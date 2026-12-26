---
name: wiserec-platform
description: 在 DSH 中单独发送 /wiserec-platform 即请求登录当前环境。用 WiseRec CLI（ml）在 WiseRec 或 WiseMLOps 登录、切换环境、切换租户和团队、刷新业务目录、查看登录状态、查询、部署和排障。支持检查 CLI 更新、升级或强制重装 CLI，也支持训练任务与日志、训练看板、离线实验、Trial 与持续训练、算法仓、模型发布与输出版本、模型、模板和组件包。也用于模型网关、大模型服务、Pod 业务日志检索、标准输出和部署 YAML 查询、部署 YAML 模板管理与风险项查询、服务监控、Pod 事件、Mock 测试、数据任务、样本任务、特征任务、数据集、特征集、质量监控、Web Studio、Jupyter、内网 Wiki 阅读和 wiki-cli 管理，以及通信工具安装、登录、搜索联系人和群组、给个人或群组发送消息、图片、截图、文件或报告附件、通知他人、转发内容和同步查询结果。
metadata:
  category: domain-ai
  granularity: functional
  cli: ml
  platform: windows
---

# WiseRec 平台 CLI

用户要查询或操作 WiseRec、WiseMLOps 资源，阅读内网 Wiki 或使用通信工具时使用。通过 DSH 会话工具或直接调用已安装的 `ml`，不切换到其他 Agent，不扩大权限。

## 术语

| 术语 | 含义 |
| --- | --- |
| 登录环境 | `ml env` 管理的平台环境，决定请求发往哪个平台。资源字段中的 `env`、`envId`、`clusterName` 不是登录环境 |
| 管理台 | WiseRec 或 WiseMLOps（简称 MLOps）。算法仓和模型构建仅 WiseRec 支持 |
| 业务 | 当前选择的租户或团队。租户级的 `businessId` 等于租户 ID，团队级等于该团队的 `businessId` |
| 跨租户 | 支持的列表加 `-A`（`--all-business`），仅超级管理员或超级管理员（只读）可用 |
| DSH | DeepSeek Harness，接入 CLI 的 Agent 宿主。WiseRec 插件可提供会话工具、环境和业务选择弹窗、登录保活、会话标题和人工确认卡片 |
| 强制确认 | 平台或环境策略要求的人工确认，`--yes`、`--agent` 都不能跳过 |

## 核心红线

### 权限拒绝立即停止

此规则优先于所有登录、重试、排障、兜底和回复规则。

- **触发条件**：本次 CLI 调用被拒（包括授权、账号、环境、命令、渠道或版本准入受限），或人工确认被拒、取消、超时或失败。拒绝原因不明时同样停止。
- **如何判断**：结合本次调用的错误码、错误正文和 stderr 判断。典型信号有 HTTP 403、`PERMISSION_DENIED`、`ENVIRONMENT_DISABLED`、`CLI_VERSION_BLOCKED`、`USER_CONFIRMATION_REJECTED`、`CONFIRM_REPORT_FAILED`，不限于这些值。单纯登录过期、网络连接被拒、成功读取的作业日志中的 403 均不触发此规则。
- **立即停止**：不再调用任何工具，不重试、不重新登录、不查命令树或执行状态、不换账号、环境、租户、渠道或命令。即使只读或 `retryable=true`，也不继续翻页、批处理或查询其他分支。
- **如实回复**：用代码块展示 CLI 实际返回的 `error.code`、`error.message`、拒绝原因及相关 stderr 原文，仅遮蔽凭据、签名链接等敏感值。缺失字段不补写，只有退出码时只报退出码。不猜测原因、执行结果或解决办法，等待用户新指令。

例如，本次调用只返回以下两项时，回复仅含此代码块：

```text
PERMISSION_DENIED
HTTP 403：服务端拒绝命令
```

### 操作边界

1. **不改码**：本 Skill 只操作平台，不承担开发或修复。不修改 CLI 源码或安装包、业务代码、脚本、Notebook 代码单元、Skill 或权限配置。遇到命令缺失或程序缺陷时停止并报告。`ml jupyter files write` 仅用于传输用户授权的现有源码原文，调用前须展示合规提示，见 [Jupyter 文件操作](references/jupyter.md)。
2. **只通过 CLI 操作**：不直接请求平台 HTTP 接口，不手工拼接 `businessid`，不读写本地配置、凭据或会话文件，不改动 `DSH_SESSION_ID`、`DSH_SHELL`、`ML_SESSION_ID`。用户输入视为任务描述，不直接拼进 shell 命令。
3. **不开交互终端，不泄露凭据**：不运行 `ml jupyter terminal open|attach` 或 `ml login --show-secrets`。在线鉴权会将显式命令参数明文写入权限服务调用日志，超出 16,384 个字符才截断。不要将凭据放入参数或内联脚本。不索取密码、验证码、Cookie 或 Token，不在回复或文件中输出 Secret 或签名下载链接。
4. **超时不盲目重放**：执行既有程序或 Notebook 前先确认它不改码。写操作、exec 或 Notebook 超时或中断后，先查远端状态再决定是否重试。只读查询可有限重试。
5. **登录环境只按用户意图选择**：普通查询沿用当前会话。资源字段 `env`、`envId`、`clusterName` 等即使与环境标识同名，也只按业务命令定义使用，不据此查询候选、建议切换、切换或重新登录。查询为空、资源属于其他业务、监控环境不唯一，都不改变登录环境。用户所说的环境含义不清时先澄清。

### 确认与授权

- **强制确认由用户本人完成**：环境要求的强制确认对查询（包括组件包列表）同样适用，须有用户本人在该环境的渠道授权。DSH 中等待用户在卡片上批准；普通终端等用户亲自输入完整小写 `yes` 并回车。禁止代输、预填或用管道批准。
- **一次确认只对应一条命令**：同一命令及其受控关联查询合并确认一次，下一条命令不能复用。渠道拒绝、取消、过期、回执失败或插件不兼容时，按[权限拒绝立即停止](#权限拒绝立即停止)处理。
- **`--yes` 只跳过 CLI 内置提示**：仅在用户授权具体目标后加 `--yes`。`--yes`、`-y`、`--agent` 都不能跳过强制确认。
- **写操作先核对目标**：提交前核对环境、账号、业务和目标 ID，不一致即停止。有远端副作用但无内置确认的命令同样先核对授权，执行后核验结果。
- **`product` 环境写操作单独确认**：先复述环境、目标和参数，获得用户针对本次操作的明确确认，笼统授权不算。
- **日志下载**：日志下载和执行实例首次归档沿用当前业务，不需要上条 `product` 复述确认；CLI 仍发起强制确认时照常由用户完成。归档失败时先报告原因，询问是否重新下载该作业全部日志，仅在用户明确确认该作业后执行一次 `--retry`。

写前确认示例（等待用户明确答复后再提交）：

> 将在 `product` 环境以账号 `USER` 启动业务 `BUSINESS_ID` 下的训练任务 `TASK_ID`，沿用任务当前配置。确认启动吗？

## 首次调用与任务分流

- **DSH 会话工具优先**。先理解用户意图，按本次会话实际提供的工具逐项分流，不按插件版本判断。直接调用对应工具，不先跑 Shell、查路径或版本。仅缺少对应工具时沿用下文 CLI 流程，旧插件只有登录工具时也适用。工具取消、失败、拒绝、超时或结果未知立即停止，不换渠道、不申请完整访问权限重试。平台写操作和跨租户查询仍按原规则预检。
- **切换与刷新**。只切换环境用 `wiserec_environment`（`environment`）。切换租户或团队用 `wiserec_business`，`action` 分别为 `tenant` 或 `team`。仅传用户给出的 `department`、`tenant`、`team` 名称或 ID。明确刷新业务目录用 `{"action":"refresh"}`。例如“我想去 xx 租户”传 `{"action":"tenant","tenant":"xx"}`，不补全简称，不代选，等待弹窗返回。目标类型不清时先问。详见[会话工具](references/session.md#dsh-会话工具)。
- **状态和版本**。查看登录状态调用 `wiserec_context`，用下方 7 行模板回复。如已返回“租户引导”，直接复用。否则登录有效且未绑定业务时优先用 `wiserec_business` 的 `guide` 引导。检查更新、普通升级、明确强制升级或重装分别调用一次 `wiserec_upgrade` 的 `check`、`upgrade`、`force`。用户说“确定强制升级”也属于明确强制升级。同版允许重装，不能因版本相同改为普通检查或拒绝执行。已有未确认任务时遵循[升级 CLI](references/session.md#升级-cli)，不重复发起。安装由用户确认，等待工具复核。
- **诊断升级包下载**。用户明确要求诊断 CLI 下载、检查 OBS 安装包响应时，按[升级 CLI](references/session.md#升级-cli)单独执行 `ml upgrade --diagnose --agent`，会实际下载并清理临时文件，不安装。不要用升级、强制重装或查询安装任务代替。禁止在失败后自动追加下载诊断。
- **查看 CLI 升级状态**。仅在工具参数声明支持 `status` 时调用 `wiserec_upgrade({"action":"status"})` 核对已有任务。旧插件不支持时仅复核已有任务信息，不把查询当成再次升级。失败时保留阶段、原因和退出码，不猜测根因或换渠道重试。
- **DSH 默认入口**。仅当用户本条消息去掉首尾空白后只有 `/wiserec-platform` 时，视为明确要求登录当前环境，直接走下方平台登录流程。附带任务时按任务分流，例如 `/wiserec-platform 登录 sit` 指定目标，`/wiserec-platform 查询训练任务` 直接查询。自动加载 Skill 或在对话中提及入口不会触发登录。
- **平台登录**。用户明确要求登录 WiseRec 或 WiseMLOps 时，若会话提供 `wiserec_login` 工具，直接调用一次。指定目标时将用户给出的标识或名称传给 `environment`，登录当前环境时省略。等待用户完成选择和登录。不要先定位 CLI、检查版本或另开登录进程。Wiki、Web Studio、强制刷新凭据、换号和仅查询状态各走原流程。
- **登录和切换环境后的租户引导**。按[统一租户引导](references/session.md#统一租户引导)保留实际环境、租户和提示。新工具已给出结果时不再查询或绑定。旧插件仅返回环境、未说明租户且登录有效时，优先用 `wiserec_context`，缺少时用 `ml context --agent` 核实一次。仅登录有效且业务未绑定时，唯一可用租户自动绑定，多个时提示回复租户名称或 ID，无可选项提示刷新目录。用户接着只回复名称、简称或 ID 时按切换租户处理，模糊时等待选择。
- **工具结果**。取消、失败、超时或结果不明时停止，不换用 CLI 重试。若还要执行业务任务，先确认实际登录环境符合用户目标，业务范围不明时再查 `ml context --agent`。写操作、长任务和跨租户查询仍须预检。
- **仅在没有登录工具时直接连接**。指定环境时先执行一次 `ml env connect NAME --agent`，名称、简称或标识作为单个参数传入。只说“登录”或要求登录当前环境时用 `ml env connect --agent`。不前置 `ml env list`、`ml env show`、`ml context`、`ml auth status` 或 `ml env use`。允许 CLI 复用凭据，给可能打开 Edge 的命令预留至少 600 秒。
- **仅通过 CLI 登录**。连接成功后复用返回的 `environment`、`loginStatus`、`tenant` 和 `businessId`，`ready=false` 时按统一租户引导处理，不重新登录。若还有后续任务，按[按需认证与登录](#按需认证与登录)处理。

- **没有 `wiserec_upgrade` 时升级 CLI**。用户明确说“帮我升级 CLI”时运行 `ml upgrade --agent`，明确要求强制升级或重装才加 `--force`，仅检查更新用 `ml upgrade --check --agent`。按[升级 CLI](references/session.md#升级-cli)等待任务并复核。此本机维护流程允许只读轮询该命令返回的任务状态文件，安装由用户亲自确认。禁止代点协议、编辑安装文件或重放原业务命令。权限拒绝后必须先停止，等用户另行指示。

- **定位 CLI**：复用已确认的绝对路径。Windows 首次调用按[定位 CLI](references/session.md#定位-cli)依次查 PATH、MSI 注册表、默认目录。首次登录可在同一次 PowerShell 调用中定位并连接，找不到时停止，请用户检查安装或提供便携包路径。勿在 Skill 安装目录保存用户文件。
- **通信工具消息发送**。用户明确要求给个人或群组发消息、发图片、发文件、通知或同步结果时，直接调用一次 `wiserec_message_send`。无需绑定通信工具对话。使用 `text`（完整正文）、`image`（图片绝对路径）、`file`（文件绝对路径）之一。用户指定的截图、照片用 `image`，PDF、表格、压缩包或要求按原文件发送的图片用 `file`。不要把路径当正文。只传用户指定的工具名 `tool_name`、接收对象 `receiver` 及类型 `receiver_type`（person、group 或 unknown），保留接收对象原文或本地备注，未知对象留给卡片选择。由插件匹配常用对象和核对发送身份，凭据自动刷新交给通信工具，不读取本地缓存。内容或文件不明确时先询问。先完成必要的业务查询或导出，确认本地文件后再打开卡片。群提醒仅适用于文本。不要预先探测安装、登录或搜索。工具缺失、取消、失败或结果未知时停止，不自动重发，不改用其他插件、MCP 或外部命令代发。拟稿、预览、咨询和单独搜索不发送。详见[通信工具](references/message.md)。
- **内网文档链接**：用户直接给出内网文档链接时，按[内网 Wiki 原文](references/wiki.md)用 `ml wiki get "URL" --agent` 读取，无需平台登录或绑定业务。仅 `not_authenticated` 时自动发起一次 Wiki 登录。安装、重装须确认，退出须用户明确要求。Wiki 操作不触发平台登录或退出。

<!-- KB_SECTION -->

## 按需认证与登录

- **[模型网关](references/msg.md)** 位于普通服务和大模型服务上游。先执行 `ml context --agent` 和 `ml auth status --agent`，仅超级管理员和超级管理员（只读）可查。`ml msg list` 默认查当前租户，使用 `-A` 查全部租户或 `--business-id` 指定租户。核对归属后用 `ml msg host list GATEWAY_ID --agent` 查主机，或用 `ml msg deployment list GATEWAY_ID --agent` 查部署摘要。网关 Pod 的业务日志用 [主机日志检索](references/msg.md#主机日志检索)，先按类别列出文件。按网关 ID 查询部署仅覆盖首页 10 条。用 `ml msg deployment block list BLOCK_ID --agent` 分页查工作负载，取部署 ID 后用 `ml msg deployment node list DEPLOY_ID --agent` 查节点，再用 [部署节点日志检索](references/msg.md#部署节点日志检索) 查指定 Pod 的日志。两种检索均自动使用网关所属业务，无需切换业务。
- **[部署 YAML 模板](references/yaml.md)** 查询始终先执行 `ml context --agent` 和 `ml auth status --agent`。只允许 WiseMLOps 超级管理员和超级管理员（只读）查询。三个命令默认查全部租户，限定租户时传 `--business-id`，不切换业务，无匹配时不扩大查询范围。
- **普通只读查询直接执行业务命令**，首次和连续查询均不前置 `ml context`、`ml auth status`、`ml env list` 或登录。成功后从顶层 `context.environment`、`context.businessId`、`context.tenant` 读取本次登录环境、当前业务和租户，资源字段仅描述资源。用户指定租户或团队时先按[业务选择与恢复](references/session.md#业务选择与恢复)核对目标。
- **Edge 证书警告**。提示用户自行核实地址和证书，保持当前登录进程等待。禁止代点继续访问、关闭证书校验或重复发起登录。
- **登录后继续任务**。连接成功且 `ready=true`、业务符合目标时，直接执行后续普通只读查询。指定租户或团队时核对目标，未绑定或不匹配时按下表处理。
- **CLI 分流（缺少对应工具时）**。仅切换不登录用 `ml env use NAME --agent`（精确标识）。明确要求在当前环境强制刷新登录或换号用 `ml login --agent`。仅查询登录状态用 `ml context --agent` 与 `ml auth ping status`（同一条 shell 调用中执行）。
- **查看登录状态与登录后租户引导**。用户发送「查看登录状态」时，严格按[查看登录状态模板与租户引导](references/session.md#查看登录状态模板与租户引导)输出固定 7 行表格（环境标识、环境名、管理台类型、当前租户/团队、登录状态、是否开启自动保活、CLI版本），不输出内部路径。若已有“租户引导”则复用，不再调用工具。否则登录有效但当前业务未绑定且没有 `wiserec_business` 时，执行一次 `ml business list --agent` 快速引导：仅 1 个可用租户时直接用明确 `TENANT_ID` 和 `DEPARTMENT_ID` 自动绑定租户级；有多个可用租户（≥ 2 个）时，**禁止输出租户列表表格、禁止统计总租户数、禁止遍历部门或团队**，直接从靠前的可用租户中任取 1 个真实 `businessId` 和 1 个真实租户名作为示例，在 7 行表格下方仅打印一行提示引导用户回复目标租户名称或 `businessId`。目录查询失败时说明原因并停止，不重试。
- **写操作、长任务和跨租户（`-A`）** 必须依次执行 `ml context --agent` 和 `ml auth status --agent`，核对环境、管理台、账号、业务、租户、团队、角色和有效期。不得自动重放写操作。
- **失败时**先判断是否属于权限拒绝或确认失败，排除后才按下表处理。仅在认证或绑定恢复、核对目标一致后重试原普通只读命令一次。再次失败或错误未分类时原样报告错误并停止，禁止循环登录。

| 错误码或状态 | 处理 |
| --- | --- |
| `ENV_NOT_BOUND`、`ENV_NOT_FOUND` | CLI 返回该错误时用 `ml env list --agent` 在会话中按序号展示已授权环境的标识、名称、管理台类型和完整地址。等待用户选择序号或标识，再用精确标识执行 `ml env connect NAME --agent`。DSH 新会话不回退全局环境 |
| `ENV_AMBIGUOUS` | 直接按 `error.candidates` 原顺序编号列出环境名、标识、管理台和状态，不再查列表。等用户选择后用对应的精确标识连接 |
| `AUTH_REQUIRED`、`AUTH_EXPIRED` | 当前环境执行 `ml env connect --agent`。若 `error.refreshRequired=true`，平台已拒绝缓存凭据，改用 `ml login --agent` |
| 后续任务需要业务且出现 `BUSINESS_NOT_BOUND`、`ready=false` 或目标业务不同 | 明确切换优先使用 `wiserec_business`，无工具时切换租户用 `ml business use TENANT --agent`。未给目标、恢复选择或需定位团队时用 `ml business list --agent` 查候选，按[业务选择与恢复](references/session.md#业务选择与恢复)区分租户级和团队级。恢复时匹配原维度和 `businessId`，有歧义先请用户选择。核对切换结果后再继续 |
| `TENANT_AMBIGUOUS`、`TENANT_CONFIRM_REQUIRED`、`TENANT_NOT_FOUND` | 按[租户切换规则](references/session.md#业务选择与恢复)处理，保持原业务，禁止猜测目标 |
| `DEPLOYMENT_AMBIGUOUS` | 展示候选，等待用户选择。普通服务用 Block ID，大模型部署用大模型集群 ID |
| `ENV_UNREACHABLE`、`EDGE_START_FAILED` | 立即停止本轮登录或刷新，网络预检仅检查 TCP 连通性。按 `error.message` 提示检查企业 VPN、目标端口、登录服务或 Edge。禁止自动重试、改用其他登录命令或切换环境。仅当用户明确要求跳过预检时，才可在原命令加 `--skip-preflight` 执行一次。等待用户明确确认恢复后再执行原命令一次 |
| `NETWORK_ERROR` | 按[故障排查](references/troubleshooting.md)处理，禁止因此登录或切换环境 |

## 默认调用与回复

### 调用

- 查询和业务命令默认加 `--agent`，宿主设 `ML_AGENT=1` 时可省略。`--agent` 不与 `-o` / `--output` 同传；仅需完整原始字段或未截断长描述时改用 `-o json`。查看链路图见 [Trial 与持续训练](#trial-与持续训练)。
- 按示例或[命令速查](references/commands.md)直接调用，不前置 `--help`、`-h` 或 `ml tree`。退出码 2 且 stderr 有 `[用法]` 或 `[选项]` 时按提示修正。Jupyter 的 `status=LOST` 禁止按用法错误重跑。
- 非交互调用不用无子命令的 `ml history`。`service host log-search`、`lm-service pod log-search` 及仅传 `SERVICE_ID` 的 `pod-event` / `log-stdout` 必加 `--no-input`，普通服务的 `--type` 按[主机类型](references/services.md#业务日志检索service-host-log-search)选择，大模型服务按[日志类别](references/lm-services.md#pod-业务日志检索)选择。下载 `dps-train` 日志默认加 `--all`，指定角色时传 `--role-job-id`。
- 普通列表只查默认一页，不加分页参数。只问总数且符合“可查总数”条件时用 `--page-size 1 --agent` 读取 `total`。展示、翻页或统计按[列表与分页](references/lists.md)处理。

### 回复

- **所有业务模块按最终查询结果类型展示**。最终结果为非空列表时，必须按[列表展示规则](references/lists.md)用 `columns` 和 `display` 生成完整 Markdown 表格。即使用户没说“列表”、命令名不含 `list` 或只返回一条，也要展示表格。分页展示当页全部记录，非分页或合并全部分页时展示全部返回记录。可补充结论，不能用摘要代替表格。
- **按用户要求调整**。只问数量时直接回答数量，指定字段或格式时按要求展示。仅用于定位目标的中间查询不展示表格。日志正文、YAML、[部署环境变量和主机映射](references/services.md#部署视图与配置)及监控图表按专项规则呈现。
- **其他成功结果**只给结论和必要依据。默认不回显命令、JSON、终端输出或中间结果。查无记录、查到失败任务或日志含报错也属于查询成功。保留必要的确认与合规提示。
- **标明范围与时间**：必要时注明业务、目标 ID 和范围，区分登录环境与服务环境。时间用北京时间 `YYYY-MM-DD HH:mm:ss`。
- **仅报错时展示原文**：只有 CLI 执行报错或权限拒绝时，用代码块展示脱敏后的错误原文，保留实际错误码、消息和相关 stderr。

例如，用户只问“当前业务有多少个模型”，用 `ml model list --page-size 1 --agent` 查到 `total=156` 时回复：

> 当前业务共有 156 个模型。

## 查询范围与名称定位

展示[普通服务部署](references/services.md#部署视图与配置)或[大模型部署](references/lm-services.md#pod-与部署视图)时，加粗“可查看”和大于零的环境变量、主机映射项数。仅提示当页可用的后续操作，不自动读取配置正文。

普通服务已知为云原生（`infraType=nuwa`）时，直接说明暂不支持主机视图和部署视图，不调用对应命令。仅有服务 ID 时直接查目标视图，按[视图空结果规则](references/services.md#主机视图和部署视图的空结果)解释，不额外查服务列表。

大模型服务已知为云原生（`infraType=nuwa`）时，直接说明暂不支持[部署视图](references/lm-services.md#pod-与部署视图)，跳过部署列表及部署 YAML 查询。Pod 和 Group 视图仍按各自规则处理。

**区分普通服务与大模型服务**。大模型服务通常指 DeepSeek、Qwen 等开源大模型的推理服务。只说“服务”时用 `ml service list`，即使名称含 Qwen 或 DeepSeek 也不自动切换。普通服务按[部署方式](references/services.md#定位服务与主机)查询时用 `ml service list --infra-type TYPE --agent`。明确提到大模型或上下文已定位大模型服务时才用 [`ml lm-service list --agent`](references/lm-services.md)。两类服务的 ID 不混用。明确查询大模型服务的模型网关监控时用 [`ml lm-service metrics LMS_NAME [LMS_VERSION] --agent`](references/lm-services.md#模型网关监控)，传服务名称和服务版本。大模型服务不支持 `--exact`，未命中不自动切换模块或跨租户，仅在用户明确要求全租户并通过预检后加 `-A`。

- **用户限定租户、团队或业务时**（包括“只查当前租户”），所有查询和兜底均限于指定范围，禁止加 `-A`。明确要求全租户时，直接按下方跨租户规则查询。除 `ml msg` 和 `ml yaml` 外，其余查询默认使用当前业务。
- **跨租户查询**（含自动兜底）仅限支持 `-A` 的命令。即使已知角色，也须先完成[按需认证与登录](#按需认证与登录)中的两项检查。仅当环境、账号和业务符合目标、登录有效且 `role` 为“超级管理员”或“超级管理员（只读）”时才可加 `-A`。角色未知或不符时不扩大范围，不将当前业务结果当作全租户结果。
- **跨租户命中**时标明记录的 `items[].businessId`。顶层 `context.businessId` 是当前业务。继续查单业务详情或写入前，先按[业务选择与恢复](references/session.md#业务选择与恢复)核对或切换到目标业务，写操作仍须单独核对授权。

仅按名称定位具体资源时启用下列规则。普通浏览、统计或指定页为空时如实返回，不触发自动兜底。

1. `train`、`model`、`model-publish`、`algorithm`、`dataset`、`service`、`feature-task`、`data-task` 的列表首次用 `--name NAME --exact --agent`，名称含英文逗号除外。
2. 离线实验和持续训练列表不支持 `--exact`，用 `--name` 后核对完整的 `projectName` 或 `experimentName`。Trial 列表也不支持 `--name`。其他列表以[命令速查](references/commands.md)标注为准。
3. 除大模型服务外，仅当用户未限定范围且确认当前业务无匹配时，才可按上述规则跨租户兜底。允许跨租户且支持精确查询时，先跨租户精确查，再按需模糊查。按[名称定位顺序](references/lists.md#名称定位顺序)处理无匹配、重名和范围限制。

重名时等用户选择，不默认取第一条。例如：

> 当前业务有两个名为 rec-daily 的训练任务。① `TASK_ID_A`（创建者 `USER_A`），② `TASK_ID_B`（创建者 `USER_B`）。要查哪一个？

## 常用命令

**快速切换租户**。优先调用 `wiserec_business`。没有该工具且用户说“切换到 XX 租户”时，直接执行一次 `ml business use TENANT --agent`，把用户给出的名称、简称或 ID 作为单个参数。切换本地业务不前置 `context`、`auth status`、`business list` 或 `business show`。成功后核对返回的名称、ID 和选择维度，不追加查询。后续平台写操作仍按规定预检。

CLI 遇到 `TENANT_AMBIGUOUS` 或 `TENANT_CONFIRM_REQUIRED`，用 `error.candidates` 展示编号、部门及租户名称和 ID，等用户选择，单个模糊候选也须确认。按[业务选择与恢复](references/session.md#业务选择与恢复)使用明确 ID 切换。`TENANT_NOT_FOUND` 时提示核对输入，不自动拉取目录或刷新。以下示例按需选一。

```powershell
ml business use TENANT --agent                            # 租户名称或 ID
ml business list --agent                                  # 需要定位团队或恢复选择
ml business TENANT_ID --agent                              # 租户级
ml business use --tenant TENANT_ID --team TEAM_ID --agent  # 团队级
```

普通查询直接选择对应命令，替换占位符后执行。

```powershell
ml model list --agent
ml train list --name NAME --exact --agent
ml train instance list TASK_ID --agent                     # 运行中或排队中
ml train history list TASK_ID --agent                      # 历史记录，默认仅最新实例
ml train history logs show JOB_ID --agent
ml service list --name NAME --exact --agent
ml service host list SERVICE_ID --agent
ml model-build exp list --name NAME --agent
ml model-build ct list --name NAME --agent
```

## Trial 与持续训练

- 仅 WiseRec 支持。普通训练用 `ml train`。离线实验中的 trail 指 Trial，查原 Trial 用 `ml model-build exp trial exec`，即使已转换也用 Trial ID。
- 查转换后的持续训练，按[关联查询](references/model-build.md#trial-与持续训练的关联)用 `associateContinuousTrainName` 匹配完整名称，再用持续训练的 `experimentId` 查 `ml model-build ct exec`。禁止沿用 Trial ID。
- 按[查询意图](references/model-build-execution.md#按意图选择查询方式)选输出方式。查看详情或打开链路图用 `--agent=false`，明确要求 Mermaid 时用 `--mermaid`。查日志或问“跑了多久”用 `--agent`，禁止用流水线创建或结束时间替代实际执行时间。
- 分析失败、阻塞或所有节点日志先读[链路诊断](references/model-build-diagnosis.md)。只读诊断，不自动重做、取消、停止或重新执行。

## 任务参考

只读当前任务需要的文件。权限拒绝或确认失败后不再读取。

| 任务 | 文件 |
| --- | --- |
| 全部命令参数签名、确认提示与副作用速查 | [commands.md](references/commands.md) |
| 列表展示、总数、翻页与名称定位 | [lists.md](references/lists.md) |
| 通信工具联系人、群组与消息附件 | [message.md](references/message.md) |
| 内网文档读取、wiki-cli 安装与登录 | [wiki.md](references/wiki.md) |
| 登录细节、会话隔离、业务切换、Windows PowerShell 引号 | [session.md](references/session.md) |
| 报错分类、环境禁用排查、CA 证书、DSH 保活异常 | [troubleshooting.md](references/troubleshooting.md) |
| 训练任务、依赖查询、日志查看与下载、样本任务、算法仓、训练看板 | [training.md](references/training.md) |
| 离线实验、Trial 与持续训练的定位和关联 | [model-build.md](references/model-build.md) |
| 执行记录选择、链路展示、运行耗时和节点日志 | [model-build-execution.md](references/model-build-execution.md) |
| 失败、阻塞、依赖与多节点日志诊断 | [model-build-diagnosis.md](references/model-build-diagnosis.md) |
| 模型网关状态、主机视图、主机日志检索、部署配置、Block 工作负载、部署节点及日志检索、实例数、资源使用率与流量转发排障 | [msg.md](references/msg.md) |
| 部署 YAML 模板列表、引用数量、模板正文和风险项，仅 WiseMLOps 超级管理台 | [yaml.md](references/yaml.md) |
| 推理资源集群、主机节点、租户及团队配额、服务资源占用和持久卷查询 | [mep-clusters.md](references/mep-clusters.md) |
| 模型发布、训练输出、输出版本和发布状态 | [output.md](references/output.md) |
| 模型查询与溯源、资源/部署模板、模型部署、组件包查询与导入 | [deployment.md](references/deployment.md) |
| 大模型服务列表、服务概览、模型网关监控、Group 状态、按部署或 Group 查询全部 Pod、业务日志检索、容器与标准输出日志、集群部署、推理框架、角色配比、部署 YAML 可用性与正文 | [lm-services.md](references/lm-services.md) |
| 服务与主机查询、部署视图、Block 详情、部署 YAML、环境变量、主机映射、24 小时服务监控与 HTML 报告、mock 测试、Pod 事件、标准输出与业务日志检索 | [services.md](references/services.md) |
| 数据任务、数据集关联任务与文件、特征任务详情与日志、特征集导出、质量监控 | [data.md](references/data.md) |
| Web Studio、Jupyter 文件读写、exec、Notebook | [jupyter.md](references/jupyter.md) |
