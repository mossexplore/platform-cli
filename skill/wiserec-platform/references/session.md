# 会话、业务切换与 Windows PowerShell 规范

权限拒绝或人工确认失败时，立即停止并原样展示 CLI 错误，不触发登录恢复。其他认证问题见 [SKILL.md](../SKILL.md)，证书或保活异常见 [故障排查](troubleshooting.md)。

## 环境与业务切换补充

用户要看业务目录时按部门分组，按 `childColumns` 中的 `tenants` 和 `tenants.teams` 展示租户和团队，依据 `selected` 标记当前选择。

- **登录与环境选择**。普通只读查询直接执行。用户要求登录当前环境时执行 `ml env connect --agent`，未绑定时请用户选择。用户指定登录环境时执行 `ml env connect NAME --agent`。精确标识直接定位，中文名或简称按可见候选匹配。即使有完全同名的环境，只要另有相似候选，例如“镜像环境”和“乌兰镜像环境”，都要展示全部候选，等待用户确认标识或序号。无匹配或授权查询失败时不猜测。
- **会话隔离**。同一登录环境的凭据跨会话共享，隔离会话的环境与业务选择独立。连接切换后若 Edge 登录失败，已切换的环境仍会保留。仅要求切换且不登录时用 `ml env use NAME --agent`。禁止将查询结果中的资源属性作为 NAME。
- **租户与团队切换**：
  - 仅切租户：`ml business TENANT_ID --agent` 或 `ml business use TENANT_ID --agent`。
  - 指定团队/部门：`ml business use --tenant TENANT_ID [--team TEAM_ID] [--department DEPARTMENT_ID] --agent`。
  - 核对当前租户/团队名称：`ml business show --agent`。
  - 业务目录缺失或失效：`ml business refresh --agent`（打开 Edge，工具超时 ≥ 600 秒）。
- **退出登录**：仅在用户明确要求或排障需要时执行 `ml logout --agent`（清除登录态，保留上次业务选择）。

## 定位 CLI

在 Windows PowerShell 中执行以下步骤（WSL 用户先切换到 Windows PowerShell）。若用户明确指定便携包，直接使用解压目录中 `ml.exe` 的绝对路径。

```powershell
$mlPath = Get-Command ml.exe -CommandType Application -ErrorAction SilentlyContinue |
    Select-Object -First 1 -ExpandProperty Path
if (-not $mlPath) {
    $installDir = Get-ItemPropertyValue -LiteralPath 'HKCU:\Software\WiseRec\CLIGo' -Name Path -ErrorAction SilentlyContinue
    if ($installDir) {
        $candidate = [IO.Path]::Combine($installDir, 'ml.exe')
        if (Test-Path -LiteralPath $candidate -PathType Leaf) { $mlPath = $candidate }
    }
}
if (-not $mlPath -and $env:LOCALAPPDATA) {
    $candidate = "$env:LOCALAPPDATA\Programs\WiseRecCLIGo\ml.exe"
    if (Test-Path -LiteralPath $candidate -PathType Leaf) { $mlPath = $candidate }
}
if (-not $mlPath) { throw '未找到 ml.exe，请检查 MSI 安装或提供便携包中 ml.exe 的绝对路径。' }
& $mlPath context --agent
```

最后一行已完成上下文预检，无需重复执行。后续用 `& $mlPath` 代替命令开头的 `ml`。若各次调用使用独立的 PowerShell 进程，复用已确认的路径字符串。程序已启动但返回错误时，按原始错误排查，避免换用其他副本重复执行。

## Windows PowerShell 避坑

- **引号规范**：含空格、反斜杠或英文逗号的值（如 `--select '1,3'`、`--directory 'D:\logs'`）**必须用单引号包住**。旧版 PowerShell（5.1 / <7.3）会剥离参数中的双引号：有文件参数时（`--from-file`、`--request-sample-file`）优先写文件传入；必须直接传 JSON 字符串（如 `--customize-config`）时把 `"` 转义为 `\"`，更新后核对平台实际值。
