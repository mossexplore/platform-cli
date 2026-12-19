# 模型查询、模板与模型部署

默认使用 `--agent`（不与 `-o json` 同传），无需预先执行 `--help`。

## 标准部署最短链路

```powershell
ml model list --name MODEL_NAME --exact --agent                                              # 1. 取 modelId
ml deployment template list --name TEMPLATE_NAME --agent                                     # 2. 取 deployTemplateId
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --dry-run --agent                     # 3. 预览核对
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --yes --agent                         # 4. 确认后提交（保留预览全部参数）
ml service list --model-name MODEL_NAME --model-version MODEL_VERSION --agent                # 5. 核验服务与部署
ml service deployment list SERVICE_ID --agent
```

## 模型查询与溯源

`model list` 每页最多 200 条。展示列表时按 `columns` 顺序列出全部列，包含业务编码。创建和更新时间已按北京时间格式化。后续查询或部署取行内 `modelId`。

```powershell
ml model list --agent
ml model detail MODEL_ID --agent
ml model source MODEL_ID --agent
ml model source MODEL_ID --train-task --agent
ml model trace MODEL_NAME MODEL_VERSION --agent
```

- `model source --agent` 返回输出版本核心字段（版本读 `modelVersion`，非详情中的 `modelTag`）；加 `--train-task` 直接返回关联训练任务核心字段（`jobId` / `taskId`）。来源标识缺失会停止溯源；`--train-task` 缺少 `jobId` 会报错。需要完整原始接口响应时改用 `-o json`。
- `model source -o table` 同时展示输出版本和关联任务时，两个区块按顺序编号。「任务基本信息」先显示 `任务id`，再显示任务名称。需要在脚本中读取关联任务 ID 时，使用 `model source MODEL_ID --train-task --agent` 并读取 `taskId`。
- `model trace` 按模型名称和版本汇总来源、训练详情及任务上下游依赖。若想看完整训练链路，对模型进行溯源，用此命令。省略版本或传空字符串时使用 `1.0.0`。命令只读，需已登录并选定业务，且具备模型列表、模型来源、训练详情和上下游依赖查询权限。训练依赖按当前训练任务 ID 核对方向，表格和 Agent 输出展示关系另一端的任务。
- `--agent` 返回 `model`、`source`、`task`、`upstream` 和 `downstream`。上下游可独立为空，空方向的 `items` 为 `[]`。匹配不到唯一模型、模型来源为空、关联任务标识缺失或查询失败时返回错误。
- `model trace -o table` 按模型溯源、训练任务详情、上游依赖和下游任务分四个编号区块。一级标题为粗体亮青色，二级标题为普通亮青色，纯文本输出也保留层级编号。

## 定位资源与部署模板

`resource template list` 和 `deployment template list` 每页最多 200 条。

```powershell
ml deployment template list --name TEMPLATE_NAME --agent
ml deployment template detail DEPLOY_TEMPLATE_ID --agent
ml resource template list --name TEMPLATE_NAME --agent
ml resource template detail RESOURCE_TEMPLATE_ID --agent
```

- 列表项均在顶层 `items`（部署模板 ID 为 `deployTemplateId`，资源模板 ID 为 `dockerId`）。`--env` 仅筛选模板环境，不切换 CLI 环境；名称匹配不唯一时请用户选择。
- 详情：`deployment template detail` 含 `deploymentTemplate` 与关联 `resourceTemplates`；`resource template detail` 含 `resourceTemplate` 与 `framework`（需完整 `frameworkPackage` 时改用 `-o json`）。
- 资源模板详情、部署模板详情和部署预览的终端标题按区块编号。云眼软件包查询返回多类筛选候选时按类别编号，返回单类候选时直接显示对应表格。

## 预览、补填与提交规则

- **资源约束**：部署模板关联的每个资源模板名必须精确匹配唯一资源，全部关联区域均参与部署；各区域实例数固定为 `1`、停用弹性伸缩；服务名与版本沿用模型。
- **缺参补填**：预览提示缺少调用超时或最大并发数时，向用户确认数值后补传 `--service-timeout MS`（毫秒）和 `--execute-limit COUNT`（并发数），**禁止猜值**，`--qps` 不能替代并发数；显式参数优先于模板。
- **预览核对**：`--dry-run` 输出完整待提交请求（业务字段在 `data`），核对模型、环境、全部区域、实例数与参数；框架参数/Secret 未脱敏，仅提取必要字段。
- **提交与判成**：`--yes` 不替代用户授权（`product` 环境须二次确认）。正式提交 `--agent` 直接返回 `result` 对象，**以 `code == 0` 判成功**（非零判失败，不凭描述猜）。发布成功不等于服务健康；超时/断连/无有效 `code` 时先查服务，**不自动重放**（已存在同名服务也不代表本次成功）；CLI 无部署等待或取消命令。

## 查询与导入组件包

用户可在终端直接运行 `ml component-pkg import`，名称和版本通过查重后，在命令内按编号选择云眼软件包。Agent 使用下面的完整参数流程。

先用 `ml component-pkg clodeye-pkg list --agent` 获取 `serviceIds`。指定 `--wise-eye-service-id` 再查 `moduleNames` 和 `domains`，补齐后查询软件包。候选服务、模块和领域的数量与软件包总数无关。只问软件包数量时在完整条件上加 `--page-size 1 --agent`，读取 `total`。来源使用 `envType` 原值，包括 `""`（生产，默认）、`aiexplore` 和 `aiexploreForPipeline`。候选匹配多个用户目标时由用户选择。

```powershell
ml component-pkg clodeye-pkg list --wise-eye-service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --source aiexplore --agent
ml component-pkg import --name NAME --version COMPONENT_VERSION --type java --service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --source aiexplore --file-version FILE_VERSION --sha256 SHA256 --dry-run --agent
ml component-pkg list --name NAME --version COMPONENT_VERSION --type java --agent
```

- 取所选条目的 `versionNum` 和 `sha256` 分别填写 `--file-version` 和 `--sha256`。`--version` 由用户指定，表示新组件包版本。沿用查询的服务、模块、领域与来源。
- 带参数查询且省略 `--source` 时直接使用生产。缺少领域时，Agent 从 `domains` 取候选，交互终端按候选选择领域。
- 核对环境与租户、类型、版本和启用状态后，获得用户授权才将预览命令中的 `--dry-run` 换为 `--yes`。收到 `comptPkgId` 后，在当前租户列表核对同一个 ID。结果未确认时先查询组件包再决定后续操作。
- 组件包命令的错误写入标准错误，前缀为 `[错误]`，支持颜色的终端显示为红色。Agent 应结合退出码和标准错误判断失败。
- DSH 中 WiseRec 和 MLOps 所有环境的组件包列表每次调用都须等待 Windows 插件确认，包括分页、跨租户和 `--agent`。提醒用户核对环境、当前租户及命令，跨租户查询需核对标题中的“全部租户”，再选择“仅允许本次”。普通终端按环境策略执行。命中确认规则的查询、部署和导入均须获得对应渠道授权并逐次确认，`--yes` 不豁免。预览不授权后续提交。不要加 `--yes` 或在拒绝后自动重试。
- 组件包列表默认查当前租户的 Java 包，其他类型须指定 `--type`。有跨租户查询权限时可用 `-A`，并按记录的 `businessId` 区分租户。`--agent` 的 `status=3` 表示已导入。
