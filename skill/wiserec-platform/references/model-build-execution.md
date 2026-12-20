# Trial 与持续训练的执行记录和节点日志

仅支持 WiseRec 当前业务。先按[模型构建](model-build.md)确定对象。每个示例只执行对应对象的命令。即使 Trial 已转换，查询原 Trial 仍用 `exp trial exec`。查转换后的运行情况才使用 `ct exec`。

## 按意图选择查询方式

| 用户意图或说法 | 执行方式 |
| --- | --- |
| 查看执行详情、打开链路图 | 用[对应对象的详情命令](#展示与分析)加 `--agent=false` 打开 HTML。仅明确要求 Mermaid 时使用 `--mermaid` |
| 分析执行链路、看看各节点状态 | 用 `--agent` 读取执行详情，按节点状态和依赖关系总结 |
| 查看某任务日志、打印某节点日志 | 按 [节点定位规则](#节点定位与日志查询) 匹配 `taskName`，只查该节点 |
| 分析节点日志、这个任务为什么报错 | 先查目标节点，按证据追查相关上游 |
| 分析链路日志、为什么失败了 | 检查所有异常分支，结合上下游日志定位根因 |
| 为什么卡住、一直等待 | 已选定执行时沿用该记录，否则先查等待、初始化或运行中的记录。检查依赖、排队、资源和运行进展 |
| 查看所有节点日志 | 逐节点查日志并记录覆盖范围，区分所有节点与每个节点的全部页 |

## ID 对照

| 参数 | 字段来源 | 用途 |
| --- | --- | --- |
| `PROJECT_ID` | 离线实验的 `projectId` | 查询 Trial 列表 |
| `TRIAL_ID` | Trial 列表首列「Trial ID（experimentId）」 | Trial 执行列表或最新详情，不能传 `--name` |
| `EXPERIMENT_ID` | 持续训练列表的 `experimentId` | 持续训练执行列表或最新详情 |
| `JOB_ID` | 执行列表的 `items[].experimentJobId` 或详情的 `experimentJobId` | 指定详情、日志第一个参数 |
| `NODE_JOB_ID` | 同一执行详情的 `nodes[i].jobId` | 日志第二个参数 |
| 拓扑节点 ID | `nodes[i].id` | 解析依赖边，不用作日志参数 |
| 任务 ID | `nodes[i].taskId` | 识别任务，不用作日志参数 |

## 选择执行记录

已确定 `experimentJobId` 时复用同一次详情，刷新也按指定 ID 查。仅在用户要求改查最新执行时重新选择。用户只给对象 ID 又未说明要查哪次时，先看上下文，无法确定时询问最新、历史周期或执行记录 ID。

| 用户请求 | 查询方法 |
| --- | --- |
| 最新执行详情 | `detail latest` 按开始周期降序，仅从 RUNNING、COMPLETED、FAILED、CANCELED 中取第一条。没有符合条件的记录时说明范围 |
| 最近一次失败 | `list --status FAILED --sort-field createTime --sort-order desc`，核对时间和周期后取执行 ID。用户问“最新执行为什么失败”时先核对最新执行是否真的失败 |
| 当前等待、初始化 | 分别用 `list --status WAIT`、`list --status INIT`，两者都不在 latest 范围内 |
| 正在运行 | `list --status RUNNING`。笼统说“卡住”时同时检查等待、初始化和运行中的候选 |
| 最近创建 | `list --sort-field createTime --sort-order desc`，不要将开始周期当作创建时间 |
| 指定历史周期 | 分页匹配 `startPeriod`、`endPeriod`。同周期多次执行时按时间、状态或 ID 消歧，仍有多个候选时请用户选择，不自动改查最新 |

普通浏览只查默认页。仅统计 Trial 或持续训练的执行记录时，保留执行目标和状态筛选，用 `--page-size 1 --agent` 读取 `total`。“全部状态”表示不按状态筛选，不要求遍历所有页。执行列表默认查询全部状态，`--status` 可重复指定 INIT、RUNNING、WAIT、COMPLETED、FAILED、CANCELED。节点的其他状态码不能直接用于筛选。排序字段支持 `startPeriod`、`endPeriod`、`createTime`、`statusTime`，方向支持 `asc` 或 `desc`，默认沿用平台排序。默认第 1 页、每页 10 条，最多 100 条。JobId 列最少占 36 格，按当页最长 ID 扩宽。`--agent` 保留原始枚举码和毫秒时间戳，展示时优先取 `display` 中的状态和北京时间，枚举说明见 `fields`。列表的 `-o json` 返回完整响应。

### Trial 查询示例

```powershell
ml model-build exp trial exec list TRIAL_ID --agent
ml model-build exp trial exec list TRIAL_ID --status FAILED --sort-field createTime --sort-order desc --agent
ml model-build exp trial exec list TRIAL_ID --status WAIT --status INIT --status RUNNING --agent
ml model-build exp trial exec detail latest TRIAL_ID --agent
ml model-build exp trial exec detail JOB_ID --agent
```

最新详情需要 Trial 执行列表和详情权限。

### 持续训练查询示例

```powershell
ml model-build ct exec list EXPERIMENT_ID --agent
ml model-build ct exec list EXPERIMENT_ID --status FAILED --sort-field createTime --sort-order desc --agent
ml model-build ct exec list EXPERIMENT_ID --status WAIT --status INIT --status RUNNING --agent
ml model-build ct exec detail latest EXPERIMENT_ID --agent
ml model-build ct exec detail JOB_ID --agent
ml model-build ct exec list --name "TRAIN_NAME" --agent
ml model-build ct exec detail latest --name "TRAIN_NAME" --agent
```

持续训练 ID 与完整名称二选一。若按名称只返回 `items` 和 `fields` 候选，先核对持续训练 ID，不能把候选当作执行详情。

## 展示与分析

用户要打开链路图或查看详情时，按对象选择一条命令。`--agent=false` 可覆盖宿主的 `ML_AGENT=1`。

```powershell
ml model-build exp trial exec detail JOB_ID --agent=false
ml model-build exp trial exec detail latest TRIAL_ID --agent=false
ml model-build ct exec detail JOB_ID --agent=false
ml model-build ct exec detail latest EXPERIMENT_ID --agent=false
```

默认生成并打开 HTML，Windows 优先保存到 `D:\tmp\cli_continuous_jobs`，目录不可用或非 Windows 环境回退当前目录。用户指定目录时加 `--output-dir DIR`。仅明确要求 Mermaid 时使用 `--mermaid`，原样展示代码块和归属提示。`--output-dir`、`--mermaid` 和启用的 `--agent` 三者互斥。

查状态、耗时、日志或分析原因时用上方 `--agent` 详情命令，不自动打开报告。详情包含 `nodes`、`edges`、`stages` 和模型输出 `outputs`。边的 `source`、`target` 对应节点 ID，按 `fields.taskStatus` 和 `fields.edgeType` 解释节点状态与主备分支。

HTML 仅展示有节点的模块。点击节点查看任务、周期、状态和作业 ID。模型输出通过虚线关联右侧发布和服务状态卡片，可点击卡片查看详情。未确认归属的输出仍可能展示，不能据此推断连接。Mermaid 在任务名下显示任务类型、周期和状态。

## 执行时间口径

使用对应对象的指定或最新结构化详情。先核对执行记录 ID。整体状态取 `execution.status`，用 `fields["execution.status"]` 解释枚举。节点状态取 `nodes[i].taskStatus`。即使部分节点成功，也不能据此判定流水线成功。没有执行记录时 `execution` 为 null。

回答任务运行问题时优先使用 `execution.beginTime` 和 `execution.endTime`（毫秒时间戳，转换为北京时间），以及 `execution.elapsedTime`（毫秒，转换为可读时长）。它们对应 HTML 报告执行状态模块的第二行。

HTML 链路节点右上角的耗时只计算该节点的执行区间，点击节点也可在详情中查看。缺少有效时间时不显示。不能把链路总耗时当成某个节点的耗时。

- **实际执行**。同一次执行中，执行开始时间取所有任务最早的有效 `task[].beginTime`，执行结束时间取所有任务最晚的有效 `task[].statusTime`，执行耗时为后者减前者。并行任务耗时不能相加。尚在运行时，已结束节点的时间不能代表整条链路最终结束。
- **链路创建**。`execution.createTime` 和 `execution.statusTime` 分别表示用户创建流水线的开始和结束时间。它们与任务级的时间含义不同。不要用两者之差回答任务跑了多久，也不要把创建后到执行前的间隔计入执行耗时。
- **数据缺失**。执行时间查询不可用时，对应字段为 null。没有同次执行的可靠数据时，明确说明“当前结果未提供实际执行时间”。结束早于开始时耗时为 null，耗时为 0 则表示有效的零时长。`--mermaid` 不查询耗时。不要用执行记录列表的 `createTime`、`statusTime` 或调度周期补算。HTML 中的 `-` 表示数据缺失或无法计算，不等于耗时为零或执行失败。

例如，周一创建链路，周三 10:00 开始执行，10:12 执行结束。用户问“跑了多久”时回答“12 分钟”，不计入之前的两天。

## 节点定位与日志查询

需要对应对象的执行详情和训练任务日志权限。先固定一次执行，再按用户指定的节点查找。多节点或故障分析见[链路诊断](model-build-diagnosis.md)。

1. 在这次执行的 `nodes[].taskName` 中先精确匹配。精确匹配唯一时直接使用，即使另有名称包含该词。仅当精确匹配为零时尝试包含匹配，唯一命中时告知完整名称后继续。
2. 任一步出现多个匹配时列出候选序号、完整任务名、模块、状态和节点 ID，等用户选择，不默认取第一项。无匹配时列出可用任务名。不要调用 `ml train list` 跨链路找节点。
3. 从同一个节点取 `nodes[i].jobId`。缺失、null 或空白时告知“无日志”，跳过该节点。不要用节点 ID（`id`）或任务 ID（`taskId`）替代作业 ID。同一个作业 ID 对应多个节点时报告歧义，当前命令无法用节点 ID 消歧。
4. 取详情顶层的 `experimentJobId` 作为 `JOB_ID`，取匹配节点的 `nodes[i].jobId` 作为 `NODE_JOB_ID`。不要混用不同执行的 ID。

例如“查看这个 Trial 最新执行中模型训练的日志”。先取详情，按上面的规则匹配“模型训练”，将返回的两个 ID 代入第二条命令。

```powershell
ml model-build exp trial exec detail latest TRIAL_ID --agent
ml model-build exp trial exec logs show JOB_ID NODE_JOB_ID --agent
```

若用户指定的是持续训练的某次执行，使用该执行的 ID。

```powershell
ml model-build ct exec detail JOB_ID --agent
ml model-build ct exec logs show JOB_ID NODE_JOB_ID --agent
```

日落任务和 `experiment_task` 由 CLI 复用训练日志，按第一个 Pod 统计，默认最后一页，页码从 1 开始，每页默认且最多 5000 行。读取日志统计、查询行范围和 `logs[].log`。遇到 `supported=false` 时转述 `message`，停止查询该节点，多节点分析继续其他节点。该命令只读，不生成报告、不归档或下载。可传 `--page N --page-size N`。直接查看遵循用户分页要求，诊断初查每页 500 行。
