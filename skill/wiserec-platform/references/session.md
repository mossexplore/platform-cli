# 会话、业务切换与 Windows PowerShell 规范

权限拒绝或人工确认失败时按[核心红线](../SKILL.md#核心红线)立即停止，不触发登录恢复。其他认证问题见 [SKILL.md](../SKILL.md)，证书或保活异常见 [故障排查](troubleshooting.md)。

## 环境与业务切换补充

用户要看业务目录时按部门分组，按 `childColumns` 中的 `tenants` 和 `tenants.teams` 展示租户和团队，依据 `selected` 标记当前选择。

- **DSH 入口**。用户单独发送 `/wiserec-platform` 表示登录当前环境。按本次会话能否调用 `wiserec_login` 分流，不代发 `/ml-login`。附带具体任务时按原意处理，例如 `/wiserec-platform 查询训练任务` 直接执行 `ml train list --agent`，不预先登录。
- **平台登录**。用户明确请求平台登录时优先使用会话已提供的 `wiserec_login` 工具。普通只读查询仍直接执行业务命令。
  - “帮我登一下镜像环境” → 调用 `wiserec_login`，参数为 `{"environment":"镜像环境"}`。单独发送 `/wiserec-platform` 时传 `{}`，等待工具复用凭据、重新连接或弹窗选环境。工具名不是终端命令。不要从资源字段推断目标。
  - 等待工具结果，以用户实际选中的环境为准。用户取消或工具未成功时停止，不自动改用其他方式登录。用户也可自行点击「WiseMLOps环境」或输入 DSH 命令 `/ml-login sit`。不要代替用户发送斜杠命令。
  - 仅登录时直接回复实际结果。复合任务先核对环境，用户选择与原目标不一致时暂停并确认。工具结果缺少业务信息且任务需要核对时用 `ml context --agent`，后续遵守原有预检与确认要求。
- **未提供登录工具时**，直接使用 CLI，不探测插件或版本。
  - “帮我登一下镜像环境” → `ml env connect '镜像环境' --agent`。把目标作为一个参数交给 CLI 匹配，不预查列表，不自行推断标识。精确标识直接定位。
  - 单独发送 `/wiserec-platform` 或要求登录当前环境 → `ml env connect --agent`。仅当未绑定环境（`ENV_NOT_BOUND`）或指定目标不存在（`ENV_NOT_FOUND`）时，执行一次 `ml env list --agent`。
  - 在会话中按返回顺序编号，列出状态为“已授权”“登录使用中”“登录已过期”的环境，展示环境标识、环境名、管理台类型和完整管理台地址。授权查询失败或没有可选项时说明原因并停止。即使只有一项也等待用户明确选择，不使用全局默认环境。
  - 用户选择序号或标识后，在同一会话用该行的精确标识执行 `ml env connect NAME --agent`。选择不明确时请用户确认，取消时停止。
  - 若返回 `ENV_AMBIGUOUS`，即使有完全同名的环境，也按 `error.candidates` 的顺序列出全部候选，例如“镜像环境”和“乌兰镜像环境”。不再查列表。等用户选择标识或序号后，在同一会话用对应的 `environment` 作为 NAME 执行 `ml env connect NAME --agent`。
  - 仅登录时，连接成功就回复，例如“已登录镜像环境（mirror），尚未选择业务。” `loginReused=true` 表示已复用有效凭据，`ready=false` 表示尚未绑定业务，无需重新登录或查业务目录。
  - “登录 SIT 并查询训练任务” → 先连接 SIT，若 `ready=true` 且业务符合目标，直接执行 `ml train list --agent`。需要选择业务时按下方规则处理。写操作、长任务及跨租户查询仍须完成规定检查。
- **登录连接失败**。连接复用有效凭据时跳过预检。需要打开 Edge 时，最多用 5 秒检查 TCP 端口，不发 HTTP 请求或进行 TLS 握手。裸 `IP:端口` 按 HTTP 打开，显式 HTTPS 地址沿用 HTTPS。首次导航请求最多等待 15 秒。若 Edge 显示证书警告，提示用户核实并自行处理，沿用原登录超时等待，不另开窗口。遇到 `ENV_UNREACHABLE` 或 `EDGE_START_FAILED`，停止当前流程，提示用户按错误信息检查。用户确认恢复后再执行原命令一次，禁止自动重试、换命令或换环境。若用户确认 Edge 能打开同一地址且明确要求跳过直连检查，可按原命令加 `--skip-preflight` 执行一次，例如 `ml env connect ENV_NAME --skip-preflight --agent`。不要自动添加该选项。
- **会话隔离**。同一登录环境的凭据跨会话共享，隔离会话的环境与业务选择独立。连接切换后若 Edge 登录失败，已切换的环境仍会保留。仅要求切换且不登录时用 `ml env use NAME --agent`。禁止将查询结果中的资源属性作为 NAME。
- **退出登录**：仅在用户明确要求或排障需要时执行 `ml logout --agent`（清除登录态，保留上次业务选择）。

## 查看登录状态模板与租户引导

当用户发送「查看登录状态」时，在同一条命令中执行 `ml context --agent` 与 `ml auth ping status`（纯本地读取），严格按以下固定 7 行表格输出，保证整齐且快速，不输出本地路径或会话文件等内部调试字段：

```markdown
### 当前登录状态

| 项目 | 值 |
| --- | --- |
| 环境标识 | `<当前环境>` |
| 环境名 | <环境名称> |
| 管理台类型 | <管理台> |
| 当前租户/团队 | <当前租户> / <当前团队>（未绑定填 `未绑定`，未登录/过期填 `—`） |
| 登录状态 | 有效（到期时间：<登录到期时间>）或 已过期（<登录到期时间>）/ 未登录 |
| 是否开启自动保活 | 已开启 / 等待选择业务 / 未开启 / 已手动停止（取自 `ml auth ping status`） |
| CLI版本 | <CLI 版本> |
```

按登录与租户绑定情况补充下方引导，**追求响应快、结论准，不展开团队列表，不遍历统计总租户数或全部部门**：

- **已登录且已绑定租户**：仅输出上述 7 行表格即可，不追加多余说明。
- **已登录但未绑定租户**：执行一次 `ml business list --agent` 后按可见租户数量处理：
  - **仅有 1 个可用租户**：直接执行 `ml business use --tenant TENANT_ID --department DEPARTMENT_ID --agent` 自动完成租户级绑定；核对成功后输出已绑定状态的 7 行表格，并在表格下方补一句：`已自动绑定唯一可用租户 **<租户名称>**。`
  - **2～5 个可用租户**：输出 7 行表格（`当前租户/团队` 填 `未绑定`，`是否开启自动保活` 填 `等待选择业务`），下方紧接引导语「当前尚未绑定租户，请回复序号或租户名称完成绑定（绑定后自动开启保活）：」及 3 列表格（`序号 | 租户名称 | 租户 ID`）。
  - **超过 5 个可用租户（或目录较长）**：**禁止逐条计数、禁止统计总租户数、禁止汇总所有部门**；输出 7 行表格后，直接从靠前的可见项中快速选取 **3～5 个租户**，下方紧接引导语「当前有多个可用租户，以下为部分示例（直接回复目标租户名称、简称或 ID 即可切换，例如「切换到推荐平台」，绑定后自动开启保活）：」及 2 列表格（`租户名称 | 租户 ID`，不带序号列）。
  - **目录异常或权限拒绝**：按核心红线原样说明原因并停止，不自动刷新目录或循环重试。
- **未绑定环境 / 未登录 / 登录已过期**：输出 7 行表格后，下方提示「请点击右上角「WiseMLOps环境」或输入 `/ml-login` 重新登录。」

## 业务选择与恢复

普通只读查询沿用当前业务。用户指定目标时，已有信息足以确认一致就直接继续。需要核对当前选择时，`ml business show --agent` 返回 `department_id`、`tenant_id`、`team_id`、`businessId`，不返回名称。核对名称用 `ml context --agent` 的“当前租户”“当前团队”，或按 ID 对照业务目录。

明确要求切换租户时，直接将用户提供的租户 ID 或名称作为单个参数执行 `ml business use TENANT --agent`，不前置查询。完整名称或 ID 唯一匹配时直接切换，未指定团队时选择租户级。返回 `switched` 表示已切换，`already_selected` 表示原本已选中。不要无参数调用 `ml business use --agent`。

仅在未指定目标、需要定位团队或恢复原选择时，按需用 `ml business list --agent` 查看当前环境的目录和 `selected`。目录缺失或失效时用 `ml business refresh --agent` 刷新后重查（打开 Edge，超时至少 600 秒）。权限拒绝（含 HTTP 403）或人工确认失败立即停止，禁止换业务重试。

| 目标 | 选择方式 | 预期结果 |
| --- | --- | --- |
| 明确选择租户级 | `ml business TENANT_ID --agent` 或 `ml business use TENANT --agent` | `team_id` 为空，`businessId` 等于租户 ID |
| 指定团队 | `ml business use --tenant TENANT_ID --team TEAM_ID --agent`，使用该租户下 `status=available` 且有业务 ID 的团队，传团队的 `id` | `team_id` 等于团队 ID，`businessId` 等于该团队的 `businessId` |

- 恢复上次业务时，在同一环境和账号下匹配原选择维度、部门、租户、团队和 `businessId`。原团队不可用时不退回租户级。跨租户定位后按目标记录的 `businessId` 匹配目录，不把业务 ID 直接当作租户或团队 ID。
- `TENANT_AMBIGUOUS` 表示精确命中多个业务范围，`TENANT_CONFIRM_REQUIRED` 表示仅部分匹配。按 `error.candidates` 原顺序用表格列出序号、部门名称和 ID、租户名称和 ID，说明原选择未变。即使仅一个部分匹配也等用户选择。不要额外查询完整目录。
- 用户确认后，将序号映射回先前候选，执行 `ml business use --tenant TENANT_ID --department DEPARTMENT_ID --agent`，团队级保留 `--team TEAM_ID`。仅在当前环境、账号和会话未变时复用候选。环境或账号变化时重新定位，不能沿用旧序号。
- `TENANT_NOT_FOUND` 时提示核对名称或 ID，不自动刷新或更换环境。用户明确给出严格 ID 时可以用 `--tenant`，不会匹配名称。
- 切换成功后直接核对返回的四个 ID 与目标是否一致，无需重复执行 `show`。字段缺失或不一致时停止后续业务操作，说明差异。切换成功仅表示本地选择已更新。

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
$mlPath
```

单独定位时，以上脚本只输出路径。首次任务是平台登录时，可将末行 `$mlPath` 换成对应的登录命令，例如 `& $mlPath env connect '镜像环境' --agent`，在同一次 PowerShell 调用中完成定位和登录。仅传入提取并安全引用的环境名称或标识，不拼接用户原话。

后续按[按需认证与登录](../SKILL.md#按需认证与登录)选择命令，用 `& $mlPath` 代替命令开头的 `ml`。若各次调用使用独立的 PowerShell 进程，复用已确认的路径字符串。程序已启动但返回错误时，按原始错误排查，避免换用其他副本重复执行。

## Windows PowerShell 避坑

- **引号规范**：含空格、反斜杠或英文逗号的值（如 `--select '1,3'`、`--directory 'D:\logs'`）**必须用单引号包住**。旧版 PowerShell（5.1 / <7.3）会剥离参数中的双引号：有文件参数时（`--from-file`、`--request-sample-file`）优先写文件传入；必须直接传 JSON 字符串（如 `--customize-config`）时把 `"` 转义为 `\"`，更新后核对平台实际值。

## 安装目录与配置路径

Windows 用户可用 `ml context` 核对重定向后的配置路径。MSI 修复和升级会整体替换 `wiserec-platform`，卸载会清理该目录。不要将用户文件保存在此目录。需要重定向时请使用上级 `skills` 目录。

## 升级 CLI

WiseRec 和 WiseMLOps 均可使用。沿用当前登录环境和已选业务，由权限系统确定推荐版本。只查看本机版本用 `ml --version`。检查更新执行 `ml upgrade --check --agent`，不下载。旧客户端缺少命令时提示从管理员取得 MSI 手动过渡。

1. 本机安装需要 Windows x64 交互桌面及当前用户的 MSI 安装。提醒用户先结束其他 CLI 任务、将个人文件移出 `wiserec-platform`。安装会暂停保活、替换 Skill 并更新 `/ml`，保留配置和登录信息。
2. 用户要求升级时运行 `ml upgrade --agent`。明确要求强制升级或同版本重装时运行 `ml upgrade --force --agent`。禁止降级，不能同时使用 `--check` 与 `--force`。
3. `current` 或 `newer` 表示无需安装，`available` 表示检查到更新。`starting` 仅表示已交接。记住 `task_id` 和 `state_file`。每 3～5 秒按原路径只读加载 UTF-8 JSON，核对任务 ID。PowerShell 用 `Get-Content -LiteralPath $stateFile -Raw -Encoding UTF8 | ConvertFrom-Json`，路径作为数据传入，不执行文件中的内容。
4. `waiting_install` 时告诉用户在安装窗口自行阅读并同意协议，按提示安装或确认重装。继续等待，无需用户回复。`checking_version` 时仍等待，不启动其他 CLI 命令。长时间无变化时提醒检查安装窗口。会话恢复时沿用原任务，文件丢失、任务不符或结果不明时报告未确认，不重新发起。
5. 仅在 `success`、`msi_exit_code` 为 0 且 `actual_version` 与推荐版本数值一致时执行 `ml --version`。三段版本按末尾补零比较。匹配后报告升级前、目标和实际版本。相同版本须说明重新安装成功。路径不一致时提示使用 `where.exe ml` 排查。不能由 CLI 版本推断附加资源都已更新。
6. `canceled` 表示用户取消，`restart_required` 提醒重启后复核，`failed` 报告原因和可用日志路径。不要暴露签名链接或自动重试。权限拒绝按主 Skill 立即停止。
