# 大模型服务列表

大模型服务通常指部署 DeepSeek、Qwen 等开源大模型形成的推理服务。用户只说“服务”或“Qwen 服务”时，按[普通服务](services.md)查询。明确说“Qwen 大模型服务”时按模型名称查，明确说“服务名为 Qwen 的大模型服务”时按服务名称查。不要在两个模块之间复用 ID。

在目标环境登录并选择业务。WiseRec 和 WiseMLOps 使用相同命令，实际可用范围以环境授权为准。只读查询，无需位置参数。默认当前业务，未命中不自动切换模块或跨租户。仅当用户明确要求全部租户且未限定业务时，按[跨租户预检](../SKILL.md#查询范围与名称定位)核对超级管理员或超级管理员（只读）权限后加 `-A`。

```powershell
# 查询指定服务名称，核对返回的 lmsName，不传 --exact
ml lm-service list --name SERVICE_NAME --agent

# 查询指定模型的在线推理服务
ml lm-service list --model-name MODEL_NAME --inference-type online --agent

# 完成跨租户预检后按归属者和类型查询
ml lm-service list -A --owner OWNER --service-type custom --agent
```

可组合使用 `--service-version` 和以下筛选项，参数也接受对应中文名称。

- `--service-type` 支持 separate（PD 分离部署）、fusion（融合部署）、individual（多角色部署）、custom（自定义部署）、predict（推荐大模型部署）、predict_separate（推荐大模型分离部署）。
- `--infra-type` 支持 nuwa（云原生）、container（云化）。
- `--inference-type` 支持 online（在线推理）、offline（离线推理）。

默认第 1 页，每页 10 条，最多 200 条。按[列表展示规则](lists.md)使用 columns 和 display，保留 lmsId 与 businessId。状态 0 表示正常，1 表示异常。角色实例数和角色 Pod 数分别按返回顺序用 / 分隔。核对具体角色时读取 roleInstanceNumInfo 和 rolePodNumInfo 的原始键值。需要表格以外的完整记录时改用 `-o json`，去掉 `--agent`。
