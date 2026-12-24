# Go CLI 模型网关 Block 与部署节点查询设计方案

## 1. 查询路径

在[模型网关部署视图](Go%20CLI%20模型网关部署视图设计方案.md)下增加三个只读命令。用户从部署列表首列复制 `blockId`，展开工作负载后再从首列复制 `deployId`。已知目标 ID 时可直接查询，无需从网关列表开始。

| 命令 | 输入来源 | 查询结果 |
| --- | --- | --- |
| `ml msg deployment list GATEWAY_ID`（已有） | 网关列表 | 网关部署，首列为 Block ID |
| `ml msg deployment block list BLOCK_ID` | 部署列表的 `blockId` | 当前 Block 的工作负载，首列为部署 ID |
| `ml msg deployment block yaml BLOCK_ID --deploy-id DEPLOY_ID` | 上述 Block ID 和目标行的 `deployId` | 指定工作负载的部署 YAML |
| `ml msg deployment node list DEPLOY_ID` | 工作负载的 `deployId` | 该次部署下的 Pod 节点 |

同一 Block 可包含多个工作负载。查节点时直接传部署 ID，无需传网关 ID、Block ID 或部署方式。新命令不依赖上级部署列表的固定首页，也不更改以下已有命令。

- `ml msg deployment yaml GATEWAY_ID --block-id BLOCK_ID` 查看 Block 的 YAML 模板。新命令 `block yaml` 读取工作负载记录的 `deployYaml`。两处内容可能不同，任一为空时都不从另一处补取。
- `ml msg deployment hosts GATEWAY_ID` 查看静态主机映射。[主机视图](Go%20CLI%20模型网关主机视图设计方案.md)的 `ml msg host list GATEWAY_ID` 汇总网关主机。新命令 `node list` 只查看一个部署的节点。

### 典型操作

```bash
# 展开指定 Block，复制目标工作负载的部署 ID
ml msg deployment block list BLOCK_ID

# 查看该工作负载的部署 YAML
ml msg deployment block yaml BLOCK_ID --deploy-id DEPLOY_ID

# 查询该部署下指定地址的异常节点
ml msg deployment node list DEPLOY_ID --status 异常 --host HOST_A --host HOST_B
```

## 2. 公共约定

- **权限**　沿用 WiseRec 和 WiseMLOps 模型网关命令的在线授权与 CLI 角色校验。仅超级管理员或超级管理员（只读）可查询。角色缺失先补查，无法确认时停止。所有输出方式及文件保存均适用。
- **环境与租户**　使用当前环境 `config.json` 中的 `api_endpoint`。每次 POST 的请求头 `businessid` 读取 `business.json` 当前具体环境的 `selected.businessId`。不使用响应中的业务编码替代。沿用 `-A` / `--all-business` 约定，显式跨租户与默认请求相同，仅查指定 ID，不切换业务，不额外向请求体写入租户字段。
- **分页**　两个列表均支持 `--page`（默认 1、最小 1）和 `--page-size`（默认 10）。工作负载每页 1 至 200 条。节点接口未明确上限，沿用网关主机视图的客户端上限 200，服务端上限待联调确认。列表仅请求指定页。
- **总数**　各自读取本次响应中有效的 `result.count`。总数须覆盖当前页偏移和返回记录数。缺失或矛盾时只报告页码、每页条数和本页返回条数，Agent 省略 `total`。不把工作负载实例数、本页条数、节点总数互相替代。
- **输出**　两个列表的 `-o` / `--output` 支持 `table`（默认）和 `json`。完整 JSON 保留接口原响应，包括扩展字段及可能的敏感配置。`--agent` 与 `-o` 互斥，列表返回分页、列、字段映射和精简记录。表格提示不写入 JSON。各层 `--help` 无需登录。
- **错误处理**　必填 ID、选项值不得为空白，非法参数在业务请求前报错。校验 `result.code` 为 0 且 `result.data` 是有效数组。若记录返回对应的 `blockId` 或 `deployId`，须与该次请求的目标一致。归属冲突、接口失败或响应结构异常时报错。空数组是有效空结果。允许字段缺失或扩展，不根据部分示例推断完整响应。
- **时间**　毫秒时间戳或带时区的时间转换到北京时间 UTC+8，格式为 `YYYY-MM-DD HH:mm:ss`。表格中缺失的普通展示字段显示 `-`。

## 3. Block 工作负载列表

```text
ml msg deployment block list [OPTIONS] BLOCK_ID
```

向 `/ai/backend/mep/services/gateway/queryDeployByBlockId` 发送 POST。默认请求体如下。

```json
{"pageIndex":1,"pageSize":10,"blockId":"BLOCK_ID"}
```

| 顺序 | 表头 | 来自 `result.data[i]` | 处理规则 |
| --- | --- | --- | --- |
| 1 | deployId | `deployId` | 固定 36 格，完整保留 ID，不换行、不截断，其余长字段优先换行 |
| 2 | 工作负载名称 | `workLoadName` | 使用响应中的准确大小写，保留完整名称 |
| 3 | 实例数 | `replicas` | 读取顶层值，保留 0，不使用 `deploymentStatus.replicas` 或更新实例数 |
| 4 | 部署 YAML | `deployYaml` | 非空白正文显示绿色“可查看”，空白、空值或缺失显示 `-`，不在表格展开 |
| 5 | 是否关联过 SLB | `associateUpstream` | 仅布尔值 true 显示“是”，其余显示“否” |
| 6 | 创建时间 | `createTime` | 示例值 1782213706000 显示为 2026-06-23 19:21:46 |
| 7 | 更新时间 | `updateTime` | 示例值 1782214134000 显示为 2026-06-23 19:28:54 |

`--agent` 保留 `blockId`、`deployId`、`workLoadName`、`replicas`、关联标记与时间，提供 `hasYaml` 布尔值，省略 YAML 正文。用 `EnumSpec` 统一可查看标记及 SLB 关联文案和字段映射。完整 JSON 可能包含部署 YAML，帮助中显式提示。

空页显示“暂无模型网关工作负载”。有有效部署 ID 时，在表格页尾提示节点命令。有正文且有部署 ID 时，再提示 YAML 命令。唯一目标可直接填入 ID，多条时提示复制首列，不默认选第一条。

```bash
# 查询第二页工作负载
ml msg deployment block list BLOCK_ID --page 2 --page-size 20

# 获取不含 YAML 正文的摘要
ml msg deployment block list BLOCK_ID --agent
```

## 4. 工作负载部署 YAML

```text
ml msg deployment block yaml [OPTIONS] BLOCK_ID --deploy-id DEPLOY_ID
```

接口按 Block 返回工作负载，无法仅凭部署 ID 从已知接口读取 YAML。因此要求同时提供 `BLOCK_ID` 和 `--deploy-id`，按完整部署 ID 定位，避免同名工作负载选错。不接受 `--page`、`--page-size` 或模糊名称。

1. 调用第 3 节同一接口，从第 1 页开始，内部每页最多 200 条。仅发送 `pageIndex`、`pageSize`、`blockId`。不向节点接口查询 YAML，不在本地持久化列表。
2. 逐页核对 Block 归属、部署 ID 和页进度。当前页唯一命中时读取该行的 `deployYaml` 并停止，不输出其他记录。缺少用于定位的 ID、发现重复部署 ID、重复分页、总数变化或未达到已知总数就返回空页时，停止并提示无法可靠定位。
3. 未命中且有可靠总数时查至总数覆盖完毕。无总数时查到短页或空页。查完未命中提示该 Block 下未找到指定部署。已命中但正文为空时提示“该工作负载暂无部署 YAML”。两种情况均不写文件。
4. 复用现有部署 YAML 解码规则。先由 JSON 解码还原普通 `\n`。已是多行文本时保留缩进、注释、空行和内容中的字面转义。确认额外编码后再解一层，无法确认时保留原文并告警。禁止无条件替换所有反斜杠序列。

| 选项 | 行为 |
| --- | --- |
| `--deploy-id DEPLOY_ID` | 必填，使用工作负载列表首列的完整部署 ID |
| `--file FILE_PATH` | 写入本地新文件，父目录须存在，不覆盖旧文件。成功只报告目标标识、路径、字节数及保存结果，不回显正文 |
| `-o text`、`-o json` | 默认文本输出 YAML。JSON 只含目标标识、工作负载名称与解码后的正文或保存结果 |
| `--agent` | 输出目标的紧凑 JSON，与 `-o` 互斥。仅用户明确要求时读取或保存配置 |

```bash
# 将指定工作负载的部署 YAML 保存到本地
ml msg deployment block yaml BLOCK_ID --deploy-id DEPLOY_ID --file FILE_PATH
```

## 5. 部署节点列表

```text
ml msg deployment node list [OPTIONS] DEPLOY_ID
```

直接向 `/ai/backend/mep/services/gateway/queryInfraInfoByDeployId` 发送一次 POST。请求体中的 `clusterName` 固定为空字符串，本次不开放集群筛选。

```json
{"pageIndex":1,"pageSize":10,"status":"","hostIp":"","clusterName":"","nodeHost":"","deployId":"DEPLOY_ID"}
```

### 状态与地址

`--status` 支持以下中文或编码。省略时发送空字符串。沿用主机视图的 `serviceHostStatuses`，用 `EnumSpec` 统一表格和 Agent 映射，使用 `FilterParamOption` 驱动参数校验、请求码和帮助。未知响应码按原值展示，不作为合法筛选值。

| 请求字符串 | 状态 | 终端颜色 |
| --- | --- | --- |
| `"0"` | 正常 | 绿色 |
| `"1"` | 异常 | 红色 |
| `"2"` | 未发布 | 黄色 |
| `"3"` | 已卸载 | 蓝色 |
| `"4"` | 不存在 | 红色 |

`--host HOST` 可重复指定，每次一个地址。去除首尾空白，按输入顺序去重。空白地址、把多个地址写入一次参数的逗号或换行输入均报错。单地址同时写入两个字段，多地址使用同一组地址、两种分隔符。

| 字段 | 多地址连接规则 | 解码后的内容 |
| --- | --- | --- |
| `hostIp` | 换行符 LF | 两行，第一行 HOST_A，第二行 HOST_B |
| `nodeHost` | 半角逗号，无空格 | `HOST_A,HOST_B` |

以下示例对应同一次调用。JSON 中的 `\n` 解码后是实际换行符。现有网关主机视图仍对两个字段都使用换行符。

```bash
ml msg deployment node list DEPLOY_ID --status 异常 --host HOST_A --host HOST_B
```

```json
{"pageIndex":1,"pageSize":10,"status":"1","hostIp":"HOST_A\nHOST_B","clusterName":"","nodeHost":"HOST_A,HOST_B","deployId":"DEPLOY_ID"}
```

### 节点输出

| 顺序 | 表头 | 来自 `result.data[i]` | 处理规则 |
| --- | --- | --- | --- |
| 1 | Pod 名称 | `nodeName` | 保留完整名称，长名称可换行 |
| 2 | IP 地址 | `nodeHost` | 保留端口，如 `10.1.1.1:8080` |
| 3 | 规格 | `spec` | 原值，如 `7C28G` |
| 4 | 状态 | `health_status` | 复用上表的状态文案与颜色 |
| 5 | CPU | `cpuUsage` | 比例 0.01 显示为绿色 1.00% |
| 6 | 内存 | `memUsage` | 比例 0.57 显示为绿色 57.00% |
| 7 | 创建时间 | `create_time` | 示例值 1782214138000 显示为 2026-06-23 19:28:58 |
| 8 | 更新时间 | `update_time` | 示例值 1795435601000 显示为 2026-11-23 20:06:41 |

复用网关主机视图的使用率规则。数字或数字字符串乘以 100，保留两位小数。按舍入前的比例着色，低于 60% 绿色，60% 至 90%（含两端）橙色，高于 90% 红色。缺失、负数或非有限值显示 `-`，不着色。

空页显示“暂无部署节点”。`--agent` 保留目标部署 ID、节点 ID、八列对应字段及展示映射，使用率原值为比例，`display` 提供百分比，省略 `container_list`。完整 JSON 保留容器列表及其他扩展字段。

```bash
# 查看指定部署的节点
ml msg deployment node list DEPLOY_ID

# 分页查询未发布的节点
ml msg deployment node list DEPLOY_ID --status 2 --page 2 --page-size 20 --agent
```

## 6. 验收清单

- 分别验证两个管理台上的普通账号、超级管理员及只读管理员。无权限时不得发出业务请求或创建文件。核对各页请求头、路径、请求体类型和实际请求次数。
- 用缺少总数、总数超过一页、空页、矛盾总数和重复页验证分页。核对工作负载七列、首列 36 格、字段大小写、顶层实例数为 0、SLB 布尔值及 YAML 提示。列表表格和 Agent 摘要不得含正文。
- 验证第二页目标、同名不同 ID、Block 归属冲突、空正文、多层转义和本地文件不覆盖。确认原有模板命令与新增工作负载 YAML 命令不会串用数据。
- 节点请求分别核对无地址、单地址、多地址和五种状态，逐字段比较换行和半角逗号。回归原主机视图的双换行行为。验证节点八列、0%、60%、90%、超过 90%、异常值、时间与端口。
- 同步更新命令树、使用手册、Skill 和命令速查。检查各层 80 列及宽终端帮助、状态选项逐行展示、命令树说明结尾无标点，并运行 Go 全量测试及 Skill 校验。
