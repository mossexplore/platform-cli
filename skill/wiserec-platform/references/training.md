# 训练任务、样本任务、算法仓、离线实验与训练看板

以下查询与操作默认使用 `--agent`（不与 `-o json` 同传），无需预先执行 `--help`。查看 Trial 或持续训练执行详情或链路图时，按下文的 HTML 默认规则调用。

**高频最短链路**：
- **查任务并下日志**：`ml train list --name NAME --exact --agent` → `ml train logs download TASK_ID --directory DIR --agent`。用户已给作业 ID 时同时传入。
- **训练看板**：`project list` → `project namespace list PROJECT_ID` → `project experiment list PROJECT_ID NAMESPACE_ID` → `experiment metrics EXPERIMENT_ID`

## 训练任务

- **概念区分**：**执行实例（`train instance`）**代表当前**正在运行/排队中**的作业；**执行记录（`train history`）**代表**历史已执行过**（完成/失败/取消/超时等）的作业。查运行中状态/日志用 `instance`，查历史结果/日志用 `history`；用户笼统问“当前状态”时先查 `instance list`，无运行中实例再查 `history list`。
- `train detail -o table` 的七个区块按顺序编号。支持配色的终端以粗体亮青色显示标题，纯文本输出也保留编号。
- 已有完整任务 ID 时，直接调用 `ml train instance list TASK_ID --agent` 或 `ml train history list TASK_ID --agent`，无需先翻页查找任务。提示未找到任务时，核对当前业务和任务 ID。
- WiseRec 和 MLOps 均支持。`train list`、`train instance list` 和 `train history list` 默认查询第 1 页，每页 10 条，`--page-size` 可设为 1–200。
- `train list` 可按 `--task-id`、`--job-id` 或可重复的 `--status` 筛选。状态只接受 `WAIT_FOR_QUOTA_QUEUE`（等待配额中）、`QUEUE`（排队中）、`INIT`（初始状态）、`RUNNING`（执行中），省略时查全部。`--sort-field` 可选 `taskName`、`updateUser`、`updateTime`、`latestRunTime`、`fileSize`、`createUser`。`--sort-order` 可选 `ascend`、`descend`。省略任一排序选项时，请求中不发送对应字段，由服务端决定。表格的「状态」列沿用持续训练链路节点的中文和颜色，`--agent` 的 `items[].jobStatus` 保留状态原码，`fields.jobStatus` 提供中文映射。
- **默认排序与筛选**：周期任务默认按 `periodDate` 排序，非周期任务默认按 `createTime` 排序；`instance list` 默认升序（`ascend`），`history list` 默认降序（`descend`）且 `--latest-flag` 默认 `true`（仅最新实例，查全部历史实例时传 `--latest-flag all`）。`history list` 支持可重复 `--status`（`COMPLETED`/`FAILED`/`TIMEOUT`/`CANCELED`，不传查全部；输出可含 `LACK_RESOURCE`，该值不能用于筛选）、`--sort-field`（`fileSize`/`checkTime`/`statusTime`，非周期另支持 `createTime`，周期用 `periodDate` 替代）和 `--sort-order`（`ascend`/`descend`）。

```powershell
ml train list --name NAME --exact --agent
ml train list --status RUNNING --status QUEUE --sort-field updateTime --sort-order descend --agent
ml train list --job-id JOB_ID --agent
ml train detail TASK_ID --agent
ml train dependency up TASK_ID --agent
ml train dependency down TASK_ID --agent
ml train instance list TASK_ID --page 1 --page-size 20 --agent
ml train history list TASK_ID --page 1 --page-size 20 --agent
ml train history list TASK_ID --sort-field fileSize --sort-order ascend --status COMPLETED --status FAILED --agent
ml train logs download TASK_ID JOB_ID --directory 'D:\logs' --agent
ml train logs download TASK_ID JOB_ID --role-job-id ROLE_JOB_ID --type plog --directory 'D:\logs' --agent
```

### 训练任务依赖查询

- 先登录当前环境并选择业务，通过 `ml train list` 查询训练任务 ID。`up` 查询上游依赖，`down` 查询下游任务。每次只读查询首页，按每页 1000 条请求。CLI 按当前任务 ID 核对关系，上游取依赖目标，下游取依赖当前任务的一方。
- `--agent` 通过 `returnedCount` 和 `total` 分别报告当页匹配条数和接口总数。`depTaskId`、`depTaskName` 和 `depTaskClass` 是实际关联任务的信息。任务类型和依赖相关枚举保留原值，`fields` 提供对应的表格文案。表格依赖类型按 `0` 至 `3` 依次显示普通依赖、全周期依赖、T-N依赖、T+N依赖，错误处理显示“不忽略错误”或“忽略错误”。表格中的任务 ID 和子数据域 ID 单行完整显示。需要响应中的其他字段时使用 `-o json`。

### 在线查看训练任务执行记录日志

在 WiseRec 或 MLOps 登录并选择业务。用户要查看或分析历史日志时，从 `ml train history list TASK_ID --latest-flag all --agent` 的 `items[].jobId` 取目标作业 ID。已有作业 ID 时直接查询。

```powershell
ml train history logs show JOB_ID --agent
ml train history logs show JOB_ID --page 1 --page-size 1000 --agent
```

- 命令只读，不触发归档，不保存文件。多个 Pod 时按第一个 Pod 的统计分页。任务详情查询失败时报告 `code` 和 `des`，不自动改为下载。
- 默认查看最后一页，`--page-size` 默认 5000，可设为 1 至 5000 行。`--page` 从 1 开始。共 7543 行时默认读取第 5001 至 7543 行。翻页时保持每页行数一致。
- `--agent` 返回 `totalLineNum`、`fileSize`（字节）、`pageIndex`、`totalPages`、行范围和 `logs` 数组。空日志时 `logs` 为 `[]`。需要完整统计及查询响应时改用 `-o json`。默认文本先用表格展示总行数、文件大小、页码及总页数、查询起止行，再原样打印首条日志正文。总行数为 0 时，起止行显示为 `-`。

### 训练日志统一下载

- WiseRec 和 MLOps 均需先登录并选择业务。保存目录须已存在。省略作业 ID 时优先选最新执行实例，其次选最新历史记录，选定后锁定作业。下载前先核对任务/作业类型（`train list` 的 `taskType`、`train instance list` / `train history list` 的 `jobType`）：类型为 `dps-train`（分布式多角色）时，**用户未指定具体角色默认直接加 `--all` 下载全部角色**；用户明确指定具体角色（如 `worker`/`server` 或 `roleJobId`）时再传可重复的 `--role-job-id`（优先从 `history list` 或 `instance list` 返回的 `roleJobInfo` 取 `roleJobId`）。非 `dps-train`（单机）不传 `--all` 或 `--role-job-id`。
- `--agent` 的标准输出是单个 JSON 结果，标准错误展示作业、角色、下载结果表和进度。选择多个候选角色时，从角色表读取完整的 roleJobId，再按用户选择传参。
- 历史普通日志和 plog 各只查一轮，直接报告结果。执行实例由 CLI 默认每 30 秒复查仍在归档的目标，等待上限 120 秒，到期做最后一次检查。每次复查开始时，stderr 单独打印复查次数、已等待秒数和本轮目标。Agent 调用一次命令并等待其结束，不使用 `Start-Sleep` 或循环重跑。工具超时需覆盖等待、接口查询和文件传输。可用 `--poll-interval`、`--wait-timeout` 调整，或用 `--no-wait` 只查一轮。
- 执行实例首次请求作业归档，`archiving` 表示仍在处理中，此时向用户报告状态。归档失败时报告作业 ID 和失败原因，询问是否重新下载**该作业的全部日志**。仅在用户针对整个作业明确同意后执行一次 `ml train logs download TASK_ID JOB_ID --retry --directory DIR --agent`，由服务端决定是否重新归档。禁止自动重跑、逐角色重试或在重试失败后沿用上次确认。
- `succeeded` 表示已保存全部文件；`not_ready` 表示单轮检查后历史日志暂不可用，`wait_timeout` 表示执行实例到期仍在归档，报告已保存和仍在归档的角色即可。遇到 `partial` 或 `failed` 时检查逐项结果及错误阶段，报告已保存路径，不展示签名链接。
- 旧入口仍支持原参数。脚本显式调用 `instance logs download` 时使用 `--select`；旧 `history logs download` 的普通日志未就绪时会提交手动归档。新流程使用统一入口。

### 写操作与配置
- `ml train start TASK_ID --agent` 返回 `jobId` 仅表示已受理，之后用 `history list` 确认状态。
- `cancel` / `delete` / `clone` 经用户授权后加 `--yes`；`cancel` 无运行实例时退出 `1`，有部分失败须核对逐项结果。
- `ml train config update TASK_ID --customize-config VALUE --agent` **无内置确认**直接生效，按原样传字符串（含双引号见 [session.md](session.md)），更新后用 `config export`（父目录须已存在）核对；禁止传入改码程序。

## 样本任务

```powershell
ml sample-task list --source legacy --name NAME --type feature_preprocess_offline --status stopped --agent
ml sample-task list --source new --name NAME --type FEATURE_ASSEMBLE --page 1 --page-size 20 --agent
ml sample-task period list TASK_ID --start-time '2026-10-01 00:00:00' --end-time '2026-10-21 23:59:59' --state COMPLETED --state FAILED --agent
ml sample-task execution list TASK_ID --include-history --page 1 --page-size 20 --agent
```

- **分页**：新旧样本任务列表每页最多 50 条，执行周期最多 100 条，执行记录最多 200 条。
- **来源差异**：默认 `--source legacy`（旧版默认仅查 `feature_preprocess_realtime`/`feature_preprocess_offline`/`feature_assemble`/`label_assemble` 4 类，传 `--type` 会替换默认范围）；`--source new` 不限类型。`--status all|stopped|started` 仅旧版支持；`--sort desc` 仅新版支持，勿跨来源混传。旧版 `taskStatus` 的 `START`、`STOP` 分别对应 `--status started`、`--status stopped`。旧版任务类型映射全量输出，新版只列本页命中的已知类型。新版展示优先使用 `taskSubCategoryCn`、`taskStateCn`。
- **`--type` 枚举**（可重复）：
  - 旧版：`feature_preprocess_realtime`、`feature_preprocess_offline`、`feature_assemble`、`label_assemble`、`feature_monitor`、`new_feature_assemble`、`spark_jar`
  - 新版：`FEATURE_ASSEMBLE`、`LABEL_ASSEMBLE`、`FEATURE_SYNC`、`FEATURE_IMPORT_OFFLINE`、`FEATURE_IMPORT_REALTIME`、`OFFLINE_FEATURE_SYNC`、`FEATURE_PREPROCESS_OFFLINE`、`FEATURE_QUALITY_MONITOR`、`OFFLINE_FEEDBACK`、`REAL_TIME_FEEDBACK`、`REALTIME_LABEL_CALC`、`SAMPLE_GENERATION_OFFLINE`、`SAMPLE_GENERATION_REALTIME`
- **周期与执行记录**（新旧共用，无需 `--source`）：`period list` 默认每页 20 条，起止时间为北京时间，`--state` 可重复，可选：`INIT`、`CANCELED`、`QUEUE`、`APPLY_FOR_RESOURCE`、`WAIT_FOR_QUOTA_QUEUE`、`RUNNING`、`COMPLETED`、`FAILED`、`LACK_RESOURCE`、`TIMEOUT`、`QUEUE_TIMEOUT`、`QUOTA_WAIT_TIMEOUT`、`FORCE_STOP`。可用值也见 `--help`；`execution list` 默认每页 10 条，`--include-history` 包含历史实例。

## 算法仓

仅 WiseRec 支持。`algorithm list` 每页最多 100 条。

```powershell
ml algorithm list --name NAME --exact --agent
ml algorithm download ALGORITHM_ID --file 'D:\download\algo.zip' --agent
ml algorithm clone ALGORITHM_ID --name NEW_NAME --version VERSION --yes --agent
```

- `download` 父目录须已存在且不覆盖同名文件，不泄露签名链接；`clone` 授权后加 `--yes`。

## 离线实验

仅支持 WiseRec。登录并选择业务，从离线实验列表取 `projectId` 作为 `PROJECT_ID`。Trial 列表只读，仅查询当前业务，默认第 1 页、每页 10 条，最多 100 条。用 `--agent` 的 `fields` 解释类型和状态码。`hasContinuousTraining` 为 true 时，将 `associateContinuousTrainName` 作为 `TRAIN_NAME` 查询持续训练并核对完整名称。为 false 时跳过关联查询。

```powershell
ml model-build exp list --name NAME --agent
ml model-build exp trial list PROJECT_ID --page 1 --page-size 10 --agent
ml model-build ct list --name TRAIN_NAME --agent
ml model-build exp clone PROJECT_ID --name NEW_NAME --dry-run --agent
ml model-build exp clone PROJECT_ID --name NEW_NAME --yes --agent
```

`model-build exp list` 每页最多 100 条。离线实验和 Trial 列表的表格页脚显示页码、每页条数和总条数。仅显示页码和本页条数时，总数未知，不能用本页条数代替。克隆先 `--dry-run` 核对，用户授权后再 `--yes` 提交。

### Trial 执行记录与日志

用 Trial 列表首列「Trial ID（experimentId）」的值作为 `TRIAL_ID`。无需转持续训练，不支持 `--name`。执行记录的状态筛选、排序和分页与下方持续训练相同。JobId 列最少占 36 格，按当页最长 ID 扩宽，方便完整复制。用列表中的 `experimentJobId` 查询指定执行。最新详情需要 Trial 执行列表和详情权限，按开始周期降序取执行中、执行完成、执行失败或执行取消的第一条。

```bash
ml model-build exp trial exec list TRIAL_ID --status FAILED --sort-field createTime --sort-order desc --agent
ml model-build exp trial exec detail JOB_ID --agent=false
ml model-build exp trial exec detail latest TRIAL_ID --agent
ml model-build exp trial exec logs show JOB_ID NODE_JOB_ID --page-size 500 --agent
```

查看详情默认保存并打开 HTML，可用 `--output-dir DIR` 指定本地目录。仅要求 Mermaid 时用 `--mermaid`，诊断用 `--agent`，三者互斥。沿用下方执行时间口径和节点定位规则。日志需要 Trial 执行详情和训练日志权限，配对使用同一份详情的 `experimentJobId` 与 `nodes[i].jobId`，默认最后一页，每页 1 至 5000 行，默认 5000 行。

## 持续训练

```powershell
ml model-build ct list --name NAME --type streaming --page 1 --page-size 10 --agent
ml model-build ct exec list EXPERIMENT_ID --status FAILED --sort-field createTime --sort-order desc --agent
ml model-build ct exec detail JOB_ID --agent=false
ml model-build ct exec detail latest EXPERIMENT_ID --agent=false
ml model-build ct exec detail latest --name "持续训练名称" --agent=false
ml model-build ct exec logs show JOB_ID NODE_JOB_ID --agent
ml model-build ct exec logs show JOB_ID NODE_JOB_ID --page 1 --page-size 1000 --agent
```

仅在 WiseRec 查询当前业务。支持 `--creator`、`--updater` 和名称筛选，类型只接受 `batch`、`streaming`。默认第 1 页、每页 10 条，最多 100 条。结果在 `items`，类型代码和调度布尔值可按 `fields` 解释。流量类型 `EXPERIMENT` 为实验流量，`MAIN` 为主流量，空值表示接口未提供。`returnedCount` 是当页实际条数，接口总数和记录矛盾时省略 `total`。需要完整接口响应时用 `-o json`。

用 `ct list` 首列「持续训练ID（experimentId）」的值或完整名称 `--name NAME` 调用 `ct exec list`，两者二选一。按名称查询需要持续训练列表权限，重名时核对候选 ID。默认查询所有状态，`--status` 支持重复指定 `INIT`、`RUNNING`、`WAIT`、`COMPLETED`、`FAILED`、`CANCELED`。`--sort-field` 可选 `startPeriod`、`endPeriod`、`createTime`、`statusTime`，`--sort-order` 可选 `asc`、`desc`，默认沿用平台排序。分页参数与持续训练列表相同。表格首列按当页最长 JobId 扩宽，最少 36 格。`--agent` 保留毫秒时间戳和枚举原码，用 `fields` 解释。用 `items[].experimentJobId` 调用 `ct exec detail JOB_ID` 查看指定记录。列表只读，两种详情命令默认保存并打开 HTML。

`ct exec detail latest` 仅从执行中、执行完成、执行失败和执行取消的记录中按开始周期降序取第一条。用持续训练列表返回的 `experimentId` 或 `--name` 指定的完整持续训练名称查询最新执行详情，两者二选一。按名称查询需有持续训练列表查询权限。若找不到持续训练，命令报错并结束。若有多个同名候选，`--agent` 按持续训练列表格式返回 `items` 与 `fields`，请核对后改用候选 ID。查到执行链路时，`--agent` 返回执行 ID 及完整 `nodes`、`edges`、`stages`，以及接口原始模型输出记录 `outputs`。连线的 `source` 和 `target` 对应节点 ID，`fields` 提供依赖周期类型和任务状态的中文映射，Agent 可用 `fields.taskStatus` 解析 `nodes[].taskStatus` 原码。HTML 在普通节点底部展示 `period` 和 `taskStatus`。输出节点使用 `model-left` 和 `model-right`，指向输出节点的专用连线类型为 `model`。Switch 节点的连接点为 `switch-top`、`switch-bottom`、`switch-left` 和 `switch-right`，`fields.edgeType` 提供 `primary`（主）和 `standby`（备）的显示映射。默认调用会生成本地 HTML 并打开浏览器，自动选中最左侧模块中最上方的节点并显示详情。流程图只展示有节点的模块，模块按节点列数取宽，同列数的模块等宽，打开时按窗口宽度显示整排模块，节点内的任务名称完整显示，每行最多 40 个字符，曲线箭头标注依赖周期类型，标签横排显示，并自动避开节点。存在模型输出时，图右侧展示发布和服务状态，从「输出」节点用虚线箭头关联卡片。卡片中的长值会自动换行。点击单张卡片可查看完整信息，点击「输出」节点可查看它关联的所有卡片详情。无法确认关联的输出仍展示卡片。用户要查看执行详情或链路图时，默认使用该模式。代用户生成报告时省略 `--output-dir`，让 CLI 在 Windows 上优先保存到 `D:\tmp\cli_continuous_jobs`。该目录不可用或在其他系统上运行时，保存到当前目录。用户指定目录时用 `--output-dir DIR`。用 `--agent=false` 确保宿主默认的结构化输出设置不会影响 HTML 生成。

仅当用户明确要求 Mermaid 图时使用 `--mermaid`。将 CLI 输出的 Mermaid 代码块和归属提示原样展示。普通节点在任务名下方分三行显示方括号包裹的任务类型、最新周期和执行状态。`--mermaid` 与 `--agent`、`--output-dir` 互斥。若用户需要 Agent 分析结构化数据，则调用 `--agent`。

### 持续训练时间口径

运行 `ml model-build ct exec detail JOB_ID --agent` 或对应的 `latest` 命令。先核对执行记录 ID。整体状态取 `execution.status`，用 `fields["execution.status"]` 解释枚举。节点状态取 `nodes[i].taskStatus`。即使部分节点成功，也不能据此判定流水线成功。没有执行记录时 `execution` 为 null。

回答任务运行问题时优先使用 `execution.beginTime` 和 `execution.endTime`（毫秒时间戳，转换为北京时间），以及 `execution.elapsedTime`（毫秒，转换为可读时长）。它们对应 HTML 报告执行状态模块的第二行。

HTML 链路节点右上角的耗时只计算该节点的执行区间，点击节点也可在详情中查看。缺少有效时间时不显示。不能把链路总耗时当成某个节点的耗时。

- **实际执行**。同一次执行中，执行开始时间取所有任务最早的有效 `task[].beginTime`，执行结束时间取所有任务最晚的有效 `task[].statusTime`，执行耗时为后者减前者。并行任务耗时不能相加。尚在运行时，已结束节点的时间不能代表整条链路最终结束。
- **链路创建**。`execution.createTime` 和 `execution.statusTime` 分别表示用户创建流水线的开始和结束时间。它们与任务级的时间含义不同。不要用两者之差回答任务跑了多久，也不要把创建后到执行前的间隔计入执行耗时。
- **数据缺失**。执行时间查询不可用时，对应字段为 null。没有同次执行的可靠数据时，明确说明“当前结果未提供实际执行时间”。结束早于开始时耗时为 null，耗时为 0 则表示有效的零时长。`--mermaid` 不查询耗时。不要用执行记录列表的 `createTime`、`statusTime` 或调度周期补算。HTML 中的 `-` 表示数据缺失或无法计算，不等于耗时为零或执行失败。

例如，周一创建链路，周三 10:00 开始执行，10:12 执行结束。用户问“跑了多久”时回答“12 分钟”，不计入之前的两天。

### 持续训练节点定位与日志查询

仅支持 WiseRec。先登录并选择业务，需要执行详情和训练任务日志权限。查日志、分析链路时直接取结构化数据，不打开 HTML。涉及多节点或诊断时遵循[持续训练诊断](continuous-training-diagnosis.md)。

**确定执行记录**

- 已知执行记录 ID 或对话中已选定同一环境、业务下的记录，复用已有详情或运行 `ml model-build ct exec detail JOB_ID --agent`。用户指定新目标时重新定位。
- 要查最新执行，用 `ml model-build ct exec detail latest EXPERIMENT_ID --agent` 或 `ml model-build ct exec detail latest --name NAME --agent`，不从普通列表首条推断最新记录。若只返回同名候选，先让用户选定持续训练。没有执行记录时告知并停止。
- 指定历史周期时用 `ml model-build ct exec list EXPERIMENT_ID --page 1 --page-size 100 --agent`，也可用 `--name NAME` 替代持续训练 ID。按 `startPeriod`、`endPeriod` 核对，按需翻页。同周期有多次执行时结合用户给出的时间、状态或 ID 消歧。无法唯一定位时列出候选，不自动改查最新执行。
- 上下文无法确定执行范围时，只询问缺少的持续训练名称、ID 或执行记录。确定后固定 `experimentJobId`，后续刷新仍查该 ID。

**按任务名称选节点**

1. 在这次执行的 `nodes[].taskName` 中先精确匹配。精确匹配唯一时直接使用，即使另有名称包含该词。仅当精确匹配为零时尝试包含匹配，唯一命中时告知完整名称后继续。
2. 任一步出现多个匹配时列出候选序号、完整任务名、模块、状态和节点 ID，等用户选择，不默认取第一项。无匹配时列出可用任务名。不要调用 `ml train list` 跨链路找节点。
3. 从同一个节点取 `nodes[i].jobId`。缺失、null 或空白时告知“无日志”，跳过该节点。不要用节点 ID（`id`）或任务 ID（`taskId`）替代作业 ID。同一个作业 ID 对应多个节点时报告歧义，当前命令无法用节点 ID 消歧。
4. 执行 `ml model-build ct exec logs show JOB_ID NODE_JOB_ID --agent`。第一个参数是详情的 `experimentJobId`，第二个是目标节点的 `jobId`。例如“查看最新执行中模型训练的日志”，先取最新执行详情，按“模型训练”匹配任务名，再用上述两个 ID 查日志。

日落任务和 `experiment_task` 由 CLI 复用训练日志，按第一个 Pod 统计，默认最后一页，页码从 1 开始，每页默认且最多 5000 行。读取日志统计、查询行范围和 `logs[].log`。遇到 `supported=false` 时转述 `message`，停止查询该节点，多节点分析继续其他节点。该命令只读，不生成报告、不归档或下载。

## 训练看板（MTP Swanboard）

项目列表和实验特性列表的表格页脚显示分页信息。总数不可用时只显示页码和本页条数。项目空间列表不分页。

```powershell
ml mtp swanboard project list --agent
ml mtp swanboard project namespace list PROJECT_ID --agent
ml mtp swanboard project experiment list PROJECT_ID NAMESPACE_ID --agent
ml mtp swanboard experiment metrics EXPERIMENT_ID --tag loss --tag accuracy --agent
```

- `project list` 和 `experiment feature list` 每页最多 100 条。
- 项目 ID、空间 ID、实验 ID 不互换；`--team-id` 仅筛选不切业务。
- `metrics` 返回统计值而非完整时间序列（`--tag` 可重复）；`inspect` 会发多次请求且特性仅含首页，只需单项时直接调子命令。
- `inspect` 的表格按实验特性、实验环境、指标信息和实验配置四个区块编号。
