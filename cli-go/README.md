# WiseRec CLI Go 客户端

从 [v1.1.7 Release](https://github.com/mossexplore/platform-cli/releases/tag/v1.1.7) 下载 Windows x64 MSI 或便携 ZIP。公开附件内置仓库示例配置，实际内网环境需使用获准分发的配置重新构建。

Go 客户端使用独立版本，由根目录 `versions.toml` 的 `components.cli_go` 管理。运行 `build.cmd` 或 `build-release.ps1` 时，打包脚本会自动同步 Go 版本文件。Windows x64 安装后使用同一套 `ml` 命令和 WiseRec Platform Skill。支持范围用 `ml tree --all` 核对，实际参数用子命令的 `--help` 核对。

Go 的各级 `--help` 随 EXE 分发，采用 Python CLI 的用法、说明和面板布局，参数及子命令以 Go 的实际支持范围为准。维护时可在安装了历史 CLI 依赖的 Python 环境中运行 `python cli-go/scripts/sync-python-help.py`，从只读的 `cli-python/` 生成帮助文案。详见 [仓库维护规则](../AGENTS.md)。

## 模型构建权限规则迁移

分发新 CLI 前，在各环境核对权限系统的禁止、需人工确认清单，以及 CLI 打包配置的 `command_policy.deny`。旧路径不再参与匹配，需先按原限制范围补齐新规则并验证。旧客户端仍在使用时保留其规则。仅配置了 `ml model-build` 整组的无需修改。

| 旧规则 | 新规则 |
| --- | --- |
| `ml model-build experiment`、`ml offline experiment` 及下级路径 | `ml model-build exp`，保留下级路径 |
| `ml offline` | `ml model-build exp` |
| `ml model-build continuous` 及下级路径 | `ml model-build ct`，保留下级路径，以下特殊情况除外 |
| `ml model-build continuous job`、`ml model-build continuous job latest` | `ml model-build ct exec detail latest` |

一次受控 CLI 调用只需人工确认一次。各项受控关联查询仍独立鉴权、复查和审计，权限系统可按调用 ID 核对。

## 一键打包

同时构建 ZIP 和 MSI 时，请在 Windows x64 上准备 Go 1.25 或以上、Python 3.12、.NET SDK 和 WiX Toolset 5.0.2。**先安装 .NET SDK，再安装 WiX。**

在 PowerShell 中从仓库根目录进入 `cli-go`。本节后续命令都在该目录执行。安装工具后重新打开终端时，请先回到 `platform-cli\cli-go`。

```powershell
Set-Location .\cli-go
```

### 1. 安装并验证 .NET SDK

在 PowerShell 中运行以下命令，安装 .NET 10 SDK。也可以从微软页面下载 Windows x64 的 **SDK 安装程序**。[微软 .NET SDK 安装说明](https://learn.microsoft.com/en-us/dotnet/core/install/windows)

```powershell
winget install --id Microsoft.DotNet.SDK.10 --exact --architecture x64
```

安装后关闭并重新打开 PowerShell，再运行 `dotnet --list-sdks`。如果没有列出 SDK，请检查安装结果。如果仍提示找不到 `dotnet`，先确认 `C:\Program Files\dotnet\dotnet.exe` 是否存在；若存在，把 `C:\Program Files\dotnet` 加入 PATH 后重开终端。

### 2. 安装并验证 WiX

确认 `dotnet --list-sdks` 列出了 SDK 后，在同一个 Windows 用户账号下运行：

```powershell
dotnet tool install --global wix --version 5.0.2
wix --version
```

如果 WiX 已安装但 PowerShell 找不到 `wix`，重新打开终端。若仍找不到，把 `%USERPROFILE%\.dotnet\tools` 加入用户 PATH 后重开终端。

### 3. 安装 Go 并检查 Python

下载 Go 1.25 或以上的 Windows x64 安装包，文件名以 `windows-amd64.msi` 结尾。双击安装后重新打开 PowerShell。如果使用 VS Code 内置终端，请重启 VS Code。 [Go 官方下载](https://go.dev/dl/)

```powershell
go version
python --version
```

预期 `go version` 显示 Go 版本及 `windows/amd64`，`python --version` 显示 `Python 3.12.x`。如果找不到 `python`，安装 Python 3.12 时勾选将 Python 加入 PATH，然后重开终端。

如果 PowerShell 提示找不到 `go`，用默认安装路径检查：

```powershell
& "$env:ProgramFiles\Go\bin\go.exe" version
```

如果能打印版本，把 `C:\Program Files\Go\bin` 加入 Windows 用户 `Path`，重新打开终端后再运行 `go version`。如果文件不存在，请核对 Go 是否安装成功，或按实际安装目录检查。

### 4. 准备配置并打包

已有当前目录的 `config.json` 时，直接检查其中的平台地址和权限服务配置。

```powershell
if (-not (Test-Path .\config.json)) {
    Copy-Item .\config.example.json .\config.json
}
notepad .\config.json
```

推理资源集群的区域与集群环境可按登录环境配置。在打包用 `config.json` 的各 `profiles` 对象中填写 `"mep_resource_cluster": {"region": {"区域名称": "区域编码"}, "env": {"环境名称": "环境编码"}}`，按管理台实际值替换示例。名称和编码须非空且映射唯一。切换登录环境后，`ml mep-cluster list --help` 自动显示对应枚举。修改映射后需重新打包。省略映射时仍可查询列表。

内网 Wiki 文档读取独立于共享知识库。打包前将本地 `config.json` 中 `wiki.url_prefixes` 换为企业允许的 HTTPS 文档目录前缀数组，`wiki.cli_install_url` 换为可直接访问的 HTTPS 安装指南或留空。不要使用带凭据的地址。省略 `wiki` 或使用空数组时不自动读取链接。`ml wiki status` 仍可检查本机工具。修改地址后需重新打包。

`ml wiki login` 在 Windows 独立控制台运行 wiki-cli 登录，默认每 3 秒检查一次认证状态。打包配置 `wiki.login_timeout` 使用正整数秒，默认 300 秒，与浏览器登录超时的毫秒单位不同。未认证且无法打开窗口时请在本机执行 `wiki auth login`。

`wiki.cli_install` 可选。打包前将 `market_registry` 换为企业 npm 市场的 HTTPS 地址，设置 `version`、`legacy_before_version` 和 `timeout`（默认 600 秒）。旧配置中的 `steps` 不会执行。缺少市场地址时只提供手动安装入口。Windows 下 `ml wiki install` 确认后全局安装市场插件并持久设置 npm 的 `@aimarket` 作用域源。失败时由用户打开 `cli_install_url` 手动处理。详见[内网 Wiki 设计方案](../docs/design/内网%20Wiki%20链接识别与%20wiki-cli%20原文读取设计方案.md)。

在打包用的 `config.json` 顶层用 `default_visible_environments` 配置允许所有人查看的环境标识，例如 `["dev"]`。标识须取自 `profiles[].name`。缺省或为空时，`ml env list` 只在实时查询确认授权后列出环境。

普通终端的受控命令确认卡片按打包配置顶层的 `environment_colors` 设置环境标签颜色。键为 `profiles[].name`，例如 `{"product":"warning","sit":"success","uat":"info"}`。支持 `warning`、`danger`、`success`、`info`、`neutral`，未配置或未知颜色显示灰色。此配置独立于 DSH 插件的 `environmentColors`，修改后需重新打包。设置非空 `NO_COLOR` 可使用纯文本提示。

保存配置后，在资源管理器中双击 `cli-go\build.cmd`。它会读取同目录的 `config.json`，生成 ZIP 和 MSI。窗口会实时显示资源准备、配置校验、Go 编译、WiX 打包和 ZIP 压缩的步骤及工具输出，完成后显示产物路径或失败原因。每次构建在 `cli-go\dist\` 下创建新的输出目录。如果之前已把离线模块缓存解压到 `cli-go\dist\go-module-cache`，双击脚本会默认复用它。

从 PowerShell 打包时，也可以执行以下命令。

```powershell
.\scripts\build-release.cmd -ConfigPath .\config.json
```

也可使用 `./scripts/build-release.ps1`。从终端打包时加 `-Verbose` 可显示同样的详细输出。未传入 `-ConfigPath` 时，构建脚本只读取 `cli-go/config.json`，与启动脚本时的工作目录无关。传入 `-ConfigPath PATH` 时只使用指定文件。文件不存在时构建会停止。只打 ZIP 时加 `-PortableOnly`，也可在装有 PowerShell 的 macOS 或 Linux 上执行。默认输出在 `cli-go/dist/`，可用 `-OutputDirectory DIR` 指定其他目录。构建脚本校验环境和权限配置并编译进 `ml.exe`。更新这些配置需重新出包。构建输入请使用获准分发的环境信息，密码、Token 等秘密由服务端管理。

| 产物 | 内容 |
| --- | --- |
| `wiserec-cli-VERSION-windows-x64.zip` | 含部署配置的 `ml.exe`、正式 Skill 和 `/ml` 资源、`release.json` 和本说明 |
| `wiserec-cli-VERSION-windows-x64.msi` | 同一个 `ml.exe`、正式 Skill 和 `/ml` 的每用户安装包 |

开发时只需裸 EXE，可运行 `./scripts/build-windows.ps1 -OutputDirectory ./dist/exe -ConfigPath ./config.json`。命令使用相同的配置读取规则，生成的 EXE 可单独运行。

### Go 依赖下载超时

如果打包时请求 `proxy.golang.org` 超时，可在能联网的机器上准备离线缓存。先将当前终端的 `GOMODCACHE` 指向一个新的空目录，再从同一版本的 `cli-go` 目录执行 `go mod download` 和 `go mod verify`。将新缓存中的 `cache/download` 放进 ZIP，压缩包根目录应为 `cache/`，内部保留 `download/`。

拿到离线 Go 模块缓存 ZIP 后，在 Windows 的 `platform-cli\cli-go` 下运行。将 `CACHE_ZIP_PATH` 替换为压缩包路径。

```powershell
$modCache = Join-Path (Get-Location).Path 'dist\go-module-cache'
Expand-Archive -LiteralPath 'CACHE_ZIP_PATH' -DestinationPath $modCache
$env:GOMODCACHE = $modCache
$env:GOPROXY = 'off'
go mod download
go mod verify
```

两条 `go mod` 命令成功后，在同一个 PowerShell 窗口运行 `.\scripts\build-release.cmd -ConfigPath .\config.json`。这些环境变量只在当前窗口生效。若仓库的 `go.mod` 或 `go.sum` 更新，请准备与新提交匹配的缓存。

## MSI 安装、升级与卸载

1. 双击 MSI，或通过 `msiexec` 安装。阅读「WiseRec CLI 与 Skill 使用规范」并勾选同意后才可继续。选择「不同意并退出」会取消本次安装。控制面板和 Windows“已安装的应用”中的名称为 **WiseRec CLI**。安装范围为当前用户，程序位于 `%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`。
2. 如果用户 PATH 中已有旧版 WiseRec Python 安装器注册的入口，MSI 会自动移除该条目并继续安装。旧版程序、配置和登录数据会保留。安装失败回滚时会恢复移除的旧入口。
3. 检测到同版本时，安装器会在确认使用规范后询问是否覆盖。打开重新打包的 MSI 时，选择「卸载并安装」，Windows Installer 会自动移除旧包并安装新包。再次打开已安装的同一份 MSI 时，选择「重新安装」会覆盖重装程序和 Skill。两种操作均保留环境配置和登录数据，点击「取消」会保留现有安装。
4. 安装进度条会显示检查环境、安装 CLI、配置命令和安装 Skill 等阶段。完成窗口会显示安装的 CLI 版本。点击「确定」后，重新打开终端与 Agent，再运行 `where.exe ml`、`ml --version` 和 `ml context -o json` 核对入口、版本和配置路径。

系统 PATH 中的冲突由管理员调整。其他工具目录中的 `ml` 需要手动核对，以免删除它们共享的 PATH 条目。PowerShell 别名或函数可用 `Get-Command ml -All` 检查。

```powershell
msiexec /i "PATH_TO_MSI"
where.exe ml
ml --version
ml context -o json
ml tree --all
```

升级或卸载前，结束仍在执行的 Go 命令，并对正在保活的环境运行 `ml auth ping stop`。运行更高版本 MSI 并确认使用规范即可升级。旧版 CLI 发起升级时若提示需确认使用规范，请下载并双击 MSI。修复可在 Windows“已安装的应用”中操作，或执行 `msiexec /fa "PATH_TO_INSTALLED_MSI"`。卸载可在同一界面执行，或运行 `msiexec /x "PATH_TO_INSTALLED_MSI"`。批量静默安装或升级时，部署方先阅读并确认使用规范，再传入 `WISECLI_ACCEPT_USAGE_TERMS=1 /qn /norestart /l*v "PATH_TO_LOG"`。修复和卸载可直接使用 `/qn`。CLI 安装完成后分别安装 Skill 和注册 `/ml`。Skill 写入失败时，交互安装会提示「Skill 安装失败」并列出出错目录。`/ml` 写入失败时会提示「/ml 命令注册失败」。各阶段独立执行，CLI 和 PATH 入口可继续使用。可使用上述修复命令重试，也可解压同批便携 ZIP，按下方目录说明手动复制 `agent/` 中的 Skill 和快捷命令。静默安装可从 MSI 日志查看 Skill 安装结果。升级拒绝降级覆盖。卸载移除 MSI 安装的程序、PATH 条目、Skill 和快捷命令，保留两套客户端的配置和登录数据。恢复使用 Python 时先卸载 Go MSI，再恢复 Python PATH 或重跑 Python 安装包。

Windows 安装程序会解析程序目录、Skill 和快捷命令父目录中的目录联接、符号链接及同名 `.lnk` 快捷方式。CLI 也会解析 `%APPDATA%\ml-go-preview` 及其上级目录。真实目录优先，快捷方式目标须已存在且可访问。请将登录数据保存在仅本人可访问的目录。使用 `where.exe ml` 和 `ml context` 核对实际路径。Agent 还需能读取重定向后的目录。

**请将个人文件放在 `wiserec-platform` 之外。** 安装、修复和升级会整体替换该目录，卸载会清理整个目录，包括自行添加的文件。可以重定向 `skills`，请勿将 `wiserec-platform` 本身设为链接。共享的 `commands` 目录只清理 `ml.md` 和历史入口 `ml-lab.md`。旧资源优先移入 Windows 回收站，系统不支持回收时会直接删除。卸载保留 CLI 配置和登录数据。

MSI 将 Skill 写入 `~/.agents/skills/wiserec-platform` 和 `~/.cac/skills/wiserec-platform`，将 `/ml` 快捷命令写入 `~/.config/opencode/commands/ml.md` 和 `~/.cac/commands/ml.md`。这些位置均相对当前 Windows 用户主目录，安装无需设置 `OPENCODE_CONFIG_DIR`。修复、升级和卸载使用这些固定位置。MSI 在默认目录停用历史 `ml-lab.md` 和旧 Skill 入口。历史自定义目录中的文件由用户自行管理。

### 检查更新、升级和重装

登录并选择业务后，使用 `ml upgrade --check` 查询当前环境和业务的推荐版本。`ml upgrade` 有更新时自动下载并打开 MSI。`ml upgrade --force` 还允许同版本重新下载安装，不能降级。用户本人在 Windows 安装窗口同意使用规范和重装提示。终端遇到版本过低或禁用时可确认进入同一流程，安装后自行重试原命令。

管理员需先部署支持主动查询的权限服务，在版本管理的策略管理中同时设置推荐版本和“升级说明地址”。使用经证书验证的 HTTPS 权限服务及 MSI 直链，支持无后缀的 OBS 对象和带签名参数的链接。下载复用训练日志的代理规则，不输出签名链接。只检查更新不会启动安装。

`ml upgrade --agent` 返回 `starting` 时，原进程退出以释放程序文件。按返回的 `task_id` 及 `state_file` 等待独立进程写入结果。确认 MSI 退出码为零、状态为 `success`，再以 `ml --version` 复核。只检查更新可用 `ml upgrade --check --agent`。便携 ZIP 请手动更新。

## 便携 ZIP

解压后在 PowerShell 中用 `.\ml.exe` 或绝对路径调用。这种方式可与 Python CLI 并行试用。解压不会修改系统、注册 PATH 或安装 Skill。需要在当前终端用 `ml` 时，可临时把解压目录放到该终端 PATH 首位，再用 `where.exe ml` 核对。

```powershell
.\ml.exe --version
.\ml.exe context -o json
$env:Path = "$(Get-Location);$env:Path"
ml --version
```

## 首次使用与状态

首次运行需要配置的命令时，`%APPDATA%\ml-go-preview\config.json` 写入形如 `{"current":"dev"}` 的环境选择。新版首次读取旧配置时，只保留仍在 EXE 内置列表中的 `current`；旧环境已移除、文件缺失或无法解析时，使用包内默认环境。`ml env use NAME` 只能选择内置列表中的环境。登录、业务选择、浏览器会话和历史也在独立 Go 用户目录内。MSI 与便携 Go 客户端共用这一套 Go 状态。Python 客户端仍使用 `%APPDATA%\ml\`。浏览器登录依赖已安装的 Microsoft Edge。

```powershell
ml env list
ml env use NAME
ml login
ml auth status
ml business show
```

如需切换业务，执行 `ml business use --tenant TENANT_ID`。Go 业务命令需要启用在线权限校验，并配置可访问的权限服务。在线鉴权会将显式参数（含密码、Token 和内联脚本）以明文记入调用日志，超过 16,384 个字符时截断。请避免通过命令行传入凭据。需要企业 CA 时，由出包人员在构建配置中设置 `access_control.ca_source` 与 `ca_file`。权限服务收到 Go 的独立版本，请按实际准入规则验证环境。

## DeepSeek Harness 保活

DeepSeek Harness 的自动保活由 [Windows Desktop 宿主插件](../dsh-plugin/wiserec-cli/README.md) 调度，插件独立打包。终端继续使用 CLI worker。用 `ml auth ping tick --capabilities` 确认 CLI 构建具备插件接口，用 `ml auth ping status` 检查插件报到与最近平台确认。

## 通信工具

`ml message status` 检查本机工具和身份。Windows DSH Desktop 搭配 WiseRec 插件 0.0.4 可在会话内使用 `ml message pick --text-stdin`，搜索并选择联系人或群组，选择后通过 `send user` 或 `send group` 发送文本、图片或文件。用 `--image LOCAL_PATH` 发送本地图片，用 `--file LOCAL_PATH` 发送文件。附件只显示文件名，不支持同时发送正文或提醒成员。单独搜索不发送。发送操作不要自动重试。

DSH 可通过上次核验的身份定位常用接收对象。发送前重新核对账号和环境，通信工具明确支持自动刷新时，由发送命令触发刷新。确认通道和附件核验仍然有效。

DSH 自然语言发送由 `wiserec_message_send` 先打开卡片，用户确认后才发送。配置使用受信任的 Go CLI 构建输入 `config.json`，不从用户目录的环境选择文件加载外部命令。迁移时将原节点改为 `message`，保留原安装及超时设置，新增显示名 `name`、命令名 `cli` 和可选的联系人账号字段 `account_field`（默认 `accountId`）。若实际字段不同必须填写，群号固定取 `groupId`。通过两种只读搜索验证映射。Windows 的 npm 启动器建议填写 `install.package`，带作用域的包须提供完整包名，即使禁用安装也可用于定位入口。

自动安装需填写 `install.package`，并读取构建输入 `config.json` 的 `message.install`。替换示例域名，填写可信 HTTPS npm 仓库 registry 和手动指南 install_url，显式启用 enabled。默认校验证书，优先配置企业 CA。version 为空使用仓库默认版本。安装和登录默认分别等待 600 秒和 300 秒。独立登录在 CMD 中完成，凭据由外部工具管理。原生工具仍通过命令行接收正文。

## 验证范围

在 `cli-go` 下运行 `go test ./...` 和 `go vet ./...`。独立的 [Windows 打包工作流](../.github/workflows/cli-go-windows.yml) 使用示例配置构建测试产物，验证 ZIP 和 MSI 的二进制一致性，以及旧 PATH 自动清理、失败回滚、版本、修复、升级、降级拒绝和卸载。真实平台登录、在线权限和 Jupyter 需在获准环境另行验收。

权限系统需先支持业务鉴权协议 2。受控命令按环境与渠道授权，DSH 使用兼容插件逐次确认，普通终端须手动输入小写 `yes`，不能通过 `--yes` 跳过。

当前源码版本为 1.1.9.1，详见 [Go CLI 1.1.9.1 版本说明](../docs/releases/CLI_GO_RELEASE_NOTES_1.1.9.1.md)。使用 `ml lm-service list` 查询大模型服务，普通服务继续使用 `ml service list`。

启用扩展问答前，先按[知识库网关升级指南](../docs/upgrades/知识库网关0.1.2升级至0.1.3指南.md)部署 0.1.3 并验证多票据转发，再升级客户端和 Skill。使用 `ml kb search "显存不足" "OOM" --all-kb --include-content 2 --agent` 核对各可见库的命中、正文和来源。单库单词摘要查询继续使用原接口。

CLI 支持可选共享 Wiki 命令和获授权知识库的原始文件列表与下载。文件操作需要配套的权限服务和网关，具体授权见 [知识库网关说明](../kb-gateway/README.md)。使用 `cli-go/config.example.json` 作为启用知识库的打包配置模板，将两个 HTTPS 地址和环境配置替换为实际部署值。将填写好的本地 `config.json` 作为构建输入。未配置 knowledge_base 的旧包配置继续隐藏命令。知识库地址在构建时锁定；本机 kb.json 可设置默认库或关闭命令。
