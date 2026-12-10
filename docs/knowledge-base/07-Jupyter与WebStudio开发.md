# WiseRec CLI Jupyter 与 Web Studio 远程开发指南

> - **适用主题**：Web Studio 实例查询、Jupyter Notebook 与远程终端连接、文件读写及非交互脚本/Notebook 执行
> - **核心命令**：`ml webstudio`、`ml jupyter`、`ml jupyter files`、`ml jupyter exec`、`ml jupyter notebook`
> - **检索关键词**：Jupyter、Web Studio、Notebook、远程终端、文件上传下载、非交互执行、exec、kernel

---

## 16. Jupyter Notebook 与远程终端

### 16.1 命令格式

```text
ml jupyter doctor [--studio-id ENV_ID]
ml jupyter notebook run SOURCE [OPTIONS]
ml jupyter terminal list [--studio-id ENV_ID]
ml jupyter terminal open [--studio-id ENV_ID]
ml jupyter terminal attach NAME [--studio-id ENV_ID]
ml jupyter terminal close NAME [--studio-id ENV_ID]
```

### 16.2 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `SOURCE` | 要执行的本地 `.ipynb` Notebook 文件 |
| `--download DIR` | Notebook 结果保存位置，默认 `results` |
| `--kernel NAME` | 指定 Kernel |
| `--cwd DIR` | 指定远程工作目录 |
| `--timeout SECONDS` | 代码执行时限，默认 600 秒 |
| `--startup-timeout SECONDS` | Kernel 启动等待时限，默认 60 秒 |
| `--output` / `-o` | Notebook 摘要使用 `text` 或 `json` |
| `--studio-id ENV_ID` | 临时指定 Web Studio 实例，不改变默认选择 |

### 16.3 说明

WiseRec 和 MLOps 环境均支持本章命令，使用当前环境的 Web Studio 连接与业务选择。

使用前需由管理员开通 Jupyter 能力。`doctor` 检查连接；`notebook run` 在前台执行并保存结果，执行失败时也会尽可能保存已有输出。远程终端需服务端启用，`open` 创建终端，`attach` 连接现有终端，`close` 关闭终端。按 `Ctrl+]` 可断开当前连接而保留远程终端。

### 16.4 示例

```bash
ml jupyter doctor
ml jupyter notebook run analysis.ipynb --download results
ml jupyter terminal list
ml jupyter terminal open
ml jupyter terminal attach NAME
ml jupyter terminal close NAME
```

## 17. Web Studio

### 17.1 命令格式

```text
ml webstudio list [--all-business] [OPTIONS]
ml webstudio login ENV_ID [--refresh]
ml webstudio show
ml webstudio start ENV_ID
ml webstudio stop ENV_ID
```

### 17.2 参数与选项

| 命令 | 主要参数与选项 |
| --- | --- |
| `list` | `--page`、`--page-size`、`--name`、`--status`、`--relator`、`--env-id`、`--business-id`、`--output` / `-o` |
| `login` | 必填实例 ID `ENV_ID`；`--refresh` 显式强制重新建立连接，普通登录同样获取新凭据 |
| `start`、`stop` | 必填实例 ID `ENV_ID` |
| `show` | 无参数 |

Go CLI 的实例列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 17.3 说明

WiseRec 和 MLOps 均支持跨租户查询实例，`-A` 与 `--business-id` 互斥。Go CLI 的 `ml webstudio list -o json` 输出未经脱敏的接口响应，普通查询和全租户查询均适用。响应若包含凭据或访问链接，会原样出现在输出中。

WiseRec 和 MLOps 环境均支持本章命令，实例及连接缓存按环境隔离。

先登录平台并选择业务，再使用 `list` 找到实例。`login` 选择默认实例并建立 Jupyter 连接；`show` 查看当前默认实例。`start` 和 `stop` 改变远程实例状态，并清除当前环境的连接缓存，不会改变默认选择。启动超时或中断时，先用 `list --env-id ENV_ID` 核对状态，再决定是否重试。

执行 Jupyter 命令时，标准错误输出显示目标提示：`目标Web Studio名称：STUDIO_NAME，envId：ENV_ID`，方便核对实例；`--output json` 的标准输出仍为 JSON 结果。

在 Jupyter 命令中使用 `--studio-id ENV_ID` 可临时操作其他实例，并复用该实例的有效连接缓存。连接按配置、环境、账号、业务和实例隔离；平台登录凭据变化后自动重新获取连接。

当前环境的 `jupyter.connection_cache_ttl_seconds` 默认 `3600` 秒（1 小时），可设为 `0` 禁用，最大 `3600` 秒。缓存保存临时 Token 和会话 Cookie，请勿分享用户配置目录中的 `webstudio-connections` 文件。到期后自动重新连接，`ml logout` 清除当前环境缓存，`ml logout --all` 清除全部缓存。每条命令仍按配置执行在线权限检查。

只读请求明确返回 HTTP 401 时最多刷新重试一次；HTTP 403 不自动重试。写操作、已提交的执行以及结果不明确的请求不自动重放。实例重启或连接失效后，可运行 `ml webstudio login ENV_ID --refresh`。

### 17.4 示例

```bash
ml webstudio list -A --status online
ml webstudio list --status online
ml webstudio start ENV_ID
ml webstudio login ENV_ID
ml webstudio show
ml jupyter doctor --studio-id ENV_ID
ml webstudio login ENV_ID --refresh
ml webstudio stop ENV_ID
```

## 18. Jupyter 文件操作

### 18.1 命令格式

```text
ml jupyter files list [PATH] [OPTIONS]
ml jupyter files stat PATH [OPTIONS]
ml jupyter files read PATH [OPTIONS]
ml jupyter files write PATH (--from-file LOCAL | --stdin) [OPTIONS]
ml jupyter files mkdir PATH [OPTIONS]
ml jupyter files upload LOCAL REMOTE [OPTIONS]
ml jupyter files download REMOTE LOCAL [OPTIONS]
ml jupyter files move SOURCE TARGET [OPTIONS]
ml jupyter files copy SOURCE TARGET_DIR [OPTIONS]
ml jupyter files delete PATH [OPTIONS]
```

### 18.2 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `PATH`、`REMOTE`、`SOURCE`、`TARGET` | 远端路径，相对 Jupyter 根目录；`list` 省略 PATH 时查看根目录 |
| `LOCAL` | 本地文件路径；下载目标须含文件名且父目录存在 |
| `TARGET_DIR` | 已有远端目录；复制后的文件名以输出的 path 为准 |
| `--from-file LOCAL` / `--stdin` | 写入 UTF-8 文本，二选一；stdin 从标准输入读取至 EOF |
| `--overwrite` | write、upload、download 允许覆盖已有文件，默认不覆盖 |
| `--start-line N` / `--end-line N` | read 的行范围，含首尾；起始行默认 1 |
| `--output text\|json` / `-o` | 默认 text；Agent 使用 json |
| `--studio-id ENV_ID` | 临时指定 Web Studio 实例，默认使用已选实例 |

### 18.3 说明

Jupyter 文件操作可被当前 profile 的 `command_policy.deny` 禁用，使用 `ml tree --all` 查看。禁止 `ml jupyter files` 会覆盖全部文件操作，禁止 `ml jupyter` 会覆盖全部 Jupyter 功能；仅填写某个叶命令时，只禁止该命令。

WiseRec 和 MLOps 环境均支持本章全部命令，参数及操作方式相同；连接地址和业务上下文取自当前环境。

先选择环境、登录并选择业务。Web Studio 模式下执行 `ml webstudio login ENV_ID`；直连模式使用管理员提供的 Jupyter 配置。文件操作无需先打开远程终端。

远端路径从 Jupyter 文件浏览器最顶层开始，不是本机目录或服务器 `/`。先用 `files list` 查看根目录，再使用返回的 path；`projects` 仅为示例，不一定存在。路径不得以 `/` 开头或包含 `..`，终端中的 `cd` 不影响文件命令。

`list/stat/read` 分别查看目录、信息和正文。mkdir 的父目录须存在；move 不覆盖目标；delete 立即删除文件或空目录，不再确认。上传、下载、复制与删除不递归处理目录。避免与浏览器同时修改同一文件；行范围读取仍会下载完整文件，不宜用于超大文件。

`write` 仅用于写入获准的源码文本。禁止通过 Base64 等编码方式传输二进制文件或其他未经批准的内容，写入操作纳入审计。发送写入请求前，CLI 会在标准错误流显示合规提示，标准输出仍返回命令结果。

JSON 结果位于 `result`，外层标明服务器、实例和业务。read 的正文在 `result.content`，时间按北京时间显示。成功退出 0，操作失败退出 1，参数错误退出 2。

### 18.4 示例

```bash
ml webstudio list --status online
ml webstudio login ENV_ID
ml jupyter files list --output json
ml jupyter files list projects --output json
ml jupyter files mkdir projects/demo
ml jupyter files write projects/demo/main.py --from-file ./main.py --output json
ml jupyter files stat projects/demo/main.py --output json
ml jupyter files read projects/demo/main.py --start-line 1 --end-line 80
ml jupyter files write projects/demo/main.py --from-file ./main.py --overwrite
ml jupyter files upload ./data.csv projects/demo/data.csv
ml jupyter files download projects/demo/data.csv ./downloaded.csv
ml jupyter files copy projects/demo/main.py projects
ml jupyter files move projects/demo/data.csv projects/demo/input.csv
ml jupyter files delete projects/demo/input.csv
```

## 19. Jupyter 非交互执行

### 19.1 命令格式

```text
ml jupyter exec [OPTIONS] -- PROGRAM [ARGS...]
```

### 19.2 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `PROGRAM [ARGS...]` | 远端程序及参数；放在 `--` 后，不隐式解释 Shell |
| `--cwd PATH` | 已有远端目录，相对 Jupyter 根目录；默认根目录 |
| `--timeout SECONDS` | 程序运行时限，默认 60 秒，最小 0.1 秒 |
| `--startup-timeout SECONDS` | Kernel 就绪等待时限，默认 60 秒 |
| `--kernel NAME` | Python Kernel 名称，默认使用当前环境配置 |
| `--max-output BYTES` | stdout/stderr 各自保留的字节上限，默认 1048576，最大 10485760 |
| `--output text\|json` / `-o` | 默认 text 为缩进 JSON；json 为单行结构化结果 |
| `--studio-id ENV_ID` | 临时指定 Web Studio 实例，默认使用已选实例 |

### 19.3 说明

Agent 模式保留子进程的退出码。通过结果中的 `status` 区分子进程失败（`FAILED`）、超时（`TIMED_OUT`，退出码 124）和中断（`INTERRUPTED`，退出码 130）。

WiseRec 和 MLOps 环境均支持本章全部命令，参数及操作方式相同；连接地址和业务上下文取自当前环境。

连接准备同文件操作。远端须为 Linux/macOS 等 POSIX 系统并提供 Python Kernel，本机可使用 Windows。每次执行使用独立 Kernel，不继承已有 Notebook 变量；程序通过远端 PATH 查找，也可指定程序绝对路径。

不支持交互输入；管道和重定向须显式使用 `sh -c`。执行完成后返回 stdout、stderr 和退出码，超过输出上限会标记 `truncated`。不用于启动后台常驻服务，完成或超时时会清理同组子进程，主动脱离进程组的进程不保证清理。

普通 JSON 在 `result` 中提供执行 ID、状态、原始退出码和输出，Agent 模式直接在顶层提供这些字段。断线或 Ctrl+C 后先检查远端状态，不自动重跑；`cleanup_errors` 非空时按 kernel_id 检查遗留资源。

| 状态 | CLI 退出码 | 含义 |
| --- | --- | --- |
| `SUCCEEDED` | 0 | 执行成功 |
| `FAILED` | Agent 模式透传 1–255，普通模式透传 1–123。其余为 1 | 执行或启动失败 |
| `TIMED_OUT` | 124 | 远端确认超时并终止进程组 |
| `LOST` | 2 | 连接中断或结果不完整，远端状态未知 |
| `INTERRUPTED` | 130 | 本地中断，远端不一定已停止 |

### 19.4 示例

```bash
ml jupyter exec --cwd projects/demo --output json -- python main.py
ml jupyter exec --cwd projects/demo --timeout 120 --output json -- python -m pytest -q
ml jupyter exec --cwd projects/demo --output json -- sh -c 'pwd && ls -la'
```
