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

复用 catalogQuery，读取 result.lms 与 result.count。默认表格按下列顺序展示，两种业务范围均只显示一次业务编码。

| 表头 | 字段 |
| --- | --- |
| 服务 ID、服务名称、服务版本、状态 | lmsId、lmsName、lmsVersion、status |
| 角色实例数、角色 Pod 数 | roleInstanceNumInfo、rolePodNumInfo |
| 业务编码、团队、服务类型、部署类型 | businessId、teamId、lmsType、infraType |
| 总实例数、总 Pod 数、创建时间、创建人 | totalInstanceNum、totalPodNum、createTime、creator |
| 归属者、推理类型、修改时间、修改人 | owner、inferenceType、updateTime、updater |

首列固定宽度 36，完整显示 ID。时间按北京时间 YYYY-MM-DD HH:mm:ss 展示。状态 0 为绿色正常，1 为黄色异常。未知码原样显示。两个角色字段独立从原始 JSON 对象按成员出现顺序读取，避免 Go map 乱序。单值直接展示，多值用 / 连接，保留零。空对象或缺失显示 -。例如 {"prompt":2,"decoder":3} 显示 2/3，两个值均为 2 时显示 2/2。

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

同步命令树、使用手册、Skill 入口、操作指南和速查模板。用模拟服务核对默认请求、组合筛选、授权、跨租户、响应扩展字段、分页边界和三种输出。覆盖角色顺序、零值、空值、状态配色和时区。检查 80 列及宽终端帮助、命令树和 Go 全量测试。功能通过后同步 Go CLI 版本、README 和发布说明，再复测并核对运行时版本。
