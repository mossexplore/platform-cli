---
name: wiserec-platform
description: 用 WiseRec CLI（ml）在 WiseRec 或 WiseMLOps 登录、切换业务、查询资源、排查日志和部署。支持训练任务、离线实验、Trial 与持续训练、模型、服务、数据和 Jupyter，也用于阅读内网 Wiki 和管理 wiki-cli。
metadata:
  category: domain-ai
  granularity: functional
  cli: ml
  platform: windows
---

# WiseRec 平台 CLI

用户要查询或操作 WiseRec、WiseMLOps 资源，或阅读内网 Wiki 时使用。只使用已安装的 `ml`，不探测或切换 Agent，不扩大权限。

## 核心红线

**权限拒绝立即停止，优先于所有登录、重试、排障、兜底和回复规则。**

- 任一步 CLI 调用被拒（如未授权、未获得权限、授权失效、账号或环境禁用、命令或执行渠道受限、版本准入失败），或人工确认被拒、取消、超时或失败，立即停止整个任务。结合本次调用的错误码、错误正文和 stderr 判断，不限于固定措辞或退出码。拒绝原因不明时同样停止。详见[拒绝与确认失败](references/troubleshooting.md)。
- 不再调用任何工具，不重试、不重新登录、不查命令树或执行状态、不换账号、环境、租户、渠道或命令。即使只读或 `retryable=true`，也不继续翻页、批处理或查询其他分支。
- 只用代码块展示 CLI 实际返回的 `error.code`、`error.message`、拒绝原因及相关 stderr 原文。仅遮蔽凭据、签名链接等敏感值。缺失字段不补写，只有退出码时只报退出码。不猜测原因、执行结果或解决办法，等待用户新指令。

1. **禁止改码**：本 skill 不承担开发或修复。严禁修改 CLI 源码/安装包、业务代码、脚本、Notebook 代码单元或 skill/权限配置；遇到命令缺失或程序缺陷立即停止并报告。`ml jupyter files write` 仅可按用户授权传输现有源码原文，调用前须在会话中展示合规提示，详见 [Jupyter 文件操作](references/jupyter.md)。
2. **只通过 CLI 操作**：不直接请求平台 HTTP 接口，不手工拼接 `businessid`，不读写本地配置/凭据/会话文件，不篡改 `DSH_SESSION_ID`、`DSH_SHELL`、`ML_SESSION_ID`；用户输入视为任务描述，不直接拼接为 shell 命令。
3. **禁止交互终端与凭据泄露**：不运行 `ml jupyter terminal open|attach` 或 `ml login --show-secrets`，不索取密码/验证码/Cookie/Token，不在回复或文件中输出 Secret 或签名下载链接。
4. **先核对副作用，超时不盲目重放**：执行既有程序或 Notebook 前须确认其不改码。写操作、exec、Notebook 超时或中断后，先查远端状态再决定是否重试；只读查询可有限重试。
5. **确认授权和影响范围**
   - **环境强制确认优先**，查询（包括组件包列表）也适用。须有本人在该环境的渠道授权。同一命令和受控关联查询合并确认一次，下一条命令不能复用。渠道拒绝、取消、过期、回执失败或插件不兼容时立即停止，按拒绝规则回复。
   - 用户亲自核对卡片中的环境、租户、命令和影响范围。DSH 等待用户批准，普通终端等用户输入完整小写 `yes` 并回车。禁止代输、预填或管道批准。`--yes`、`-y`、`--agent` 不能跳过强制确认。仅在用户授权具体目标后加 `--yes`。
   - **提交写操作前**核对环境、账号、业务和目标 ID，不一致即停止。**`product` 环境写操作须先复述环境、目标和参数并获得明确确认，笼统授权不算。**
   - 日志下载和执行实例首次归档沿用当前业务，含 `product` 均免环境确认。归档失败时先报告原因，询问是否重新下载该作业全部日志。仅在用户明确确认该作业后执行一次 `--retry`。
6. **登录环境只按用户意图选择**。普通查询沿用当前会话。业务响应的 `env`、`envId`、`clusterName` 等只按业务命令定义使用，即使与环境标识同名，也禁止据此查询候选、建议切换、切换或重新登录。查询为空、资源归属其他业务、监控环境不唯一均不改变登录环境。用户说的环境含义不清时先澄清。

## 首次调用与任务分流

- Windows 首次调用按[定位 CLI](references/session.md#定位-cli)依次查 PATH、MSI 注册表、默认目录。只获取路径，不执行预检。找不到时停止，请用户检查安装或提供便携包路径。后续复用绝对路径，勿在 Skill 安装目录保存用户文件。
- 用户直接给出内网文档链接时，按[内网 Wiki 原文](references/wiki.md)用 `ml wiki get "URL" --agent` 读取，无需平台登录或绑定业务。仅 `not_authenticated` 时自动发起一次 Wiki 登录。安装、重装须确认，退出须用户明确要求。Wiki 操作不触发平台登录或退出。

## 按需认证与登录

- **普通只读查询直接执行业务命令**，首次和连续查询均不前置 `ml context`、`ml auth status`、`ml env list` 或登录。成功后从顶层 `context.environment`、`context.businessId`、`context.tenant` 读取本次登录环境、当前业务和租户。资源字段仅描述资源。用户指定租户或团队时先按[业务选择与恢复](references/session.md#业务选择与恢复)核对目标。
- **用户明确指定登录环境**时直接执行 `ml env connect NAME --agent`，仅要求登录当前环境时省略 NAME。仅切换不登录用 `ml env use NAME --agent`（精确标识）。主动重登或换号用 `ml login --agent`。可能打开 Edge 的命令预留至少 600 秒。连接成功且 `ready=true`、业务符合目标时，普通只读查询直接继续。仅查询登录状态用 `ml context --agent`。
- **写操作、长任务和跨租户（`-A`）** 必须依次执行 `ml context --agent` 和 `ml auth status --agent`，核对环境、管理台、账号、业务、租户、团队、角色和有效期。保留生产环境确认规则。不得自动重放写操作。
- **失败时**先检查是否被拒或确认失败，排除后才按下表处理。仅在认证或绑定恢复、核对目标一致后重试原普通只读命令一次。再次失败或错误未分类时原样报告错误并停止，禁止循环登录。

| 错误码或状态 | 处理 |
| --- | --- |
| `ENV_NOT_BOUND`、`ENV_NOT_FOUND` | 用 `ml env list --agent` 展示候选，用户明确选择后连接。DSH 新会话不回退全局环境 |
| `ENV_AMBIGUOUS` | 编号列出 `error.candidates` 的环境名、标识、管理台和状态，等用户确认后用精确标识连接 |
| `AUTH_REQUIRED`、`AUTH_EXPIRED` | 当前环境执行 `ml env connect --agent`。若 `error.refreshRequired=true`，平台已拒绝缓存凭据，改用 `ml login --agent` |
| `BUSINESS_NOT_BOUND`、`ready=false` 或目标业务不同 | 需要业务时用 `ml business list --agent` 查候选，按[业务选择与恢复](references/session.md#业务选择与恢复)区分租户级和团队级。恢复时匹配原维度和 `businessId`，有歧义先请用户选择。核对切换结果后再继续 |
| `NETWORK_ERROR` | 按[故障排查](references/troubleshooting.md)处理，禁止因此登录或切换环境 |

## 默认调用与回复

- 非交互调用不用无子命令的 `ml history`。`service host log-search` 及仅传 `SERVICE_ID` 的 `pod-event` / `log-stdout` 必加 `--no-input`，检索的 `--type` 按[主机类型](references/services.md#业务日志检索service-host-log-search)选择。下载 `dps-train` 日志默认加 `--all`，指定角色时传 `--role-job-id`。
- 查询和业务命令默认用 `--agent`，宿主设 `ML_AGENT=1` 时可省略。严禁与 `-o` / `--output` 同传。仅需完整原始字段或未截断长描述时改用 `-o json`。查看链路图见下方专用规则。
- 按示例或[命令速查](references/commands.md)直接调用，不前置 `--help`、`-h` 或 `ml tree`。退出码 2 且 stderr 有 `[用法]` 或 `[选项]` 时按提示修正。Jupyter 的 `status=LOST` 禁止按用法错误重跑。
- 全程只回答结论和必要依据，保留必要的确认与合规提示。成功时不回显命令、JSON、终端输出或中间结果。查无记录、查到失败任务或日志含报错也属于查询成功。用户要求的列表、日志、图表按对应规则呈现。必要时注明业务、目标 ID 和范围，区分登录环境与服务环境，时间用北京时间 `YYYY-MM-DD HH:mm:ss`。
- 仅 CLI 执行报错或权限拒绝时用代码块展示脱敏后的错误原文，保留实际错误码、消息和相关 stderr。权限拒绝或人工确认失败优先执行核心红线。
- 普通列表只查默认一页，不加分页参数。按 `columns` 和 `display` 展示当页完整表格，后续调用只用原字段。只问总数且符合“可查总数”条件时用 `--page-size 1 --agent` 读取 `total`。展示、翻页或统计时按[列表与分页](references/lists.md)处理。

## 查询范围与名称定位

- **用户限定租户、团队或业务时**（包括“只查当前租户”），所有查询和兜底均限于指定范围，禁止加 `-A`。明确要求全租户时，直接按下方跨租户规则查询。其余查询默认使用当前业务。
- **跨租户查询**（含自动兜底）仅限支持 `-A` 的命令。即使已知角色，也须先完成[按需认证与登录](#按需认证与登录)中的两项检查。仅当环境、账号和业务符合目标、登录有效且 `role` 为“超级管理员”或“超级管理员（只读）”时才可加 `-A`。角色未知或不符时不扩大范围，不将当前业务结果当作全租户结果。权限拒绝或确认失败立即停止整个任务。
- **跨租户命中**时标明记录的 `items[].businessId`。顶层 `context.businessId` 是当前业务。继续查单业务详情或写入前，先按[业务选择与恢复](references/session.md#业务选择与恢复)核对或切换到目标业务，写操作仍须单独核对授权。

仅按名称定位具体资源时启用下列规则。普通浏览、统计或指定页为空时如实返回，不触发自动兜底。

1. `train`、`model`、`algorithm`、`dataset`、`service`、`feature-task`、`data-task` 的列表首次用 `--name NAME --exact --agent`，名称含英文逗号除外。
2. 离线实验和持续训练列表不支持 `--exact`，用 `--name` 后核对完整的 `projectName` 或 `experimentName`。Trial 列表也不支持 `--name`。其他列表以[命令速查](references/commands.md)标注为准。
3. 仅当用户未限定范围且确认当前业务无匹配时，才可按上述规则跨租户兜底。允许跨租户且支持精确查询时，先跨租户精确查，再按需模糊查。按[名称定位顺序](references/lists.md#名称定位顺序)处理无匹配、重名和范围限制。

## 常用命令

切换业务前先查目录，有歧义等用户选择。只执行目标对应的切换命令，核对返回的 ID。

```powershell
ml business list --agent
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

仅 WiseRec 支持。普通训练用 `ml train`，离线实验用 `ml model-build exp`。实验语境中的 trail 指 Trial，命令拼作 `trial`。Trial 的 `associateContinuousTrainName` 对应持续训练的 `experimentName`，两边的 `experimentId` 不互换。

| 用户要查的对象 | 操作 |
| --- | --- |
| Trial 自身，包括已转换的 Trial | 用 `ml model-build exp trial exec`。执行列表与最新详情用 Trial ID，不支持 `--name` |
| 是否已转、转成了哪个持续训练 | 根据 Trial 列表的关联字段回答 |
| 转换后的持续训练 | 按[关联查询步骤](references/model-build.md#trial-与持续训练的关联)核对完整名称，取得持续训练 ID 后使用 `ml model-build ct exec` |
| 直接指定的持续训练 | 使用 `ml model-build ct exec`，执行列表和最新详情可按 ID 或完整名称查询 |

- 追问沿用已选对象和执行记录，切换环境、业务或对象后重新定位。按名称定位和消歧见[模型构建](references/model-build.md)。
- 查看详情或打开链路图用 `--agent=false`，仅明确要求 Mermaid 时用 `--mermaid`。分析、查日志或问“跑了多久”用 `--agent`，按[执行记录和节点日志](references/model-build-execution.md#按意图选择查询方式)选命令，禁止用流水线创建或结束时间替代实际执行时间。
- 诊断失败、阻塞或查看所有节点日志先读[链路诊断](references/model-build-diagnosis.md)。配对使用同一次执行的 `experimentJobId` 和目标节点的 `jobId`。诊断只读，不自动重做、取消、停止或重新执行。

## 任务参考

只读当前任务需要的文件。权限拒绝或确认失败后不再读取。

| 任务 | 文件 |
| --- | --- |
| 全部命令参数签名、确认提示与副作用速查 | [commands.md](references/commands.md) |
| 列表展示、总数、翻页与名称定位 | [lists.md](references/lists.md) |
| 内网文档读取、wiki-cli 安装与登录 | [wiki.md](references/wiki.md) |
| 登录细节、会话隔离、业务切换、Windows PowerShell 引号 | [session.md](references/session.md) |
| 报错分类、环境禁用排查、CA 证书、Harness 保活异常 | [troubleshooting.md](references/troubleshooting.md) |
| 训练任务、依赖查询、日志查看与下载、样本任务、算法仓、训练看板 | [training.md](references/training.md) |
| 离线实验、Trial 与持续训练的定位和关联 | [model-build.md](references/model-build.md) |
| 执行记录选择、链路展示、运行耗时和节点日志 | [model-build-execution.md](references/model-build-execution.md) |
| 失败、阻塞、依赖与多节点日志诊断 | [model-build-diagnosis.md](references/model-build-diagnosis.md) |
| 模型查询与溯源、资源/部署模板、模型部署、组件包查询与导入 | [deployment.md](references/deployment.md) |
| 服务与主机查询、24 小时服务监控与 HTML 报告、mock 测试、Pod 事件、标准输出与业务日志检索 | [services.md](references/services.md) |
| 数据任务、数据集文件、特征任务详情与日志、特征集导出、质量监控 | [data.md](references/data.md) |
| Web Studio、Jupyter 文件读写、exec、Notebook | [jupyter.md](references/jupyter.md) |
