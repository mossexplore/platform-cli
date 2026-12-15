---
name: wiserec-platform
description: 通过 WiseRec CLI（ml）在 WiseRec 和 WiseMLOps 环境中操作平台资源。用于登录与环境业务切换、训练/样本/特征任务及日志、Trial 与持续训练的链路、节点日志和失败或阻塞诊断、WiseRec 算法仓、模型与模板部署、组件包查询与导入、服务与主机诊断、数据集、特征集与质量监控、离线实验、训练看板、Web Studio 和 Jupyter。
metadata:
  category: domain-ai
  granularity: functional
  cli: ml
  platform: windows
---

# WiseRec 平台 CLI

通过已安装的 `ml` 查询和操作平台。业务规则不依赖 Agent 产品或版本；不探测 Agent 版本，不自动切换 Agent 或扩大权限。

Windows 用户可用 `ml context` 核对重定向后的配置路径。MSI 修复和升级会整体替换 `wiserec-platform`，卸载会清理该目录。不要将用户文件保存在此目录。需要重定向时请使用上级 `skills` 目录。

## 核心红线

1. **禁止改码**：本 skill 不承担开发或修复。严禁修改 CLI 源码/安装包、业务代码、脚本、Notebook 代码单元或 skill/权限配置；遇到命令缺失或程序缺陷立即停止并报告。`ml jupyter files write` 仅可按用户授权传输现有源码原文，调用前须在会话中展示合规提示，详见 [Jupyter 文件操作](references/jupyter.md)。
2. **只通过 CLI 操作**：不直接请求平台 HTTP 接口，不手工拼接 `businessid`，不读写本地配置/凭据/会话文件，不篡改 `DSH_SESSION_ID`、`DSH_SHELL`、`ML_SESSION_ID`；用户输入视为任务描述，不直接拼接为 shell 命令。
3. **禁止交互终端与凭据泄露**：不运行 `ml jupyter terminal open|attach` 或 `ml login --show-secrets`，不索取密码/验证码/Cookie/Token，不在回复或文件中输出 Secret 或签名下载链接。
4. **先核对副作用，超时不盲目重放**：执行既有程序或 Notebook 前须确认其不改码。写操作、exec、Notebook 超时或中断后，先查远端状态再决定是否重试；只读查询可有限重试。
5. **非交互参数与写操作确认**：
   - 有确认提示的命令仅在用户授权具体目标后加 `--yes`；`service host log-search` 及仅传 `SERVICE_ID` 的 `pod-event` / `log-stdout` 必加 `--no-input`，日志检索的 `--type` 按[主机类型](references/services.md#业务日志检索service-host-log-search)选择；统一日志下载遇到分布式（`dps-train`）作业时，用户未指定具体角色默认加 `--all`，指定角色时传 `--role-job-id`；不使用无子命令的 `ml history`。
   - **提交写操作前**必须核对环境、账号、业务和目标 ID（与确认目标不一致时停止）；**`product` 环境写操作须先复述环境、目标和参数并获得明确确认，笼统授权不算**（日志下载和执行实例首次归档直接使用当前业务，含 `product` 均免环境确认。遇到归档失败，先报告原因并询问是否重新下载该作业的全部日志；仅在用户明确确认该作业后执行一次 `--retry`）。

## Windows 下定位 ml.exe

首次调用前按顺序查找，找到可用文件即停止查找。

1. 用 `Get-Command ml.exe -CommandType Application` 获取 PATH 中的程序路径。
2. 若未找到，读取注册表 `HKCU:\Software\WiseRec\CLIGo` 的 `Path` 值。它是 MSI 实际安装目录，在其下查找 `ml.exe`。
3. 若登记缺失或文件不存在，检查默认路径 `%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`。

三处均未找到时停止操作，提示用户检查 MSI 安装或提供便携包中 `ml.exe` 的路径。当前会话后续命令复用已确认的绝对路径，文中的 `ml` 均指该程序。见 [PowerShell 查找示例](references/session.md#定位-cli)。

## 上下文检查与登录（高频最短闭环）

1. **一步预检**：先执行 `ml context --agent`（查看当前环境、业务与登录状态），并与用户指定的环境、租户/团队比对。
   - **普通只读查询**：若 `当前环境`、`当前业务` 均已绑定、**与用户指定目标一致（或用户未指定）**且 `登录状态` 为 `有效`，**直接执行业务查询**，无需再跑 `ml auth status`；若与用户指定目标不同，先按第 2/4 步切换（核对当前租户/团队名称用 `ml business show --agent`）。
   - **写操作 / 长任务 / 跨租户（`-A`）前**：补执行 `ml auth status --agent`，确认 `status=valid`、`profile` 一致、`businessId` 有效及剩余有效期/权限角色。
2. **未绑定或需切换环境**（DeepSeek Harness 会话隔离模式下新会话默认 `未绑定`，绝不回退全局配置；**同一环境的登录凭据跨会话共享**）：
   - 已知精确英文 `环境标识` 直接 `ml env use NAME --agent`；未指定或给的是中文名/简称时先执行 `ml env list --agent` 查候选：**仅当列表中无其他包含同核心词的相似环境（仅 1 条相关候选）时**直接用其 `环境标识` 切换；**只要存在多个包含该词的相似环境（即便其中 1 条完全同名，如“镜像环境”与“mlops镜像环境”“乌兰镜像环境”），禁止自动切换或登录，先按序号列出所有候选（环境名、环境标识、管理台类型、状态）待用户确认后再切**（匹配细则见 [session.md](references/session.md)）。
   - `ml env use NAME --agent` 会直接返回该环境的 `loginStatus`、`businessId` 与 `tenant`：若 `loginStatus` 为 `有效`，**直接复用已有登录态，不要执行 `ml login`**（除非用户明确要求重新登录或切换账号）；若 `businessId` 已有有效值（非空且非 `未绑定`/`未获取`）且符合用户目标（或用户未指定），**直接使用该 `businessId` 继续任务，不要要求用户重新绑定租户**；仅当 `businessId` 为 `未绑定`/`未获取` 或与目标不符时，才进入第 4 步绑定业务。
3. **仅当未登录或已过期时才执行登录**：
   - 确认已绑定目标环境且 `loginStatus` / `登录状态` 为 `未登录` 或 `已过期`（或用户明确要求重登/换号）时，运行 `ml login --agent`（**务必为执行工具预留至少 10 分钟 / 600 秒超时**，等待用户在 Edge 完成 SSO 或验证码；不靠跑业务命令触发登录）。
   - 登录返回 JSON 若 `businessId` 有效（非空且非 `未获取`）且符合用户目标，直接继续任务；若为 `未获取` 或与目标不符，进入第 4 步绑定业务。
4. **未绑定或需切换业务**：当 `当前业务` 为 `未绑定`、`businessId` 为 `未获取` 或与用户指定目标不同时，运行 `ml business list --agent`，按用户选择执行 `ml business TENANT_ID --agent` 或 `ml business use --tenant TENANT_ID --team TEAM_ID --agent`。

## 调用铁律

- **默认统一 `--agent`**：除下方 Trial 与持续训练执行详情的显示规则外，查询与业务命令**默认加 `--agent`** 获取紧凑 JSON（**严禁与 `-o`/`--output` 同传**，否则退出码 2）。列表顶层 `fields` 说明字段含义、单位和适用的枚举映射。回复用户时优先使用记录中的后端展示字段（如 `taskStateCn`），缺失时用 `fields` 映射，再回退到原码。调用命令时按命令参数规则传值。仅在明确需要原始全量字段或未截断长描述时，才去掉 `--agent` 改用 `-o json`。宿主设 `ML_AGENT=1` 时可省略 `--agent`。
- **禁止无故前置帮助查询**：直接按下方速查卡片与 [commands.md](references/commands.md) 的签名调用，**不要先跑 `--help`（或 `-h`）或 `ml tree`**。若返回退出码 2 且 stderr 含 `[用法]`/`[选项]`（确认非 `jupyter` 的 `status=LOST`），直接按提示修正，勿将 `LOST` 当作参数错重跑。
- `[错误]` 及其正文写入 stderr。支持配色的终端将整条错误显示为红色，重定向或设置 `NO_COLOR` 时显示纯文本。
- **分页查询**：`--page` 从 1 开始，`--page-size` 按速查表对应命令的范围取值。需要下一页时递增 `--page`。
- **按名称查询与跨租户兜底（必须严格按顺序）**：
  1. **必须首选精确查**：对 `train` / `model` / `algorithm` / `dataset` / `service` / `feature-task` / `data-task` 的列表，只要用户给出名称（不含英文逗号），**首次查询必须加 `--exact`**（即 `--name NAME --exact --agent`），**禁止跳过 `--exact` 直接模糊查**。
     `--exact` 按完整名称匹配。算法仓、数据集和服务也可使用各自的名称别名搭配 `--exact`。查服务时，`--exact` 作用于服务名称。
  2. **当前租户查不到 → 超管自动 `-A` 兜底**：若上述查询返回 0 条（或不支持 `--exact` 但支持 `-A` 的列表在当前租户查不到），先核对账号角色（未知时查 `ml auth status --agent` 的 `role`）；**若为超级管理员或超级管理员只读，直接加 `-A` 跨租户查询**（支持精确查的先 `-A --name NAME --exact --agent`）。命中其他租户资源时，回复中明确标出其 `businessId`（后续对其做单租户详情或写操作前须先核对/切换业务）。
  3. **仍为 0 条再回退模糊查**：去掉 `--exact` 查当前租户 `--name NAME --agent`（超管仍无结果可再 `-A --name NAME --agent`）。
- **回复规范**：写明环境、业务、目标 ID、实际命令与可观察结果，时间统一北京时间 `YYYY-MM-DD HH:mm:ss`。

## 高频命令直达卡片

常规只读查询与登录切环境可直接执行，无需先翻参考文档：

```powershell
# 上下文、登录与切换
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
ml service host list SERVICE_ID --page 1 --page-size 10 --agent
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
