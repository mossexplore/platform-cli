# 模型网关排障

模型网关是用 Java 开发、部署在 Kubernetes（K8s）上的微服务，位于普通服务和大模型服务的上游。它负责对请求流量进行分类、流量控制和负载均衡，再将请求转发给下游服务。

## 查询范围

WiseRec 和 WiseMLOps 均支持。先依次运行 `ml context --agent`、`ml auth status --agent` 核对环境、业务和登录状态。仅超级管理员和超级管理员（只读）可查询，权限不足时停止。

`ml msg list` 默认查当前环境选中的租户。指定租户用 `--business-id BUSINESS_ID`，查询全部租户用 `-A`，两者互斥。无结果时不自动扩大范围。查询不会切换业务。状态接受正常（0）、异常（1）。默认第 1 页，每页 10 条，最多 200 条。

```powershell
ml msg list --agent
ml msg list --business-id BUSINESS_ID --name GATEWAY_NAME --agent
ml msg list -A --status 异常 --page 1 --page-size 50 --agent
```

## 主机视图

用网关 ID 查询，不能传服务 ID 或 Block ID。限定租户时，先用上面的列表命令核对网关归属。主机视图不接受 `--business-id`，加不加 `-A` 都只查指定网关，不切换业务。沿用上述角色检查和分页范围。

```powershell
ml msg host list GATEWAY_ID --agent
ml msg host list GATEWAY_ID --cluster-name CLUSTER_NAME --status 异常 --agent
ml msg host list GATEWAY_ID -A --host HOST_A --host HOST_B --page 2 --page-size 50 --agent
```

主机状态支持正常（0）、异常（1）、未发布（2）、已卸载（3）、不存在（4）。每个地址单独传一次 `--host`。按集群、Pod 名称和带端口的地址核对目标。主机总数按筛选结果统计，不能直接代替网关列表的服务实例数。`cpuUsage` 和 `memUsage` 为比例，`display` 中为百分比。比较主机创建、更新时间与故障时段，再结合网关日志验证。

## 主机日志检索

沿用网关角色和范围核对。确认网关 ID、Pod 和集群后，先用 `--list` 取文件清单，再按返回的完整文件名检索。只读取用户指定网关的日志。加不加 `-A` 都只查指定网关。使用网关 ID，不能用部署 ID 或普通服务 ID 代替。

文件清单和正文均使用主机列表返回的网关所属业务编码。出现 `BUSINESS_ID_REQUIRED` 或 `BUSINESS_ID_MISMATCH` 时，核对列表的 `result.businessId` 是否缺失或跨页不一致，不用切换登录业务。

```powershell
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type router --list --agent
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type router --file FILE_NAME -k TRACE_ID -n 50 --grep-line 3 --agent
```

Agent 不等待输入，必须传 `--type`。按问题选择 `run`（运行）、`interface`（接口）、`gc`（JVM 垃圾回收）、`router`（路由）、`service`（服务）、`switch`（切换）、`stat`（统计）或 `access`（访问）。多主机时成对传入 `--pod`、`--cluster-name`，多文件时显式传 `--file`。目标有歧义时先核对候选，不默认选择第一条。文件轮转后重新列清单。

`--list` 不与正文选项同用。`--file` 指远端文件，不保存到本地。正文默认从末尾读取 200 行，可用 `--search-order head` 从开头检索。关键词 `-k` 可重复。上下文行数默认 0，`--grep-scope` 支持 A（后）、B（前）、C（前后，默认）。尽量缩小行数并用请求标识定位，避免在关键词或回复中暴露凭据。无文件和文件无匹配内容应分别说明。

## 部署视图与配置

沿用上面的管理台、登录和角色检查。限定业务时先用网关列表核对归属。本节四个按网关 ID 查询的部署命令只查给定网关，`-A` 与默认范围相同，均不切换业务。只查第 1 页，最多 10 条，不传分页参数。首页未命中时应说明范围，不能断言网关没有其他部署。

先查摘要，按区域、站点和集群确定目标，再复制 `blockId`。`hasYaml` 表示 YAML 是否可查看，`envCount` 和 `hostMappingCount` 分别为环境变量和静态主机映射数量。查看实际 Pod 和资源使用率用 `ml msg host list`。

```powershell
ml msg deployment list GATEWAY_ID --agent
ml msg deployment yaml GATEWAY_ID --block-id BLOCK_ID --agent
ml msg deployment env GATEWAY_ID --cluster-name CLUSTER_NAME --agent
ml msg deployment hosts GATEWAY_ID --block-id BLOCK_ID --agent
ml msg deployment yaml GATEWAY_ID --block-id BLOCK_ID --file FILE_PATH --agent
```

每次只执行用户需要的命令。详情按完整 Block ID 或完整集群名称匹配，两种条件互斥。遇到 `DEPLOYMENT_AMBIGUOUS` 时按候选核对目标，无法确定时请用户选择，不能默认取第一条。

列表的 `-o json` 可能包含完整敏感配置。仅在用户明确要求时查看相应配置，回复中对凭据和敏感值脱敏。保存 YAML 前核对用户指定的本地路径，父目录须存在，目标文件不得已存在。保存后只报告结果，不回显正文。

## 工作负载与部署节点

先核对当前环境、业务范围和超级管理员或超级管理员（只读）角色。WiseRec 与 WiseMLOps 均支持。已知目标 ID 时直接查询，`-A` 与默认范围相同，只查该 ID，不切换业务。限定业务时先核对归属，不扩大范围。

1. 从部署列表取 `blockId`，用 `block list` 获取 `deployId`、`workLoadName`、`replicas` 和 `hasYaml`。`associateUpstream` 表示是否关联过 SLB，不能据此确认当前流量。实例数也不表示当前健康节点数。
2. 用 `node list` 查看指定部署的 Pod。按正常（0）、异常（1）、未发布（2）、已卸载（3）、不存在（4）筛选。每个地址重复传一次 `--host`。查询全网关主机用 `ml msg host list`，查询静态映射用 `ml msg deployment hosts`。
3. 两个列表均从第 1 页开始，默认每页 10 条，最多 200 条。没有 `total` 时不能把本页条数当作总数。节点使用率原值为比例，百分比见 `display`。

```powershell
ml msg deployment block list BLOCK_ID --agent
ml msg deployment node list DEPLOY_ID --status 异常 --host HOST_A --host HOST_B --agent
```

仅用户明确要求时读取工作负载的部署 YAML。使用同一条记录的 Block ID 和部署 ID，命令会自动翻页定位。缺少正文时不能用上级 Block 的 YAML 模板代替。列表原始 JSON 可能包含正文，优先使用 Agent 摘要。分享时脱敏，保存须确认用户指定的本地路径，已有文件不覆盖。

```powershell
ml msg deployment block yaml BLOCK_ID --deploy-id DEPLOY_ID --agent
ml msg deployment block yaml BLOCK_ID --deploy-id DEPLOY_ID --file FILE_PATH --agent
```

## 部署节点日志检索

使用同一工作负载的部署 ID 和 Block ID，从节点列表复制完整 Pod 名称。节点已返回集群时可省略 `--block-id`，也可用已核实的 `--cluster-name` 补充缺失的集群。归属冲突时先核对工作负载。不要猜测集群或改查同名 Pod。

文件清单和正文使用部署节点列表返回的业务编码，缺失或跨页不一致时停止。沿用[主机日志检索](#主机日志检索)的权限、八类日志和检索选项。先列文件，再按返回的远端文件名查询。Agent 模式不交互，输出可能包含敏感信息，转述前脱敏。

```powershell
ml msg deployment node log-search DEPLOY_ID --block-id BLOCK_ID --pod POD_NAME --type run --list --agent
ml msg deployment node log-search DEPLOY_ID --block-id BLOCK_ID --pod POD_NAME --type run --file FILE_NAME -k TRACE_ID --grep-line 3 --agent
```

## 分析顺序

1. 按业务编码、环境和网关 ID 确认目标，同名时核对 runtime 集群。环境编码按当前配置的 `mep_resource_cluster.env` 从值反查名称。部署方式沿用普通服务映射，`container` 为云化，`algo-container` 为算子云化，`composite-container` 为组合服务云化，`nuwa` 为云原生。未知编码保留原值。Agent 的 `fields` 提供枚举映射，`display` 提供百分比等展示值。`currentCpuUsage` 和 `currentMemUsage` 是比例，1 表示 100%，不要对 `display` 中的百分比再次换算。每行 `count` 是服务实例数，分页总数才是网关数。
2. 对照故障时段核对状态、部署与更新时间（北京时间）。CPU 和内存使用率低于 60% 为绿色，60% 至 90% 为橙色，高于 90% 为红色。当前快照不能证明历史过载，缺失值不能当作零。
3. 若多个下游同时异常，先核查共用网关的实例、资源和流控。若只有部分请求异常，核对分类规则和负载均衡对应的后端。列表不提供实际路由规则，需结合网关配置、K8s 事件及 Java 日志确认。
4. 按已确认的下游类型继续查[普通服务](services.md)或[大模型服务](lm-services.md)。保持相同业务范围，不能用网关 ID 代替服务 ID。
