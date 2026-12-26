# 训练任务、样本任务、算法仓与训练看板

查看模型导出后的训练产物与发布状态，见[模型发布](output.md)。

以下查询与操作默认使用 `--agent`（不与 `-o json` 同传），无需预先执行 `--help`。离线实验、Trial 与持续训练见[模型构建](model-build.md)。

**高频最短链路**：
- **查任务并下日志**：`ml train list --name NAME --exact --agent` → `ml train logs download TASK_ID --directory DIR --agent`。用户已给作业 ID 时同时传入。
- **训练看板**：`project list` → `project namespace list PROJECT_ID` → `project experiment list PROJECT_ID NAMESPACE_ID` → `experiment metrics EXPERIMENT_ID`

## 训练任务

列表按 `columns` 展示。状态和时长优先取行内 `display`，查询执行记录时使用原始任务 ID。

| 用户目标 | 查询方式 |
| --- | --- |
| 按名称定位 | 先用 `train list --name NAME --exact` 取得 `taskId`。已有完整任务 ID 时跳过此步 |
| 正在运行或排队的作业 | 查执行实例 `train instance list TASK_ID`，`runningTime` 以分钟计 |
| 已执行作业或历史日志 | 查执行记录 `train history list TASK_ID`，用对应的 `jobId` 查日志 |
| 笼统问当前状态 | 先查执行实例，无实例时再查历史记录。任务不存在时核对当前业务和任务 ID |

WiseRec 和 MLOps 均支持这三种列表，默认第 1 页、每页 10 条，最多 200 条。

**任务列表**（`train list`）

- 可按 `--task-id`、`--job-id` 或重复的 `--status` 筛选。省略状态时查全部。
- 状态仅接受 `WAIT_FOR_QUOTA_QUEUE`（等待配额中）、`QUEUE`（排队中）、`INIT`（初始状态）、`RUNNING`（执行中）。返回的 `items[].jobStatus` 是原码，释义见 `fields.jobStatus`。
- `--sort-field` 可选 `taskName`、`updateUser`、`updateTime`、`latestRunTime`、`fileSize`、`createUser`。`--sort-order` 可选 `ascend` 或 `descend`。省略的排序项由服务端决定。

**执行实例与历史记录**

- 周期任务默认按 `periodDate`，非周期按 `createTime`。实例默认升序，历史记录默认降序。
- 历史记录默认 `--latest-flag true`，仅查最新实例。包含历史实例时用 `--latest-flag all`。
- 历史记录的 `--status` 可重复，仅接受 `COMPLETED`、`FAILED`、`TIMEOUT`、`CANCELED`，省略查全部。**输出中的 `LACK_RESOURCE` 不可用于筛选。**
- 历史记录可按 `fileSize`、`checkTime`、`statusTime` 或对应任务的默认时间字段排序，方向为 `ascend` 或 `descend`。
- `ml train detail TASK_ID --agent` 从 `taskInfo.baseInfo.trainMode` 读取原码，按 `fields.trainMode` 解读。表格中的训练模式显示为单机CPU（`singleNodeCpu`）、单机单卡（`singleNodeSingleGpu`）、单机多卡（`singleNodeMultiGpu`）、多机CPU（`multiNodeMultiCpu`）或多机多卡（`multiNodeMultiGpu`）。未知值原样显示，空值显示 `-`。

```powershell
ml train list --name NAME --exact --agent
ml train list --status RUNNING --status QUEUE --sort-field updateTime --sort-order descend --agent
ml train list --job-id JOB_ID --agent
ml train detail TASK_ID --agent
ml train dependency up TASK_ID --agent
ml train dependency down TASK_ID --agent
ml train instance list TASK_ID --agent
ml train history list TASK_ID --agent
ml train history list TASK_ID --sort-field fileSize --sort-order ascend --status COMPLETED --status FAILED --agent
ml train logs download TASK_ID JOB_ID --directory 'D:\logs' --agent
ml train logs download TASK_ID JOB_ID --role-job-id ROLE_JOB_ID --type plog --directory 'D:\logs' --agent
```

### 训练任务依赖查询

- 沿用当前业务。缺少训练任务 ID 时用 `ml train list` 定位。`up` 取上游依赖目标，`down` 取依赖当前任务的下游任务。CLI 按当前任务 ID 核对关系。
- 只读首页，每页请求 1000 条。`returnedCount` 是本页匹配条数，`total` 是接口总数。
- 关联任务取 `depTaskId`、`depTaskName` 和 `depTaskClass`。任务类型、依赖和错误处理保留原值，展示文案见 `fields`。需要其他原始字段时用 `-o json`。

### 在线查看训练任务执行记录日志

在 WiseRec 或 MLOps 登录并选择业务。用户要查看或分析历史日志时，从 `ml train history list TASK_ID --latest-flag all --agent` 的 `items[].jobId` 取目标作业 ID。已有作业 ID 时直接查询。

```powershell
ml train history logs show JOB_ID --agent
ml train history logs show JOB_ID --page 1 --page-size 1000 --agent
```

- 命令只读，不触发归档，不保存文件。多个 Pod 时按第一个 Pod 的统计分页。任务详情查询失败时报告 `code` 和 `des`，不自动改为下载。
- 默认查看最后一页，`--page-size` 默认 5000，可设为 1 至 5000 行。`--page` 从 1 开始。共 7543 行时默认读取第 5001 至 7543 行。翻页时保持每页行数一致。
- `--agent` 返回 `totalLineNum`、`fileSize`（字节）、`pageIndex`、`totalPages`、行范围和 `logs` 数组。空日志时 `logs` 为 `[]`。需要完整统计及查询响应时改用 `-o json`。

### 训练日志统一下载

WiseRec 和 MLOps 均须登录并选择业务，保存目录须已存在。省略作业 ID 时，优先选最新执行实例，其次选最新历史记录，选定后锁定作业。

**角色选择**。核对任务列表的 `taskType` 和实例或历史记录的 `jobType`。

| 作业及请求 | 传参 |
| --- | --- |
| 非 `dps-train` | 不传 `--all` 或 `--role-job-id` |
| `dps-train` 未指定角色 | 默认加 `--all` 下载全部角色 |
| `dps-train` 指定角色 | 从 `roleJobInfo` 取完整 `roleJobId`，可重复传 `--role-job-id`，不加 `--all`。同类角色有多个候选时请用户选择 |

**归档和等待**

- 历史普通日志和 plog 各只查一轮。执行实例首次请求归档，由 CLI 每 30 秒复查未完成的目标，默认等待 120 秒，最后再检查一次。
- 只调用一次，等待 CLI 结束。工具超时须覆盖等待、接口查询和文件传输。可用 `--poll-interval`、`--wait-timeout` 调整，或用 `--no-wait` 只查一轮。禁止自行循环重跑。
- `--agent` 在 stdout 返回单个 JSON。stderr 含角色、进度及错误。成功只汇总路径及各目标状态，不展示进度或签名链接。CLI 报错按主 Skill 展示脱敏原文。

| 返回状态 | 处理 |
| --- | --- |
| `succeeded` | 全部保存，报告路径 |
| `not_ready` | 历史日志本轮暂不可用 |
| `archiving` / `wait_timeout` | 仍在归档 / 等待到期仍未完成。说明已保存和仍在归档的角色 |
| `partial` / `failed` | 检查各目标及失败阶段，报告已保存路径。只有确认归档失败后才进入下方流程 |

**归档失败**。报告作业 ID 和原因，询问是否重新下载该作业的全部普通日志。仅在用户针对该作业明确同意后执行一次 `ml train logs download TASK_ID JOB_ID --retry --directory DIR --agent`，是否重新归档由服务端决定。

- `--retry` 限运行中作业的普通日志，须显式传 `JOB_ID`，不能与 `--role-job-id` 同用。禁止自动重跑、逐角色重试或复用上次确认。
- 旧入口仍支持原参数。脚本显式调用 `instance logs download` 时使用 `--select`；旧 `history logs download` 的普通日志未就绪时会提交手动归档。新流程使用统一入口。

### 写操作与配置
- `ml train start TASK_ID --agent` 返回 `jobId` 仅表示已受理，之后用 `history list` 确认状态。
- `cancel` / `delete` / `clone` 经用户授权后可加 `--yes` 跳过普通提示。受控操作仍须用户本人确认，批量取消先核对完整实例清单，部分完成后不得整批重试。`cancel` 无运行实例时退出 `1`，有部分失败须核对逐项结果。
- `ml train config update TASK_ID --customize-config VALUE --agent` **无内置确认**直接生效，按原样传字符串（含双引号见 [session.md](session.md)），更新后用 `config export`（父目录须已存在）核对；禁止传入改码程序。

## 样本任务

执行周期按返回顺序逐行列出周期和状态，保留周期原值。

```powershell
ml sample-task list --source legacy --name NAME --type feature_preprocess_offline --status stopped --agent
ml sample-task list --source new --name NAME --type FEATURE_ASSEMBLE --agent
ml sample-task period list TASK_ID --start-time '2026-10-01 00:00:00' --end-time '2026-10-21 23:59:59' --state COMPLETED --state FAILED --agent
ml sample-task execution list TASK_ID --include-history --agent
```

- **分页**：新旧样本任务列表每页最多 50 条，执行周期最多 100 条，执行记录最多 200 条。
- **旧版**（默认 `--source legacy`）默认仅查 `feature_preprocess_realtime`、`feature_preprocess_offline`、`feature_assemble`、`label_assemble`。传 `--type` 替换此范围。
- 仅旧版支持 `--status all|stopped|started`。输出的 `START`、`STOP` 分别对应 `started`、`stopped`。任务类型映射全量输出。
- **新版**（`--source new`）默认不限类型，支持 `--sort desc`。仅映射本页命中的已知类型，优先展示 `taskSubCategoryCn`、`taskStateCn`。
- **`--type` 枚举**（可重复）：
  - 旧版：`feature_preprocess_realtime`、`feature_preprocess_offline`、`feature_assemble`、`label_assemble`、`feature_monitor`、`new_feature_assemble`、`spark_jar`
  - 新版组装与同步用 `FEATURE_ASSEMBLE`、`LABEL_ASSEMBLE`、`FEATURE_SYNC`、`OFFLINE_FEATURE_SYNC`。
  - 新版导入、预处理与监控用 `FEATURE_IMPORT_OFFLINE`、`FEATURE_IMPORT_REALTIME`、`FEATURE_PREPROCESS_OFFLINE`、`FEATURE_QUALITY_MONITOR`。
  - 新版反馈、标签计算与样本生成用 `OFFLINE_FEEDBACK`、`REAL_TIME_FEEDBACK`、`REALTIME_LABEL_CALC`、`SAMPLE_GENERATION_OFFLINE`、`SAMPLE_GENERATION_REALTIME`。

**周期与执行记录**。新旧版共用，无需 `--source`。

- `execution list` 默认每页 10 条，加 `--include-history` 包含历史实例。
- `period list` 默认每页 20 条，起止时间为北京时间。`--state` 可重复指定，取值如下。

| 阶段 | 状态 |
| --- | --- |
| 初始化与等待 | `INIT`、`QUEUE`、`APPLY_FOR_RESOURCE`、`WAIT_FOR_QUOTA_QUEUE` |
| 运行与结束 | `RUNNING`、`COMPLETED`、`FAILED`、`CANCELED`、`FORCE_STOP` |
| 资源不足或超时 | `LACK_RESOURCE`、`TIMEOUT`、`QUEUE_TIMEOUT`、`QUOTA_WAIT_TIMEOUT` |

## 算法仓

算法仓查询、下载与克隆仅支持 WiseRec。当前管理台为 MLOps 时，说明平台限制，不调用算法仓命令。登录并选择业务后，从 `algorithm list` 获取算法仓 ID。每页最多 100 条，仅列表支持 `-A`。

```powershell
ml algorithm list --name NAME --exact --agent
ml algorithm download ALGORITHM_ID --file 'D:\download\algo.zip' --agent
ml algorithm clone ALGORITHM_ID --name NEW_NAME --version VERSION --yes --agent
```

- `download` 父目录须已存在且不覆盖同名文件，不泄露签名链接。
- `clone` 会创建算法仓，授权后可加 `--yes` 跳过普通提示，仍需遵守环境要求的人工确认。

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
