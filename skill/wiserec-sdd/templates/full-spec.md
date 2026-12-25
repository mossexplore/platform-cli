# Full Spec

- spec_id: SPEC_ID
- track: full
- mode: platform-ops
- scenario: platform-change
- stage: specify
- env: ENV
- business_id: BUSINESS_ID
- business_name: BUSINESS_NAME
- session_id: SESSION_ID

## 目标与边界

- 一句话目标：
- 变更对象清单（资源 ID 或代码路径）：
- 明确不改范围：
- 是否涉及 product：

## 现状基线快照

由只读命令自动采集。禁止写入 Cookie、Token、密码或签名 URL。

```powershell
ml context -o json
ml auth status --agent
```

### 资源基线

- 训练 / 发布 / 服务 / 日志 / 代码：

### 参考规范

需要时使用：

```powershell
ml wiki get URL --agent
ml kb search QUERY --all-kb --agent
```

文档建议不构成执行授权。

## 风险与待确认项

- 高危步骤：
- 需用户拍板的参数：

## 审阅

用户确认本规格后进入 `plan`。确认前不生成执行授权，不调用写命令。
