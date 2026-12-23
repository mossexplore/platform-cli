# 服务与服务日志

用户仅提到“服务”时默认查询本模块。明确查询大模型服务时使用[大模型服务列表](lm-services.md)，不将 lmsId 用作 SERVICE_ID。

以下查询与操作默认使用 `--agent`（不与 `-o json` 同传）；仅在需要原始完整字段（如 `nodeId`、`deployId`、`mockResponseRaw`）时去掉 `--agent` 改用 `-o json`。

## 主机视图和部署视图的空结果

- 已从用户或普通服务列表确认 `infraType=nuwa` 时，直接答复“该服务采用云原生部署方式，当前暂不支持查询主机视图和部署视图，请等待后续开放。”跳过视图查询及依赖这些视图的后续操作。多个服务逐个判断，不影响其他服务或服务列表本身。
- 仅有服务 ID、部署方式未知时，直接查目标视图，不为确认部署方式额外查询或遍历服务列表。无筛选的主机首页返回空数组且 `total=0`，或部署首页返回空数组时，说明未查到对应记录，并提醒云原生服务暂不支持该视图，无法据此确认是否有运行实例。不要把空结果当成云原生的证据。已知为其他部署方式时按实际结果回答。
- 指定了具体状态、集群名称或 Pod IP 时，只说明筛选范围和匹配情况。`--status 全部` 等同于未筛选状态。第二页及以后为空时仅说明本页情况。查询失败时保留错误码和脱敏后的描述，不作空结果处理。

## 服务查询与主机定位

**登录环境与服务环境**。直接查询服务。登录环境取顶层 `context.environment`。例如登录环境为 `mirror`，记录的 `env=production` 仅表示服务环境。

- 只查服务时直接回答。继续查主机时在原登录环境使用该记录的 `serviceId`。
- 禁止据此运行 `ml env list`、`ml env use`、`ml env connect` 或 `ml login`。监控环境歧义按原错误报告。

**高频最短链路**：
- **定位 Pod**。先用 `ml service list --name NAME --exact --agent` 取得服务 ID 和部署方式，确认不是云原生后再用 `ml service host list SERVICE_ID --agent` 取 `nodeName`、`clusterName`。
- **查事件**用 `ml service host pod-event --pod POD_NAME --cluster-name CLUSTER_NAME --agent`。**查标准输出**用 `ml service host log-stdout --pod POD_NAME --agent`。
- **业务日志检索**：先 `--type TYPE --list --no-input --agent` 取文件名 → 再 `--type TYPE --file FILE_NAME -k KEY -n 200 --no-input --agent` 查正文

## 定位服务与主机

按部署方式查询普通服务时使用 `--infra-type`，支持 `container`（云化）、`algo-container`（算子云化）、`composite-container`（组合服务云化）、`nuwa`（云原生）及对应中文名称。列表在服务环境后展示部署方式，优先使用 `display.infraType`。服务环境 `env` 和部署方式 `infraType` 是独立字段。

- `service list` 和 `service host list` 每页最多 200 条。各列表按 `columns` 渲染。
- 服务列表使用 `-A` 前按[查询范围与名称定位](../SKILL.md#查询范围与名称定位)核对范围和权限。跨租户时末列为业务编码，查主机前按记录的 `businessId` 核对或切换业务。
- 部署列表从 `display` 读取组合后的镜像、资源规格和框架文案。状态优先使用 `display.status`，缺少时保留 `status` 原值。

```powershell
ml service list --agent
ml service list --infra-type algo-container --agent
ml service list --name SERVICE_NAME --exact --agent
ml service host list SERVICE_ID --agent
# 用户明确要求第 2 页、每页 50 条时使用
ml service host list SERVICE_ID --page 2 --page-size 50 --agent
ml service host list SERVICE_ID --status 异常 --cluster-name CLUSTER_NAME --agent
ml service host list SERVICE_ID --pod-ip POD_IP --agent
ml service deployment list SERVICE_ID --agent
```

- WiseRec 和 MLOps 均可分页查询 `host list`。`--page` 从 1 开始，默认 1。`--page-size` 为 1 到 200，默认 10。`nodeName` 为 Pod 名称，`nodeHost` 为 Pod IP。
- `--agent` 返回 `pagination: "paged"`，`returnedCount` 为本页返回条数。用 `pageIndex`、`pageSize` 和 `total` 判断是否还有下一页。
- `--pod-ip` 仅传 IP（不带端口），空值会报错。
- `--status` 接受状态代码或中文名称：`0` 正常、`1` 异常、`2` 未发布、`3` 已卸载、`4` 不存在。省略、传 `全部` 或传空字符串时查询全部状态。`--cluster-name` 输入完整集群名称，默认查询全部集群。筛选条件可一起使用。
- `--agent` 省略空值，保留非空的 `health_status` 代码，其释义见 `fields.health_status`。`-o json` 保留原值。

## 部署视图与配置

查询实际部署配置使用本节命令。查询模板定义、引用数量或风险项见[部署 YAML 模板](yaml.md)，仅 WiseMLOps 超级管理台可用。

WiseRec 和 WiseMLOps 均支持。登录并选择服务所属业务，使用普通服务的 `serviceId`，不传 `-A`。各命令分别鉴权，只读访问平台。`yaml --file` 会新建本地文件。已知云原生时遵循[视图限制](#主机视图和部署视图的空结果)，其余情况已有必要参数时直接执行目标命令。查实际运行的主机用 `service host list`。

```powershell
# 查询部署信息
ml service deployment list SERVICE_ID --agent

# 按集群展开 Block 详情
ml service deployment block SERVICE_ID --infra-type container --cluster-name CLUSTER_NAME --agent

# 查看算子云化的 PredictLite 资源
ml service deployment block SERVICE_ID --infra-type algo-container --block-id BLOCK_ID --agent

# 查看指定工作负载的部署 YAML
ml service deployment yaml SERVICE_ID --infra-type container --block-id BLOCK_ID --workload-name WORKLOAD_NAME --agent

# 保存指定部署记录的 YAML 到本地
ml service deployment yaml SERVICE_ID --infra-type composite-container --block-id BLOCK_ID --deploy-id DEPLOY_ID --file FILE_PATH --agent

# 查询指定部署的环境变量
ml service deployment env SERVICE_ID --block-id BLOCK_ID --agent

# 查询指定集群的主机映射
ml service deployment hosts SERVICE_ID --cluster-name CLUSTER_NAME --agent
```

- 用户说“查看部署情况”时按[列表规则](lists.md)展示当页完整 14 列表格，只有一行也展示。镜像、规格、框架、YAML 模板、实例数优先取 `display`。环境变量和主机映射仅显示条数。分别按 `envCount` 和 `hostMappingCount` 判断，大于零时加粗整格，如 **3 项**。0 项和 `-` 不加粗。首列为区域，保留 Block 名称。`blockId` 仅用于定位部署，不加入列表表格。
- 部署列表非空时，分页信息后提示可查看 Block 详情。仅当页有对应正数时才提及环境变量或主机映射。例如仅有环境变量时，写“**提示** 可继续查看环境变量或 Block 详情。”不自动查询这些内容。
- 用户要求展开部署、查看 Block 详情、部署的工作负载、组件包或 PredictLite 资源时用 `block`。查正文才用 `yaml`。这两个命令必填 `SERVICE_ID` 和 `--infra-type`，支持 `container`（云化）、`composite-container`（组合服务云化）、`algo-container`（算子云化）及对应中文名称。已知是 `nuwa` 时不调用这两个命令。可选 `--block-id` 或 `--cluster-name` 精确定位，两者互斥。优先复用服务列表的 `serviceId`、`infraType` 及部署视图的 `blockId`，不要从集群名称推断部署方式。
- Block 详情即使只有一条也按 `columns` 展示表格。云化和组合服务云化展示 7 列，算子云化展示 5 列，不添加定位 ID。仅算子云化按所有分片整体计算一个实例。例如，模型有 3 个分片，实例数为 1。算子云化时在表格下保留这条说明。部署 YAML 列按 `hasYaml` 展示 **可查看** 或 `-`。仅当页有可查看的记录时，提示一次可继续查看部署 YAML。
- 仅在用户明确要求查看、分析或保存部署 YAML 时取正文。使用 `hasYaml` 判断是否可查。可指定 `--deploy-id` 或完整 `--workload-name`，两者互斥。遇到 `DEPLOYMENT_AMBIGUOUS` 或 `WORKLOAD_AMBIGUOUS` 时展示候选并等待选择，再分别传 `--block-id` 或 `--deploy-id`。正文脱敏后用 YAML 代码块展示。仅按用户指定路径保存，目录须存在，不覆盖文件，保存后不回显正文。
- `list` 和 `block` 默认第 1 页，每页 10 条，最多 200 条。仅有 `returnedCount`，页脚显示页码、页长和当页条数。仅为统计总数时加 `--page-size 200` 逐页查询至短页或空页，汇总实际条数，满页时继续查下一页。部署列表出现重复 Block ID、Block 详情出现重复部署记录 ID、分页失败或无法确认完整性时不报告总数。
- 仅在用户要求对应配置时执行 `env` 或 `hosts`，不为读取单项配置请求完整部署 JSON。可省略定位条件或指定一个完整 Block ID 或集群名称。遇到 `DEPLOYMENT_AMBIGUOUS`，按 `error.candidates` 列表展示候选并等待选择，再传 `--block-id`，不默认选择首条。
- 配置正文按 `items` 原序用多行代码块展示 `envKey=envValue` 或 `hostIp=hostName`，保留重复项、空值和等号。只展示所需内容，遮蔽密码、密钥、Token、签名链接等敏感信息。空数组说明该部署未配置相应内容。

## 查看最近 24 小时的服务监控

```powershell
ml service metrics MODEL_NAME --agent
ml service metrics MODEL_NAME MODEL_VERSION -o json
```

- WiseRec 和 MLOps 均支持。先登录并选择业务，需要 `service metrics` 和 `service list` 的权限。监控接口只读，按模型名称和模型版本精确查询，省略版本时使用 `1.0.0`。同一模型和版本匹配多个监控环境时终止。
- `--agent` 以紧凑 JSON 输出完整接口响应，`-o json` 则使用缩进。全部采样点位于 `result.data`，保留接口返回的字段、顺序、时间、比例值和空值。需要逐点表格时用 `-o table`，时间按北京时间显示。
- **生成报告**。Windows 上用 `ml service metrics MODEL_NAME [MODEL_VERSION] -o html`，保存后自动打开浏览器。优先写入 `D:\tmp\cli_service_metrics`。该目录不可用时改存当前目录，跳过历史清理。
- **保留历史**。默认目录 HTML 达到 10 个时，非交互调用会报错。用户希望保留历史时加 `--keep-history` 生成新报告。
- **清理风险**。交互终端会列出本工具在共享目录生成的普通服务和[模型网关](lm-services.md#模型网关监控)历史报告。用户确认继续并输入 `DELETE` 后会全部删除，Agent 不得代为确认。
- 生成报告后告知用户实际保存路径。报告页头含服务名称、版本和查询时间范围，图表细节由用户在浏览器中查看。

## 服务与主机 Mock 测试

```powershell
ml service mock SERVICE_ID --agent
ml service mock SERVICE_ID --request-sample-file '.\sample.json' --transmission-tag 1 --agent
ml service host mock SERVICE_ID --pod-ip POD_IP --agent
ml service host mock SERVICE_ID --pod-ip POD_IP --request-sample-file '.\sample.json' --transmission-tag 1 --agent
```

- **真实调用且无内置确认，环境另有确认要求时须等待用户批准**：无 `--dry-run` / `--yes`，执行前核对服务 ID、样例与用户意图；超时或断连不盲目重试。
- **请求报文**。默认读取服务文档样例。自定义报文只通过 `--request-sample-file` 传本地 UTF-8 JSON 文件，勿构造 `--request-file`。
- **目标参数**。`--transmission-tag` 默认 `0`，仅支持 `0|1`。`host mock` 仅需 `--pod-ip`（不带端口），无匹配或多台匹配时停止。
- **结果与退出码**：`--agent` 返回顶层 `nodeList`；当节点 `retCode` 为非零整数时，两个测试命令均在 stderr 输出“服务响应码异常”警告，仅有该警告时退出 `0`。两者在无节点、结果码缺失或非整数、报文无效时均退出 `1`。结合节点报文和 stderr 判断业务结果。

## Pod 事件与标准输出日志

```powershell
ml service host pod-event --pod POD_NAME --cluster-name CLUSTER_NAME --agent
ml service host pod-event SERVICE_ID --no-input --agent
ml service host log-stdout --pod POD_NAME --agent
ml service host log-stdout --pod POD_NAME -c filebeat --agent
ml service host log-stdout SERVICE_ID --no-input --agent
```

- **双模式寻址**：已知 `--pod`（`pod-event` 需配 `--cluster-name`）时可省 `SERVICE_ID`；仅传 `SERVICE_ID` 时仅单台主机自动选中，多台主机在非交互下须传 `--no-input` 并补齐参数。
- **`pod-event`**：返回无分页列表 JSON（`items` 含 `type`、`reason`、`message`、`lastTimestamp`、`count`）。
- **`log-stdout`**：`-c` / `--container` 默认 `appcontainer`，合法容器名动态取自返回中的 `containerStates`（顶层含 `containerStates` 与 `data`）。文本输出按「1. 容器状态」「2. 详细日志」展示。

## 业务日志检索（`service host log-search`）

非交互环境必加 `--no-input` 并显式指定 `--type`（该命令不支持 `-o json`，加 `--agent` 时 `--list` 返回文件列表 JSON，正文返回 `{"fileName":"...","content":"..."}`）：

```powershell
ml service host log-search SERVICE_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type interface_manager --list --no-input --agent
ml service host log-search SERVICE_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type interface --file FILE_NAME -k error -n 200 --no-input --agent
```

- `--pod` 与 `--cluster-name` 必须成对提供（CLI 按 Pod 名称和集群查找实例，读取匹配实例的 `infraType`）；未指定时仅唯一主机自动选中，多文件同理需补 `--file`。
- `--list` 与正文选项互斥；`-k` 可重复，`-n` 默认 `200`；高级选项：`--search-order tail|head`（默认 `tail`）、`--grep-scope A|B|C`、`--grep-line N`。
- **`--type` 类别**（无默认值，取决于主机 `infraType`）：
  - `algo`：`run`、`interface`、`interface_manager`、`gc`、`metrics`
  - `infer-python`：`run`、`interface`、`metrics`、`engine`、`ascend`、`mslite`、`alarm`
  - `rtc`：`rtc`、`run`、`interface`、`dcs`、`metrics`、`gc`、`interface_manager`、`interface_extend`、`engine`、`monitor`、`catalina`、`dmq`
- 日志可能含敏感信息，仅摘录任务所需片段。
