# Go CLI 模型网关部署视图设计方案

## 1. 命令与使用场景

用户先从[模型网关列表](Go%20CLI%20模型网关列表查询设计方案.md)取得网关 ID，再查该网关部署在哪些集群、使用什么镜像和规格，最后按 Block 查看某一项配置。命令层级沿用普通服务的 `ml service deployment`。

| 命令 | 用途 | 默认展示 |
| --- | --- | --- |
| `ml msg deployment list GATEWAY_ID` | 查询指定模型网关的部署视图 | 13 列表格 |
| `ml msg deployment yaml GATEWAY_ID` | 查看或保存指定部署的 YAML 模板 | 多行 YAML 正文 |
| `ml msg deployment env GATEWAY_ID` | 查看指定部署的环境变量 | 每行一个 `键=值` |
| `ml msg deployment hosts GATEWAY_ID` | 查看指定部署的主机映射 | 每行一个 `IP=主机名` |

`hosts` 展示部署中的静态主机映射。查询 Pod、健康状态及资源使用率请用[主机视图](Go%20CLI%20模型网关主机视图设计方案.md)的 `ml msg host list GATEWAY_ID`。

```bash
# 查看部署并复制首列 Block ID
ml msg deployment list GATEWAY_ID

# 查看该 Block 的 YAML 模板
ml msg deployment yaml GATEWAY_ID --block-id BLOCK_ID

# 保存 YAML 到本地新文件
ml msg deployment yaml GATEWAY_ID --block-id BLOCK_ID --file FILE_PATH

# 查看指定集群的环境变量
ml msg deployment env GATEWAY_ID --cluster-name CLUSTER_NAME

# 查看指定 Block 的主机映射
ml msg deployment hosts GATEWAY_ID --block-id BLOCK_ID
```

## 2. 权限与接口

沿用模型网关列表和主机视图的权限边界。WiseRec 和 WiseMLOps 均须登录、选定业务、通过在线命令授权，并由 CLI 校验超级管理员或超级管理员（只读）角色。角色标志缺失时先补查，无法确认权限时停止。四条命令、所有输出模式及保存文件均执行相同检查。`--help` 无需登录。

四条命令每次执行各查询一次当前环境 `config.json` 中 `api_endpoint` 对应的接口。请求头 `businessid` 固定读取 `business.json` 当前环境的 `selected.businessId`。只读查询不切换业务。

```text
POST /ai/backend/mep/services/gateway/queryServiceByGatewayId
```

```json
{"pageIndex":1,"pageSize":10,"gatewayId":"GATEWAY_ID"}
```

- 请求体只含上面三个字段。仅替换 `gatewayId`，不附加主机视图的空筛选字段，不调用主机、框架或 YAML 详情接口。每次从本次响应取值，不缓存配置。
- `-A` / `--all-business` 沿用主机视图约定，显式跨租户按 ID 查询，省略时请求相同。始终只查询给定网关。限定租户时先用 `ml msg list --business-id BUSINESS_ID` 核对归属。
- 不提供 `--page`、`--page-size` 或自动翻页。详情命令的 `--block-id` 和 `--cluster-name` 只在本次返回的记录中匹配，不发送给服务端。
- 校验 `result.code` 成功及 `result.data` 为有效数组。若记录含 `gatewayId`，核对与请求一致。接口失败、归属冲突、无效列表均报错，不输出配置。允许存在未列出的响应字段。

**范围限制**　四条命令都只能访问第 1 页，最多 10 条。页尾显示“第 1 页 · 每页 10 条 · 本页返回 N 条”。若有效的 `result.count` 大于本页条数，另提示总数和当前限制。未给总数且返回满 10 条时提示可能还有更多部署。空数组表示本页无记录，不把缺失或矛盾的总数推断为零。

## 3. 部署列表

| 顺序 | 表头 | 来自 `result.data[i]` | 表格处理 |
| --- | --- | --- | --- |
| 1 | blockId | `blockId` | 首列固定 36 格，ID 完整可复制，不换行、不截断。其余长字段优先换行 |
| 2 | 区域 | `region` | 在当前环境的 `mep_resource_cluster.region` 中按 value 反查 key。未匹配时保留原码 |
| 3 | 站点 | `domain` | 原值 |
| 4 | 集群名称 | `clusterName` | 原值 |
| 5 | 镜像 | `imageName`、`imageVersion` | 名称与版本之间恰好一个半角空格，如 `gateway IMAGE_TAG` |
| 6 | 规格 | `cpuLimit`、`memoryLimit` | CPU 后加 C，内存后加 G，连续拼接，如 `12C48G` |
| 7 | MSG 框架 | `inferName`、`inferVersion` | 用 `@` 连接，如 `FRAMEWORK_NAME@FRAMEWORK_VERSION` |
| 8 | YAML 名称 | `yamlId` | 直接展示接口值，不根据 ID 另查名称 |
| 9 | YAML 模板 | `deployYaml` | 有非空正文显示绿色“可查看”，否则显示 `-` |
| 10 | 环境变量 | `envVars` | 非空数组显示绿色“N 项”，空数组显示“0 项”，缺失或不可计数显示 `-` |
| 11 | 主机映射 | `hostIpNames` | 与环境变量使用相同计数和颜色规则 |
| 12 | 创建时间 | `createTime` | 毫秒时间戳或带时区时间转北京时间 |
| 13 | 更新时间 | `updateTime` | 与创建时间相同，格式为 `YYYY-MM-DD HH:mm:ss` |

拼接时仅展示有值的部分，保留数值 0，缺失一项时不留下孤立的空格、`@` 或单位。两项均缺失时显示 `-`。例如 CPU 为 12、内存缺失时显示 `12C`。时间戳 `1798077993000` 对应北京时间 **2026-12-24 10:06:33**。

列表按当页实际存在的内容在表格下方显示对应命令提示。单条记录可直接带入 Block ID。多条记录提示从首列复制目标 ID，不默认选择第一条。提示只出现在表格模式，避免混入 JSON。

## 4. 选择部署与查看配置

`yaml`、`env`、`hosts` 共享以下规则。每次只输出所选 Block 的一类配置。

1. `--block-id BLOCK_ID` 精确匹配完整 ID，`--cluster-name CLUSTER_NAME` 精确匹配完整集群名称。两者互斥，均不接受空白值。网关记录已包含配置，不要求 `--infra-type`、`--deploy-id` 或工作负载名称。
2. 未指定条件时，以本页记录为候选。唯一匹配时直接显示。若已知有后续记录，或满页且总数未知，未指定 Block ID 时明确提示匹配范围仅限首页，避免误认为全网关唯一。
3. 多条匹配时，交互文本模式列出序号、Block ID、区域、站点、集群名称和所选配置的可用性供选择。非交互、JSON 和 Agent 模式返回 `DEPLOYMENT_AMBIGUOUS` 与候选标识，提示使用 `--block-id`。候选不包含配置正文。
4. 无匹配提示“当前网关第 1 页未找到匹配部署，仅查询前 10 条”。重复的目标 ID 或无法确认目标身份时停止，不猜测目标，不写文件。

### YAML 模板

直接读取选中记录的 `deployYaml`。外层 JSON 解码将普通 `\n` 还原为换行。若已经是多行文本，保留原始缩进、注释、空行及值内部的字面转义。只有确定额外编码时才再解码一层。无法判定时保留原文并向标准错误输出告警，避免整段替换破坏 YAML 中的脚本和字符串。正文为空时提示暂无 YAML 配置，不创建空文件。

`--file FILE_PATH` 仅用于 `yaml`，保存与文本输出相同的内容。要求本地父目录存在，已有文件不覆盖。成功后只报告路径、保存结果和字节数，不再回显正文。

### 环境变量与主机映射

按普通服务的条目格式设计，网关环境变量数组使用 `envVars`。目前只提供了顶层字段名，以下条目键名是待用网关实际响应核对的假设。

| 命令 | 数组 | 条目字段 | 文本示例 |
| --- | --- | --- | --- |
| `env` | `envVars` | `envKey`、`envValue` | `LOG_LEVEL=INFO` |
| `hosts` | `hostIpNames` | `hostIp`、`hostName` | `192.0.2.10=gateway.example` |

逐条按原顺序输出，每行一项，保留重复键和空字符串值。值中的 `=` 保留。空数组提示该部署未配置对应内容。字段缺失、类型不符或条目缺少必要键时明确报错，不把解析失败显示成 0 项，也不输出半份结果。

## 5. 输出与帮助

| 模式 | 列表 | 配置详情 |
| --- | --- | --- |
| `-o` / `--output` | `table` 或 `json`，默认表格。JSON 保留完整原响应，可能包含敏感配置 | `text` 或 `json`，默认文本。JSON 仅返回目标标识及所选内容 |
| `--agent` | 紧凑 JSON，提供 `columns`、`fields`、`items` 和固定首页分页信息。保留 Block ID、区域映射、拼接展示值、`hasYaml`、`envCount`、`hostMappingCount`，省略三类正文 | 返回 `gatewayId`、`blockId`、`clusterName` 及选中的 `deployYaml` 或键值条目。保存文件时只返回标识和保存结果 |
| `--help` | 说明固定首页、权限、配置敏感性及详情入口 | 说明选择规则、互斥关系、敏感内容及 YAML 保存副作用 |

`--agent` 和 `-o` 互斥。帮助和命令树可离线查看。列表不把配置值放入提示或报错。完整 JSON、详情输出和保存的 YAML 可能包含凭据，Skill 应先用列表定位目标，仅在用户明确要求查看对应内容时读取详情。

## 6. 实施验收清单

- 用两种管理台的模拟响应检查角色拒绝、请求头、固定三字段请求、每次一次查询、无额外详情请求和无翻页。验证普通账号被拒绝时不查询配置。
- 核对 13 列顺序、36 格首列、区域反查、字段缺失与零值、三种拼接、时间换算及长内容摘要。列表表格和 Agent 输出不得包含配置正文。
- 覆盖空页、满页无总数、总数超过 10、重复 Block ID、同名集群、多候选交互和非交互错误。确认首页未命中不会误报全局不存在。
- 用实际换行、额外 JSON 编码、字面反斜杠、重复键、空值和异常条目验证详情解析。检查文件不覆盖、保存后不回显，以及 JSON 可独立解析。
- 同步使用手册、命令树、Skill 与速查表，检查 80 列和宽终端帮助，执行 Go 全量测试及 Skill 校验。
