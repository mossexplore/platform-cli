# Go CLI 普通服务部署视图设计方案

## 1. 命令与范围

在普通服务的 deployment 分组增强 list，新增 env、hosts，与 host 主机视图区分。WiseRec 和 WiseMLOps 均支持。登录并选定服务所属业务，SERVICE_ID 取服务列表 serviceId。三条命令独立鉴权，均为只读，不支持 -A。使用当前环境 api_endpoint，所有 POST 请求头 businessid 均取 business.json 当前环境 selected.businessId。均支持 --agent 和 -h/--help，--agent 与 -o/--output 互斥。

```powershell
ml service deployment list SERVICE_ID --page 2 --page-size 20
ml service deployment env SERVICE_ID --block-id BLOCK_ID
ml service deployment hosts SERVICE_ID --cluster-name CLUSTER_NAME
```

### 配置列与操作提示

表格中的“可查看”和正数环境变量、主机映射项数使用加粗绿色。0 项和缺失值保留默认颜色。分页后用 WriteHint 输出橙色 [提示]，WriteCommandHint 将命令单独一行与说明对齐。仅当页有对应内容时提示环境变量、主机映射或部署 YAML。部署列表非空时另提示 Block 详情，TYPE 由用户按实际部署方式替换。空结果的云原生说明和算子云化分片说明使用同一提示格式。JSON 和 Agent 不附加终端提示。

### 普通服务视图校验

checkNuwaViews 默认关闭。按服务 ID 直接查询主机和部署视图，不额外查询服务列表或申请其权限。视图接口返回非零业务码时保留 code 和 des。仅开启开关后才按当前业务的云原生服务列表校验并拦截 nuwa。

Skill 已知普通服务为 nuwa 时直接说明主机视图和部署视图暂不支持，不请求视图。仅有服务 ID 时直接查目标视图。主机表格仅在第一页没有有效的状态、集群或 Pod IP 筛选，且列表为空、总数为 0 时提示云原生限制。部署表格仅在第一页为空时提示。提示引导用户通过 ml service list 核对部署方式。JSON 和 Agent 协议不变。部署方式未知时，Agent 对相同的空结果说明无法判断是否有运行实例，不自动补查服务列表。

## 2. 分页和列表展示

POST `/ai/backend/mep/services/rtcContainer/queryDetail`，仅传 pageIndex、pageSize、serviceId、businessId（与请求头相同）。--page 从 1 开始，默认 1，--page-size 范围 1～200，默认 10。result.data 为部署数组，无 count。页脚显示页码、每页条数、本页返回条数。JSON 和 Agent 不提供 total。统计总数时按每页 200 条遍历至短页或空页，重复页或请求失败时不能推断总数。

表格显示 14 列，首列为区域。blockId 仅作为 JSON 和 Agent 数据中的定位字段，不展示在列表表格中。非空表格页脚提示 block，按当页实际配置引导运行 env 或 hosts。缺失值用 -，数字 0 保留。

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

核对业务头、独立权限、分页边界与无总数协议、14 列且不展示 Block ID、时间及零值、并发去重与失败处理、跨页消歧和重复页、配置保真、列表与候选无正文泄漏。同步手册、Skill 和命令速查，验证 80 列与宽终端帮助、命令树、普通服务与大模型服务回归。

## 6. 展开 Block 与查看部署 YAML

```powershell
ml service deployment block SERVICE_ID --infra-type container --block-id BLOCK_ID
ml service deployment block SERVICE_ID --infra-type 算子云化 --cluster-name CLUSTER_NAME --page 2 --page-size 20
ml service deployment yaml SERVICE_ID --infra-type composite-container --block-id BLOCK_ID --deploy-id DEPLOY_ID --file FILE_PATH
```

两条命令独立鉴权，沿用当前环境和业务，支持 --agent 和 --help，--agent 与 -o 互斥。queryDetail 没有 infraType，必传 --infra-type，复用普通服务列表的编码与中文名称，接受 container（云化）、composite-container（组合服务云化）、algo-container（算子云化）和 nuwa（云原生）。nuwa 先沿用云化的接口与表格。Skill 优先复用 serviceId、infraType、blockId、deployId。

按第 4 节规则在当前服务的部署中定位 Block，--block-id 与 --cluster-name 互斥。仅查询部署列表，不加载框架或模板。唯一定位后 POST /ai/backend/mep/services/rtcContainer/queryServiceBlockDetail，请求体仅含 pageIndex、pageSize、blockId、businessId，请求头 businessid 和请求体业务值均取当前环境的 selected.businessId。读取 result.data，接口没有 result.count。

### 6.1 Block 列表

block 默认 table，支持 -o json。--page 从 1 开始，--page-size 默认 10，范围 1 至 200。只展示本页条数，不推算总数。表格与 Agent columns 使用下列顺序，即使仅有一行也展示表格。

| 云化、组合服务云化 | 算子云化 | 来源与展示 |
| --- | --- | --- |
| 工作负载名称 | PredictLite 资源名称 | workLoadName |
| 组件包 | 不展示 | compts 按原序拼接 comptPkgName@comptPkgVersion，英文逗号分隔，缺一项保留另一项 |
| 实例数(k8s) | 不展示 | deploymentStatus.replicas |
| 实例数 | 实例数 | replicas，保留 0 |
| 部署 YAML | 部署 YAML | deployYaml 非空显示“可查看”，否则显示 - |
| 创建时间 | 创建时间 | createTime，按北京时间显示 YYYY-MM-DD HH:mm:ss |
| 更新时间 | 更新时间 | updateTime，同上 |

仅算子云化在表格、帮助、Agent fields 和 Skill 中说明所有分片整体作为一个实例。例如，模型有 3 个分片，实例数为 1。Agent items 保留定位 ID、hasYaml 和展示字段，列表及候选不输出 YAML 正文。原始 JSON 按现有约定保留接口数据，可能含敏感配置。

### 6.2 YAML 定位与输出

yaml 在选定 Block 后按完整 --deploy-id 或 --workload-name 定位记录，两者互斥。每页 200 条，ID 命中可直接返回，按名称或省略条件时遍历到短页或空页，拦截重复记录。多条时交互终端选择，非交互、JSON 和 Agent 模式返回 WORKLOAD_AMBIGUOUS 及候选，不默认取首条。无匹配或 YAML 为空时提示。

默认 text，仅输出 YAML 原文。复用大模型服务的换行解码与保存逻辑，保留缩进和字面转义。-o json 或 --agent 返回定位字段和 deployYaml。--file 仅保存至已有本地目录，不覆盖文件，不回显正文。Skill 仅在用户要求时查询、保存配置，回答时脱敏。

### 6.3 验收

检查业务隔离、请求体、必填及互斥选项、无总数分页、两种表头、组件包顺序、分片说明、两层消歧、YAML 保真及文件保护。同步命令树、手册、Skill 与帮助，回归现有部署命令。
