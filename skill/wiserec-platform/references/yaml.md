# 部署 YAML 模板

业务将模型部署成普通服务或大模型服务时，通常需要选择 YAML 模板。模板由超级管理台统一管理。普通服务部署视图的“YAML 模板”列将名称与版本用 @ 连接，查询时拆分为完整名称和独立的 `--version`，不要把拼接值作为参数。模板定义可能与实际部署不同。查看实际部署 YAML 用[普通服务](services.md#部署视图与配置)或[大模型服务](lm-services.md#部署-yaml)的命令。

先执行 `ml context --agent`、`ml auth status --agent`，确认已登录、已选定业务、管理台为 WiseMLOps（mlops）且角色为超级管理员或超级管理员（只读）。在 WiseRec、普通用户或无法确认权限时停止模板查询，说明限制。此限制只适用于模板管理。

三个命令默认查询全部租户，显式 `-A` 范围相同。用户限定租户时只传 `--business-id`，限定当前租户时取当前业务编码。不切换登录业务，不与 `-A` 同传。继续查询时沿用所选记录的业务编码。

```powershell
ml yaml list -A --run-type python --status 优选 --agent
ml yaml list --business-id BUSINESS_ID --region REGION --risk-item 是 --agent
ml yaml list --name YAML_NAME --version VERSION --agent
ml yaml detail YAML_NAME --version VERSION --business-id BUSINESS_ID --agent
ml yaml detail YAML_NAME --version VERSION --business-id BUSINESS_ID --file FILE_PATH --agent
ml yaml risk YAML_NAME --version VERSION --business-id BUSINESS_ID --agent
```

- 列表默认第 1 页，每页 10 条，最多 200 条。支持 java、python，区域按当前环境名称或编码。状态可选（1）、优选（2）、禁选（0），风险项是（1）、否（0）。不支持 `--exact`，定位时核对完整名称和版本。
- 按 12 列展示当页，优先使用 display。serviceCount 和 lmsCount 分别是普通服务与大模型服务引用数。riskCount 大于零时加粗，riskParseError 为真时说明解析异常，缺失不可当作零。状态和风险独立判断。只查列表时不展开正文或风险，避免用含完整配置的 `-o json`。
- 正文和风险项可省略版本。遇到 YAML_TEMPLATE_AMBIGUOUS 时展示候选并等待选择，补充版本、业务编码、区域或运行环境后重查。禁止自动选首条或优选模板。
- 仅按要求取正文或风险，脱敏后分别用 YAML、JSON 代码块展示。风险项保留嵌套字段和异常原文。仅按用户要求用 `--file` 保存完整配置，目录须存在，不覆盖文件，保存后不回显正文。
