# 故障排查、环境禁用与保活排障

仅在未触发[核心红线](../SKILL.md#核心红线)时查阅本文档。下列错误示例供事前识别。权限拒绝或确认失败后禁止再读取文件或调用其他工具。

## 1. 权限拒绝与确认失败

以下任一情况均按 [SKILL.md](../SKILL.md) 立即停止整个任务，只展示 CLI 错误原文。错误码和文案仅为示例，不要求两者同时出现。

| 本次调用返回的错误 | 示例 |
| --- | --- |
| 无授权、授权过期或撤销、角色或跨租户权限不足 | `PERMISSION_DENIED`、`NOT_GRANTED`、`GRANT_EXPIRED`、`FORBIDDEN`、HTTP 403、服务端拒绝命令 |
| 账号、环境或命令受限 | `USER_DISABLED`、`ENVIRONMENT_DISABLED`、`ENVIRONMENT_MISMATCH`、`COMMAND_DISABLED`、禁止执行 |
| 无受控命令权限或当前渠道不允许执行 | `CONTROLLED_COMMAND_DENIED`、`EXECUTION_CHANNEL_DENIED`、未获得当前环境的受控命令执行权限 |
| 版本或协议不符合准入要求 | `CLI_VERSION_INVALID`、`CLI_VERSION_BLOCKED`、`CLI_VERSION_TOO_OLD`、`CLI_PROTOCOL_UNSUPPORTED`、`CONFIRM_UPGRADE_REQUIRED` |
| 人工确认被拒、取消、超时或过期 | `USER_CONFIRMATION_REJECTED`、`USER_CONFIRMATION_CANCELLED`、`USER_CONFIRMATION_TIMEOUT`、`USER_CONFIRMATION_EXPIRED`、`CONFIRM_NOT_APPROVED` |
| 确认不可用、范围变化、回执失败或结果未知 | `DSH_CONFIRM_PLUGIN_REQUIRED`、`CONFIRM_CHANNEL_UNAVAILABLE`、`CONFIRM_BUSY`、`CONFIRM_REQUEST_INVALID`、`CONFIRM_ID_REQUIRED`、`CONFIRM_SCOPE_CHANGED`、`CONFIRM_REPORT_FAILED`、`CONFIRM_RESULT_UNKNOWN` |

例如，CLI 只返回下列文字时，直接回复该段原文，不推断是哪项授权缺失，也不追加查询。

```text
当前账号或命令未获授权，业务请求已停止
```

## 2. 常见失败分类速查

仅在排除上述情况后使用。CLI 报错时按 [主 Skill](../SKILL.md) 用代码块展示脱敏后的错误原文，下表中的处理建议不能替代错误原文。单纯登录过期、网络连接被拒和成功查询到的作业日志中的权限错误，都不能据此判定本次 CLI 调用被拒。

| 现象 | 下一步 |
| --- | --- |
| `ml` 不在 PATH 中 | 按[定位 CLI](session.md#定位-cli)检查 `HKCU:\Software\WiseRec\CLIGo` 的 `Path` 值，再检查 `%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`。均未找到时请用户检查安装或提供便携包路径 |
| `配置文件不存在` | 告知用户报错信息并停止，由用户检查安装或配置 |
| `安装包中缺少 config.json` / 内置配置无效 | 核对已选程序的绝对路径和 `& $mlPath --version`，请用户用完整安装包重装 |
| 认证过期或缺失 | 仅连接当前环境 `ml env connect --agent`，若 `error.refreshRequired=true` 则用 `ml login --agent`（预留 ≥ 600 秒） |
| 当前会话未绑定环境 | 用户确认目标登录环境后执行 `ml env connect NAME --agent` |
| DSH 自动标题未更新或遥测缺少业务 | 在目标会话执行 `ml context --agent`，核对会话模式、环境、管理台、登录状态、到期时间、业务、租户和团队。“未选择（租户级）”表示已选择租户且未指定团队。脚本读取 JSON 统一使用 `ml context -o json`，不要照搬插件内部参数 |
| `ml env use` 报“本地状态正在使用” | 同会话运行 `ml context --agent`；仍在原环境时稍后重试 |
| 未选业务或业务绑定失效 | 按[业务选择与恢复](session.md#业务选择与恢复)查目录、确认选择维度并核对返回的 ID |
| `selected.businessId 与业务目录不一致` | 用 `ml business refresh --agent` 刷新，再按[业务选择与恢复](session.md#业务选择与恢复)核对目录和原目标 |
| `缺少有效的 DSH_SESSION_ID` / `ML_SESSION_ID 无效` | 停止并报告原始错误，不绕过或回退全局配置 |
| 权限服务证书校验失败 | 运行 `ml access status --diagnose --agent` 核对 CA 来源（见第 4 节） |
| `history clear` 报“非交互清理必须传入 --yes” | 先核对清理范围，获用户明确授权后再传 `--yes` |
| 退出码 2（用法错误） | **优先按 stderr 中的 `[提示]`/`[用法]`/`[选项]` 直接修正**，仍不明确时再查 `--help`；不按网络问题重试 |
| 显示“已取消操作”（退出码 1/130） | 原样反馈并停止 |
| 普通请求超时或断连 | 只读查询可有限重试；**写操作先查远端状态再决定是否重试** |
| 结果为空 | 核对环境、业务、筛选条件与分页，如实报告 |
| 训练日志 / 算法仓 ZIP 下载失败 | 优先使用 `HTTPS_PROXY` / `ALL_PROXY`（按 `NO_PROXY` 绕过）或系统 HTTPS 代理；仅 PAC 环境可设 `HTTPS_PROXY` 后重试，不复述签名参数 |
| “插件尚未登记” / “插件调度已过期” / “自动保活未能确认启动” | 运行 `ml auth ping status --agent` 核对（见第 3 节） |

`[警告]` 和 `[错误]` 及其正文写入 stderr，判断结果时须同时读取 stderr。

通常退出码 `0` 正常、`1` 执行错误、`2` 用法错误（`jupyter exec` / `notebook run` 的特殊退出码见 [jupyter.md](jupyter.md)）。认证进度写 stderr；若旧版登录输出混入 stdout，先核对认证状态再重跑只读查询。

## 3. 自动保活与 Harness 插件状态

- 交互终端使用 CLI 后台保活；DeepSeek Harness 使用宿主保活插件（同一环境有符合条件的 Harness 会话时插件优先，终端进程待命并在会话关闭或插件过期后接手）。
- 插件默认每 10 分钟检查一次会话，连续 12 分钟未报到时登记过期。报到不代表平台已续期。
- 用 `ml auth ping status --agent` 查看调度状态、插件报到时间与上次平台确认成功时间；`ml auth ping stop --agent` 停止当前环境保活，`ml auth ping start --agent` 恢复。
- **Agent 不直接调用插件协议 `ml auth ping tick --json`**。
- Edge 证书警告出现在 TCP 预检之后。请用户核实目标地址和证书，无法确认时关闭窗口并联系管理员。保持原进程等待，不代为确认，不重试。`--skip-preflight` 仅影响 TCP 检查。
- `ENV_UNREACHABLE` 时按 `error.reason` 提示用户检查。预检失败不会打开 Edge。域名解析失败（`DNS_RESOLUTION_FAILED`）、连接被拒（`TCP_CONNECTION_REFUSED`）、其他连接失败（`TCP_CONNECTION_FAILED`）或预检超时（`PREFLIGHT_TIMEOUT`）先检查企业 VPN、目标主机和端口。预检只连接 TCP 端口，默认 HTTP 用 80、HTTPS 用 443，指定端口时按指定值连接。`https://IP` 无需域名，默认直连 443。核对 `error.port`。若 Edge 能访问同一地址，可能存在代理或路由差异。仅在用户明确要求时可用 `--skip-preflight` 跳过本次直连检查。页面加载失败（`NAVIGATION_FAILED`）或超时（`NAVIGATION_TIMEOUT`）检查网络和登录服务。不要断言 VPN 一定未连接。
- `EDGE_START_FAILED` 时提示检查 Edge 策略和专用目录占用。以上两类错误均停止操作，禁止自动重试、换命令或换环境，等用户确认恢复。
- Edge 兼容说明：登录/刷新若见 `unknown IPAddressSpace value: Private` 或“还原页面”提示，以命令最终退出码与结果为准。

## 4. 权限服务 CA 证书排障

代理与 CA 来源独立（`use_env_proxy: false` 不忽略证书环境变量）。部分 Agent 会向子进程注入 `SSL_CERT_FILE` / `SSL_CERT_DIR`，导致普通终端成功而 Agent 证书校验失败，勿误判为代理或权限拒绝。

- `ca_source` 可选：`certifi`（随包默认，忽略环境 CA）、`env`（优先 `SSL_CERT_FILE` 再 `SSL_CERT_DIR`）、`custom`（需配绝对路径 `ca_file`）。
- 运行 `ml access status --diagnose --agent`，从 stderr 核对证书来源、请求耗时和收到响应时的 HTTP 状态。诊断输出隐藏权限服务地址，由管理员核对服务地址和证书链。保持证书校验开启。
