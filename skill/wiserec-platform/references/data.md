# 数据集、特征任务、特征集与质量监控

以下查询与操作默认使用 `--agent`（不与 `-o json` 同传）；仅在需要完整原始响应（如被截断的超长数据集描述）时改用 `-o json`。

**高频最短链路**：
- **数据集查文件/上传**：`ml dataset list --name NAME --exact --agent`（跨租户命中后先按记录的 `businessId` 核对或切换业务）→ `ml dataset files list DATASET_ID --dir / --agent` / `ml dataset files upload DATASET_ID LOCAL_FILE --dir / --agent`（返回 `accepted` 后用 `files list` 核验）
- **特征任务查日志**：`ml feature-task list --name NAME --exact --agent` → `ml feature-task execution list TASK_ID --agent`（取 `jobId`）→ `ml feature-task execution logs search JOB_ID --agent`
- **质量监控装配**：`ml quality wide-featureset list --agent`（取 `setId`）→ `feature-assemble list --set-id SET_ID --agent`（取 `definitionId`）→ `feature-assemble feature list --set-id SET_ID --definition-id DEFINITION_ID --agent`

## 数据任务

```powershell
ml data-task list --name NAME --exact --agent
ml data-task list --category spark_jar --sort-field latestRunTime --sort-order descend --agent
ml data-task detail TASK_ID --agent
ml data-task dependency up TASK_ID --agent
ml data-task dependency down TASK_ID --agent

# 仅在用户要求全租户列表时分步执行，确认目标、登录和超管或超管只读权限后才执行最后一条
ml context --agent
ml auth status --agent
ml data-task list -A --agent
```

- 登录并选定业务后查询。默认当前业务，第 1 页，每页 10 条，最大 200 条。使用 `-A` 前按[查询范围与名称定位](../SKILL.md#查询范围与名称定位)核对范围和权限，按 `items[].businessId` 区分业务。
- `--category` 仅传一个代码，可选 `data_export`、`data_import`、`spark_jar`、`py_spark`、`spark_sql`，省略查全部。`--create-user` 与 `--update-user` 按账号筛选。
- `--sort-field` 接受 `taskName`、`updateUser`、`updateTime`、`latestRunTime`、`createUser`、`createTime`。`--sort-order` 接受 `ascend`、`descend`。省略任一排序选项时，对应字段传 `null`，由服务端决定。
- Agent 分页结果的 `items` 保留 `category` 和 `taskStatus` 原码，`fields` 提供映射。时间按北京时间展示。需要接口原始响应时选 `-o json`。
- 用 `ml data-task detail TASK_ID --agent` 查询当前业务的任务详情。跨租户列表找到的任务需先切换到所属业务。结果的 `taskInfo` 是基本信息，`up` 是当前任务直接依赖的任务，`down` 是直接依赖当前任务的任务，两组记录的 `taskId` 均为关联任务 ID。空列表返回 `[]`，`fields` 提供枚举映射，`taskClass` 代码 `3` 对应「数据任务」。需要完整响应时用 `-o json`。
- 单查当前任务直接依赖的任务时用 `dependency up`，单查直接依赖当前任务的任务时用 `dependency down`。结果在 `items`，没有记录时为 `[]`。两条命令的 `-o json` 也只输出所选方向的 `items`。

## 数据集

数据集或文件查询的最终结果为列表时，按[列表展示规则](lists.md)和 `columns` 展示完整表格。若 `_truncated` 标记描述已截断，向用户说明，只有需要完整描述时才改查 `-o json`。

```powershell
ml dataset list --name DATASET_NAME --exact --agent
ml dataset detail DATASET_ID --agent
ml dataset related task DATASET_ID --agent
ml dataset related data-task DATASET_ID --page 1 --page-size 20 --agent
ml dataset files list DATASET_ID --dir / --agent
ml dataset files upload DATASET_ID 'D:\data\sample.csv' --dir / --agent
```

- `dataset list` 每页最多 200 条。
- WiseRec 和 MLOps 登录并选择业务后，用数据集的 `dataSetId` 只读查询关联任务。两条 `related` 命令都不支持 `-A`，跨租户命中时先切换到所属业务。默认 `--page 1 --page-size 10`，每页 1 至 200 条，按 `total` 判断是否需要翻页。
- 查关联任务及执行状态用 `related task`，按 `category` 和 `jobStatus` 解读任务类型和状态。查关联数据任务用 `related data-task`，无状态列，仅转换 `data_export`、`data_import`、`spark_jar`、`py_spark`、`spark_sql`。两者均展示任务 ID 和名称，使用各自的 `fields` 和 `display`，未知代码原样展示。
- **路径规则**：以 `/` 表示数据集根目录并用 `/` 分隔（与 Jupyter 路径无关），禁止 `\`、`.`、`..`。
- **目录与上传**：`files list --agent` 返回顶层 `currentDir`、`hasMore`、`fields`、`items`（含 `fullPath`）；`hasMore=true` 表示结果不完整且无目录分页参数。`files upload` 仅追加单文件（无 `--overwrite`），仅支持 `.txt`/`.csv`/`.zip`/`.tar`/`.gz`/`.json`（≤ 2,000,000,000 字节），文件名以字母/数字开头且仅含字母、数字、`_`、`-`、`.`；**网络超时默认 1800 秒**，工具超时须大于该值，失败/超时先 `files list` 核验再决定是否重试。

## 特征任务与执行日志

WiseRec 和 MLOps 均支持。特征任务列表和执行记录列表每页最多 200 条。

```powershell
ml feature-task list --name NAME --exact --category dpp-all --agent
ml feature-task detail TASK_ID --agent
ml feature-task execution list TASK_ID --include-history --agent
ml feature-task execution logs search JOB_ID --start-line 1 --end-line 2000 --keyword ERROR --scope C --scope-lines 10 --agent
```

- **`--category` 枚举**（默认 `dpp-all`）：`dpp-all`、`feature_preprocess_realtime`、`train_fi`、`data_sync`、`data-preproc`、`feature_generate`、`feature_evaluation`、`feature_improve`、`work_flow`、`feature-push`、`train_spark`、`train_fi_sync_hdfs`、`train_fi_data_monitor`、`generate_samples`（与 `sample-task list` 不同入口，勿混用参数）。
- 特征任务列表的 `fields.taskType` 说明本页命中的已知类型，`items[].taskType` 保留原码。执行记录列表的 `fields.status` 提供状态映射，`items[].status` 保留原码。
- 定位上游数据先查 `feature-task detail TASK_ID --agent`（详情可能仅含名称/引用，缺少 ID 时按名称在对应列表核对）。
- **日志搜索**：入参为执行记录的 `jobId`（非 `taskId`），默认行 1–2000；`--keyword` 可重复，`--scope A|B|C` 分别表示后/前/前后。`--agent` 返回 `{"logs":[...]}`（正文在 `logs[0].log`），日志可能含凭据，仅摘录所需内容。

## 特征集

```powershell
ml featureset wide list --name NAME --agent
ml featureset model list --name NAME --agent
ml featureset wide config SET_ID --agent
ml featureset wide export SET_ID --lang zh_cn --file 'D:\data\wide.csv' --agent
```

- 宽表（`wide`）与模型（`model`）特征集列表每页最多 200 条。
- 宽表（`wide`）与模型（`model`）特征集 ID 不互换，且与 `ml quality wide-featureset` 为不同入口。
- 从 `config` 的 JSON 结果中提取用户需要的配置项，不回显整个响应（`--agent` 在 `data` 中完整保留嵌套、空集合与 null，不加 `-o`）。
- `export` 支持 `--lang zh_cn|en_us`（默认 `zh_cn`），省略 `--file` 时保存到当前目录并自动命名，重名自动编号，按返回的实际路径读取导出文件。

## 质量监控报告

```powershell
ml quality feature list --name NAME --table-name TBL --feature-value-type DISCRETE --indicator-type VECTOR --agent
ml quality wide-featureset list --name SET_NAME --agent
ml quality wide-featureset feature-assemble list --set-id SET_ID --agent
ml quality wide-featureset feature-assemble feature list --set-id SET_ID --definition-id DEFINITION_ID --agent
```

- 只问特征质量记录总数时，用 `ml quality feature list --page-size 1 --agent`，保留用户指定的筛选条件，读取顶层 `total`。
- 分页列表默认每页 10 条、最大 100 条；`--feature-value-type` 与 `--indicator-type` 独立筛选，均接受 `连续/CONTINUOUS`、`离散/DISCRETE`、`有序/ORDINAL`、`分类/CATEGORICAL`、`序列/SEQUENCE`、`长序列/LONG_SEQUENCE`、`向量/VECTOR`（忽略大小写并去除首尾空白）。Agent 输出的 `fields` 包含类型映射，`latestCycleTime` 的小时分区值保留原类型。
- 装配查询分 `feature-assemble` 与 `label-assemble` 两个分组（不传 `--type`）。样本定义列表不分页（返回 `featureSetId`，若与请求不同先核对，后续显式传经确认的 `--set-id`）；装配特征列表必同时传 `--set-id` 与 `--definition-id`（不混用特征 ID）。
