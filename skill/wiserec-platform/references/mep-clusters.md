# 推理资源集群

WiseRec 和 MLOps 均提供入口，需管理台支持、登录并选定业务。只读查询，不跨租户。区域和集群环境可传名称或编码，未知时用 `ml mep-cluster list --help` 查看当前登录环境的枚举。若未配置则省略对应选项，不猜编码。`--env` 不切换登录环境。算力可传自有算力（0）或三方算力（1）。集群和节点查询每个 `--host` 仅接受一个主机地址，多地址重复指定，自动去重。遇到逗号拼接的旧调用，改写为 `--host HOST_A --host HOST_B`，不要手动拼接分隔符。

```powershell
ml mep-cluster list --region REGION --env ENV --provider-type 自有算力 --agent
ml mep-cluster list --host HOST_A --host HOST_B --agent
ml mep-cluster list --page 1 --page-size 200 --agent
```

默认第 1 页、每页 10 条，最多 200 条。统计全部集群时按 `total` 继续翻页。读取 `items` 中的 `clusterId` 和原始枚举，按 `fields` 解读，选择启用集群时检查 `used=1`。

| 资源 | 已占用量 | 总量 | 占用率（%） |
| --- | --- | --- | --- |
| CPU | cpuUseTotal | cpuLimitTotal | cpuUsagePercent |
| GPU | gpuUseTotal | gpuLimitTotal | gpuUsagePercent |
| NPU | npuUseTotal | npuLimitTotal | npuUsagePercent |
| 内存 | memoryUseTotal | memoryLimitTotal | memoryUsagePercent |

表格的斜线左侧是已占用量，右侧是总量。例如 CPU 的 15119.69/15574.65 表示已占用 15119.69 C，总量 15574.65 C，剩余 454.96 C，占用率 97.08%。终端达到 200 列时展示 14 列表格，140 至 199 列时合并展示集群信息，少于 140 列时每个集群显示为一张卡片。四项资源均有进度条，长数值会换行。终端按单格显示进度条字符，自动分析时直接读取 Agent 数值字段。Agent 直接读取数值百分比，容量字符串先转数值再计算。

- 剩余量为总量减已占用量。寻找空闲 GPU 时同时要求总量大于零、剩余量大于零。表格 0/0 表示没有容量，Agent 占用率为 null 时不参与占用率排序。
- 筛选高占用集群时按相应占用率降序。汇总同一种资源时用有效记录的已占用量之和除以总量之和，再乘 100%，避免直接平均百分比。
- 容量占用不能推断实时硬件负载。实际可部署性还取决于规格和调度条件。

## 从集群名称继续查询

后续命令均从集群列表读取 `clusterName`，名称不唯一时先向用户确认。默认使用 `--agent`，与 `-o` 互斥。以下均为只读查询，按 `total` 逐页获取全部记录，不改变当前业务。

### 主机节点

```powershell
ml mep-cluster node list CLUSTER_NAME --host HOST_A --host HOST_B --agent
ml mep-cluster node list CLUSTER_NAME --schedule 可以调度 --page-size 200 --agent
ml mep-cluster node list CLUSTER_NAME --service-name SERVICE_NAME --service-version SERVICE_VERSION --agent
ml mep-cluster node list CLUSTER_NAME --lm-service-name LMS_NAME --lm-service-version LMS_VERSION --agent
```

节点查询由 CLI 自动生成两种地址格式，传参时每个 `--host` 只跟一个地址，不带 `@` 或换行符。普通服务和大模型服务名称互斥，版本须与同类型名称一起传。`forbiddenSchedule` 的 0 表示可以调度，1 表示禁止调度。节点容量读取 cpuUse/cpu、gpuUse/gpu、npuUse/npu、memUse/memory、podUse/pods。数值空值按 0 处理。判断可用 NPU 节点时检查允许调度、NPU 总量大于已用量且 Pod 有剩余容量，结果仍需调度条件确认。

### 资源分配

```powershell
ml mep-cluster assign list CLUSTER_NAME --business-id BUSINESS_ID --agent
```

租户编码只过滤可见记录。普通资源前缀为 cpu、gpu、npu、mem，弹性资源为 elasticCpu、elasticGpu、elasticNpu、elasticMem。每项展示实际使用量（UsageNum）/已占用量（Occupy）/已分配总额（Quota）。Occupy 为团队获配额度加上未分配团队实际用量。使用率按 UsageNum 除以 Quota 计算，已占用比例按 Occupy 除以 Quota 计算。内存使用率字段为 memoryUsagePercent 和 elasticMemoryUsagePercent。零总额时百分比为 null。普通和弹性分开报告。

例如 1112.0/2530.0/2530 的实际使用率为 43.95%，已占用比例为 100%。总额减去实际使用量为 1418，但尚未占用的额度是 Quota 减 Occupy，即 0。

### 团队资源配额

```powershell
ml mep-cluster assign list CLUSTER_NAME --agent
ml mep-cluster assign team list CLUSTER_NAME BUSINESS_ID --page-size 200 --agent
```

先从目标集群分配记录取 `businessId`，与 `clusterName` 一起传入。WiseRec 和 MLOps 均提供命令入口，需接口可用且已授权。三个租户详情查询均为只读，不切换当前业务。

普通和弹性配额分别按 UsageNum/Quota 展示，团队仅有两段。使用率字段与租户配额查询同名，弹性内存分母为 elasticMemQuota。检查 CPU 紧张团队时排除无有效额度的记录，再按 cpuUsagePercent 降序排列。isAllowPublic 表示公共资源使用权限，不代表实际用量。团队配额与租户配额不可重复累加。

### 租户服务资源占用

```powershell
ml mep-cluster assign service list CLUSTER_NAME BUSINESS_ID --agent
ml mep-cluster assign service list CLUSTER_NAME BUSINESS_ID --team-id TEAM_ID --agent
ml mep-cluster assign lm-service list CLUSTER_NAME BUSINESS_ID --team-id TEAM_ID --agent
```

两种服务均可传团队配额列表的 teamId，不传时查询租户下的可见服务。默认每页 10 条，最大 200 条，按 total 继续翻页。普通服务行内 count 和大模型服务行内 totalInstanceNum 是实例数。

- 普通服务保留 serviceId 和四种资源占用量。cpuMaxUsagePercent24h、gpuMaxUsagePercent24h、npuMaxUsagePercent24h、memoryMaxUsagePercent24h 是最近 24 小时最大使用率，原始比例 0.18 对应数值 18。原始值 -1 的派生字段为 null。筛选低使用率服务时排除 null，按占用量和峰值综合分析，不能将峰值当作实时或平均负载。
- 大模型服务保留 lmsId、实例数和四项占用量。按 npuOccupy 等字段做数值排序，不从占用量推算使用率。进一步查看服务详情前需确认当前业务有访问权限。

### 持久卷

```powershell
ml mep-cluster pv list CLUSTER_NAME --page-size 200 --agent
```

按 name、pvc、storageClass 和 sfsId 关联持久卷。访问模式取 accessModels。容量比较前统一单位。区分 Available、Bound、Pending、Released 和 Failed，不要将所有未绑定的卷视为可用。
