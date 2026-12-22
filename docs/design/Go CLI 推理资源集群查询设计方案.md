# Go CLI 推理资源集群查询设计方案

## 命令与使用范围

在“模型与服务”下注册只读命令 `ml mep-cluster list`。按当前业务查询，不跨租户。WiseRec 和 MLOps 共用命令入口，实际可用性取决于管理台接口和权限。沿用已有认证、权限检查和审计流程。

```sh
ml mep-cluster list --help
ml mep-cluster list --name CLUSTER_NAME --region REGION --env ENV --provider-type 自有算力
ml mep-cluster list --host HOST_A --host HOST_B --page 1 --page-size 200 --agent
```

## 环境与枚举

打包时将以下配置放入打包用 config.json 的各个 profiles 对象。左侧是管理台名称，右侧是字符串编码。实际部署前替换示例值。

```json
{
  "mep_resource_cluster": {
    "region": {"xxx": "yyy"},
    "env": {"mmm": "nnn"}
  }
}
```

允许省略配置。禁止空名称、空编码、重复编码或名称与其他条目编码冲突。执行时按当前会话选定的登录环境取映射。切换登录环境立即生效，修改映射需要重新打包。用户目录的环境选择文件只保存 current。

列表帮助允许只读获取当前环境，离线展示该环境的枚举，无需凭据或权限请求。无映射时仍可查看帮助、查询列表并显示原始编码，使用未配置的筛选项时给出明确错误。枚举使用 EnumSpec 生成展示与 Agent 字段说明，使用 FilterParamOption 统一支持名称、编码、参数校验和帮助。

## 请求与响应

向当前 profile 的 api_endpoint 发送 POST /ai/backend/mep/systemManager/cluster/queryClusterList。请求头 businessid 取当前环境 business.json 的 selected.businessId。默认请求如下。

```json
{"pageIndex":1,"pageSize":10,"env":null,"clusterName":"","region":null,"nodeHost":"","providerType":null}
```

| 参数 | 请求字段 | 规则 |
| --- | --- | --- |
| --name | clusterName | 集群名称 |
| --region、--env | region、env | 名称转为配置编码，也接受编码 |
| --host | hostIps | 每次只传一个地址，重复指定时去首尾空格、按输入顺序去重，用 @ 拼接。拒绝空项和内嵌 @，不筛选时省略 hostIps，nodeHost 始终为空字符串 |
| --provider-type | providerType | 自有算力为数字 0，三方算力为数字 1 |
| --page、--page-size | pageIndex、pageSize | 页码至少 1，每页 1 至 200 条 |

接受 result.code 为字符串或数字 0。列表来自 result.clusters，总数取 result.count。未知字段不影响解析。-o json 保留完整响应，--agent 与 -o 互斥。

## 表格与资源容量

按顺序显示集群名称、环境、集群类型、CPU占比、GPU占比、NPU占比、内存占比、区域、站点、启用、算力类型、描述、创建时间、更新时间。cceType 为 1 显示 CCE-标准，2 显示 CCE-Turbo。used 为 1 显示是，其余显示否。站点取 domainName。时间按北京时间转换为 YYYY-MM-DD HH:mm:ss。

四种资源使用 cpu、gpu、npu、memory 前缀。按终端可用列数选择布局，保留所有表格字段和原始容量精度。

| 终端宽度 | 布局 |
| --- | --- |
| 至少 200 列 | 使用完整的 14 列表格 |
| 140 至 199 列 | 集群名称下方显示站点、描述和两个时间。集群属性列显示环境、类型、区域、启用状态和算力类型。四个资源列并排展示 |
| 少于 140 列 | 每个集群一张卡片，进度条靠右，空间不足时另起一行 |

每项资源显示 UseTotal/LimitTotal（已占用量/总量）。长文本和长数值换行，不截断。表格按可用空间限制四个资源列的宽度，在数值下方显示 10 格分数进度条及两位小数的百分比。集群表格和卡片统一将 █、▊、░ 等进度条字符按单格计算，普通中文按双格计算。换行、测宽和补齐使用同一规则，避免中文区域设置导致分隔线错位。仅进度条和百分比着色，重定向时保留纯文本。以未舍入占用率判断颜色，超过 90% 为红色，超过 80% 至 90% 为橙色，大于 0 至 80% 为绿色，0 为灰色。超过 100% 保留真实百分比，进度条封顶。0/0 显示灰色 0.00%，非零除以零、负数或无效值显示 N/A，两个字段都缺失时显示短横线。

## Agent 与验证

Agent 保留 clusterId、枚举编码、字段映射、分页和四组原始容量，额外提供数值型 UsagePercent，零容量或数据异常时为 null。保留表格列定义与纯文本展示值，去掉进度条和颜色。汇总时按总容量加权。容量占用不代表实时硬件负载。

验证覆盖环境切换、无配置降级、80 列和宽终端帮助、命令树、业务请求头、组合筛选、分页边界、空列表、额外字段、时区、颜色阈值及 Agent 序列化。同步手册、Skill 入口及速查表。

## 集群下的只读查询

三个子命令都要求传入集群列表中的完整名称 CLUSTER_NAME。WiseRec 和 MLOps 使用相同入口，实际权限和接口可用性由管理台决定。共用当前环境认证、审计和 businessid 请求头。向 /ai/backend/mep/systemManager/cluster/ 下的对应接口发送 POST。请求体包含 clusterName、pageIndex 和 pageSize，默认第 1 页、每页 10 条，最多 200 条。兼容数字或字符串 0 成功码，总数来自 result.count。支持 --help、--agent 和 -o table|json，后两者互斥。

| 命令 | 接口 | 列表字段 |
| --- | --- | --- |
| ml mep-cluster node list CLUSTER_NAME | queryNodeList | result.clusterNodes |
| ml mep-cluster assign list CLUSTER_NAME | queryAssignList | result.assignInfo |
| ml mep-cluster pv list CLUSTER_NAME | queryPvList | result.pvList |

### 主机参数兼容性

集群和节点查询统一用 --host HOST_A --host HOST_B。原来使用逗号列表的脚本须改为重复选项。拒绝空值、逗号、@ 和换行符。去首尾空格、按顺序去重。集群查询将地址用 @ 连接为 hostIps，nodeHost 始终为空。节点查询将地址用实际换行符连接为 nodeHost，hostIp 保持为空。无主机条件时节点的 nodeHost 也为空。

### 节点

--schedule 映射到 forbiddenSchedule，默认 null。可以调度、启用、0 对应数字 0，展示绿色“启用”。禁止调度、禁止、1 对应数字 1，展示红色“禁止”。--service-name 与 --lm-service-name 互斥。--service-version 和 --lm-service-version 分别要求对应名称。四个条件对应 serviceName、lmsServiceName、serviceVersion、lmsServiceVersion，未设置时与 labelSelector 一样传空字符串。

从 180 列起依次显示主机地址、CPU、GPU、NPU、内存、Pod 占比、调度状态、创建时间和更新时间。140 至 179 列合并主机信息，保留五项资源并排显示，更窄时按主机展示卡片。五组分别为 cpuUse/cpu、gpuUse/gpu、npuUse/npu、memUse/memory、podUse/pods。缺失或 null 容量按 0 处理。Agent 保留节点及集群标识、原始数值、调度映射和五项数值百分比。

### 资源分配

--business-id 只设置请求体的 businessId，省略时为 null，不改变当前业务和请求头。按服务端权限返回可见分配。首列业务编码，其后按 CPU、GPU、NPU、内存顺序展示普通和弹性共八项配额，再列出 msg 和 role 服务各自的注册地址、注册 group、注册用户及创建时间。保留 registryGroup 和 roleRegistryGroup 在内的六个字段。320 列起使用全表，140 至 319 列按业务分区对比两类配额及两组注册信息，更窄时按业务展示卡片。

每项按实际使用量 UsageNum / 已占用量 Occupy / 已分配总额 Quota 展示。已占用量为团队获配额度与未分配团队实际使用额度之和。普通及弹性进度条均以实际使用量除以总额，已占用量不参与计算。Agent 保留 assignId、clusterId、业务编码、24 个配额数值字段以及八个使用率，普通和弹性单独统计。

### 持久卷

无附加筛选。依次显示 name、capacity、accessModels、reclaimPolicy、status、pvc、storageClass、sfsId，保留原始容量单位和状态。Available、Bound 为绿色，Pending、Released 为橙色，Failed 为红色，未知状态保留原文。120 列起使用表格，更窄时按卷展示卡片。

### 共同展示与验证

复用集群进度条及中文终端单格测宽逻辑。原始数值精度完整保留，长字段换行。无有效总量的 Agent 百分比为 null。时间统一为北京时间。测试覆盖接口字段、默认值、租户隔离、互斥与依赖、主机参数迁移、各布局边界、原始 JSON 额外字段、Agent 映射及零容量。
