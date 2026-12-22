# Go CLI 大模型服务列表查询设计方案

## 1. 命令与适用范围

在「模型与服务」分组新增 `ml lm-service`（查询大模型服务）及 `ml lm-service list [OPTIONS]`（分页查询当前业务下的大模型服务列表）。沿用普通服务的管理台接入和授权机制，两个管理台均注册，真实环境可用性需联调确认。查询只读，无位置参数。

Skill 默认将「服务」路由至 `ml service list`。只有明确提到大模型服务或大模型推理服务时才用新命令。DeepSeek、Qwen 等名称本身不足以改变路由。无结果不自动切换模块或扩大业务范围。

## 2. 请求与筛选

通过当前环境 api_endpoint 发送 POST /ai/backend/mep/services/lmsmgr/queryLMSList。请求头 businessid 始终取该环境 business.json 的 selected.businessId。默认请求体 businessId 取相同值。指定 -A / --all-business 时显式传 null，查询当前环境全部租户，需要超级管理员或超级管理员只读权限。teamId、queryParam、scaleFlag 固定为空字符串。

| 选项 | 请求字段 | 规则 |
| --- | --- | --- |
| --name | lmsName | 服务名称 |
| --model-name | modelName | 模型名称 |
| --service-type | lmsType | 服务类型 |
| --service-version | lmsVersion | 服务版本 |
| --infra-type | infraType | 部署方式 |
| --inference-type | inferenceType | 推理类型 |
| --owner | owner | 归属者 |
| --page | pageIndex | 默认 1，最小 1 |
| --page-size | pageSize | 默认 10，范围 1～200 |

七个筛选字段默认传空字符串。显式输入去除首尾空白后不能为空。用 EnumSpec 描述展示值，用 FilterParamOption 声明筛选码及中文别名，统一驱动校验、转换与帮助。状态只展示。暂不提供 --exact。

- 服务类型支持 separate（PD 分离部署）、fusion（融合部署）、individual（多角色部署）、custom（自定义部署）、predict（推荐大模型部署）、predict_separate（推荐大模型分离部署）。
- 部署方式支持 nuwa（云原生）、container（云化）。
- 推理类型支持 online（在线推理）、offline（离线推理）。

## 3. 输出契约

复用 `catalogQuery`。`result.count` 表示当前业务范围内符合全部筛选条件的服务总数，覆盖所有页。`result.lms` 是当页记录，其长度为当页实际返回条数。指定 `-A` 时，总数按当前环境全部租户统计，仍应用相同的筛选条件。

`-o json` 将 `result.count` 映射为 `total`。表格页脚和 `--agent` 使用经分页校验的总数。若总数与当页记录矛盾，页脚仅报告当页条数，Agent 省略 `total`。`--agent` 的 `returnedCount` 始终为当页实际返回条数。

默认表格按下列顺序展示，两种业务范围均只显示一次业务编码。

| 表头 | 字段 |
| --- | --- |
| 服务 ID、服务名称、服务版本、状态 | lmsId、lmsName、lmsVersion、status |
| 角色实例数、角色 Pod 数 | roleInstanceNumInfo、rolePodNumInfo |
| 业务编码、团队、服务类型、部署类型 | businessId、teamId、lmsType、infraType |
| 总实例数、总 Pod 数、创建时间、创建人 | totalInstanceNum、totalPodNum、createTime、creator |
| 归属者、推理类型、修改时间、修改人 | owner、inferenceType、updateTime、updater |

首列固定宽度 36，完整显示 ID。时间按北京时间 YYYY-MM-DD HH:mm:ss 展示。状态 0 为绿色正常，1 为红色异常，其他状态见第 6 节。未知码原样显示。两个角色字段独立从原始 JSON 对象按成员出现顺序读取，避免 Go map 乱序。单值直接展示，多值用 / 连接，保留零。空对象或缺失显示 -。例如 {"prompt":2,"decoder":3} 显示 2/3，两个值均为 2 时显示 2/2。

-o json 返回 items、pageIndex、pageSize、total，保留每条记录全部字段。--agent 与 -o 互斥，使用通用分页结构，保留原始枚举和角色对象，通过 fields、columns、display 提供含义、顺序和展示值。空表提示「暂无大模型服务记录」。

## 4. 帮助和示例

使用 Cobra 和通用帮助渲染器，业务筛选后依次为分页、输出、跨租户、Agent、帮助。服务类型逐行列出，另两组行内展示。

```bash
# 按服务名称查询
ml lm-service list --name SERVICE_NAME

# 按模型和部署条件查询
ml lm-service list --model-name MODEL_NAME --infra-type nuwa --inference-type online

# 跨租户查询指定归属者的自定义部署服务
ml lm-service list -A --owner OWNER --service-type custom --agent
```

## 5. 实施与验收

同步命令树、使用手册、Skill 入口、操作指南和速查模板。用模拟服务核对默认请求、组合筛选、授权、跨租户、响应扩展字段、分页边界和三种输出。覆盖角色顺序、零值、空值、状态配色和时区。检查 80 列及宽终端帮助、命令树和 Go 全量测试。仅在明确要求调整版本时同步 Go CLI 版本、README 和发布说明，复测并核对运行时版本。

## 6. 部署信息与服务状态

在 lm-service 下新增 pod 和 deployment 两个同级分组。将来可按相同层级扩展 group，本次不注册。LMS_ID 来自服务列表的 lmsId。三个新命令均按当前业务查询，跨租户命中后先核对并切换业务。请求使用当前环境 api_endpoint，所有 POST 请求头 businessid 取该环境选中的业务 ID。两个列表请求体的 businessId 取同一值。

服务列表与 Pod 列表共用运行状态枚举，兼容数字与字符串。0 正常（绿）、1 异常（红）、2 未发布（黄）、3 已卸载（蓝）、4 不存在（灰），未知码原样展示。仅 Pod 列表提供状态筛选，使用 FilterParamOption 驱动请求、校验与帮助。

两个列表均接受 --page、--page-size、-o table|json、--agent、--help。分页默认 1 和 10，每页最多 200 条。result.count 表示符合条件的全部记录数，沿用第 3 节的 total 与 returnedCount 规则。时间按北京时间显示。JSON 保留原始字段，Agent 保留表格列、展示值和定位 ID。--agent 和 -o 互斥。

## 7. Pod 视图

`ml lm-service pod list LMS_ID` 调用 /ai/backend/mep/services/lmsmgr/queryLMSPodList。请求包含 pageIndex、pageSize、lmsId、businessId。lmsGroupName 为空字符串，quotaType 为 null。以下筛选默认传空字符串。

| 参数 | 字段 | 说明 |
| --- | --- | --- |
| --status | status | 支持 0～4 或中文名称，全部转为空字符串 |
| --cluster-name | cceClusterName | 底层集群名称 |
| --instance-name | lmsInstanceName | 实例名称 |
| --pod-ip | lmsPodIp | Pod IP，保留端口 |

按 result.lmsPodList 原顺序展示。Pod IP、主机 IP、Pod 名称、实例名称、Group 名称、角色类型、规格、状态、集群、创建时间、修改时间依次取 lmsPodIp、lmsHostIp、lmsPodName、lmsInstanceName、lmsGroupName、lmsPodRole、scope、status、cceClusterName、createTime、updateTime。Agent 另保留 lmsPodId、lmsId、lmsGroupId、lmsClusterId、businessId。

## 8. 部署视图

`ml lm-service deployment list LMS_ID` 调用 /ai/backend/mep/services/lmsmgr/queryLMSClusterList，仅发送 pageIndex、pageSize、lmsId、businessId。读取 result.lmsClusterList。

| 表头 | 字段或计算规则 |
| --- | --- |
| 大模型集群名称、集群名称、站点、区域、镜像 | lmsClusterName、cceClusterName、domainName、region、imageMessage |
| 推理框架 | inferFrameworkId 关联的 name@version |
| Group 数（正常/现有/预期） | readyGroupCount/currentGroupReplicas/expectedGroupReplicas，保留零，缺项填 -，全缺显示 - |
| 实例数配比 | roleInstanceRatio 按第 3 节角色顺序规则拼接 |
| 部署 YAML | finalYaml 去除首尾空白后非空时显示“可查看”，空值或缺失显示 `-`。Agent 的 hasYaml 保留布尔值，display.hasYaml 提供展示值 |
| 创建时间 | createTime |

框架详情复用资源模板的 POST /ai/backend/mep/scm/frameworkPkg/queryFrameworkPkgDetail，唯一请求字段 frameworkPkgId 取 inferFrameworkId。按本页非空 ID 去重，最多 4 个并发，保留列表顺序。拼接 result.data.name 和 version。空 ID 显示 -，一般查询失败显示“框架信息不可用”并汇总警告，认证、权限或取消错误终止。无持久缓存。

彩色终端将“可查看”显示为加粗绿色，`-` 保持默认颜色。当页存在 YAML 时，分页信息后先提示一次查看命令，再提示关联 Pod 和按需显示 ID。部署与 Group 表格共用橙色 [提示] 前缀，命令另起一行，与说明左对齐。JSON 保留 finalYaml。Agent 只提供 hasYaml、定位 ID、原始数量和配比、框架及展示值，不返回完整 YAML。

## 9. 查看与保存部署 YAML

`ml lm-service deployment yaml LMS_ID [--lms-cluster-id ID | --lms-cluster-name NAME] [--file PATH] [--no-input] [-o text|json | --agent]` 复用部署列表接口，跳过框架查询。两个定位选项互斥，分别对应 lmsClusterId、lmsClusterName，按完整值匹配。按页查找，ID 命中即停，名称须排查跨页重名。单条直接输出，多条交互选择，非交互或 Agent 模式报告候选并要求唯一定位。无匹配或 YAML 为空时明确报错。

默认 text 输出 JSON 解码后的完整 YAML，保留缩进、注释、换行和转义字符，无边框和标题。只对明确额外编码的文本解码一层。--file 以 UTF-8 写入已有目录，不覆盖文件，不保留失败残片。JSON 与 Agent 返回定位信息及 finalYaml，保存时仅返回定位和文件信息。配置可能敏感，不将正文写入日志或缓存。

```powershell
ml lm-service pod list LMS_ID --status 异常 --cluster-name CLUSTER_NAME
ml lm-service deployment list LMS_ID --agent
ml lm-service deployment yaml LMS_ID --lms-cluster-id LMS_CLUSTER_ID --file FILE_PATH
```

## 10. 部署信息验收

检查筛选映射、总数、共享状态、框架去重和异常、跨页定位、交互与非交互、原文保真和保存失败。同步手册、Skill、命令速查并验证命令树、窄宽终端帮助、全量 Go 测试和文档一致性。

## 11. Pod 标准输出日志

`ml lm-service pod log-stdout [OPTIONS] LMS_ID` 查询当前业务下指定大模型服务的 Pod 标准输出。LMS_ID 必填，来自服务列表的 lmsId。普通服务继续使用 `ml service host log-stdout`。不提供跨租户、日志跟随或行数选项。

| 选项 | 行为 |
| --- | --- |
| --pod POD_NAME | 指定 lmsPodName，省略时查询第 7 节的 Pod 列表 |
| -c、--container CONTAINER_NAME | 按完整名称区分大小写匹配，默认 appcontainer |
| --list-containers | 仅列出容器，与显式 --container 互斥 |
| --no-input | 禁止交互，目标不唯一时返回错误 |
| -o、--output | 默认 text，json 保留对应接口的完整 result |
| --agent | 紧凑 JSON，不等待输入，与 -o 互斥 |
| -h、--help | 显示用法及示例 |

### 11.1 查询顺序

所有请求均通过当前环境 api_endpoint 发送 POST，businessid 请求头和 businessId 请求字段取当前环境选中的业务 ID。权限拒绝或登录失效立即停止。

1. 指定 --pod 时跳过 Pod 列表。否则每页取 10 条，唯一时自动选中，多条时按页显示名称、角色、IP 和状态。编号选择，n / p 翻页，q 退出。提示写入标准错误。非交互模式遇到多条时提示使用 --pod 并提供当页候选。
2. 调用 /ai/backend/mep/services/lmsmgr/queryLMSPodContainers，请求仅含 businessId、lmsId、lmsPodName。按返回顺序读取 result.containers，result.count 表示容器总数。--list-containers 在此结束。
3. 显式指定的容器必须存在，否则列出候选并停止。未指定时优先 appcontainer，缺少默认容器时自动选中唯一容器，多条时交互选择。非交互模式要求通过 -c 指定。空列表不查日志，空白参数和无效响应明确报错。
4. 复用 /ai/backend/mep/services/rtcContainer/queryPodLog，请求仅含 businessId、podName、containerName。podName 取 lmsPodName，containerName 必须来自该 Pod 的容器列表。每次只查询目标容器一次，不额外探测默认容器。

### 11.2 输出与验收

文本模式沿用普通服务的容器状态和详细日志两个区块。状态来自 containerStates 的 name、restartCount、state。缺失状态时提示并继续显示 data.content。保留原始日志时间、缩进和换行，空正文提示暂无日志内容。Agent 返回 lmsId、podName、containerName、containers、containerStates 和 data。目标不唯一时返回 POD_AMBIGUOUS 或 CONTAINER_AMBIGUOUS 及候选。

容器列表文本展示序号、容器名称、默认容器标记和总数。Agent 使用 unpaged 列表，提供 name、isDefault、fields、columns、total 和 returnedCount。只列容器时不读取日志。

```powershell
ml lm-service pod log-stdout LMS_ID --pod POD_NAME
ml lm-service pod log-stdout LMS_ID --pod POD_NAME --list-containers
ml lm-service pod log-stdout LMS_ID --pod POD_NAME -c CONTAINER_NAME --agent
```

用模拟服务验证请求顺序、业务隔离、分页、交互与非交互、动态容器选择、异常和空响应、日志保真及三种输出。回归普通服务，检查帮助、命令树、手册与 Skill。日志可能包含敏感信息，Agent 按需摘取并脱敏。

## 12. Pod 业务日志检索

`ml lm-service pod log-search [OPTIONS] LMS_ID` 在当前业务内检索指定大模型服务的日志文件。普通服务沿用 `ml service host log-search`，容器标准输出沿用 `ml lm-service pod log-stdout`。业务日志按 Pod 和集群定位，无需查询容器。

### 12.1 参数与约束

| 参数 | 规则 |
| --- | --- |
| LMS_ID | 必填，服务列表的 lmsId |
| --pod、--cluster-name | 同时指定完整 Pod 名称和底层集群名称，或同时省略 |
| --type | 默认 run（运行日志），另支持 interface（接口日志）、metrics（指标日志）、engine（引擎日志）、ascend（Ascend 日志）、mslite（MSLite 日志）、alarm（告警日志） |
| --file | 远端日志文件完整名称，省略时从候选中选择 |
| -k、--keyword | 可重复指定，按原顺序保留，不拆分，默认空数组 |
| -n、--lines | 默认 200，最小 1 |
| --search-order | tail 从末尾向前（默认），head 从开头向后 |
| --grep-scope | A 匹配行后，B 匹配行前，C 匹配行前后（默认） |
| --grep-line | 上下文行数，默认 0，最小 0 |
| --list | 只列文件，与文件名、关键词、行数、检索顺序和两个上下文选项分别互斥 |
| --no-input、--agent、-h / --help | 禁止交互、紧凑 JSON、查看帮助。Agent 自动禁止交互 |

显式空白值报错。枚举筛选由 FilterParamOption 统一驱动校验、请求转换和帮助。与普通服务一致，默认文件清单为表格、正文为原文，不额外注册 -o。

### 12.2 定位与请求顺序

1. 按第 7 节分页调用 queryLMSPodList，指定集群时传 cceClusterName，同时核对 lmsPodName 与 cceClusterName 的完整值。即使用户给出两者，也必须确认目标属于指定服务。未指定时单条自动选中，多条在终端按页展示集群、Pod、角色、IP 和状态，按编号选择，n / p 翻页，q 退出。
2. POST /ai/backend/mep/services/rtcContainer/queryPodAdvanceLogFileList，serviceLogSearch 只传 type。读取 result.podLogFiles，按返回顺序显示编号、fileName、fileSize 和北京时间 updateTime。--list 在此结束。
3. 按完整文件名匹配。省略文件名时唯一文件自动选中，多条交互选择。无可用文件、匹配失败或目标不唯一且禁止交互时不查询正文。
4. POST /ai/backend/mep/services/rtcContainer/queryPodAdvanceLog，serviceLogSearch 传 type、keywords、line、searchOrder、logFileName、grepScope、grepLine。读取 result.data.content 原样输出，保留时间戳、空行和堆栈，不在本地重新过滤。交互提示写入标准错误。

全部请求使用当前环境 api_endpoint 和选中业务的 businessid 请求头。两个日志接口均传 version 为字符串 1.0、每次新生成的 meta.uuid、data。data 包含 podStatus（固定数字 0，含异常 Pod）、businessId（当前业务）、podName、clusterName、type（固定 rtc_python）、belongingService（固定 lms）及 serviceLogSearch。日志类别仅影响内层 type。普通服务保持原有类型和空 belongingService。

### 12.3 Agent、示例和验收

文件列表使用 unpaged，保留 columns、fields、items、returnedCount，只有响应给出可信 count 时才返回 total。正文返回 lmsId、podName、clusterName、type、fileName 和 content。非交互模式返回 POD_AMBIGUOUS（含 Pod 和集群）、LOG_FILE_AMBIGUOUS 或 LOG_FILE_NOT_FOUND 及候选。敏感日志按需摘取并脱敏。

```powershell
ml lm-service pod log-search LMS_ID
ml lm-service pod log-search LMS_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type engine --list --no-input
ml lm-service pod log-search LMS_ID --pod POD_NAME --cluster-name CLUSTER_NAME --file LOG_FILE -k ERROR --grep-line 5 --agent
```

验证七种日志类别、默认值和多关键词、跨页定位与同名 Pod、文件选择、权限失败、空响应、正文保真、Agent 输出及普通服务回归。核对手册、Skill、命令树、80 列与宽终端帮助。

## 13. 模型网关监控

`ml lm-service metrics LMS_NAME [LMS_VERSION]` 查询当前业务下指定大模型服务最近 24 小时的模型网关监控。WiseRec 和 WiseMLOps 均按当前命令授权。名称必填，去除首尾空格后不能为空。版本省略或为空时默认 `1.0.0`。参数来自大模型服务列表的服务名称和服务版本，已知目标时直接查询。无需列表权限，不接受跨租户、环境或时间范围选项。

向 `/ai/backend/mep/monitor/queryServiceMonitorInfo` 发送 POST，请求头 businessid 使用 business.json 中当前具体环境的 selected.businessId。请求体仅含以下字段。

| 字段 | 值 |
| --- | --- |
| modelName | LMS_NAME，取自 lmsName |
| modelVersion | LMS_VERSION，取自 lmsVersion |
| env | 固定字符串 lms |
| endTime | 当前 Unix 毫秒时间戳 |
| beginTime | endTime 减 86400000 |

普通服务保留列表鉴权和环境定位。两种命令共享监控请求、响应解析与展示。按 result.data 的 staticTime 升序展示北京时间，沿用请求总数、成功率、请求成功数、请求失败数、平均请求长度、平均响应长度、平均时延、最大并行数、最大 QPS、P95 耗时、P99 耗时和 Top 错误码。成功率转百分比，无请求时单独标记，错误码按类别展示。

- `-o/--output html` 为默认方式，生成带有“模型网关监控”标题、文件名前缀 metrics_lms_ 的联动图表并尝试打开。与普通服务共用 D:\tmp\cli_service_metrics，默认目录内 HTML 达 10 个时列出工具生成的两类报告，两次确认后清理，非交互模式报错。`--keep-history` 跳过清理。目录不可用时回退到当前目录且不清理。
- `-o table` 仅输出表格。HTML 和表格模式无数据时提示并退出，不写文件。
- `-o json` 保留完整响应。`--agent` 与 `-o` 互斥，输出带 context 的紧凑 JSON，保留原始采样点和扩展字段。

```powershell
ml lm-service metrics LMS_NAME --keep-history
ml lm-service metrics LMS_NAME LMS_VERSION -o table
ml lm-service metrics LMS_NAME LMS_VERSION --agent
```

验证参数、鉴权次数、请求头和五字段请求体、时间跨度、空数据、JSON 保真、表格与报告标识、普通服务回归。同步命令树、帮助、手册和 Skill。

## 14. Group 视图

`ml lm-service group list LMS_ID` 与 Pod、部署视图平级。仅非融合部署支持。Skill 已知 lmsType 为 fusion 时提示改查 Pod 或部署视图。仅有服务 ID 时直接查询，不遍历服务列表。服务端明确说明融合部署不支持时给出指引，成功空列表仅提示暂无分组记录，其他错误沿用通用处理。

本节和第 15 节均适用于 WiseRec 和 WiseMLOps，独立鉴权。LMS_ID 必填，取自当前业务下的 lmsId。使用当前环境 api_endpoint，POST 请求头 businessid 和请求体 businessId 均取该具体环境 business.json 中的 selected.businessId。跨租户命中后先切换业务，不提供 -A。支持 -o/--output table|json（默认 table）、--agent 和 -h/--help，--agent 与 -o 互斥。

POST `/ai/backend/mep/services/lmsmgr/queryLMSGroupList`，请求体仅含 lmsId、businessId、pageIndex 和 pageSize。--page 默认为 1，至少为 1。--page-size 默认为 10，范围 1～200。result.count 为全部分组总数，沿用现有分页可信度校验。按指定状态查询全部分组时遍历所有页后按原始状态判断。

按 result.lmsGroupList 顺序展示。

| 分组名称 | 大模型集群名称 | 集群名称 | 状态 | 创建时间 | 更新时间 |
| --- | --- | --- | --- | --- | --- |
| lmsGroupName | lmsClusterName | cceClusterName | status | createTime | updateTime |

时间按北京时间展示。`Updating` 显示橙色“更新中”，`Ready` 显示绿色“正常”，`Terminating` 显示蓝色“停止中”，`Unknown` 显示灰色“未知”。空值、缺失或未识别的状态也显示灰色“未知”。局部归一化后用 EnumSpec 统一驱动文案、颜色与 Agent 映射，保留原始状态。JSON 返回 items、pageIndex、pageSize、total，保留完整分组记录。Agent 使用 paged 协议，保留 columns、fields、items、display、lmsGroupId、lmsId、lmsClusterId 和实际 returnedCount，不展开 lmsPodList。

```powershell
ml lm-service group list LMS_ID
ml lm-service group list LMS_ID --page 2 --page-size 50
ml lm-service group list LMS_ID --page-size 1 --agent
```

## 15. 服务概览

`ml lm-service detail LMS_ID` 一次 POST 至 `/ai/backend/mep/services/lmsmgr/queryLMSDetail`，请求体仅含 lmsId 和 businessId。无需列表权限，不分页。按 result.lmsDetail.lmsDetailInfo 原序展示全部角色配置，同名模型不去重，保留零值，缺项显示 -，空数组提示暂无大模型服务概览信息。

| 模型名称 | 模型版本 | 角色 | 模型类型 | 每个 Group 实例数 | 每个实例 Pod 数 |
| --- | --- | --- | --- | --- | --- |
| modelName | modelVersion | roleType | modelType | replicasPerGroup | replicasPerInstance |

JSON 保留完整接口响应。Agent 使用 unpaged 协议，returnedCount 取数组实际长度，不用外层 count 推算角色总数。额外保留 lmsDeployItemId、businessId、modelId、roleIndex 和顶层 trafficAccessPoint。区分模型版本与服务版本，实例及 Pod 配置与运行数量分别查询。

```powershell
ml lm-service detail LMS_ID
ml lm-service detail LMS_ID -o json
ml lm-service detail LMS_ID --agent
```

两节验证独立权限、业务与请求体、参数边界、分页总数、状态和颜色、时间转换、融合部署与空结果、多角色与零值、JSON 保真及 Agent 投影。同步手册、Skill 和命令树，检查 80 列及宽终端帮助和现有命令回归。

## 16. 从部署和 Group 查看 Pod

扩展 `ml lm-service pod list LMS_ID`，复用现有权限和第 7 节的 11 列、状态、时间与 Agent 字段。WiseRec 和 WiseMLOps 均按当前业务查询。直接 POST 到 `/ai/backend/mep/services/lmsmgr/queryLMSPodList`，请求头 businessid 和请求体 businessId 使用当前环境选中的业务。已知 ID 时不预查部署或分组。

| 范围 | 参数 | 额外请求字段 | 默认每页条数 |
| --- | --- | --- | --- |
| 整个服务 | 无 | 无 | 10 |
| 部署 | --lms-cluster-id LMS_CLUSTER_ID | lmsClusterId | 200 |
| Group | --lms-group-id LMS_GROUP_ID | lmsGroupId | 200 |

两个 ID 互斥，去除首尾空格后不能为空，未指定的关联字段不发送。保留原有 status、cceClusterName、lmsInstanceName、lmsPodIp 筛选和默认值，lmsGroupName 为空字符串，quotaType 为 null。默认第 1 页，显式 --page-size 优先，范围 1～200。result.count 表示当前范围与筛选条件下的 Pod 总数。

### 16.1 全部分页

--all-pages 适用于三个范围，分别与 --page、--page-size 互斥。按每页 200 条从第 1 页顺序请求，每页保留相同业务、范围和筛选条件。按 count 核对各页长度及累计条数，检查重复 Pod、总数变化和提前空页。数据不完整或请求失败时终止，不输出部分结果。按接口原序合并为一张表并显示总数。JSON 返回 items 和 total，Agent 使用 unpaged、total 和 returnedCount，均省略单页页码和页大小。普通分页输出保持原协议。仅统计数量时用 --page-size 1 --agent 读取 total。

### 16.2 ID 展示与引导

deployment list 和 group list 新增 --show-id，仅表格首列增加大模型集群 ID 或分组 ID，宽度固定为 36。非空表格页脚提示关联 Pod 命令，尚未显示 ID 时提示 --show-id，保留已有的部署 YAML 提示。JSON 和 Agent 保留原字段，无操作提示，不自动查询 Pod。

Skill 按 lmsClusterName 或 lmsGroupName 跨页核对完整名称，唯一命中才取 lmsClusterId 或 lmsGroupId，多个候选由用户选择，未命中不猜测。禁止混用 cceClusterId。融合部署无 Group 视图。

```powershell
ml lm-service deployment list LMS_ID --show-id
ml lm-service pod list LMS_ID --lms-cluster-id LMS_CLUSTER_ID --status 异常 --all-pages
ml lm-service group list LMS_ID --show-id
ml lm-service pod list LMS_ID --lms-group-id LMS_GROUP_ID --all-pages --agent
```

验证普通查询回归、两种关联请求、筛选组合、参数互斥、跨页合并与失败、ID 列宽、引导文案和三种输出。同步手册与 Skill，检查命令树及 80 列和宽终端帮助。
