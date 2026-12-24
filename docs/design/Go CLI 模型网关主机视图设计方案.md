# Go CLI 模型网关主机视图设计方案

## 命令和范围

主机视图采用与普通服务一致的命令层级，用 [模型网关列表](Go%20CLI%20模型网关列表查询设计方案.md) 返回的网关 ID 查询该网关的主机。部署视图单独设计。

```text
ml msg host list [OPTIONS] GATEWAY_ID
```

```bash
# 查询指定网关的主机
ml msg host list GATEWAY_ID

# 查询指定集群中状态异常的主机
ml msg host list GATEWAY_ID --cluster-name CLUSTER_NAME --status 异常

# 按多个主机地址查询，以紧凑 JSON 返回第二页
ml msg host list GATEWAY_ID -A --host HOST_A --host HOST_B --page 2 --page-size 50 --agent
```

在 WiseRec 和 WiseMLOps 沿用在线授权及 `admin_required` 角色校验。仅超级管理员和超级管理员（只读）可以访问。角色缺失时先补查，无法确认权限时停止。两个 POST 都使用当前环境的 `api_endpoint`，请求头 `businessid` 取该环境 `business.json` 中的 `selected.businessId`。

**跨租户范围** 两个请求示例均未提供租户筛选字段，沿用 `ml msg list` 的默认范围，允许管理员按 ID 查询当前环境中有权访问的网关。`-A` / `--all-business` 显式表达跨租户意图，与省略时发送相同请求。两种情况都只查询指定网关，不枚举其他网关，不切换业务。实际跨租户可见性需核对服务端行为。

| 输入 | 两步请求行为 |
| --- | --- |
| `--status` | 使用普通服务主机状态枚举，中文或编码转字符串。0 正常（绿）、1 异常（红）、2 未发布（黄）、3 已卸载（蓝）、4 不存在（红）。默认空字符串 |
| `--cluster-name` | 传入 `clusterName`，按集群名称筛选，默认空字符串 |
| `--host` | 每个地址指定一次，按顺序用换行符连接，同步写入 `hostIp` 和 `nodeHost`。未传时保留各自请求模板 |
| `--page`、`--page-size` | 主机页码从 1 开始，默认第 1 页，每页 10 条，可选 1 至 200 条。Block 从第 1 页独立查全，使用相同页大小 |

`GATEWAY_ID` 是必填位置参数。需求中第二处“状态”对应的 `clusterName` 按集群名称处理。`--status` 复用普通服务的 `serviceHostStatuses` 和 `FilterParamOption` 映射，避免用仅含正常和异常的网关列表状态。非法状态、空白地址、空白网关 ID、分页越界或输出参数冲突均在业务请求前报错。

`ml msg host --help` 展示子命令，`ml msg host list --help` 依次展示用途与权限、用法、网关 ID、筛选项、分页、输出格式、跨租户选项、Agent 选项、帮助和上述示例。五种状态逐行列出，帮助无需登录。

## 先查 Block

向 `/ai/backend/mep/services/gateway/queryServiceByGatewayId` 发送下列默认请求。

```json
{"pageIndex":1,"pageSize":10,"status":"","hostIp":"","clusterName":"","nodeHost":"","gatewayId":"GATEWAY_ID"}
```

检查每页 `result.code` 和 `result.data`，按顺序收集非空的 `blockId` 并去重。返回 `gatewayId` 时核对目标。有效 `result.count` 存在时按原始记录数查满，没有总数时以短页或空页结束。遇到错误、归属冲突、分页不前进或数据不完整时停止，避免误查或只展示部分主机。没有 Block 时直接返回零条，不发送空 ID 列表。

## 再查主机

向 `/ai/backend/mep/services/queryGatewayHostList` 提交全部 Block ID。主机分页独立于 Block 页码，两个接口的筛选条件保持一致。

```json
{"blockIds":["BLOCK_ID"],"status":"","hostIp":"","clusterName":"","pageIndex":1,"pageSize":10}
```

第二步默认请求未列出 `nodeHost`，但筛选要求同时控制两个地址字段。在无地址时按上方模板省略第二步的 `nodeHost`，有地址时两步都发送这两个字段。以第三个命令示例为例，假设第一步只匹配两个 Block，则两步请求分别如下。JSON 中的 `\n` 解码后是一个换行符。

```json
{"pageIndex":1,"pageSize":50,"status":"","hostIp":"HOST_A\nHOST_B","clusterName":"","nodeHost":"HOST_A\nHOST_B","gatewayId":"GATEWAY_ID"}
```

```json
{"blockIds":["BLOCK_A","BLOCK_B"],"status":"","hostIp":"HOST_A\nHOST_B","nodeHost":"HOST_A\nHOST_B","clusterName":"","pageIndex":2,"pageSize":50}
```

## 输出

确认第二步 `result.code` 为 0 后读取 `result.data`，仅以第二步的 `result.count` 作为主机总数。总数缺失或矛盾时只显示页码和本页条数。空数组显示“暂无模型网关主机”，接口失败或数据格式错误单独报错。记录允许缺少可选字段或带有额外字段。

| 表头 | 记录字段 | 显示 |
| --- | --- | --- |
| 集群 | `clusterName` | 集群名称 |
| Pod 名称 | `nodeName` | 完整名称 |
| IP 地址 | `nodeHost` | 保留端口 |
| 规格 | `spec` | 原值 |
| 状态 | `health_status` | 与筛选共用枚举，未知编码保留原值 |
| CPU、内存 | `cpuUsage`、`memUsage` | 比例乘以 100，保留两位小数。低于 60% 为绿色，60% 至 90% 为橙色，高于 90% 为红色。无效值显示短横线 |
| 创建时间、更新时间 | `create_time`、`update_time` | 毫秒时间戳或带时区时间转换到北京时间，格式为 `YYYY-MM-DD HH:mm:ss` |

`-o` / `--output` 支持 `table` 和 `json`。表格显示上述九列和分页信息。示例中的 CPU 比例 0.02 显示为绿色 2.00%，内存比例 0.57 显示为绿色 57.00%。JSON 保留主机接口完整成功响应，无 Block 时由 CLI 返回 `{"result":{"code":0,"data":[],"count":0}}`，不虚构服务端请求标识。`--agent` 与 `-o` 互斥，提供列、枚举说明、资源比例及展示值、分页信息，省略容器明细。

## 验收

同步命令树、使用手册、Skill 入口、命令速查和排障示例。排障时先按业务与环境确认网关 ID，再查看异常主机及资源使用率，避免混用网关 ID、服务 ID 和 Block ID。

验证无权限时不调用任何网关接口，跨租户查询保持登录业务请求头。覆盖多地址、状态编码与中文、第二页主机、无总数的多页 Block、空结果、重复页及失败中止。核对表格、JSON、Agent、窄屏与宽屏帮助以及命令树。
