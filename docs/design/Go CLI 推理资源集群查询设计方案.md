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
| --host | hostIps | 可重复或英文逗号分隔，去空格、按输入顺序去重，用 @ 拼接。拒绝空项和内嵌 @，不筛选时省略 hostIps，nodeHost 始终为空字符串 |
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
