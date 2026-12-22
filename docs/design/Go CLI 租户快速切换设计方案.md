# Go CLI 租户快速切换设计方案

## 1. 目标和命令

用户说“切换到某某租户”时，Agent 直接调用一次 `ml business use TENANT --agent`。WiseRec 和 WiseMLOps 均使用当前环境、当前账号的本地业务目录。CLI 在本地完成匹配与切换，正常路径无需 Agent 预查目录、登录状态或上下文，也不需要切换后再调用 show。优化目标是减少工具调用和传入模型的目录数据量。

| 命令 | 行为 |
| --- | --- |
| ml business use TENANT | 按租户完整 ID 或名称匹配，默认选择租户级业务 |
| ml business use --tenant TENANT_ID | 严格按 ID，适合确认候选及自动化脚本 |
| ml business TENANT_ID | 保留按 ID 切换的快捷命令 |
| ml business use | 保留部门、租户、团队的交互选择及 --search 部门过滤 |

位置参数与 --tenant 互斥。--department 限定部门 ID，--team 指定团队 ID 或标识，仅允许可用且业务编码有效的团队。未指定团队时，即使原选择为同租户的团队也切回租户级。明确指定团队或恢复上次业务时仍需核对原维度和业务 ID。

## 2. 本地匹配与歧义

在指定部门范围内，去除输入首尾空白，拒绝空输入。完整 ID 和完整名称区分大小写并行比较，同一条租户记录只计一次。唯一精确命中才直接切换。存在多个精确命中（包括 ID 与另一租户名称冲突）时不默认选择。无精确命中时，按 ID 或名称做大小写不敏感的子串匹配，只有一个模糊候选也需用户确认。严格 ID 入口不回退名称或模糊匹配。

| Agent 错误码 | 处理 |
| --- | --- |
| TENANT_AMBIGUOUS | 展示全部精确候选，请用户选择 |
| TENANT_CONFIRM_REQUIRED | 展示相关模糊候选，等待用户确认 |
| TENANT_NOT_FOUND | 说明未匹配，提示核对输入，不自动刷新目录 |

沿用 error 封装，返回 query 和 candidates，候选仅含 department_id、department_name、tenant_id、tenant_name。Agent 与非交互调用不等待输入。普通终端列出编号，输入序号选择，q 或 EOF 取消。Agent 展示候选表格，用户确认后用 --tenant 和 --department 对应到具体记录，保留显式团队条件。环境或账号变化时重新定位。

## 3. 状态与输出

沿用登录有效性、环境、账号、目录状态校验和写锁，等待用户输入前释放锁，确认后重新校验。全局模式更新本地业务选择，隔离会话只更新当前会话。无匹配、歧义未确认、取消及失效时不改选择。目标与当前选择完全相同时跳过重复保存。切换结果只代表本地上下文。

成功时 Agent 保留 department_id、tenant_id、team_id、businessId，附加名称与 status（switched 或 already_selected）。直接核对返回字段。只在恢复、团队定位或用户要求查看目录时按需查 business list。权限拒绝仍立即停止。

## 4. 示例和验收

```powershell
ml business use "TENANT_NAME" --agent
ml business use --tenant TENANT_ID --department DEPARTMENT_ID --agent
ml business use --tenant TENANT_ID --team TEAM_ID --agent
```

覆盖 ID、名称、同名、跨字段冲突、单个及多个模糊候选、无匹配、取消、重复选择、部门消歧、团队可用性与会话隔离。检查命令树、两种宽度帮助、手册及 Skill，验证正常路径无需前置目录调用。
