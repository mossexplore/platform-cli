# 模型网关排障

模型网关是用 Java 开发、部署在 Kubernetes（K8s）上的微服务，位于普通服务和大模型服务的上游。它负责对请求流量进行分类、流量控制和负载均衡，再将请求转发给下游服务。

## 查询范围

WiseRec 和 WiseMLOps 均支持。先依次运行 `ml context --agent`、`ml auth status --agent` 核对环境、业务和登录状态。仅超级管理员和超级管理员（只读）可查询，权限不足时停止。

默认查当前环境全部租户，等同于 `-A`。用户指定租户或只查当前业务时必须传 `--business-id BUSINESS_ID`，不能加 `-A`，无结果也不扩大范围。查询不会切换业务。状态接受正常（0）、异常（1）。默认第 1 页，每页 10 条，最多 200 条。

```powershell
ml msg list --business-id BUSINESS_ID --name GATEWAY_NAME --agent
ml msg list -A --status 异常 --page 1 --page-size 50 --agent
```

## 分析顺序

1. 按业务编码、环境和网关 ID 确认目标，同名时核对 runtime 集群。环境编码按当前配置的 `mep_resource_cluster.env` 从值反查名称。部署方式沿用普通服务映射，`container` 为云化，`algo-container` 为算子云化，`composite-container` 为组合服务云化，`nuwa` 为云原生。未知编码保留原值。Agent 的 `fields` 提供枚举映射，`display` 提供百分比等展示值。`currentCpuUsage` 和 `currentMemUsage` 是比例，1 表示 100%，不要对 `display` 中的百分比再次换算。每行 `count` 是服务实例数，分页总数才是网关数。
2. 对照故障时段核对状态、部署与更新时间（北京时间）。CPU 和内存使用率低于 60% 为绿色，60% 至 90% 为橙色，高于 90% 为红色。当前快照不能证明历史过载，缺失值不能当作零。
3. 若多个下游同时异常，先核查共用网关的实例、资源和流控。若只有部分请求异常，核对分类规则和负载均衡对应的后端。列表不提供实际路由规则，需结合网关配置、K8s 事件及 Java 日志确认。
4. 按已确认的下游类型继续查[普通服务](services.md)或[大模型服务](lm-services.md)。保持相同业务范围，不能用网关 ID 代替服务 ID。
