# 会话、业务切换与 Windows PowerShell 规范

基础上下文检查与登录闭环见 [SKILL.md](../SKILL.md)；遇到报错、权限拒绝、CA 证书或保活异常见 [troubleshooting.md](troubleshooting.md)。

## 环境与业务切换补充

- **环境切换（防同名/相似名误切）**：
  - 与当前环境相同时不重复切换；用户直接给出精确英文 `环境标识`（如 `mirror`、`mlops-mirror`）时直接执行 `ml env use NAME --agent`。
  - 用户给出中文名或简称时，先执行 `ml env list --agent`，对输入去首尾空格、忽略英文大小写，并同时提取去掉末尾“环境”二字的核心词（如“镜像环境”→“镜像”、“乌兰镜像环境”→“乌兰镜像”），在 `items` 中召回所有 `环境名` 包含该核心词（或 `环境标识` 匹配）的候选：
    1. **仅命中 1 条**（无其他相似环境）：直接用其 `环境标识` 执行 `ml env use NAME --agent`。
    2. **命中 ≥ 2 条（即便其中 1 条与输入完全同名）**：若用户同一句话中明确限定了管理台类型（如 `WiseMLOps` / `搜推广`）且按 `管理台类型` 过滤后仅剩 1 条，直接切换；**否则暂停执行 `ml env use` / `ml login`**，按「精确同名且已授权 → 其他已授权 → 默认可见/未授权」排序，编号列出全部候选的 **`环境名`、`环境标识`、`管理台类型`、`状态`**，仅在用户回复序号或 `环境标识` 确认后再切换。
    3. **命中 0 条**：展示全部可用环境请用户核对选择。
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
