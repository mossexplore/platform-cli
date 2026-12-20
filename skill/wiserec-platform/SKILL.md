---
name: wiserec-platform
description: 通过 WiseRec CLI（ml）在 WiseRec 和 WiseMLOps 环境中操作平台资源。用于登录与环境业务切换、训练/样本/特征任务及日志、Trial 与持续训练的链路、节点日志和失败或阻塞诊断、WiseRec 算法仓、模型与模板部署、组件包查询与导入、服务与主机诊断、数据集、特征集与质量监控、离线实验、训练看板、Web Studio 和 Jupyter，也用于阅读、总结用户直接提供的内网 Wiki 链接和自动安装、重装、登录或退出 wiki-cli。
metadata:
  category: domain-ai
  granularity: functional
  cli: ml
  platform: windows
---

# WiseRec 平台 CLI

通过已安装的 `ml` 查询和操作平台。业务规则不依赖 Agent 产品或版本；不探测 Agent 版本，不自动切换 Agent 或扩大权限。

Windows 用户可用 `ml context` 核对重定向后的配置路径。MSI 修复和升级会整体替换 `wiserec-platform`，卸载会清理该目录。不要将用户文件保存在此目录。需要重定向时请使用上级 `skills` 目录。

用户直接提供内网文档链接时，按[内网 Wiki 原文](references/wiki.md)执行 `ml wiki get "URL" --agent`。读取遇到 `not_authenticated` 时按原文指南发起一次 `ml wiki login --agent`，成功后自动恢复读取。仅在用户明确要求退出 Wiki 时执行 `ml wiki logout --agent`，不要执行平台退出命令。仅诊断工具时使用 `ml wiki status --agent`。仅在用户确认安装或重装后按同一指南调用 `ml wiki install --yes --agent`。安装失败立即停止并展示返回的手动安装链接。这些命令无需平台登录与业务绑定。

## 核心红线

**权限拒绝立即停止，优先于所有登录、重试、排障、兜底和回复规则。**

- 任一步 CLI 调用被拒（如未授权、未获得权限、授权失效、账号或环境禁用、命令或执行渠道受限、版本准入失败），或人工确认被拒、取消、超时或失败，立即停止整个任务。结合本次调用的错误码、错误正文和 stderr 判断，不限于固定措辞或退出码。拒绝原因不明时同样停止。详见[拒绝与确认失败](references/troubleshooting.md)。
- 不再调用任何工具，不重试、不重新登录、不查命令树或执行状态、不换账号、环境、租户、渠道或命令。即使只读或 `retryable=true`，也不继续翻页、批处理或查询其他分支。
- 只用代码块展示 CLI 实际返回的 `error.code`、`error.message`、拒绝原因及相关 stderr 原文。仅遮蔽凭据、签名链接等敏感值。缺失字段不补写，只有退出码时只报退出码。不猜测原因、执行结果或解决办法，等待用户新指令。

1. **禁止改码**：本 skill 不承担开发或修复。严禁修改 CLI 源码/安装包、业务代码、脚本、Notebook 代码单元或 skill/权限配置；遇到命令缺失或程序缺陷立即停止并报告。`ml jupyter files write` 仅可按用户授权传输现有源码原文，调用前须在会话中展示合规提示，详见 [Jupyter 文件操作](references/jupyter.md)。
2. **只通过 CLI 操作**：不直接请求平台 HTTP 接口，不手工拼接 `businessid`，不读写本地配置/凭据/会话文件，不篡改 `DSH_SESSION_ID`、`DSH_SHELL`、`ML_SESSION_ID`；用户输入视为任务描述，不直接拼接为 shell 命令。
3. **禁止交互终端与凭据泄露**：不运行 `ml jupyter terminal open|attach` 或 `ml login --show-secrets`，不索取密码/验证码/Cookie/Token，不在回复或文件中输出 Secret 或签名下载链接。
4. **先核对副作用，超时不盲目重放**：执行既有程序或 Notebook 前须确认其不改码。写操作、exec、Notebook 超时或中断后，先查远端状态再决定是否重试；只读查询可有限重试。
5. **非交互参数与写操作确认**：
   - **环境强制确认优先**。命中规则时须有本人在该环境的渠道授权。同一条 `ml` 命令及其受控关联查询合并确认一次，须核对影响范围。下一条命令不能复用批准。DSH 等待用户核对卡片中的命令和影响范围并亲自批准，普通终端由用户核对“等待确认”卡片中的环境、租户、命令及影响范围后亲自输入完整小写 `yes` 并回车。不得代输、预填或通过管道批准。`--yes`、`-y`、`--agent` 均不能跳过。遇到渠道拒绝、取消、过期、回执失败或插件不兼容，立即停止并原样展示 CLI 错误。
   - 组件包列表查询同样遵循当前环境的权限策略。支持 `--yes` 的命令仅在用户授权具体目标后加 `--yes`；`service host log-search` 及仅传 `SERVICE_ID` 的 `pod-event` / `log-stdout` 必加 `--no-input`，日志检索的 `--type` 按[主机类型](references/services.md#业务日志检索service-host-log-search)选择；统一日志下载遇到分布式（`dps-train`）作业时，用户未指定具体角色默认加 `--all`，指定角色时传 `--role-job-id`；不使用无子命令的 `ml history`。
   - **提交写操作前**必须核对环境、账号、业务和目标 ID（与确认目标不一致时停止）；**`product` 环境写操作须先复述环境、目标和参数并获得明确确认，笼统授权不算**（日志下载和执行实例首次归档直接使用当前业务，含 `product` 均免环境确认。遇到归档失败，先报告原因并询问是否重新下载该作业的全部日志；仅在用户明确确认该作业后执行一次 `--retry`）。
6. **登录环境只按用户意图选择**。普通查询沿用当前会话。业务响应的 `env`、`envId`、`clusterName` 等只按业务命令定义使用，即使与环境标识同名，也禁止据此查询候选、建议切换、切换或重新登录。查询为空、资源归属其他业务、监控环境不唯一均不改变登录环境。用户说的环境含义不清时先澄清。

## Windows 下定位 ml.exe

首次调用前按顺序查找，找到可用文件即停止查找。

1. 用 `Get-Command ml.exe -CommandType Application` 获取 PATH 中的程序路径。
2. 若未找到，读取注册表 `HKCU:\Software\WiseRec\CLIGo` 的 `Path` 值。它是 MSI 实际安装目录，在其下查找 `ml.exe`。
3. 若登记缺失或文件不存在，检查默认路径 `%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`。

三处均未找到时停止操作，提示用户检查 MSI 安装或提供便携包中 `ml.exe` 的路径。当前会话后续命令复用已确认的绝对路径，文中的 `ml` 均指该程序。见 [PowerShell 查找示例](references/session.md#定位-cli)。

## 按需认证与登录

- **普通只读查询直接执行业务命令**，首次和连续查询均不前置 `ml context`、`ml auth status`、`ml env list` 或登录。成功后从顶层 `context.environment`、`context.businessId`、`context.tenant` 读取本次登录环境、当前业务和租户。资源字段仅描述资源。用户明确指定租户或团队时先核对目标，必要时用 `ml business show --agent`。
- **用户明确指定登录环境**时直接执行 `ml env connect NAME --agent`，仅要求登录当前环境时省略 NAME。仅切换不登录用 `ml env use NAME --agent`（精确标识）。主动重登或换号用 `ml login --agent`。可能打开 Edge 的命令预留至少 600 秒。连接成功且 `ready=true`、业务符合目标时直接继续，不重复预检。仅查询登录状态用 `ml context --agent`。
- **写操作、长任务和跨租户（`-A`）** 仍须先用 `ml context --agent` 和 `ml auth status --agent` 核对环境、管理台、账号、业务、租户、团队、角色和有效期。保留生产环境确认规则。不得自动重放写操作。
- **失败时**先检查是否被拒或确认失败，排除后才按下表处理。仅在认证或绑定恢复、核对目标一致后重试原普通只读命令一次。再次失败或错误未分类时原样报告错误并停止，禁止循环登录。

| 错误码或状态 | 处理 |
| --- | --- |
| `ENV_NOT_BOUND`、`ENV_NOT_FOUND` | 用 `ml env list --agent` 展示候选，用户明确选择后连接。DSH 新会话不回退全局环境 |
| `ENV_AMBIGUOUS` | 编号列出 `error.candidates` 的环境名、标识、管理台和状态，等用户确认后用精确标识连接 |
| `AUTH_REQUIRED`、`AUTH_EXPIRED` | 当前环境执行 `ml env connect --agent`。若 `error.refreshRequired=true`，平台已拒绝缓存凭据，改用 `ml login --agent` |
| `BUSINESS_NOT_BOUND`、`ready=false` 或目标业务不同 | 需要业务时用 `ml business list --agent` 查候选，按用户选择执行 `ml business TENANT_ID --agent` 或 `ml business use --tenant TENANT_ID --team TEAM_ID --agent` |
| `NETWORK_ERROR` | 按[故障排查](references/troubleshooting.md)处理，禁止因此登录或切换环境 |

## 调用铁律

- **回复规范**：执行过程中和最终回复都遵守以下规则，操作前的必要确认和合规提示照常展示。
  - **调用成功**时直接回答用户的问题，只给结论和必要依据，不回显执行命令、原始 JSON、终端输出或中间查询结果。用户要求的列表、日志、图表等按对应规则呈现。查无记录、查到任务失败或日志中含报错都属于查询成功。
  - **只有 CLI 执行报错或权限拒绝时才展示错误原文**。用代码块保留实际返回的错误码、错误消息和相关 stderr，仅遮蔽凭据、签名链接等敏感值。只有退出码时只报退出码。普通报错按下文规则处理；权限拒绝或人工确认失败时严格遵守核心红线，立即停止，只展示脱敏后的错误原文。
  - 需要标明范围或目标时写明业务和目标 ID，区分登录环境与服务环境，时间统一北京时间 `YYYY-MM-DD HH:mm:ss`。
- **默认统一 `--agent`**：除下方 Trial 与持续训练执行详情的显示规则外，查询与业务命令**默认加 `--agent`** 获取紧凑 JSON（**严禁与 `-o`/`--output` 同传**，否则退出码 2）。列表顶层 `fields` 说明字段含义、单位和适用的枚举映射。没有 `columns` 时优先使用记录中的后端展示字段（如 `taskStateCn`），缺失时用 `fields` 映射，再回退到原码。调用命令时按命令参数规则传值。仅在明确需要原始全量字段或未截断长描述时，才去掉 `--agent` 改用 `-o json`。宿主设 `ML_AGENT=1` 时可省略 `--agent`。
- **列表展示**。用户要看列表时，直接用本次 `--agent` 响应生成 Markdown 表格，无需再跑 `-o table`。用户指定字段或格式时优先遵循。仅用于定位后续操作目标时不展示中间表格，需用户消歧时只列出必要的候选信息。
  - 严格按 `columns` 顺序使用 `title` 作表头、`key` 取值。保留当页全部记录及原顺序，不增删列、不缩写 ID。单元格优先取该行 `display[key]`，再取行内同名字段；缺失、空字符串或 null 显示 `-`，保留 0 和 false。转义单元格中的竖线，换行用 `<br>`。后续命令使用行内字段，不能使用展示文案作为参数。
  - 业务目录按 `childColumns` 逐层展示租户和团队，标明 `selected`，不要把嵌套数组直接塞进单元格。样本周期按周期、状态逐行展示。
  - 空页且 `total` 大于 0 时说明本页为空并报告总数；只有确认总数为 0 或确认无匹配时才说明暂无匹配记录。仅分页列表在表后按实际分页信息写“第 N 页 · 每页 S 条 · 共 T 条”，总数未知时改报本页条数。若响应没有 `columns`，按 `fields` 解释已有字段，不猜测缺失的列。
- **禁止无故前置帮助查询**：直接按下方速查卡片与 [commands.md](references/commands.md) 的签名调用，**不要先跑 `--help`（或 `-h`）或 `ml tree`**。若返回退出码 2 且 stderr 含 `[用法]`/`[选项]`（确认非 `jupyter` 的 `status=LOST`），直接按提示修正，勿将 `LOST` 当作参数错重跑。
- `[警告]` 和 `[错误]` 及其正文写入 stderr。支持配色的终端将整条警告显示为黄色加粗，整条错误显示为红色加粗，重定向或设置 `NO_COLOR` 时显示纯文本。
- **普通列表只查默认一页**。用户说“查询模型列表”“看看有哪些模型”或仅指定筛选条件时，省略 `--page` 和 `--page-size`，不询问数量，不因存在更多结果而翻页或扩大页长。其他未指定的可选项沿用 CLI 默认值，保留本 Skill 明确要求的精确查询、输出、非交互和安全规则。
  - **WiseRec 和 MLOps 数量查询**。仅对当前管理台支持且速查表中标有「可查总数」的列表，用户只问匹配总数、未指定分页且条件可完全由服务端筛选时，保留业务范围及筛选条件，加 `--page-size 1 --agent`，例如 `ml model list --page-size 1 --agent`。直接报告顶层 `total`，包括 0，无需展示样例行或继续翻页。明确问名称包含某词的数量时用 `--name` 模糊筛选，不加 `--exact`。本地过滤、去重或分组后的数量不能直接用接口总数。
  - **复用结果**。同时要列表和总数时按正常列表查一次。紧接着追问刚才的总数时，若登录环境、账号、业务范围、目标和筛选条件未变，期间没有相关变更且用户未要求刷新，直接复用可信的 `total`。仅为统计取的 1 条记录不作为后续浏览的默认页长。
  - **指定范围**。只指定页码就只传 `--page`，只指定每页条数就只传 `--page-size`。例如“前 20 个模型”用 `ml model list --page-size 20 --agent`。前 N 条超过单页上限时按需分批，达到 N 条或结果末尾即停。用户要求上一页或下一页时，沿用登录环境、业务、筛选、排序和每页条数，只调整页码，从 1 开始。
  - **报告范围**。根据 `pageIndex`、`returnedCount`（缺失时用 `items` 长度）和可信的 `total` 说明范围，例如“共 156 个模型，当前第 1 页，展示 10 个”。总数缺失或矛盾时说明总数未知，不把本页数量当总数。只问数量时优先用 `total`，不为补齐普通列表的总数追加请求。
  - **跨页例外**。仅在用户明确要求全部、完整导出、指定范围，或准确统计、定位特定对象和历史周期确需更多记录时按需翻页。重复页、失败或结果受限时说明实际覆盖范围。非分页和固定首页命令不加分页参数。日志与故障诊断遵循各自的专用规则。
- **按名称查询与跨租户兜底（必须严格按顺序）**：
  1. **按名称定位资源时必须首选精确查**：对 `train` / `model` / `algorithm` / `dataset` / `service` / `feature-task` / `data-task` 的列表，只要用户给出名称（不含英文逗号），**首次查询必须加 `--exact`**（即 `--name NAME --exact --agent`），**禁止跳过 `--exact` 直接模糊查**。
     `--exact` 按完整名称匹配。算法仓、数据集和服务也可使用各自的名称别名搭配 `--exact`。查服务时，`--exact` 作用于服务名称。
  2. **当前租户查不到 → 超管自动 `-A` 兜底**：普通浏览、统计或指定页为空时如实返回，不执行第 2、3 步。仅按名称定位资源且确认当前租户无匹配时，先核对账号角色（未知时查 `ml auth status --agent` 的 `role`）；**若命令支持 `-A` 且账号为超级管理员或超级管理员只读，直接加 `-A` 跨租户查询**（支持精确查的先 `-A --name NAME --exact --agent`）。命中其他租户资源时，回复中明确标出其 `businessId`（后续对其做单租户详情或写操作前须先核对/切换业务）。
  3. **仍为 0 条再回退模糊查**：去掉 `--exact` 查当前租户 `--name NAME --agent`（超管仍无结果可再 `-A --name NAME --agent`）。

## 高频命令直达卡片

常规只读查询与登录切环境可直接执行，无需先翻参考文档：

```powershell
# 按需选择一条，普通查询跳过此组
ml env connect NAME --agent
ml env connect --agent
ml context --agent
ml auth status --agent
ml env list --agent
ml env use NAME --agent
ml login --agent
ml business list --agent
ml business TENANT_ID --agent

# 高频只读查询
ml train list --name NAME --exact --agent
ml train list --task-id TASK_ID --agent
ml train instance list TASK_ID --agent                   # 执行实例：当前运行中/排队中的作业
ml train history list TASK_ID --agent                    # 执行记录：历史已执行作业（默认仅最新实例；查全部加 --latest-flag all）
ml train history logs show JOB_ID --agent                # 查看执行记录日志，默认最后一页，无需下载
ml train dependency up TASK_ID --agent
ml train dependency down TASK_ID --agent
ml model list --agent                                    # 查询模型列表，默认第 1 页、每页 10 条
ml model list --name NAME --exact --agent
ml model trace MODEL_NAME MODEL_VERSION --agent
ml model-build exp list --name NAME --agent
ml model-build exp trial list PROJECT_ID --agent
ml model-build exp trial exec list TRIAL_ID --agent
ml model-build exp trial exec detail JOB_ID --agent=false
ml model-build exp trial exec detail latest TRIAL_ID --agent=false
ml model-build exp trial exec logs show JOB_ID NODE_JOB_ID --agent
ml model-build ct list --name NAME --agent
ml model-build ct exec list EXPERIMENT_ID --status FAILED --sort-field createTime --sort-order desc --agent
ml model-build ct exec detail JOB_ID --agent=false
ml model-build ct exec detail latest EXPERIMENT_ID --agent=false
ml model-build ct exec detail latest --name NAME --agent=false
ml model-build ct exec logs show JOB_ID NODE_JOB_ID --agent
ml service list --name NAME --exact --agent
ml service metrics MODEL_NAME --agent
ml service host list SERVICE_ID --agent
ml service host list SERVICE_ID --status 正常 --cluster-name CLUSTER_NAME --agent
ml dataset list --name NAME --exact --agent
ml feature-task list --name NAME --exact --agent
ml data-task list --name NAME --exact --agent
ml data-task detail TASK_ID --agent
ml data-task dependency up TASK_ID --agent
ml data-task dependency down TASK_ID --agent
ml webstudio list --status online --agent

# 高频日志下载（历史日志只查一轮，执行实例由 CLI 等待归档；dps-train 未指定角色时默认加 --all）
ml train logs download TASK_ID JOB_ID --directory 'D:\logs' --agent
```

### Trial 与持续训练意图识别

仅支持 WiseRec。先核对环境和业务，再根据用户的目标选择命令。普通训练任务用 `ml train`，离线实验用 `ml model-build exp`。离线实验语境中的 trial、Trial、误拼的 trail 都指 Trial，命令始终拼作 `trial`。

每个 Trial 都可以转为持续训练，每个持续训练都由 Trial 转换而来。Trial 的 `associateContinuousTrainName` 对应持续训练的 `experimentName`。两边的 `experimentId` 分别标识各自的对象，不能直接关联。

| 用户要查的对象 | 操作 |
| --- | --- |
| Trial 自身，包括已转换的 Trial | 用 `ml model-build exp trial exec`。执行列表与最新详情用 Trial ID，不支持 `--name` |
| 是否已转、转成了哪个持续训练 | 根据 Trial 列表的关联字段回答 |
| 转换后的持续训练 | 按[关联查询步骤](references/model-build.md#trial-与持续训练的关联)核对完整名称，取得持续训练 ID 后使用 `ml model-build ct exec` |
| 直接指定的持续训练 | 使用 `ml model-build ct exec`，执行列表和最新详情可按 ID 或完整名称查询 |

追问“它”“刚才那个”时沿用已选对象和执行记录。按序号选择时以实际展示的列表为准。切换对象、环境或业务后重新定位。已知业务对象和执行记录 ID 时直接查指定详情。需要按名称定位或消除重名时读[模型构建](references/model-build.md)。

| 用户意图或说法 | 执行方式 |
| --- | --- |
| 查看执行详情、打开链路图 | 用[对应对象的详情命令](references/model-build-execution.md#展示与分析)加 `--agent=false` 打开 HTML。仅明确要求 Mermaid 时使用 `--mermaid` |
| 分析执行链路、看看各节点状态 | 用 `--agent` 读取执行详情，按节点状态和依赖关系总结 |
| 查看某任务日志、打印某节点日志 | 按 [节点定位规则](references/model-build-execution.md#节点定位与日志查询) 匹配 `taskName`，只查该节点 |
| 分析节点日志、这个任务为什么报错 | 先查目标节点，按证据追查相关上游 |
| 分析链路日志、为什么失败了 | 检查所有异常分支，结合上下游日志定位根因 |
| 为什么卡住、一直等待 | 已选定执行时沿用该记录，否则先查等待、初始化或运行中的记录。检查依赖、排队、资源和运行进展 |
| 查看所有节点日志 | 逐节点查日志并记录覆盖范围，区分所有节点与每个节点的全部页 |

询问状态或“跑了多久”时用 `--agent` 取详情，整体看 `execution.status`，节点看 `nodes[i].taskStatus`。按[执行时间口径](references/model-build-execution.md#执行时间口径)使用实际起止时间和耗时。流水线创建时间和结束时间描述创建过程，不得用这两个时间替代实际执行时间。

分析或查日志时使用 `--agent`，不自动打开 HTML。节点诊断、失败或阻塞排查、所有节点日志查询先读[链路诊断](references/model-build-diagnosis.md)。始终配对使用同一次执行的 `experimentJobId` 和目标节点的 `jobId`。诊断只读，不自动重做、取消、停止或重新执行。

## 按任务按需读取参考

仅在涉及以下细分流程或出错排障时按需读取，不预先通读全部：

| 任务 | 文件 |
| --- | --- |
| 全部命令参数签名、确认提示与副作用速查 | [commands.md](references/commands.md) |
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
