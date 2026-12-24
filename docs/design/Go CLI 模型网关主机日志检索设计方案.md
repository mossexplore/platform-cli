# Go CLI 模型网关主机日志检索设计方案

## 1. 命令与典型操作

在[模型网关主机视图](Go%20CLI%20模型网关主机视图设计方案.md)下新增只读命令，沿用普通服务 `ml service host log-search` 的选择顺序和检索参数。每次定位一个网关下的一个 Pod、一个日志类别和一个远端文件。仅列文件时不读取正文。

```text
ml msg host log-search [OPTIONS] GATEWAY_ID
```

```bash
# 交互选择主机、类别和文件，默认读取末尾 200 行
ml msg host log-search GATEWAY_ID

# 仅列出指定 Pod 的运行日志文件
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type run --list --no-input

# 在已确认的文件中检索 ERROR，并附带前后各 5 行
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type run --file run.log -k ERROR --grep-line 5 --no-input
```

`GATEWAY_ID` 取自 `ml msg list`。可先用 `ml msg host list GATEWAY_ID` 复制集群和 Pod 名称。Block ID、部署 ID、Pod IP 和主机地址均不能代替网关 ID。主机视图有可选记录时，在表格页尾给出日志检索命令提示，不向 JSON 追加文本。

## 2. 权限与目标定位

沿用 WiseRec 和 WiseMLOps 的在线命令授权及模型网关角色校验。仅超级管理员或超级管理员（只读）可查询。角色缺失先补查，无法确认时停止。文件列表和正文采用相同权限，帮助和命令树可离线查看。

所有接口使用当前环境 `config.json` 的 `api_endpoint`。请求头 `businessid` 始终取自 `business.json` 当前环境的 `selected.businessId`。沿用 `-A` / `--all-business` 约定，显式跨租户与默认查询都只定位给定网关，不切换登录业务，不遍历所有租户。

### 定位主机

1. 复用主机视图的两步查询。用 `queryServiceByGatewayId` 按网关查齐 Block ID，再以这些 ID 调用 `queryGatewayHostList`。无需用户另行执行主机列表命令。一次检索复用同一组 Block ID，不随主机翻页重复查询 Block。
2. 显式指定 `--pod` 和 `--cluster-name` 时，按 `clusterName` 缩小范围，再逐页核对 `nodeName` 与 `clusterName` 的完整值。不可把 Pod 名称填入地址字段，也不可直接信任手输名称绕过网关归属核对。未找到、归属矛盾或无法唯一定位时，不发起日志请求。
3. 未指定两项时，整个查询范围只有一台主机才自动选中。交互终端按每页 10 条展示编号、集群、Pod 名称、IP 地址、状态、创建时间和更新时间。支持输入编号选择、`n` 下一页、`p` 上一页、`q` 退出。状态颜色和北京时间沿用主机视图。选择后不扫描无关页面。
4. 主机总数缺失时按短页或空页结束，不以当前页条数冒充总数。空网关、无主机、缺少 Pod 或集群名称、重复分页均给出明确提示。目标未确认时不查询文件或正文。

### 业务编码与目标上下文

| 字段 | 来源 |
| --- | --- |
| 请求头 `businessid` | 当前环境选中的登录业务，跨租户时也保持原值 |
| 请求体 `data.businessId` | 文件清单与正文均使用目标列表的 `result.businessId` |
| `data.podName` | 已核对的主机记录 `nodeName` |
| `data.clusterName` | 同一条主机记录的 `clusterName` |
| `data.podStatus` | 固定数字 0，不使用主机健康状态作为请求码 |
| `data.type` | 固定字符串 `gateway`，不依赖 `infraType` |
| `data.belongingService` | 固定空字符串 |
| `data.serviceLogSearch.type` | 用户指定或交互选中的日志类别，两次请求保持一致 |

主机视图使用 `queryGatewayHostList` 的 `result.businessId`，部署节点视图使用 `queryInfraInfoByDeployId` 的同一字段。非空分页缺少有效业务编码或跨页编码不一致时，在日志请求前停止，不回退到登录业务。普通服务和大模型服务的日志请求继续沿用各自的业务编码规则。

## 3. 类别、参数与校验

网关支持以下八个类别。类别清单由 CLI 提供，选定类别后再调用文件清单接口。无需为显示类别菜单向服务端发起八次请求。

| `--type` | 菜单与帮助说明 |
| --- | --- |
| `run` | 运行日志 |
| `interface` | 接口日志 |
| `gc` | JVM 垃圾回收日志 |
| `router` | 路由日志 |
| `service` | 服务日志 |
| `switch` | 切换日志 |
| `stat` | 统计日志 |
| `access` | 访问日志 |

沿用普通服务的交互约定，`run` 是示例类别，不设隐式默认值。省略 `--type` 时交互展示“编号、日志类别、说明”，非交互时要求显式指定。类别、检索方向和上下文范围统一用 `FilterParamOption` 驱动合法值、请求码和帮助，不混入普通服务或大模型服务专属类别。

| 参数与选项 | 规则及对应字段 |
| --- | --- |
| `GATEWAY_ID` | 必填，定位网关，不放入两个日志请求体 |
| `--pod POD_NAME`、`--cluster-name CLUSTER_NAME` | 同时提供或同时省略，按完整名称核对 |
| `--type TYPE` | 上表中的类别编码 |
| `--list` | 仅列出该 Pod 在指定类别下的远端文件，不查正文 |
| `--file FILE_NAME` | 从清单按完整远端文件名匹配，省略时唯一文件自动选中，多文件交互选择。此选项不写本地文件 |
| `-k TEXT` / `--keyword TEXT` | 可重复指定，按出现顺序组成 `keywords` 数组，省略传 `[]`，不按逗号拆分 |
| `-n N` / `--lines N` | `line`，整数，默认 200，最小 1 |
| `--search-order ORDER` | `searchOrder`，默认 `tail` 从末尾向前，`head` 从开头向后 |
| `--grep-scope SCOPE` | `grepScope`，`A` 关键词后、`B` 关键词前、`C` 关键词前后，默认 `C` |
| `--grep-line N` | `grepLine`，关键词上下文行数，整数，默认 0，最小 0 |
| `--no-input` | 禁止交互，目标有歧义时列出候选并停止 |
| `-A` / `--all-business` | 显式跨租户按网关 ID 检索，目标范围与默认相同 |
| `--agent` | 输出紧凑 JSON，始终禁止交互 |
| `-h` / `--help` | 展示用途、权限、用法、参数、选项和三条示例 |

`--list` 分别与 `--file`、`--keyword`、`--lines`、`--search-order`、`--grep-scope`、`--grep-line` 互斥。显式传入默认值也算冲突。正文参数之间可以组合。空白 ID、名称、文件名、类别或关键词，以及非法枚举和越界整数均在业务请求前拒绝。

与普通服务日志检索保持一致，文件列表默认表格，正文默认纯文本，机器读取使用 `--agent`。不新增 `--json`、`-o`、本地保存、持续跟踪或分页选项。主机选择翻页与日志正文行数独立。

## 4. 先查文件清单

`POST /ai/backend/mep/services/rtcContainer/queryPodAdvanceLogFileList`

```json
{
  "version": "1.0",
  "meta": {"uuid": "REQUEST_UUID_1"},
  "data": {
    "podStatus": 0,
    "businessId": "GATEWAY_BUSINESS_ID",
    "podName": "POD_NAME",
    "clusterName": "CLUSTER_NAME",
    "type": "gateway",
    "serviceLogSearch": {"type": "run"},
    "belongingService": ""
  }
}
```

每次请求独立生成 `meta.uuid`。文件清单的 `serviceLogSearch` 仅含类别。即使用户已传 `--file`，也必须先查一次清单核对目标文件。

校验 `result.code` 为 0，读取 `result.podLogFiles`。保留响应顺序。交互文件菜单与 `--list` 使用同一表格。

| 编号 | 文件名称 | 大小 | 修改时间 |
| --- | --- | --- | --- |
| 从 1 开始 | `fileName` | `fileSize`，沿用接口值 | `updateTime`，北京时间 `YYYY-MM-DD HH:mm:ss` |

- `--list` 输出清单即结束。空数组提示“暂无日志文件”，Agent 返回空列表。缺失或类型错误的数组作为响应异常。
- 未传文件名且没有候选时提示暂无日志文件，不调用正文接口。一个文件自动选中。多个文件时，交互终端只显示一次文件表格并按编号选择，非交互模式返回候选文件名并提示使用 `--file`。
- 已指定文件时必须完整匹配。未找到、重名无法区分或文件名无效时停止，不自动选择其他文件。即使类别为 `run`，也不假设一定存在 `run.log`。

## 5. 再查日志正文

`POST /ai/backend/mep/services/rtcContainer/queryPodAdvanceLog`

与文件清单共用已确认的 Pod、集群和类别。以下是选择 `run.log` 且未传正文筛选项时的请求。

```json
{
  "version": "1.0",
  "meta": {"uuid": "REQUEST_UUID_2"},
  "data": {
    "podStatus": 0,
    "businessId": "GATEWAY_BUSINESS_ID",
    "podName": "POD_NAME",
    "clusterName": "CLUSTER_NAME",
    "type": "gateway",
    "serviceLogSearch": {
      "type": "run",
      "keywords": [],
      "line": 200,
      "searchOrder": "tail",
      "logFileName": "run.log",
      "grepScope": "C",
      "grepLine": 0
    },
    "belongingService": ""
  }
}
```

例如 `-k ERROR -k timeout -n 500 --search-order head --grep-scope B --grep-line 3` 分别传入 `["ERROR","timeout"]`、`500`、`"head"`、`"B"`、`3`。匹配和排序交由服务端处理，CLI 不额外过滤、倒序或截取。

校验 `result.code` 为 0 后读取字符串 `result.data.content`。保留原文顺序、空行、缩进及末尾换行状态。JSON 解码一次后不再全局替换字面 `\n`。空字符串表示本次无内容，缺失、null 或非字符串报错。允许响应包含额外字段。若文件轮转导致正文读取失败，提示重新列出文件，不自动改查其他文件。

## 6. 交互、自动化与错误输出

交互顺序为主机、类别、文件。已指定且核对成功的步骤直接跳过菜单。标准输出仅放最终表格、正文或 Agent JSON。菜单、输入提示和诊断写入标准错误。非终端输入、`--no-input` 和 `--agent` 均不得等待输入。

```bash
# 排障时先查路由日志有哪些文件
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type router --list --agent

# 使用上一步返回的完整文件名检索
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type router --file FILE_NAME -k TRACE_ID --grep-line 3 --agent
```

| 场景 | Agent 输出约定 |
| --- | --- |
| 文件清单 | 包含 `gatewayId`、`podName`、`clusterName`、`type` 和标准非分页列表，记录含文件名、大小、北京时间及展示编号 |
| 日志正文 | 包含上述目标信息、`fileName` 和 `content`。有文件但正文为空时保留文件名及空字符串 |
| 无文件且未指定文件名 | 保留目标信息，`content` 为空字符串，省略 `fileName`，与有文件但无命中区分 |
| 无法唯一定位 | 返回结构化错误、必要候选标识及补充参数提示，不附带日志正文 |

日志可能包含凭据或业务数据。帮助需提示敏感性。Skill 应先确认环境、角色和目标，尽量用关键词、小行数及必要上下文缩小返回范围，分享时遮蔽敏感值。

## 7. 后续实施与验收

- 复用网关主机定位、普通服务文件清单和正文检索逻辑。在现有 Pod 日志目标中明确区分网关、普通服务和大模型服务，避免普通服务的主机类型映射或大模型服务的 `belongingService` 影响网关。
- 模拟两种管理台、普通账号、超级管理员和只读管理员。确认拒绝时不访问业务接口，显式指定 Pod 仍校验归属，主机页与 Block 页独立，后续日志请求始终使用同一目标。
- 逐一核对八类日志、两个请求体、独立 UUID、空关键词数组、重复关键词、上下文方向和默认值。除主机定位外，`--list` 只发一次文件请求，成功检索正文共发一次文件请求和一次正文请求。
- 覆盖主机或文件为空、同名 Pod 跨集群、只有一个候选、多候选交互和非交互、指定文件不存在、文件轮转、空正文、缺失字段、中文、多行和字面转义。非交互不得自动取第一条。
- 开发阶段同步命令树、使用手册、Skill 排障指引与速查表。核对 80 列及宽终端帮助、命令树标点、Go 全量测试和 Skill 校验。真实管理台联调时验证当前租户和跨租户场景下请求头与请求体的业务编码是否分别对应登录业务与网关所属业务。

## 部署节点入口

`ml msg deployment node log-search DEPLOY_ID` 复用主机入口的授权、类别、文件选择、正文检索和输出。部署节点列表在表格下方提示命令，结构化输出保持原有格式。

按部署 ID 分页调用 `queryInfraInfoByDeployId`，每页 10 条。支持交互选择或用 `--pod` 精确匹配。优先使用节点或响应中的集群。缺少集群时，可按返回的 Block ID 回查 `queryDeployByBlockId`，或由用户提供 `--cluster-name`。显式指定 `--block-id` 时总是核对工作负载。部署、Block 或集群冲突以及无法确定集群时，在请求日志前停止。

文件清单和正文均使用网关日志接口，请求头保留当前环境的 `businessid`，请求体 `data.businessId` 使用部署节点列表返回的业务编码。Agent 输出用部署 ID 和可用的节点 ID 标识来源。
