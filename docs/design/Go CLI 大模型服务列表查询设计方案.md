# Go CLI 大模型服务列表查询设计方案

## 1. 命令与适用范围

在「模型与服务」分组新增 `ml lm-service`（查询大模型服务）及 `ml lm-service list [OPTIONS]`（分页查询当前业务下的大模型服务列表）。沿用普通服务的管理台接入和授权机制，两个管理台均注册，真实环境可用性需联调确认。查询只读，无位置参数。

Skill 默认将「服务」路由至 `ml service list`。只有明确提到大模型服务或大模型推理服务时才用新命令。DeepSeek、Qwen 等名称本身不足以改变路由。无结果不自动切换模块或扩大业务范围。

## 2. 请求与筛选

通过当前环境 api_endpoint 发送 POST /ai/backend/mep/services/lmsmgr/queryLMSList。请求头 businessid 始终取该环境 business.json 的 selected.businessId。默认请求体 businessId 取相同值。指定 -A / --all-business 时显式传 null，查询当前环境全部租户，需要超级管理员或超级管理员只读权限。teamId、queryParam、scaleFlag 固定为空字符串。

| 选项 | 请求字段 | 规则 |
| --- | --- | --- |
| --name | lmsName | 服务名称 |
| --model-name | modelName | 模型名称 |
| --service-type | lmsType | 服务类型 |
| --service-version | lmsVersion | 服务版本 |
| --infra-type | infraType | 部署方式 |
| --inference-type | inferenceType | 推理类型 |
| --owner | owner | 归属者 |
| --page | pageIndex | 默认 1，最小 1 |
| --page-size | pageSize | 默认 10，范围 1～200 |

七个筛选字段默认传空字符串。显式输入去除首尾空白后不能为空。用 EnumSpec 描述展示值，用 FilterParamOption 声明筛选码及中文别名，统一驱动校验、转换与帮助。状态只展示。暂不提供 --exact。

- 服务类型支持 separate（PD 分离部署）、fusion（融合部署）、individual（多角色部署）、custom（自定义部署）、predict（推荐大模型部署）、predict_separate（推荐大模型分离部署）。
- 部署方式支持 nuwa（云原生）、container（云化）。
- 推理类型支持 online（在线推理）、offline（离线推理）。

## 3. 输出契约

复用 `catalogQuery`。`result.count` 表示当前业务范围内符合全部筛选条件的服务总数，覆盖所有页。`result.lms` 是当页记录，其长度为当页实际返回条数。指定 `-A` 时，总数按当前环境全部租户统计，仍应用相同的筛选条件。

`-o json` 将 `result.count` 映射为 `total`。表格页脚和 `--agent` 使用经分页校验的总数。若总数与当页记录矛盾，页脚仅报告当页条数，Agent 省略 `total`。`--agent` 的 `returnedCount` 始终为当页实际返回条数。

默认表格按下列顺序展示，两种业务范围均只显示一次业务编码。

| 表头 | 字段 |
| --- | --- |
| 服务 ID、服务名称、服务版本、状态 | lmsId、lmsName、lmsVersion、status |
| 角色实例数、角色 Pod 数 | roleInstanceNumInfo、rolePodNumInfo |
| 业务编码、团队、服务类型、部署类型 | businessId、teamId、lmsType、infraType |
| 总实例数、总 Pod 数、创建时间、创建人 | totalInstanceNum、totalPodNum、createTime、creator |
| 归属者、推理类型、修改时间、修改人 | owner、inferenceType、updateTime、updater |

首列固定宽度 36，完整显示 ID。时间按北京时间 YYYY-MM-DD HH:mm:ss 展示。状态 0 为绿色正常，1 为红色异常，其他状态见第 6 节。未知码原样显示。两个角色字段独立从原始 JSON 对象按成员出现顺序读取，避免 Go map 乱序。单值直接展示，多值用 / 连接，保留零。空对象或缺失显示 -。例如 {"prompt":2,"decoder":3} 显示 2/3，两个值均为 2 时显示 2/2。

-o json 返回 items、pageIndex、pageSize、total，保留每条记录全部字段。--agent 与 -o 互斥，使用通用分页结构，保留原始枚举和角色对象，通过 fields、columns、display 提供含义、顺序和展示值。空表提示「暂无大模型服务记录」。

## 4. 帮助和示例

使用 Cobra 和通用帮助渲染器，业务筛选后依次为分页、输出、跨租户、Agent、帮助。服务类型逐行列出，另两组行内展示。

```bash
# 按服务名称查询
ml lm-service list --name SERVICE_NAME

# 按模型和部署条件查询
ml lm-service list --model-name MODEL_NAME --infra-type nuwa --inference-type online

# 跨租户查询指定归属者的自定义部署服务
ml lm-service list -A --owner OWNER --service-type custom --agent
```

## 5. 实施与验收

同步命令树、使用手册、Skill 入口、操作指南和速查模板。用模拟服务核对默认请求、组合筛选、授权、跨租户、响应扩展字段、分页边界和三种输出。覆盖角色顺序、零值、空值、状态配色和时区。检查 80 列及宽终端帮助、命令树和 Go 全量测试。仅在明确要求调整版本时同步 Go CLI 版本、README 和发布说明，复测并核对运行时版本。

## 6. 部署信息与服务状态

在 lm-service 下新增 pod 和 deployment 两个同级分组。将来可按相同层级扩展 group，本次不注册。LMS_ID 来自服务列表的 lmsId。三个新命令均按当前业务查询，跨租户命中后先核对并切换业务。请求使用当前环境 api_endpoint，所有 POST 请求头 businessid 取该环境选中的业务 ID。两个列表请求体的 businessId 取同一值。

服务列表与 Pod 列表共用运行状态枚举，兼容数字与字符串。0 正常（绿）、1 异常（红）、2 未发布（黄）、3 已卸载（蓝）、4 不存在（灰），未知码原样展示。仅 Pod 列表提供状态筛选，使用 FilterParamOption 驱动请求、校验与帮助。

两个列表均接受 --page、--page-size、-o table|json、--agent、--help。分页默认 1 和 10，每页最多 200 条。result.count 表示符合条件的全部记录数，沿用第 3 节的 total 与 returnedCount 规则。时间按北京时间显示。JSON 保留原始字段，Agent 保留表格列、展示值和定位 ID。--agent 和 -o 互斥。

## 7. Pod 视图

`ml lm-service pod list LMS_ID` 调用 /ai/backend/mep/services/lmsmgr/queryLMSPodList。请求包含 pageIndex、pageSize、lmsId、businessId。lmsGroupName 为空字符串，quotaType 为 null。以下筛选默认传空字符串。

| 参数 | 字段 | 说明 |
| --- | --- | --- |
| --status | status | 支持 0～4 或中文名称，全部转为空字符串 |
| --cluster-name | cceClusterName | 底层集群名称 |
| --instance-name | lmsInstanceName | 实例名称 |
| --pod-ip | lmsPodIp | Pod IP，保留端口 |

按 result.lmsPodList 原顺序展示。Pod IP、主机 IP、Pod 名称、实例名称、Group 名称、角色类型、规格、状态、集群、创建时间、修改时间依次取 lmsPodIp、lmsHostIp、lmsPodName、lmsInstanceName、lmsGroupName、lmsPodRole、scope、status、cceClusterName、createTime、updateTime。Agent 另保留 lmsPodId、lmsId、lmsGroupId、lmsClusterId、businessId。

## 8. 部署视图

`ml lm-service deployment list LMS_ID` 调用 /ai/backend/mep/services/lmsmgr/queryLMSClusterList，仅发送 pageIndex、pageSize、lmsId、businessId。读取 result.lmsClusterList。

| 表头 | 字段或计算规则 |
| --- | --- |
| 大模型集群名称、集群名称、站点、区域、镜像 | lmsClusterName、cceClusterName、domainName、region、imageMessage |
| 推理框架 | inferFrameworkId 关联的 name@version |
| Group 数（正常/现有/预期） | readyGroupCount/currentGroupReplicas/expectedGroupReplicas，保留零，缺项填 -，全缺显示 - |
| 实例数配比 | roleInstanceRatio 按第 3 节角色顺序规则拼接 |
| 创建时间 | createTime |

框架详情复用资源模板的 POST /ai/backend/mep/scm/frameworkPkg/queryFrameworkPkgDetail，唯一请求字段 frameworkPkgId 取 inferFrameworkId。按本页非空 ID 去重，最多 4 个并发，保留列表顺序。拼接 result.data.name 和 version。空 ID 显示 -，一般查询失败显示“框架信息不可用”并汇总警告，认证、权限或取消错误终止。无持久缓存。

表格只在当页存在 YAML 时显示一次查看提示。JSON 保留 finalYaml。Agent 只提供 hasYaml、定位 ID、原始数量和配比、框架及展示值，不返回完整 YAML。

## 9. 查看与保存部署 YAML

`ml lm-service deployment yaml LMS_ID [--lms-cluster-id ID | --lms-cluster-name NAME] [--file PATH] [--no-input] [-o text|json | --agent]` 复用部署列表接口，跳过框架查询。两个定位选项互斥，分别对应 lmsClusterId、lmsClusterName，按完整值匹配。按页查找，ID 命中即停，名称须排查跨页重名。单条直接输出，多条交互选择，非交互或 Agent 模式报告候选并要求唯一定位。无匹配或 YAML 为空时明确报错。

默认 text 输出 JSON 解码后的完整 YAML，保留缩进、注释、换行和转义字符，无边框和标题。只对明确额外编码的文本解码一层。--file 以 UTF-8 写入已有目录，不覆盖文件，不保留失败残片。JSON 与 Agent 返回定位信息及 finalYaml，保存时仅返回定位和文件信息。配置可能敏感，不将正文写入日志或缓存。

```powershell
ml lm-service pod list LMS_ID --status 异常 --cluster-name CLUSTER_NAME
ml lm-service deployment list LMS_ID --agent
ml lm-service deployment yaml LMS_ID --lms-cluster-id LMS_CLUSTER_ID --file FILE_PATH
```

## 10. 部署信息验收

检查筛选映射、总数、共享状态、框架去重和异常、跨页定位、交互与非交互、原文保真和保存失败。同步手册、Skill、命令速查并验证命令树、窄宽终端帮助、全量 Go 测试和文档一致性。
