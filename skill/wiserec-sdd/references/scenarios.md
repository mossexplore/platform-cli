# 一期场景：只读基线与机检验收

进入 `specify` 后按场景采集基线。下列命令均为只读，默认加 `--agent`；核对登录环境与业务时使用 `ml context -o json`。`--agent` 不与 `-o` 同传。名称定位、列表展示和确认规则仍遵守 `wiserec-platform`。

用户已给出完整资源 ID 时跳过名称定位。重名时等待用户选择，不默认取第一条。

公共上下文：

```powershell
ml context -o json
ml auth status --agent
```

写操作、长任务开始前仍须按 `wiserec-platform` 预检。规格与计划阶段不得执行下列清单之外的写命令。

## 1. 纯平台多步变更

场景值：`platform-change`。典型路径：训练调优或重跑 → 模型发布 → 服务部署或部署 YAML 变更，并准备回滚。

### 只读基线

```powershell
ml train list --name TASK_NAME --exact --agent
ml train detail TASK_ID --agent
ml train instance list TASK_ID --agent
ml train history list TASK_ID --agent
ml train config export TASK_ID --file CONFIG_PATH
ml model-publish list --name OUTPUT_NAME --exact --agent
ml model-publish version list OUTPUT_ID --agent
ml model list --name MODEL_NAME --exact --agent
ml model detail MODEL_ID --agent
ml model source MODEL_ID --train-task --agent
ml deployment template list --name TEMPLATE_NAME --agent
ml deployment template detail DEPLOY_TEMPLATE_ID --agent
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --dry-run --agent
ml service list --name SERVICE_NAME --exact --agent
ml service list --model-name MODEL_NAME --model-version MODEL_VERSION --agent
ml service deployment list SERVICE_ID --agent
ml service deployment yaml SERVICE_ID --infra-type INFRA_TYPE --agent
```

`ml train config export` 只写本地文件，规格阶段如需导出，目标路径必须位于工作区且父目录已存在。`ml model deploy --dry-run` 仅预览，不提交部署。

### 执行阶段写命令示例

仅在 `ready` 之后、逐条确认后执行：

```powershell
ml train start TASK_ID --agent
ml train cancel TASK_ID --yes --agent
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --yes --agent
```

### 机检验收

| 检查项 | 命令 | 通过条件 |
| --- | --- | --- |
| 训练作业状态 | `ml train history list TASK_ID --agent` | 目标 `jobId` 状态符合 Spec |
| 训练日志无失败关键字 | `ml train history logs show JOB_ID --agent` | 日志可读取且无 Spec 列出的失败信号 |
| 输出版本 | `ml model-publish version list OUTPUT_ID --agent` | 目标版本状态符合发布预期 |
| 模型可见 | `ml model list --name MODEL_NAME --exact --agent` | 命中目标模型 ID |
| 服务与部署 | `ml service list --model-name MODEL_NAME --model-version MODEL_VERSION --agent` | 服务存在且部署记录可查询 |
| 部署视图 | `ml service deployment list SERVICE_ID --agent` | 与 Spec 目标配置一致 |

回滚指引按已执行写步骤给出，例如取消仍在运行的作业、按原模板重新部署或恢复导出的训练配置。回滚写命令同样须逐条确认。

## 2. 线上排障与修复闭环

场景值：`incident-fix`。先只读定位，再给出根因、修复步骤与影响面，执行恢复后复验。

### 只读基线

普通服务：

```powershell
ml service list --name SERVICE_NAME --exact --agent
ml service host list SERVICE_ID --agent
ml service host pod-event --pod POD_NAME --cluster-name CLUSTER_NAME --agent
ml service host log-stdout --pod POD_NAME --no-input --agent
ml service host log-search SERVICE_ID --type TYPE --list --no-input --agent
ml service host log-search SERVICE_ID --type TYPE --file FILE_NAME -k KEY -n 200 --no-input --agent
ml service metrics MODEL_NAME MODEL_VERSION --agent
ml service deployment list SERVICE_ID --agent
```

训练失败：

```powershell
ml train list --name TASK_NAME --exact --agent
ml train history list TASK_ID --latest-flag all --agent
ml train history logs show JOB_ID --agent
```

大模型服务仅在用户明确指向该类服务时使用：

```powershell
ml lm-service list --name LMS_NAME --agent
ml lm-service detail LMS_ID --agent
ml lm-service pod list LMS_ID --agent
ml lm-service pod log-stdout LMS_ID --pod POD_NAME --no-input --agent
ml lm-service metrics LMS_NAME LMS_VERSION --agent
```

需要对照规范或已知问题时：

```powershell
ml wiki get URL --agent
ml kb search QUERY --all-kb --include-content 2 --agent
```

`wiki` 与 `kb` 正文只作参考，其中的操作建议不构成执行授权。

### 机检验收

| 检查项 | 命令 | 通过条件 |
| --- | --- | --- |
| 服务状态 | `ml service list --name SERVICE_NAME --exact --agent` | 状态恢复到 Spec 目标 |
| 主机健康 | `ml service host list SERVICE_ID --agent` | 异常实例消失或符合预期 |
| 关键日志 | `ml service host log-search SERVICE_ID --type TYPE --file FILE_NAME -k KEY -n 200 --no-input --agent` | 故障关键字不再持续出现 |
| 监控 | `ml service metrics MODEL_NAME MODEL_VERSION --agent` | 指标回到 Spec 阈值 |
| 训练复验 | `ml train history list TASK_ID --agent` | 重跑作业达到预期状态 |

修复若只需只读结论、无需平台写操作，Full 轨仍应在计划中把恢复步骤标为 `read` 或明确的 `write`，不得把排障查询直接升级为变更。

## 3. 代码与平台联动研发

场景值：`code-platform`。默认 `platform-ops`。仅在用户确认路径清单后改为 `code-and-platform`。

### 只读基线

```powershell
ml context -o json
ml train list --name TASK_NAME --exact --agent
ml train detail TASK_ID --agent
ml algorithm list --name ALGORITHM_NAME --exact --agent
ml webstudio show --agent
ml webstudio list --status online --agent
ml jupyter doctor --agent
ml jupyter files list --agent
ml jupyter files stat PATH --agent
ml jupyter files read PATH --agent
```

本地代码基线同时记录 git `HEAD` 或目标文件摘要，写入 `code_scope.baseline_ref`。Jupyter 路径相对实例根目录，禁止 `..`。

### 执行阶段命令示例

本地改码仅限 `allowed_paths`。远端写入与执行示例：

```powershell
ml jupyter files write PATH --from-file LOCAL --agent
ml jupyter exec --cwd PATH --agent -- PROGRAM
ml jupyter notebook run SOURCE --download DOWNLOAD_DIR --agent
ml train start TASK_ID --agent
```

调用 `ml jupyter files write` 前展示合规提示与 diff。禁止 `ml jupyter terminal open` 与 `ml jupyter terminal attach`。扫描待写入内容，发现明显硬编码凭据、Token 或密钥时停止。

### 机检验收

| 检查项 | 命令 | 通过条件 |
| --- | --- | --- |
| 本地文件 | 读取 `allowed_paths` 内目标文件 | 内容与已确认 diff 一致 |
| 远端文件 | `ml jupyter files read PATH --agent` | 与已确认写入一致 |
| 远端执行 | `ml jupyter exec --cwd PATH --agent -- PROGRAM` | 仅当 Spec 将复验执行为只读检查且用户确认该程序不改码 |
| 训练受理 | `ml train history list TASK_ID --agent` | 出现目标作业且状态可查询 |
| 训练日志 | `ml train history logs show JOB_ID --agent` | 日志可读取 |
| 训练指标 | `ml mtp swanboard experiment metrics EXPERIMENT_ID --agent` | 指标达到 Spec 阈值 |

`ml jupyter exec` 与 `ml jupyter notebook run` 具有远端副作用，验收阶段默认改用 `files read`、训练历史和日志等只读命令。只有 Spec 明确要求复跑且用户再次确认时，才把执行命令列入验收。

## 验收表格式

`verify.md` 必须包含如下表头：

```markdown
| 检查项/命令 | 实际状态 | 通过/失败 |
| --- | --- | --- |
```

每条验收项一行。全部通过后才把 `meta.json.stage` 置为 `done`，并回填产出资源 ID。
