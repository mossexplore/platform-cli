# Go CLI 模型网关列表查询设计方案

## 范围与权限

模型网关是部署在 Kubernetes 上的 Java 微服务，位于普通服务和大模型服务的上游。网关对流量进行分类、流控和负载均衡，再转发给下游服务。排障时可先确认同一网关是否影响多个服务，再结合网关日志和下游实例状态定位。列表只提供查询时的快照，无法据此还原历史路由或故障原因。

在 WiseRec 和 WiseMLOps 的“模型与服务”分组注册只读命令 `ml msg list`。帮助和命令树可离线查看。查询须登录、选定业务并通过在线命令授权。所有查询路径均通过 `admin_required` 调用 `RequireAdmin`，包括仅查当前业务、跨租户、JSON 和 Agent 输出。角色标志缺失时通过 `/ai/user/info` 补查。只有超级管理员或超级管理员（只读）可以继续。权限不足或无法确认时停止，不调用网关接口。

## 调用与租户范围

```bash
# 查询当前环境全部租户的异常网关
ml msg list -A --status 异常

# 限定租户和网关名称
ml msg list --business-id BUSINESS_ID --name GATEWAY_NAME

# 获取当前租户正常网关的第二页
ml msg list --status 0 --page 2 --page-size 50 --agent
```

使用当前具体环境在 `config.json` 中的 `api_endpoint`，发送 `POST /ai/backend/mep/services/gateway/queryGatewayList`。请求头 `businessid` 始终取自 `business.json` 中该环境的 `selected.businessId`。默认查询当前租户，请求体中的 `CURRENT_BUSINESS_ID` 取自同一环境的 `selected.businessId`。筛选目标仅写入请求体，不更改登录业务或本地选择。

```json
{
  "pageIndex": 1,
  "pageSize": 10,
  "businessId": "CURRENT_BUSINESS_ID",
  "gatewayName": "",
  "teamId": "",
  "upstreamName": "",
  "status": null
}
```

| 选项 | 请求字段 | 规则 |
| --- | --- | --- |
| `--name` | `gatewayName` | 网关名称，去除首尾空白后提交 |
| `--status` | `status` | 正常或 0 发送字符串 `"0"`，异常或 1 发送字符串 `"1"`，省略时为 null |
| `--business-id` | `businessId` | 目标业务编码，不接受空白值。省略时默认查询当前租户 |
| `-A`、`--all-business` | `businessId` | 显式查询全部租户，发送 null，与 `--business-id` 互斥 |
| `--page`、`--page-size` | `pageIndex`、`pageSize` | 页码从 1 开始，每页 1 至 200 条 |

`teamId` 和 `upstreamName` 保持空字符串。使用 `EnumSpec` 定义状态码、名称和颜色，由同一份定义生成 `FilterParamOption`，统一驱动参数校验、编码转换和帮助。非法参数在查询前返回用法错误。

## 响应与展示

校验 `result.code` 为 0，读取 `result.gateways`。以 `result.count` 作为匹配的网关总数，缺失或与分页矛盾时不推算总数。空数组显示“暂无模型网关”，接口错误单独报错。允许记录包含额外字段，也允许缺少可选展示字段。

| 表头（按顺序） | 记录字段 | 展示规则 |
| --- | --- | --- |
| 网关 ID | `gatewayId` | 首列固定 36 格，完整保留 ID，其他长字段优先换行 |
| 网关名称 | `gatewayName` | 原值 |
| 环境 | `env` | 在当前环境的 `mep_resource_cluster.env` 中按值反查键，未匹配时显示原码 |
| 状态 | `status` | 0 正常绿色，1 异常红色，未知码保留原值 |
| 服务实例 | `count` | 当前网关的实例数 |
| 业务编码 | `businessId` | 网关所属业务，所有查询范围都展示 |
| runtime 集群名称 | `runtimeClusterName` | 缺失显示 `-` |
| 部署方式 | `infraType` | 复用普通服务的 `serviceInfraTypes`，未知编码保留原值，缺失显示 `-` |
| CPU 使用率 | `currentCpuUsage` | 比例转换为百分比 |
| 内存 | `currentMemUsage` | 比例转换为百分比 |
| 部署时间 | `createTime` | 按北京时间展示 |
| 更新时间 | `updateTime` | 按北京时间展示 |

使用率接收数字或数字字符串，乘以 100 并保留两位小数，如 `0.47` 显示为 `47.00%`。按未舍入的比例着色，低于 60% 为绿色，60% 至 90%（含两端）为橙色，高于 90% 为红色。缺失、负数和非有限值显示 `-`，不着色。毫秒时间戳和含时区的时间统一转换到 UTC+8，格式为 `YYYY-MM-DD HH:mm:ss`。

`-o table` 使用上述表格，`-o json` 保留完整成功响应及扩展字段。`--agent` 与 `-o` 互斥，返回分页信息、列定义、字段说明和精简记录。字段说明区分实例数和网关总数，标明 CPU、内存原值的比例单位，并提供状态、环境和部署方式映射。记录保留原始比例，百分比等展示值放入 `display`。

## 验收

- 模拟普通账号、超级管理员和只读管理员。验证拒绝时网关请求数为零，指定其他业务时请求头仍为登录业务。
- 核对默认请求体、两种状态的中文和编码、分页上限、范围互斥、空结果、未知环境、缺失集群名和额外字段。
- 对照表格、完整 JSON 与 Agent 输出，检查 36 格首列、两种时间输入、颜色边界和分页总数。检查 80 列及宽终端帮助与命令树。
- 同步[使用手册](../guides/WiseRec%20CLI%20使用手册.md)和[模型网关排障指引](../../skill/wiserec-platform/references/msg.md)，运行 Go 全量测试及 Skill 索引校验。真实管理台联调需另行确认权限和返回数据。
