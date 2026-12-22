# Go CLI 普通服务部署视图设计方案

## 1. 命令与范围

在普通服务的 deployment 分组增强 list，新增 env、hosts，与 host 主机视图区分。WiseRec 和 WiseMLOps 均支持。登录并选定服务所属业务，SERVICE_ID 取服务列表 serviceId。三条命令独立鉴权，均为只读，不预查服务列表，不支持 -A。使用当前环境 api_endpoint，所有 POST 请求头 businessid 均取 business.json 当前环境 selected.businessId。均支持 --agent 和 -h/--help，--agent 与 -o/--output 互斥。

```powershell
ml service deployment list SERVICE_ID --show-id
ml service deployment list SERVICE_ID --page 2 --page-size 20
ml service deployment env SERVICE_ID --block-id BLOCK_ID
ml service deployment hosts SERVICE_ID --cluster-name CLUSTER_NAME
```

## 2. 分页和列表展示

POST `/ai/backend/mep/services/rtcContainer/queryDetail`，仅传 pageIndex、pageSize、serviceId、businessId（与请求头相同）。--page 从 1 开始，默认 1，--page-size 范围 1～200，默认 10。result.data 为部署数组，无 count。页脚显示页码、每页条数、本页返回条数。JSON 和 Agent 不提供 total。统计总数时按每页 200 条遍历至短页或空页，重复页或请求失败时不能推断总数。

默认表格按接口顺序显示 14 列。--show-id 仅为表格增加首列 Block ID（blockId），宽度固定 36。非空表格页脚按需引导显示 ID、运行 env 或 hosts。缺失值用 -，数字 0 保留。

| 表头 | 来源与规则 |
| --- | --- |
| 区域、站点、集群名称 | region、domain、clusterName |
| 镜像 | imageName 与 imageVersion 用空格拼接 |
| 规格 | 复用已有 CPU、内存、GPU、NPU 拼接，省略零值，如 7C57G |
| 推理框架 | inferId 关联查询 |
| YAML 模板 | yamlId 关联查询 |
| Block 名称 | blockName |
| 环境变量、主机映射 | envs、hostIpNames 仅展示条数，空数组显示 0 项，缺失或 null 显示 - |
| 描述 | description |
| 实例数 | replicas/availableReplicas，如 0/6，单边缺失用 - 占位 |
| 创建时间、更新时间 | createTime、updateTime 转北京时间 YYYY-MM-DD HH:mm:ss |

原始 -o json 直接返回 items、pageIndex、pageSize，保留完整记录，可能含敏感配置。--agent 使用 paged、columns、fields、display、returnedCount，保留定位 ID、镜像与资源原始值、实例数原值、envCount 和 hostMappingCount，省略配置正文及长数组。

## 3. 关联查询

仅表格和 Agent 模式按本次请求的 ID 分类去重，共享最多 4 个并发请求，按原顺序回填。缺少 ID 跳过。普通失败在对应列显示“框架信息不可用”或“模板信息不可用”，向 stderr 汇总失败数。权限拒绝、登录失效、版本拒绝或上下文取消时停止。

| POST 路径 | 请求字段 | 展示值 |
| --- | --- | --- |
| /ai/backend/mep/scm/frameworkPkg/queryFrameworkPkgDetail | frameworkPkgId 取 inferId | result.data 的 name@version |
| /ai/backend/mep/deployyaml/queryDeployYamlDetail | yamlId 取 yamlId | result.template 的 name@version |

大模型服务继续用 inferFrameworkId。普通服务不使用 inferPkgId 或 wiseEyeName 推算框架。deployYaml 正文不在本次范围内。

## 4. 配置正文

env 和 hosts 复用部署分页接口，不请求框架或模板。可选 --block-id 和 --cluster-name 互斥，精确匹配，拒绝空白。每页 200 条，Block ID 命中即可返回，按集群或无条件时遍历至短页或空页，防止重复页。唯一匹配直接输出，无匹配提示。多条时交互终端选择序号，Agent、JSON 和非交互模式不等待输入，返回 DEPLOYMENT_AMBIGUOUS 候选，仅含定位信息和对应配置数量。Agent 用候选表格消歧。

默认 text 每行一个 envKey=envValue 或 hostIp=hostName，保留顺序、重复键、空值和等号。空数组提示未配置。-o json 与 --agent 输出目标服务、Block、集群、returnedCount 和对应 items。Skill 仅在用户明确请求时读取对应配置，脱敏后以代码块展示，禁止输出凭据。

## 5. 验收

核对业务头、独立权限、分页边界与无总数协议、14 列和可选 ID、时间及零值、并发去重与失败处理、跨页消歧和重复页、配置保真、列表与候选无正文泄漏。同步手册、Skill 和命令速查，验证 80 列与宽终端帮助、命令树、普通服务与大模型服务回归。
