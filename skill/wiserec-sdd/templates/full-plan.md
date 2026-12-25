# Full Plan

- spec_id: SPEC_ID
- stage: plan
- mode: platform-ops

## 步骤清单

| 步骤 | 标题 | 类型 | product 风险 | 命令或路径 | 回滚 |
| --- | --- | --- | --- | --- | --- |
| S1 | 复核基线 | read | 否 | `ml context -o json` | 无 |
| S2 |  | write | 否 |  |  |

类型只能是 `read`、`code` 或 `write`。`code` 仅允许出现在已确认的 `code-and-platform` 模式，且路径必须落在 `allowed_paths`。

## 高危标记

- `prod_risk=true` 的步骤：
- 写前复述要点：环境、账号、业务、目标 ID、关键参数

## 回滚方案

按已执行写步骤给出可执行回滚，不在本阶段实际执行回滚命令。

## 审阅

用户确认本计划后阶段置为 `ready`。批准计划不替代 `access-service` 鉴权、`dsh-confirm-v1` 确认卡片或 `product` 写前复述。
