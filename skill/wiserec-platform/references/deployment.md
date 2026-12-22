# 模型查询、模板与模型部署

默认使用 `--agent`（不与 `-o json` 同传），无需预先执行 `--help`。

## 推理资源集群

WiseRec 和 MLOps 均提供入口，需管理台支持、登录并选定业务。只读查询，不跨租户。区域和集群环境可传名称或编码，未知时用 `ml mep-cluster list --help` 查看当前登录环境的枚举。若未配置则省略对应选项，不猜编码。`--env` 不切换登录环境。算力可传自有算力（0）或三方算力（1）。主机地址可重复或用英文逗号分隔，CLI 自动去重并用 @ 拼接。

```powershell
ml mep-cluster list --region REGION --env ENV --provider-type 自有算力 --agent
ml mep-cluster list --host HOST_A --host HOST_B --agent
ml mep-cluster list --page 1 --page-size 200 --agent
```

默认第 1 页、每页 10 条，最多 200 条。统计全部集群时按 `total` 继续翻页。读取 `items` 中的 `clusterId` 和原始枚举，按 `fields` 解读，选择启用集群时检查 `used=1`。

| 资源 | 已占用量 | 总量 | 占用率（%） |
| --- | --- | --- | --- |
| CPU | cpuUseTotal | cpuLimitTotal | cpuUsagePercent |
| GPU | gpuUseTotal | gpuLimitTotal | gpuUsagePercent |
| NPU | npuUseTotal | npuLimitTotal | npuUsagePercent |
| 内存 | memoryUseTotal | memoryLimitTotal | memoryUsagePercent |

表格的斜线左侧是已占用量，右侧是总量。例如 CPU 的 15119.69/15574.65 表示已占用 15119.69 C，总量 15574.65 C，剩余 454.96 C，占用率 97.08%。终端达到 200 列时展示 14 列表格，140 至 199 列时合并展示集群信息，少于 140 列时每个集群显示为一张卡片。四项资源均有进度条，长数值会换行。终端按单格显示进度条字符，自动分析时直接读取 Agent 数值字段。Agent 直接读取数值百分比，容量字符串先转数值再计算。

- 剩余量为总量减已占用量。寻找空闲 GPU 时同时要求总量大于零、剩余量大于零。表格 0/0 表示没有容量，Agent 占用率为 null 时不参与占用率排序。
- 筛选高占用集群时按相应占用率降序。汇总同一种资源时用有效记录的已占用量之和除以总量之和，再乘 100%，避免直接平均百分比。
- 容量占用不能推断实时硬件负载。实际可部署性还取决于规格和调度条件。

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

`model list` 每页最多 200 条。模型列表作为最终结果时，按[列表展示规则](lists.md)和 `columns` 顺序展示全部列，包含业务编码。创建和更新时间已按北京时间格式化。后续查询或部署取行内 `modelId`。

```powershell
ml model list --agent
ml model detail MODEL_ID --agent
ml model source MODEL_ID --agent
ml model source MODEL_ID --train-task --agent
ml model trace MODEL_NAME MODEL_VERSION --agent
```

- `model source --agent` 的输出版本读 `modelVersion`。详情命令中对应字段是 `modelTag`。来源标识缺失时停止溯源。
- 加 `--train-task` 取训练任务的 `jobId` 和 `taskId`，缺少 `jobId` 会报错。完整原始响应使用 `-o json`。
- `model trace` 按模型名称和版本汇总来源、训练详情及任务上下游依赖。若想看完整训练链路，对模型进行溯源，用此命令。省略版本或传空字符串时使用 `1.0.0`。命令只读，需已登录并选定业务，且具备模型列表、模型来源、训练详情和上下游依赖查询权限。训练依赖按当前训练任务 ID 核对方向，表格和 Agent 输出展示关系另一端的任务。
- `--agent` 返回 `model`、`source`、`task`、`upstream` 和 `downstream`。上下游可独立为空，空方向的 `items` 为 `[]`。匹配不到唯一模型、模型来源为空、关联任务标识缺失或查询失败时返回错误。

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

## 预览、补填与提交规则

- **资源约束**：部署模板关联的每个资源模板名必须精确匹配唯一资源，全部关联区域均参与部署；各区域实例数固定为 `1`、停用弹性伸缩；服务名与版本沿用模型。
- **缺参补填**：预览提示缺少调用超时或最大并发数时，向用户确认数值后补传 `--service-timeout MS`（毫秒）和 `--execute-limit COUNT`（并发数），**禁止猜值**，`--qps` 不能替代并发数；显式参数优先于模板。
- **预览核对**：`--dry-run` 输出完整待提交请求（业务字段在 `data`），核对模型、环境、全部区域、实例数与参数；框架参数/Secret 未脱敏，仅提取必要字段。
- **授权**。预览不授权提交。`product` 环境先复述环境、目标和参数并等用户明确确认。`--yes` 不替代用户授权或强制确认。

| 提交结果 | 处理 |
| --- | --- |
| `--agent` 返回的 `result` 对象中 `code == 0` | 部署成功，继续核查服务健康 |
| `code` 非零 | 按失败处理，不凭描述猜测结果 |
| 超时、断连或缺少有效 `code` | 先查服务，禁止自动重放。同名服务已存在不能证明本次成功。CLI 无部署等待或取消命令 |

## 查询与导入组件包


1. 用 `ml component-pkg clodeye-pkg list --agent` 获取 `serviceIds`，指定 `--wise-eye-service-id` 后查 `moduleNames` 和 `domains`。有多个匹配时请用户选择。
2. 补齐服务、模块和领域后查询软件包。来源沿用 `envType` 原值，可选 `""`（生产）、`aiexplore`、`aiexploreForPipeline`。带参数查询省略来源时默认生产。
3. 只问软件包总数时，在完整条件上加 `--page-size 1 --agent` 取 `total`。不能使用候选服务、模块或领域的数量。

```powershell
ml component-pkg clodeye-pkg list --wise-eye-service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --source aiexplore --agent
ml component-pkg import --name NAME --version COMPONENT_VERSION --type java --service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --source aiexplore --file-version FILE_VERSION --sha256 SHA256 --dry-run --agent
ml component-pkg list --name NAME --version COMPONENT_VERSION --type java --agent
```

- 取所选条目的 `versionNum` 和 `sha256` 分别填写 `--file-version` 和 `--sha256`。`--version` 由用户指定，表示新组件包版本。沿用查询的服务、模块、领域与来源。
- 核对环境与租户、类型、版本和启用状态后，获得用户授权才将预览命令中的 `--dry-run` 换为 `--yes`。收到 `comptPkgId` 后，在当前租户列表核对同一个 ID。结果未确认时先查询组件包再决定后续操作。
- WiseRec 和 MLOps 的组件包列表查询（含分页、跨租户、`--agent`）都遵循环境策略。命中[强制确认](../SKILL.md#确认与授权)时由用户本人完成，跨租户核对“全部租户”提示。拒绝或确认超时立即停止。
- 组件包列表默认查当前业务的 Java 包，其他类型须指定 `--type`。使用 `-A` 前按[查询范围与名称定位](../SKILL.md#查询范围与名称定位)核对范围和权限，按记录的 `businessId` 区分业务。`--agent` 的 `status=3` 表示已导入。
