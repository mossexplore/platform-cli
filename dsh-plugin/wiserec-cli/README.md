# WiseRec CLI 保活与会话遥测插件

## 通信工具消息与附件

插件 0.0.4 配合 Go CLI 1.1.9.1 和对应 Skill 使用。在 Windows Desktop 中启用插件，重启宿主后可输入「用通信工具发个通知，下午三点开会」。在当前会话内选择联系人或群组，按回车在线搜索，核对单选结果和消息预览。点击「确认发送」后才会投递。搜索失败可以在原卡片内重试。关闭卡片即取消，结果不明时请先在通信工具核实。更新插件时保留原有配置。

常用联系人和群组各保留 100 条。默认展示最近使用的 10 条，输入关键词可匹配全部记录。输入姓名、群名、备注、账号或群号即可本地筛选。打开卡片时，指定对象没有本地匹配项会自动在线搜索。点击「在线搜索」可跳过本地匹配，重新核对原名和账号。常用对象唯一匹配时会预选，仍须确认发送。

点击铅笔编辑本地备注，回车保存、Esc 取消，清空后恢复原名。点击移除并确认仅删除本地记录。记录不按时间过期，群组改名后可手动改备注，或在线搜索并成功发送以更新原名。每次发送前请核对真实账号或群号。

成功发送后只整理本次使用的列表，保留刚使用的对象。超出上限时先移除无备注的记录，再按最久未使用、发送次数较少的顺序移除。全部都有备注时，仍会移除最久未使用的旧记录及其备注。历史超额列表在下一次成功发送后整理。

插件在 `%APPDATA%\ml-go-preview\message\identity.json` 保存上次核验的工具、环境、账号及配置和程序标识，不保存登录凭据。打开卡片时可先展示本地结果。更换外部账号后，在线核验前可能仍看到旧列表。发送时核对工具、环境和账号，发现不一致会停止，请重新打开卡片。附件核验期间可选择对象，核验完成后才可确认。工具明确支持自动刷新时，发送命令自行刷新过期凭据。明确未登录时，按卡片提示登录并重新确认。发送结果不明时请勿重发。

插件仅在收到成功回执后记录使用时间和次数。数据保存在 `%APPDATA%\ml-go-preview\message\<工具名称>\<环境>\<UID>.json`，不保存正文、文件路径或附件内容。列表不展示发送次数，移除常用对象时同步清除其计数。

发送图片或文件时，请提供单个本地附件。卡片只显示文件名，确认前请核对接收对象和文件名。群提醒仅适用于文本。需要同时更新 Go CLI、插件和 Skill。

大模型调用 `wiserec_message_send`，插件先展示卡片，再通过 `ml message` 检查工具和身份。请由管理员配置 Go CLI 分发配置中的 `message`。发送无需平台登录。命令确认与通信工具共用本机通信通道，各自校验独立的交互协议。缺少确认通道时会停止发送。

插件在 DeepSeek Harness 宿主内定时调用 Go CLI，续期当前会话已经绑定的环境和业务。宿主调用不会发送模型消息。普通交互终端仍使用 Go CLI worker。

保活版和完整版在 DSH 插件管理器中均只注册一个 `wiserec-cli` 组件。停用组件会停止整个插件。升级旧版时，若曾单独停用过某一组件，请先在本机配置中保留相应设置（`enabled: false` 或 `telemetry.mode: "off"`），再启用新版。旧组件 ID 的开关不会自动迁移。

完整 Bundle 还会向内网 WiseRec 网关上报会话、模型和工具调用指标。DSH 自动从 Bundle 加载配置，并提供官方会话遥测库。员工只需安装并启用 WiseRec Bundle。完整包默认只上报元数据，交付方可配置通过 HTTPS 上报脱敏可见文本的环境，通配符会包含生产环境。

## Windows Desktop 离线安装

1. 准备支持 `dsh-keepalive-v1` 的 Go CLI 构建。运行 `ml auth ping tick --capabilities` 检查协议；旧的同版本构建可能没有该命令。默认从 MSI 登记或每用户安装目录定位 `ml.exe`，便携版需要在插件配置中填写绝对 `mlPath`。
2. 将构建生成的 `dsh-wiserec-cli-<版本>.tgz` 保存在长期保留的目录。
3. 在目标 Desktop Profile 的“插件 → 添加插件”中选择本地 Bundle，直接选择该 `.tgz` 文件。确认插件已启用。若宿主提示重启，请完全退出桌面端及系统托盘后再打开。
4. 在 DSH 会话中绑定环境、登录并选择业务。执行 `ml auth ping status` 查看最近报到和上次平台确认成功时间。插件调度默认每 10 分钟检查一次，是否请求平台仍由 CLI 的空闲间隔决定。

同一环境同时有符合条件的 DSH 会话和交互终端时，插件优先保活。终端保留后台进程，`ml auth ping status` 显示「DSH 托管，终端待命」和进程 ID。会话关闭或插件连续 12 分钟未报到后，符合条件的终端会自动接手。

Bundle 的 DSH 安装门槛为 `>=0.3.0-rc.4`。完整包由宿主提供遥测库，安装无需另外下载 npm 包、设置网关地址或填写凭据。Windows Desktop 离线加载与真实平台长时保活需按宿主版本执行实机验收。Web Profile 支持范围以单独验收为准。

## DSH 命令确认

先升级权限服务，再更新 Go CLI 和插件。在 Windows 上运行 `ml auth ping tick --capabilities`，核对 `confirm_protocol` 为 `dsh-confirm-v1` 且存在 `confirm_pipe`。便携版请将 `mlPath` 指向 DSH 实际使用的 ml.exe。完全退出桌面端和托盘后重启，同一用户只运行一个监听宿主。插件仅接受包含调用 ID 和确认 ID 的动态确认请求。请配套更新 CLI 和插件，旧版 CLI 的固定查询请求无法获得批准。缺少确认通道时保活可独立运行。

- 命中环境的需人工确认清单时，先检查当前人员的 DSH 授权。无权限时直接拒绝。有权限时，核对原生卡片上的环境、租户、脱敏命令及操作范围，在 60 秒内选择「仅允许本次」。完整权限模式、`--yes` 和 `--agent` 都不能代替批准。批准后 CLI 还会向权限服务复查。
- 在测试环境中用 `ml component-pkg list --agent` 核对策略。具备查询权限且未命中限制时直接查询，命中禁止规则时直接拒绝，命中确认规则且具备渠道授权时仅显示一张卡片。使用 `-A` 时核对标题中的「全部租户」。
- 每个会话同时只允许一张卡片，宿主最多同时等待 16 张。侧栏标注待确认的会话。生产环境及警示色环境展示后 500 毫秒内不能批准，仍可立即拒绝。标签和长命令随窗口折行。确认信息超过 16 KiB 时缩小操作范围后重新核对。
- 拒绝、超时、会话停止、插件不可用或校验失败时停止，不自动重试或切换渠道。独立终端需要单独授权，受控命令必须手动输入完整小写 `yes`，没有倒计时。

可在插件构建配置或下方 Windows 用户配置中设置 `environmentColors`，例如 `{"environmentColors":{"线上":"warning","联调":"success"}}`。键与当前环境名称精确匹配，值可用 `danger`（红）、`warning`（橙）、`success`（绿）、`info`（蓝）、`neutral`（灰）。用户配置整项覆盖包内映射，完全退出并重启 DSH 后生效。未匹配环境使用灰色，租户固定蓝色。颜色不改变权限策略。

确认只对当前调用生效。插件通过当前用户的命名管道与 CLI 通信，CLI 校验服务进程位于自己的存活祖先链。若宿主将工具执行与插件放在不同进程分支，检查可能失败。此机制用于防误操作，不能独立证明真人身份。真实进程关系和宿主访问隔离仍需 Windows 实机核验。

## 插件配置

安装包内的 `config.json` 提供运行默认值，不含构建选项。Windows 上插件首次启用时会生成 `%LOCALAPPDATA%\WiseRec\dsh-plugins\wiserec-cli\config.json`，预填日志参数。升级保留已有文件。修改后完全退出 DSH（含系统托盘）再打开即可生效。

用户文件中填写的字段优先。缺失字段沿用原 Profile 的保活配置或包内默认值。`enabled` 启停本插件，`pollSeconds` 设置检查间隔（60–600 秒，默认 600 秒），`idleWindowMinutes` 设置会话空闲窗口（默认 120 分钟），`timeoutSeconds` 为 `0` 时按 CLI 调用预算计算。使用便携版时在用户配置文件加上绝对路径，例如 `"mlPath": "C:\\WiseRec\\ml.exe"`。空字符串启用安装目录自动定位。

完整包用户可在本机 `config.json` 中添加 `"telemetry": {"mode": "off"}` 并重启 DSH，停止 WiseRec 上报。使用 `metadata_only` 可在允许采集正文的环境中仅保留元数据。两个设置都独立于保活开关，网关地址和正文环境清单由交付方在构建时确定。

| `logging` 字段 | 默认值 | 用途 |
| --- | ---: | --- |
| `directoryName` | `logs` | 插件数据目录下的日志子目录名，使用英文字母、数字、连字符或下划线 |
| `maxFileKB` | `256` | 单个日志段的轮转阈值 |
| `maxTotalKB` | `10240` | 日志目录容量软上限 |
| `retentionMinutes` | `10080` | 根据最后修改时间保留旧日志，默认 7 天 |
| `cleanupIntervalMinutes` | `1440` | 定时清理间隔，默认 24 小时；启动时额外清理一次 |

容量按 1 KB = 1024 字节换算。容量和时间均填写正整数，定时清理间隔最长为 35791 分钟。配置文件无法读取或日志字段无效时，插件记录 `config_invalid`，暂停自动清理并继续按有效设置保活和写日志。

### 快速验证 Windows 日志清理

在 Windows 用户配置的 `logging` 中将 `directoryName` 改为 `logs-test`，`retentionMinutes` 改为 `2`，`cleanupIntervalMinutes` 改为 `1`，保存并重启 DSH。让该目录先生成一轮测试日志。取一份已退出宿主的测试日志，把文件的最后修改时间调到 3 分钟前。重启后检查清理摘要中的 `trigger: startup`，或在运行期间准备另一份到期的测试日志，等约 1 分钟检查 `trigger: periodic`。查看 `expired_deleted` 和 `deleted_kb`。测试后可将目录及时间参数改回默认值并重启 DSH。

## 会话保活标识

DSH 会话列表的行尾图标显示该会话所绑定的 WiseRec 环境状态。绿点表示保活正常，蓝点表示本地登录有效但尚未确认保活状态，红点表示登录已过期，黄点表示本次检查待确认，灰点表示待检查、未登录、未选业务或保活已暂停。悬浮卡片复用 `ml context -o json` 的环境、管理台、租户、团队及登录到期时间，悬停时不额外调用 CLI。插件将保活返回的 `next_attempt` 对齐到下一次可执行的检查周期，显示预计保活或重试时间。暂停、缺少时间依据或预计执行时登录已到期时隐藏该项。具体时间使用北京时间。

插件监听 CLI 会话文件和凭据文件的变更通知，合并 500 毫秒内的连续变化。登录状态变化后，重新核对同环境的其他会话。侧栏每 2 秒读取宿主内存中的状态，不会触发保活请求。精确区分「本地登录已过期」和「待登录」需要支持该状态的 Go CLI 构建。

## 历史会话与归档

宿主提供 `workspaceRegistry.archivedSessionIds` 和 `sessionPersistence.list()` 时，插件按会话头和 CLI 会话文件名筛选未归档的历史会话，串行读取本地状态。未加载的历史会话不启动保活、不写标题。缺少归档列表时跳过历史扫描，仅跟踪宿主已加载的会话。

插件监听 `workspace/session-archived` 并每 2 秒核对归档列表。归档会取消待处理的刷新、清除状态缓存并释放当前会话的保活登记。取消归档后重新检查，只有已加载且符合条件的会话才参与保活。状态保存在内存中，重启后重新获取。

## 会话自动标题

当前会话的 CLI 登录有效时，标题显示环境标识，例如 `sit环境`。选定租户后显示租户名称，例如 `sit环境 · 推荐平台`。选择租户下的团队时仍显示所属租户。登录过期或退出后保留最近一次确认的标题，可通过行尾图标查看状态。手动重命名优先，重启 DSH 后也会保留。

插件在启动、打开会话、任务结束及定期检查时读取上下文。检测到文件变化时，即使任务仍在运行，也会优先读取对应会话。状态和标题共用一次本地查询，读取失败时保留原标题。两种 Bundle 都支持此功能，需要宿主提供会话标题服务，且 `ml context -o json` 输出 `登录状态` 和 `当前租户`。

部分 0.0.1 构建调用 `ml context --json`。支持该兼容调用的 Go CLI 仅在识别为有效 DSH 会话且没有其他参数时，按 `ml context -o json` 处理。普通终端和显式指定 `ML_SESSION_ID` 的会话不适用。插件无需为此更换，手动调用和新脚本仍使用 `-o json`。

## 构建

仓库仅维护 [config.example.json](config.example.json)。首次构建或从源码运行插件测试前，在 `dsh-plugin/wiserec-cli` 目录执行以下 PowerShell 命令，已有本地配置时保留原文件。

```powershell
if (-not (Test-Path -LiteralPath config.json)) {
    Copy-Item -LiteralPath config.example.json -Destination config.json
}
```

核对本地 `config.json` 后运行 `build.cmd`。该文件已被 Git 忽略，缺少时构建会停止。样例文件不会随包分发。安装现成 Bundle 的用户无需执行这一步。

安装包使用 [INSTALL.md](INSTALL.md) 作为包内的 `README.md`，并在 `package.json` 的 `description` 中提供同样的简短介绍。

| 字段 | 用途 |
| --- | --- |
| `build.includeTelemetry` | 样例配置为 `false`，直接打包保活、会话标题和命令确认。需要遥测时设为 `true` 并填写网关地址。 |
| `build.telemetryEndpoint` | 完整包必填。填写实际网关的完整 URL，包括 `/v1/traces`。网关地址写入 Bundle。 |
| `build.telemetryContentEnvironments` | 默认 `[]`，仅上报元数据。填写获准上报脱敏正文的环境名，例如 `["sit"]`。显式填写 `["*"]` 可让所有已确认环境发送脱敏正文，包括生产环境。名单非空时网关 URL 须使用 HTTPS。 |

逐项配置时沿用对 `prod`、`production` 及其带分隔符变体的正文拦截规则。

插件允许发送正文后，网关仍可按环境决定转发整条记录或仅转发元数据。详见 [网关环境配置](../../telemetry-gateway/README.md#按环境控制写入)。

网关使用写入 Token 时，在构建进程中设置 `DSH_TELEMETRY_INGEST_TOKEN`。该 Token 只赋予网关写入权限，分发完整包时应按写入凭据管理。服务器配置见 [Go 遥测网关](../../telemetry-gateway/README.md)。

在 Windows 安装 Git 和 Python 3.11 或更新版本后，双击本目录的 `build.cmd`。窗口会显示 Git 提交、版本校验、包元数据准备和 `.tgz` 打包进度。成功后显示 SHA-256 和产物完整路径，失败时保留错误信息。按任意键关闭窗口。

每次双击都会在 `build.cmd` 同目录的 `dist\` 下创建 `dsh-YYYYMMDD-HHmmss-xxxxxxxx` 子目录，里面只有一个可直接安装的 `dsh-wiserec-cli-<版本>.tgz`。脚本在包内记录本地 `HEAD` 的完整提交 SHA。

在仓库根目录也可直接执行以下命令。

```powershell
python scripts/build_dsh_plugin.py --output dsh-plugin/wiserec-cli/dist --bundle-only --new-output-directory --verbose
```

Windows CI 使用测试地址验证完整包与仅保活包，并验证 `build.cmd` 的产物路径、Bundle 校验值与 CLI 调度协议。解包后还会用实际 Go CLI 验证两个隔离会话的 `ml context -o json` 输出。包内 `release.json` 的 `cli_context_args` 和 `runner_sha256` 可用于区分同版本的不同构建。

## 保活日志

Windows 上，日志默认位于 `%LOCALAPPDATA%\WiseRec\dsh-plugins\wiserec-cli\logs\keepalive-<宿主PID>.jsonl`。每行记录一个事件，时间为北京时间，表示写入宿主日志的时间。文件默认达到 256 KB 时轮转，同一宿主保留当前段和上一段。

按默认配置，插件启动时及运行期间每 24 小时清理一次。已退出宿主的日志按最后修改时间保留 7 天。插件日志合计超过 10 MiB 时，按最旧优先额外清理已退出宿主的日志。运行中的宿主及存活状态不明的宿主日志受保护，目录可能暂时超过容量上限。卸载插件时保留配置和日志。

每轮清理在同一日志中写一条摘要，`trigger` 为 `startup`（启动）或 `periodic`（定时）。`expired_deleted` 和 `capacity_deleted` 分别表示本轮按保留期和容量成功删除的文件数。`deleted_kb` 按 1 KB = 1024 字节换算，最多保留两位小数。无文件可删时计数为 0。成功使用 `log_cleanup_completed`，部分或全部失败使用 `log_cleanup_failed`，并记录固定错误分类 `scan_failed` 或 `delete_failed`。

```json
{"time":"2026-11-22 09:00:00","level":"info","event":"log_cleanup_completed","trigger":"startup","expired_deleted":3,"capacity_deleted":1,"deleted_kb":512}
```

`scheduler_started` 表示调度器已启动，`keepalive_confirmed` 表示平台确认续期。请求可用 `request_id` 与 `ml auth ping status` 对照。`keepalive_unconfirmed` 表示本次未获确认，`session_expired` 表示 CLI 判定平台会话已失效，`cli_timeout` 表示调用超时。`session_id` 来自 DSH，`env` 来自本次 CLI 响应。CLI 在返回环境或请求 ID 前中断时，对应字段省略。

正常跳过探活不写日志。相同会话、环境和原因的重复警告五分钟内合并，成功确认逐次记录。清理摘要按宿主记录，标题事件也可记录会话 ID。

## 升级后排查

1. 在目标 Desktop Profile 确认使用新构建的插件包，完全退出桌面端和托盘后重新启动。先检查保活日志中的 `scheduler_started`，再检查 `title_started`。若均缺失，检查 DSH 启动日志里的 `skipping profile bundle` 和 `disabling profile plugin`。
2. 在目标会话执行 `ml context -o json`，核对会话 ID、环境、登录状态和租户。插件每次读取上下文最多等待 6 秒。若 `title_context_failed` 的原因是 `incompatible_cli`，核对插件 `mlPath` 指向的程序是否支持上述命令。插件不会回退到已移除的选项。`session_mismatch` 表示会话不匹配，`invalid_response` 表示返回格式异常。
3. `title_updated` 表示已更新标题并保存记录。`title_service_unavailable` 表示标题服务接口不完整，`title_update_failed` 表示标题读写或本地记录操作失败。未登录、未绑定和保留手动标题时不会产生成功事件。
4. 仅完整包需要在 DSH 宿主日志中查找 `WiseRec telemetry`。确认出现 `backend_started` 后再完成一轮新对话。`backend_disabled` 表示已关闭，`host_library_unavailable` 表示宿主遥测库无法加载，`host_backend_conflict` 表示已有后端占用服务。遇到冲突时核对当前 Profile 是否覆盖了完整包对 `session-telemetry-otel` 的设置。插件不会强制替换其他后端。
5. `context_incompatible_cli` 表示遥测读取 CLI 参数不兼容。`context_unavailable` 或 `context_changed` 表示无法确认整轮的会话归属，此时不会附带用户、业务或正文。`gateway_acknowledged` 仅表示网关返回成功且未报告拒绝，不能证明下游已入库。若仍看不到数据，检查网关环境过滤和转发日志。请求异常可查 `gateway_rejected`、`gateway_partial`、`delivery_timeout` 和 `delivery_failed`。同类遥测日志每分钟最多记录一次，计数为累计值。

## 停止、恢复和卸载

从会话执行 `ml auth ping stop` 停止当前环境的保活，包含终端 worker。插件重新报到后，`ml auth ping start` 恢复该环境的插件调度。宿主退出、会话关闭、休眠或登录失效会中断保活，具体状态以 `ml auth ping status` 为准。

从目标 Profile 的插件管理器移除插件。完整包移除后，DSH 重新应用原来的遥测配置。若需保留保活和命令确认，可安装用 `build.includeTelemetry: false` 重新构建的 Bundle。仍有其他 Profile 使用该本地 Bundle 时继续保留其归档。
