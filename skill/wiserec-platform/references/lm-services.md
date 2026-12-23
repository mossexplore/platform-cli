# 大模型服务概览、监控、Group、Pod 与部署视图

大模型服务通常指部署 DeepSeek、Qwen 等开源大模型形成的推理服务。用户只说“服务”或“Qwen 服务”时，按[普通服务](services.md)查询。明确说“Qwen 大模型服务”时按模型名称查，明确说“服务名为 Qwen 的大模型服务”时按服务名称查。不要在两个模块之间复用 ID。

## 查询结果展示

服务列表、服务概览、部署、Group 和 Pod 视图均遵循[通用列表展示规则](lists.md)。即使用户只说“查看部署情况”或“找出异常 Pod”，最终查询返回记录时也要按 `columns` 和 `display` 展示完整 Markdown 表格。只问数量、指定字段或格式时按通用规则处理。

- “看看服务概览”对应 `ml lm-service detail`，按角色逐行展示，只有一条配置也用表格，不加分页信息。
- “查看这个分组下的全部 Pod”只展示最终 Pod 表格。按名称定位分组的中间查询无需展示。`--all-pages` 合并后展示全部记录并注明总条数。按部署查询同理。

## 服务列表

在目标环境登录并选择业务。WiseRec 和 WiseMLOps 使用相同命令，实际可用范围以环境授权为准。只读查询，无需位置参数。默认当前业务，未命中不自动切换模块或跨租户。仅当用户明确要求全部租户且未限定业务时，按[跨租户预检](../SKILL.md#查询范围与名称定位)核对超级管理员或超级管理员（只读）权限后加 `-A`。

```powershell
# 查询指定服务名称，核对返回的 lmsName，不传 --exact
ml lm-service list --name SERVICE_NAME --agent

# 查询指定模型的在线推理服务
ml lm-service list --model-name MODEL_NAME --inference-type online --agent

# 完成跨租户预检后按归属者和类型查询
ml lm-service list -A --owner OWNER --service-type custom --agent
```

可组合使用 `--service-version` 和以下筛选项，参数也接受对应中文名称。

- `--service-type` 支持 separate（PD 分离部署）、fusion（融合部署）、individual（多角色部署）、custom（自定义部署）、predict（推荐大模型部署）、predict_separate（推荐大模型分离部署）。
- `--infra-type` 支持 nuwa（云原生）、container（云化）。
- `--inference-type` 支持 online（在线推理）、offline（离线推理）。

默认第 1 页，每页 10 条，最多 200 条。只问总数时，保留查询范围和筛选条件，用 `--page-size 1 --agent` 查询，读取顶层 `total`（对应接口 `result.count`，表示符合条件的全部服务数，含 0）。`returnedCount` 仅表示当页实际返回条数。缺少 `total` 时说明总数未知，不用当页条数推算。

按[列表展示规则](lists.md)使用 columns 和 display，保留 lmsId 与 businessId。服务和 Pod 状态共用 0（正常）、1（异常）、2（未发布）、3（已卸载）、4（不存在）。角色实例数和角色 Pod 数分别按返回顺序用 / 分隔。核对具体角色时读取 roleInstanceNumInfo 和 rolePodNumInfo 的原始键值。需要表格以外的完整记录时改用 `-o json`，去掉 `--agent`。

## 服务概览

WiseRec 和 WiseMLOps 均支持。登录并选择服务所属业务，使用当前业务的 `lmsId`。概览与 Group 视图均只读，均不传 `-A`。已知 ID 时可直接查询。

```powershell
# 查询模型、角色、每个 Group 的实例数及每个实例的 Pod 数
ml lm-service detail LMS_ID --agent

# 获取完整详情
ml lm-service detail LMS_ID -o json
```

一次返回全部角色配置，保留同名模型的不同角色。以 `returnedCount` 统计配置条数，顶层 `trafficAccessPoint` 指示流量接入角色（如有）。角色的 `modelVersion` 与服务版本 `lmsVersion` 分开使用。实际运行数量查服务列表或 Pod 视图。

## Group 视图

WiseRec 和 WiseMLOps 均支持。登录并选择服务所属业务。若已知 `lmsType=fusion`，告知用户融合部署不支持 Group 视图，引导查看 Pod 视图。仅在部署方式允许时推荐部署视图。仅有 ID 时直接查，不能从空列表推断部署类型。

```powershell
# 只查分组总数，读取 total
ml lm-service group list LMS_ID --page-size 1 --agent

# 按页检查分组状态
ml lm-service group list LMS_ID --page 1 --page-size 200 --agent
```

默认第 1 页，每页 10 条，最多 200 条。Group 列表非空时，在分页信息后提示可查看指定 Group 下的全部 Pod。优先按 `display.status` 展示分组状态。`Updating` 为更新中，`Ready` 为正常，`Terminating` 为停止中，`Unknown`、空值、缺失和未识别值为未知。不要将所有非 Ready 状态都判为异常。查指定状态的全部分组时按[列表规则](lists.md)逐页查询，在本地筛选。保留分组、服务和大模型集群 ID。需要完整嵌套记录时改用 `-o json`，去掉 `--agent`。

## 模型网关监控

WiseRec 和 WiseMLOps 均支持。登录并选择服务所属业务，需要 `lm-service metrics` 权限，仅查当前业务。已知服务名称和版本时直接查询。否则先从列表核对 `lmsName` 和 `lmsVersion`，不要传模型名称或服务 ID。省略版本默认 `1.0.0`，多版本时先明确目标。

```powershell
# 查询最近 24 小时的原始采样点
ml lm-service metrics LMS_NAME LMS_VERSION --agent

# 用户要求生成并打开报告时保留历史
ml lm-service metrics LMS_NAME LMS_VERSION --keep-history
```

从 `result.data` 读取 12 项指标。仅汇总不重叠时段的请求数，整体成功率用成功数之和除以请求总数之和。无请求时单独说明。不要平均各点 P99 或把最大 QPS 当作每秒 Token 数。`-o table` 按北京时间展示，`-o json` 保留完整响应，两者均与 `--agent` 互斥。

默认生成 HTML 并尝试打开。与普通服务共用报告目录，默认目录 HTML 达 10 个时非交互调用报错，交互清理会在两次确认后删除两类历史报告。不得代为确认删除。目录不可用时回退到当前目录且跳过清理。

## Pod 与部署视图

仅说“服务的 Pod”时按普通服务查主机。明确查询大模型或上下文已定位到大模型服务时，使用其 `lmsId`。跨租户命中须先按[业务选择与恢复](session.md#业务选择与恢复)核对或切换业务。以下命令仅查当前业务，均不传 `-A`。

- 已从用户或大模型服务列表确认 `infraType=nuwa` 时，直接答复“该大模型服务采用云原生部署方式，当前暂不支持查询部署视图，请等待后续开放。”跳过 `ml lm-service deployment list` 和依赖该视图的 YAML 查询与保存。多个服务逐个判断。Pod 视图仍可查询，Group 视图按 `lmsType` 判断。
- 仅有 `lmsId` 且部署方式未知时，直接查部署视图，不额外查询或遍历服务列表。首页为空且总数为 0 时，说明未查到部署记录，并提醒云原生暂不支持部署视图。不能据此推断部署方式或断定没有运行实例。后续页为空时只说明分页情况，查询失败时保留错误码和脱敏后的描述。
- 运行状态、IP、主机、角色、实例和 Group 归属查 Pod。仅 Pod 视图支持 `--status`，接受上述状态码、中文名称或“全部”。`--cluster-name` 是底层集群名称，Pod IP 可带端口。
- 站点、区域、镜像、推理框架、Group 数和实例配比查部署列表。Group 数依次为正常、现有、预期。核对角色用 `roleInstanceRatio`。框架信息不可用时不要猜测。
- 部署列表按 `columns` 展示 10 列。在实例数配比和创建时间之间保留“部署 YAML”列，优先取 `display.hasYaml`。`hasYaml` 为 true 时加粗显示 **可查看**，为 false 时显示 `-`。仅确认配置是否存在时直接使用列表结果，无需另查 [YAML 正文](#部署-yaml)。
- 部署列表非空时，在分页信息后提示可查看指定部署下的全部 Pod。当页任一记录有 YAML 时合并提示，例如“**提示** 可继续查看部署 YAML 或指定部署下的全部 Pod。”没有 YAML 时只提示 Pod。不要自动执行后续查询。
- 两个列表默认第 1 页，每页 10 条，最多 200 条。指定部署或分组 ID 查询 Pod 时默认每页 200 条。只问总数时保留筛选，加 `--page-size 1 --agent`，按服务列表的总数规则回答。

```powershell
# 查询指定集群的异常 Pod
ml lm-service pod list LMS_ID --cluster-name CLUSTER_NAME --status 1 --agent

# 按实例名称与 Pod IP 查询
ml lm-service pod list LMS_ID --instance-name INSTANCE_NAME --pod-ip POD_IP --agent

# 查看部署及配置可用性，已知云原生时跳过
ml lm-service deployment list LMS_ID --agent

# 查询指定部署的全部异常 Pod
ml lm-service pod list LMS_ID --lms-cluster-id LMS_CLUSTER_ID --status 异常 --all-pages --agent

# 查询指定 Group 的全部 Pod
ml lm-service pod list LMS_ID --lms-group-id LMS_GROUP_ID --all-pages --agent

# 统计指定 Group 的 Pod 数量
ml lm-service pod list LMS_ID --lms-group-id LMS_GROUP_ID --page-size 1 --agent
```

已知服务和关联 ID 时直接查询。只有名称时从部署或 Group 列表跨页精确匹配 `lmsClusterName` 或 `lmsGroupName`，唯一命中才使用 `lmsClusterId` 或 `lmsGroupId`，多个候选请用户选择，未命中不猜测。两个 ID 参数互斥，禁止用 `cceClusterId` 替代大模型集群 ID。融合部署无 Group 视图。人工查看 ID 可给部署或 Group 列表加 `--show-id`，仅影响表格。

用户要求全部 Pod 时加 `--all-pages`，可按服务、部署或 Group 查询，保留原有筛选条件，去掉 `--page` 和 `--page-size`。结果为 unpaged，`total` 和 `returnedCount` 表示合并条数。若总数变化、重复或分页不完整，重新查询或告知用户，不能据此断言全部 Pod 的状态。

## Pod 业务日志检索

大模型服务查业务日志文件、关键词、最近若干行或匹配上下文时用 `log-search`。查容器标准输出、重启次数时用 `log-stdout`。普通服务沿用 [service host log-search](services.md#业务日志检索service-host-log-search)。

1. 核对当前业务与 `lmsId`。从 Pod 列表读取 `lmsPodName` 和 `cceClusterName`，同时传给 `--pod` 和 `--cluster-name`。按角色定位时核对 `lmsPodRole`。不需要查询容器。
2. `--type` 支持 run（运行，默认）、interface（接口）、metrics（指标）、engine（引擎）、ascend（Ascend）、mslite（MSLite）、alarm（告警）。仅列文件用 `--list`，不传正文选项。已知完整远端文件名可直接传 `--file`，命令会自行校验。不要猜测文件名或额外预查。
3. 默认从末尾检索 200 行。`-n` 指定行数，`--search-order head` 从开头查。关键词用 `-k` 重复传入，保留含空格和逗号的原词。`--grep-line` 默认 0，`--grep-scope` 支持 A（后）、B（前）、C（前后，默认）。
4. 使用 `--no-input --agent`。遇到 `POD_AMBIGUOUS`、`LOG_FILE_AMBIGUOUS` 或 `LOG_FILE_NOT_FOUND` 时根据候选核对目标，有歧义时请用户选择。文件列表用 `items[].fileName`，正文用 `content`。结合服务、Pod、集群和文件名说明来源，摘取必要内容并脱敏。

```powershell
# 列出指定 Pod 的运行日志文件
ml lm-service pod log-search LMS_ID --pod POD_NAME --cluster-name CLUSTER_NAME --list --no-input --agent

# 检索引擎日志并保留上下文
ml lm-service pod log-search LMS_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type engine --file LOG_FILE -k ERROR --grep-line 5 --no-input --agent
```

## Pod 标准输出日志

明确查询大模型服务或上下文已定位到大模型服务时，使用当前业务的 `lmsId` 和 `lmsPodName`。普通服务沿用 [service host log-stdout](services.md)。查异常 Pod 先用 `ml lm-service pod list LMS_ID --status 1 --agent`。按角色查询时核对 `lmsPodRole`（如 prompt、decoder、vit、balancer）。多个候选请用户选择。

```powershell
# 查询指定 Pod 的默认容器日志
ml lm-service pod log-stdout LMS_ID --pod POD_NAME --agent

# 只查询可用容器
ml lm-service pod log-stdout LMS_ID --pod POD_NAME --list-containers --agent

# 查询指定容器
ml lm-service pod log-stdout LMS_ID --pod POD_NAME -c CONTAINER_NAME --agent
```

日志命令会先查询当前 Pod 的容器，无需提前列出容器。默认优先使用 `appcontainer`，缺少默认容器时自动使用唯一候选。显式容器名称区分大小写，不从其他 Pod 推断。仅列容器时按 `items[].name` 和 `isDefault` 回答，不传 `-c`。

Agent 不等待输入。遇到 `POD_AMBIGUOUS` 时可用 Pod 列表翻页核对，遇到 `CONTAINER_AMBIGUOUS` 或 `CONTAINER_NOT_FOUND` 时按 `error.candidates` 确认目标。结合 `containerName`、`containerStates` 中的重启次数与状态和 `data.content` 分析问题。日志可能含内部地址、凭据及业务数据，按需摘取并脱敏。

## 部署 YAML

查询实际部署配置使用本节命令。查询模板定义、引用数量或风险项见[部署 YAML 模板](yaml.md)，仅 WiseMLOps 超级管理台可用。

已知云原生时按[部署视图规则](#pod-与部署视图)说明限制，不调用以下命令。其他情况下，列表优先用 `--agent` 读取 `hasYaml` 和 `lmsClusterId`。仅在用户要求查看、分析或保存配置时取完整 YAML。部署列表的 `-o json` 包含完整配置，避免无关读取。可用 `--lms-cluster-name` 匹配完整大模型集群名称，不能与 `--lms-cluster-id` 同传。多条匹配时请用户选择，再传大模型集群 ID，不能用底层 `cceClusterId` 替代。Agent 不交互。配置可能含敏感信息，回答时仅摘取必要字段并脱敏。

```powershell
# 查看指定部署
ml lm-service deployment yaml LMS_ID --lms-cluster-id LMS_CLUSTER_ID --agent

# 按用户指定的本地路径保存，父目录须存在，已有文件不覆盖，仅返回保存结果
ml lm-service deployment yaml LMS_ID --lms-cluster-id LMS_CLUSTER_ID --file FILE_PATH --agent
```
