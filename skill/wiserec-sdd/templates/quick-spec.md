# Quick Spec

- spec_id: SPEC_ID
- track: quick
- mode: platform-ops
- scenario: platform-change
- stage: specify
- env: ENV
- business_id: BUSINESS_ID
- business_name: BUSINESS_NAME

## 目标与边界

- 一句话目标：
- 变更对象：
- 明确不改：

## 现状基线

由只读 `ml` 采集，不手抄凭据。

```powershell
ml context -o json
```

- 登录环境：
- 当前业务：
- 目标资源摘要：

## 执行步骤与回滚

| 步骤 | 类型 | product 风险 | 动作 | 回滚 |
| --- | --- | --- | --- | --- |
| S1 | read | 否 |  | 无 |
| S2 | write | 否 |  |  |

类型只能是 `read`、`code` 或 `write`。`platform-ops` 不得出现 `code`。

## 验收标准

| 检查项/命令 | 实际状态 | 通过/失败 |
| --- | --- | --- |
|  | 待执行 | 待执行 |

## 审阅

用户确认本规格前，阶段保持 `specify`，不执行写操作。确认后进入 `ready`。批准规格不替代逐条鉴权与确认卡片。
