# 服务与服务日志

以下查询与操作默认使用 `--agent`（不与 `-o json` 同传）；仅在需要原始完整字段（如 `nodeId`、`deployId`、`mockResponseRaw`）时去掉 `--agent` 改用 `-o json`。

**登录环境与服务环境**。直接查询服务，登录环境取顶层 `context.environment`。例如登录环境为 `mirror`，命中记录的 `env=production` 仅表示服务环境。只查服务时直接回答，继续查主机时在原登录环境使用该记录的 `serviceId`。禁止据此运行 `ml env list`、`ml env use`、`ml env connect` 或 `ml login`。监控环境歧义按原错误报告。

**高频最短链路**：
- **查服务与 Pod 诊断**：`ml service list --name NAME --exact --agent` → `ml service host list SERVICE_ID --agent`（取 `nodeName`、`clusterName`）→ `ml service host pod-event --pod POD_NAME --cluster-name CLUSTER_NAME --agent` / `ml service host log-stdout --pod POD_NAME --agent`
- **业务日志检索**：先 `--type TYPE --list --no-input --agent` 取文件名 → 再 `--type TYPE --file FILE_NAME -k KEY -n 200 --no-input --agent` 查正文

## 定位服务与主机

`service list` 和 `service host list` 每页最多 200 条。各列表按 `columns` 渲染。服务列表使用 `-A` 前按[查询范围与名称定位](../SKILL.md#查询范围与名称定位)核对范围和权限。跨租户时末列为业务编码，查主机前按记录的 `businessId` 核对或切换业务。部署列表可从 `display` 读取组合后的镜像、资源规格和框架文案。状态优先使用 `display.status`，缺少时保留 `status` 原值。

```powershell
ml service list --agent
ml service list --name SERVICE_NAME --exact --agent
ml service host list SERVICE_ID --agent
# 用户明确要求第 2 页、每页 50 条时使用
ml service host list SERVICE_ID --page 2 --page-size 50 --agent
ml service host list SERVICE_ID --status 异常 --cluster-name CLUSTER_NAME --agent
ml service host list SERVICE_ID --pod-ip POD_IP --agent
ml service deployment list SERVICE_ID --agent
```

- WiseRec 和 MLOps 均可分页查询 `host list`。`--page` 从 1 开始，默认 1；`--page-size` 为 1 到 200，默认 10。`--agent` 返回 `pagination: "paged"`，`returnedCount` 为本页返回条数，可根据 `pageIndex`、`pageSize` 和 `total` 判断是否还有下一页。`nodeName` 为 Pod 名称，`nodeHost` 为 Pod IP。
- `deployment list` 仅返回首页 10 条。
- `--pod-ip` 仅传 IP（不带端口），空值会报错。
- `--status` 接受状态代码或中文名称：`0` 正常、`1` 异常、`2` 未发布、`3` 已卸载、`4` 不存在。省略、传 `全部` 或传空字符串时查询全部状态。`--cluster-name` 输入完整集群名称，默认查询全部集群。筛选条件可一起使用。
- 表格状态显示中文，正常为绿、异常和不存在为红、未发布为黄、已卸载为蓝。空值或缺失显示 `-`，未知状态显示原值。`-o json` 保留 `health_status` 原值。`--agent` 省略空值，保留非空代码，其释义见 `fields.health_status`。

## 查看最近 24 小时的服务监控

```powershell
ml service metrics MODEL_NAME --agent
ml service metrics MODEL_NAME MODEL_VERSION -o json
```

- WiseRec 和 MLOps 均支持。先登录并选择业务，需要 `service metrics` 和 `service list` 的权限。监控接口只读，按模型名称和模型版本精确查询，省略版本时使用 `1.0.0`。同一模型和版本匹配多个监控环境时终止。
- `--agent` 以紧凑 JSON 输出完整接口响应，`-o json` 则使用缩进。全部采样点位于 `result.data`，保留接口返回的字段、顺序、时间、比例值和空值。需要逐点表格时用 `-o table`，时间按北京时间显示。
- 用户要求生成报告时，在 Windows 上执行 `ml service metrics MODEL_NAME [MODEL_VERSION] -o html`（也可省略 `-o html`）。报告优先写入 `D:\tmp\cli_service_metrics`。该目录不可用时，改存到执行命令的当前目录并跳过历史清理。生成后会自动打开浏览器。默认目录中 HTML 文件达到 10 个时，交互终端会列出全部本工具生成的历史报告，用户确认继续后再输入 `DELETE` 全部删除；非交互模式直接报错。用户希望保留历史时加 `--keep-history`，可直接生成新报告，也适用于非交互调用。
- HTML 页头显示服务名称、服务版本和查询起止时间，工具栏标注统计粒度。成功率纵轴可显示小数，其他数值图使用整数刻度。整万数缩写为「万」。数值图显示可见时间范围内的最大值和最小值，悬停可读采样值。

## 服务与主机 Mock 测试

```powershell
ml service mock SERVICE_ID --agent
ml service mock SERVICE_ID --request-sample-file '.\sample.json' --transmission-tag 1 --agent
ml service host mock SERVICE_ID --pod-ip POD_IP --agent
ml service host mock SERVICE_ID --pod-ip POD_IP --request-sample-file '.\sample.json' --transmission-tag 1 --agent
```

- **真实调用且无内置确认，环境另有确认要求时须等待用户批准**：无 `--dry-run` / `--yes`，执行前核对服务 ID、样例与用户意图；超时或断连不盲目重试。
- **参数规则**：不传 `--request-sample-file` 时自动读取服务文档样例；自定义报文只通过 `--request-sample-file` 传本地 UTF-8 JSON 文件（勿构造 `--request-file`）。`--transmission-tag` 默认 `0`，仅支持 `0|1`。`host mock` 仅需 `--pod-ip`（不带端口），无匹配或多台匹配时停止。
- **结果与退出码**：`--agent` 返回顶层 `nodeList`；当节点 `retCode` 为非零整数时，两个测试命令均在 stderr 输出“服务响应码异常”警告，仅有该警告时退出 `0`。两者在无节点、结果码缺失或非整数、报文无效时均退出 `1`。结合节点报文和 stderr 判断业务结果。

## Pod 事件与标准输出日志

```powershell
ml service host pod-event --pod POD_NAME --cluster-name CLUSTER_NAME --agent
ml service host pod-event SERVICE_ID --no-input --agent
ml service host log-stdout --pod POD_NAME --agent
ml service host log-stdout --pod POD_NAME -c filebeat --agent
ml service host log-stdout SERVICE_ID --no-input --agent
```

- **双模式寻址**：已知 `--pod`（`pod-event` 需配 `--cluster-name`）时可省 `SERVICE_ID`；仅传 `SERVICE_ID` 时仅单台主机自动选中，多台主机在非交互下须传 `--no-input` 并补齐参数。
- **`pod-event`**：返回无分页列表 JSON（`items` 含 `type`、`reason`、`message`、`lastTimestamp`、`count`）。
- **`log-stdout`**：`-c` / `--container` 默认 `appcontainer`，合法容器名动态取自返回中的 `containerStates`（顶层含 `containerStates` 与 `data`）。文本输出按「1. 容器状态」「2. 详细日志」展示。

## 业务日志检索（`service host log-search`）

非交互环境必加 `--no-input` 并显式指定 `--type`（该命令不支持 `-o json`，加 `--agent` 时 `--list` 返回文件列表 JSON，正文返回 `{"fileName":"...","content":"..."}`）：

```powershell
ml service host log-search SERVICE_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type interface_manager --list --no-input --agent
ml service host log-search SERVICE_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type interface --file FILE_NAME -k error -n 200 --no-input --agent
```

- `--pod` 与 `--cluster-name` 必须成对提供（CLI 按 Pod 名称和集群查找实例，读取匹配实例的 `infraType`）；未指定时仅唯一主机自动选中，多文件同理需补 `--file`。
- 交互式 CLI 用编号表格显示主机、日志类别和日志文件。文件选择和 `--list` 的文本表格都显示编号、文件名称、大小、修改时间。
- `--list` 与正文选项互斥；`-k` 可重复，`-n` 默认 `200`；高级选项：`--search-order tail|head`（默认 `tail`）、`--grep-scope A|B|C`、`--grep-line N`。
- **`--type` 类别**（无默认值，取决于主机 `infraType`）：
  - `algo`：`run`、`interface`、`interface_manager`、`gc`、`metrics`
  - `infer-python`：`run`、`interface`、`metrics`、`engine`、`ascend`、`mslite`、`alarm`
  - `rtc`：`rtc`、`run`、`interface`、`dcs`、`metrics`、`gc`、`interface_manager`、`interface_extend`、`engine`、`monitor`、`catalina`、`dmq`
- 日志可能含敏感信息，仅摘录任务所需片段。
