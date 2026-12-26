# Verify

- spec_id: SPEC_ID
- stage: verifying
- env: ENV
- business_id: BUSINESS_ID

## 上下文复核

```powershell
ml context -o json
```

与 `meta.json.context` 不一致时停止验收，不切换环境。

## 验收对照

| 检查项/命令 | 实际状态 | 通过/失败 |
| --- | --- | --- |
|  |  |  |

## 产出资源

| 步骤 | 资源类型 | 资源 ID |
| --- | --- | --- |
|  |  |  |

## 结论

- 全部通过：将阶段置为 `done`
- 存在失败：保持 `verifying`，列出失败项与建议的只读复查命令
- 不在本文件写入凭据、Cookie、Token 或签名 URL
