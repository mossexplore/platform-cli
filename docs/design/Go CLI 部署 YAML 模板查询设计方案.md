# Go CLI 部署 YAML 模板查询设计方案

## 范围与权限

在“模型与服务”增加只读命令组 ml yaml。普通服务部署视图把模板名称与模板版本用 @ 拼接，调用时拆分两者。模板定义和实例部署 YAML 可能不同，保留 service deployment yaml 与 lm-service deployment yaml 的原有行为。

仅 WiseMLOps 超级管理员和超级管理员（只读）可使用。WiseRec 根帮助和命令树隐藏该组，执行时在授权请求前拒绝。登录并选定业务后沿用命令授权，角色缺失时刷新，普通用户或无法确认权限时不查询模板。指定租户也要检查角色。帮助不要求登录。

## 接口与范围

全部命令向当前环境 api_endpoint 发送 POST /ai/backend/mep/deployyaml/queryDeployYamlList。请求头 businessid 始终取 business.json 当前环境 selected.businessId。请求体默认如下。

```json
{"pageIndex":1,"pageSize":10,"status":null,"businessId":null,"name":null,"version":null,"domain":null,"region":null,"runType":null,"riskItem":""}
```

省略范围或显式 -A / --all-business 均查询全部租户。--business-id 指定请求体业务编码，不改变登录业务，与 -A 互斥。domain 不开放。检查 result.code，读取 result.deployYamlInfos 与总数 result.count。无需另调详情接口。

## ml yaml list

| 选项 | 请求字段 | 约束 |
| --- | --- | --- |
| --run-type | runType | java、python |
| --region | region | 沿用推理资源集群，当前环境 mep_resource_cluster.region 名称或编码转编码，未配置时禁止指定 |
| --name、--version | name、version | 服务端匹配，不提供 --exact |
| --status | status | 数字 1 可选（蓝）、2 优选（绿）、0 禁选（红） |
| --risk-item | riskItem | 字符串 1 是、0 否 |
| --page、--page-size | pageIndex、pageSize | 页码从 1 开始，每页 1 至 200 条 |

枚举筛选支持中文标签与编码，EnumSpec 和 FilterParamOption 驱动展示、帮助和校验。按顺序展示 YAML 模板名称、YAML 模板版本、业务编码、运行环境、区域、状态、描述、被引用服务数量、被引用大模型服务数量、风险项、创建时间、更新时间。时间按北京时间展示，未知区域显示原编码。风险项非零黄色，解析异常红色，未知显示短横线。分页后提示查看正文，有风险项或异常时提示查看风险。

-o json 保留原响应。--agent 返回分页、列、字段映射与精简记录，保留 yamlId、hasContent、riskCount、riskParseError，省略正文与风险原文。解析异常或未知时数量为 null。

## ml yaml detail YAML_NAME 与 ml yaml risk YAML_NAME

名称必填，--version 独立指定，不解析组合标识。可用 --business-id、--region、--run-type 缩小范围。按页查全，客户端核对完整名称、版本及其他条件。无匹配时报错，唯一时直接输出，多条时列出候选交互选择。--no-input、非交互和 JSON 模式不自动选择，Agent 返回 YAML_TEMPLATE_AMBIGUOUS 及候选摘要。分页不完整或选中记录变化时停止。

- detail 从 content 读取正文，按 JSON 编码层次还原换行，保留缩进、注释、字面转义，无法确认时保留原文并告警。--file 指定已有目录下的新文件，写入后不回显正文，不覆盖文件。
- risk 将 riskItem 解为数组，再解码字符串元素中的 JSON 对象，保留嵌套字段和异常原文。逐项格式化展示并区分空数组、缺失和异常。
- 默认文本，-o json 返回定位字段及正文、保存信息或结构化风险项。所有命令支持 --help 和 --agent，--agent 与 -o 互斥。

## 验收

用模拟接口检查两种管理台、两类管理员、普通用户、角色刷新、请求头与跨租户请求体、筛选类型、分页消歧、异常风险、转义和文件保护。检查窄宽终端帮助、命令树、手册与 Skill 一致性，执行 Go 全量测试和 Skill 索引校验。
