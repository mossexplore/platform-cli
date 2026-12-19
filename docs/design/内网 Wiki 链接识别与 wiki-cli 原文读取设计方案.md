# 内网 Wiki 链接识别与 wiki-cli 原文读取设计方案

本文说明 Go CLI 的内网 Wiki 配置、命令和 Skill 行为。示例域名仅用于说明，正式打包时应替换为企业认可的地址。

## 1. 目标与范围

用户直接发送内网 Wiki 链接，或 WeKnora 词条引用内网操作指南时，Agent 应通过用户本机的 `wiki-cli` 读取原文，以返回 JSON 的 `content` 回答问题。首次使用缺少工具时，优先展示适用的 CMD 步骤。安装失败时引导用户点击企业指南手动安装。需要认证时，由用户在本机完成。

两个入口共用同一套读取规则。直接查阅链接无需登录 WiseRec、选择业务或启用共享知识库。通过 WeKnora 查找资料时，原有知识库权限与检索流程继续生效。两种方式都遵守当前 Wiki 用户的访问权限。

| 组件 | 职责 |
|---|---|
| Go CLI（`ml`） | 在内部匹配地址前缀、检查安装和认证状态、调用工具并解析正文 |
| WiseRec Skill | 判断阅读意图、选择相关链接、根据返回状态引导用户并引用原文 |
| 用户本机的 wiki-cli（`wiki`） | 管理 Wiki 认证，按当前账号权限获取文档 |
| WeKnora 与知识库网关 | 继续提供词条、预览和来源，不接收用户的 Wiki 凭据 |

不新增服务端接口、数据库表或同步任务，不将原文回写知识库，不代用户登录或自动安装程序。

## 2. 配置与分发

### 2.1 配置结构

在打包用的 `config.json` 顶层增加可选的 `wiki`，与 `knowledge_base` 平级。以下为需要合并的配置片段。

```json
{
  "wiki": {
    "login_timeout": 300,
    "url_prefixes": [
      "https://wiki.abcdef.com/domains/",
      "https://wiki.ghijkl.com/domains/"
    ],
    "cli_install_url": "https://tools.example.com/wiki-cli/install"
  }
}
```

| 字段 | 类型 | 默认值 | 约定 |
|---|---|---|---|
| `wiki.url_prefixes` | 字符串数组 | `[]` | 任意一个前缀匹配即可，单个前缀也使用数组 |
| `wiki.login_timeout` | 正整数秒 | `300` | 独立窗口登录等待时限，不影响文档读取超时 |
| `wiki.cli_install_url` | 字符串 | `""` | 未安装时展示的可点击指南，可独立省略 |

不另设启用开关。缺少 `wiki`、缺少前缀、前缀为空数组或仅提供安装地址时，均关闭自动读取。安装地址为空不影响已安装用户读取文档。

### 2.2 打包校验

- 前缀必须是带主机名的绝对 HTTPS 地址，不含用户信息、查询串或片段。统一将末尾缺少的 `/` 补齐，保证 `/domains` 不会匹配到 `/domains-test/`。按规范化后的值去重，保留首次出现顺序。
- 配置项类型错误、数组内存在空白项或非法地址时，打包失败并指出字段及数组下标。禁止把空字符串作为匹配所有地址的前缀。
- 非空安装指导地址必须是合法的 HTTPS 地址，不得含凭据或临时访问令牌。优先选择无需 wiki-cli 即可在浏览器查阅的页面。
- 仅配置企业认可的文档范围。域名、字母个数和工具版本均不写入 Skill 的识别逻辑。

### 2.3 生效方式

沿用 [Go CLI 打包机制](../../cli-go/README.md)。管理员维护打包输入，程序读取内置配置。当前[运行时配置加载逻辑](../../cli-go/internal/localstate/config_seed.go)只从用户配置中恢复环境选择。修改本机环境选择文件不会改变前缀或安装地址。修改这两项需重新打包并分发 CLI。

配置对同一安装包内所有环境生效，仅由 Go CLI 内部读取。无需用户或 Agent 查询配置。命令树、帮助、补全和输出均不提供配置查看入口，不返回前缀列表。安装指导地址仅在缺少工具或查看安装指南时返回。Skill 不打开本地配置、会话或凭据文件。

### 2.4 可选的结构化安装步骤

在 `wiki` 对象内合并以下字段，原有 `cli_install_url` 继续作为手动安装入口。示例的镜像、市场地址和第三条 pip 命令的键值均为占位信息，打包前须替换。两处市场地址分别对应安装与配置。

```json
{
  "cli_install": {
    "version": "1.1.4",
    "shell": "cmd",
    "steps": [
      {
        "id": "mirror",
        "title": "配置下载镜像",
        "description": "仅在下载超时时按需执行，会修改本机 npm 和 pip 的后续下载设置。",
        "condition": "download_timeout",
        "commands": [
          "npm config set registry https://npm.example.com/",
          "pip config set global.index-url https://pip.example.com/simple/",
          "pip config set PIP_CONFIG_KEY PIP_CONFIG_VALUE"
        ]
      },
      {
        "id": "market_install",
        "title": "安装市场插件",
        "description": "命令较长，请完整复制整行。",
        "condition": "always",
        "commands": [
          "npm install @aimarket/agentcenter -g --@aimarket:registry=https://market.example.com/ --strict-ssl=false"
        ]
      },
      {
        "id": "market_config",
        "title": "配置市场插件",
        "condition": "always",
        "commands": [
          "npm config set @aimarket:registry=https://market.example.com/ strict-ssl=false"
        ]
      },
      {
        "id": "uninstall_legacy",
        "title": "卸载旧包",
        "description": "内部包名已变更，升级前请卸载旧包。",
        "condition": "legacy_upgrade",
        "before_version": "1.1.4",
        "commands": [
          "npm uninstall -g wiki-cli"
        ]
      },
      {
        "id": "install",
        "title": "安装 wiki-cli",
        "condition": "always",
        "commands": [
          "npx @aimarket/agentcenter cli add wiki-cli@{version}"
        ]
      },
      {
        "id": "login",
        "title": "登录 wiki-cli",
        "description": "如需认证，在本机按提示输入工号和密码。",
        "condition": "after_install",
        "commands": [
          "wiki auth login"
        ]
      }
    ]
  }
}
```

- `version` 是推荐安装目标，`before_version` 是旧包迁移边界，二者独立维护。使用三段非负整数版本。只替换命令中的 `{version}`。不改变 WiseRec CLI 自身版本。
- 每步需要唯一的 `id`、标题、条件和至少一条单行命令。说明可省略。仅支持 CMD。命令按数组顺序逐行展示，不拼接或执行。配置不得包含凭据。
- 示例沿用企业命令中的 `strict-ssl=false`。该选项关闭证书校验，写入 npm 配置还会影响后续下载。展示相关步骤前明确提示，优先使用企业可信 CA。镜像设置只在超时时提供。
- 未提供步骤时直接展示手动安装地址。两者均无时提示联系管理员，不猜测地址。打包后更改步骤需重新分发。

## 3. 对外命令与返回约定

```text
wiki             查阅内网 Wiki 文档
├── get             读取内网 Wiki 文档正文
├── install-guide   查看 wiki-cli 安装与重装指南
├── login           打开独立窗口登录 wiki-cli
├── logout          清除本机 wiki-cli 登录凭据
└── status          检查 wiki-cli 安装和登录状态
```

五个命令均独立于共享知识库开关，无需平台登录或业务绑定。支持 `-o/--output` 和 `--agent`，两者互斥。以下 JSON 只展示业务字段，外层和错误处理沿用 Go CLI 统一约定。

### 3.1 按需诊断

```powershell
ml wiki status
ml wiki status --agent
```

无位置参数。默认表格展示安装与登录状态。仅检查本机工具，即使没有配置文档前缀也能诊断。未检查或无法判断的布尔字段返回 `null`，避免误报为未登录。

```json
{
  "status": "ready",
  "installed": true,
  "authenticated": true
}
```

### 3.2 直接读取

```powershell
ml wiki get "https://wiki.abcdef.com/domains/123" --agent
```

必填位置参数 `URL` 为单篇文档地址。默认以文本展示标题、来源和正文。成功时 Agent 得到 `status=success`、来源地址和第 6 节中的正文及必要元数据。只需调用一次，Skill 无需预先运行 `status`。两个命令在 Go CLI 内部复用同一套检查逻辑。

| 返回状态 | 适用范围 | 调用方处理 |
|---|---|---|
| `ready` | status | 工具已安装且已登录，不代表有权读取任意文档 |
| `success` | get | 使用 `content` 回答并引用来源 |
| `unsupported_url` | get | 未配置前缀或地址未命中，按普通链接处理，不提示安装或登录 |
| `not_installed` | 两者 | 优先展示安装步骤，保留 `install_url`，参见第 5.1 节 |
| `not_authenticated` | 两者 | 仅原文读取任务自动发起一次登录，参见第 5.2 节 |
| `invalid_cli`、`auth_unknown`、`execution_error` | 两者 | 分别提示工具身份不明、认证状态未知或执行异常 |
| `read_failed`、`invalid_content` | get | 区分文档请求失败与正文不可用，参见第 7 节 |

格式非法的地址按参数错误处理。对合法候选地址，先在本机完成前缀匹配，未命中时不启动 wiki-cli、不访问目标地址、不回显配置。已经命中但读取失败时保留具体失败原因，禁止误判为普通链接。

### 3.3 安装与重装指导

```cmd
ml wiki install-guide
ml wiki install-guide --reinstall --agent
ml wiki install-guide -o json
```

只查询本机 wiki-cli 状态并输出指南，不执行安装、卸载、写配置或交互登录。默认纯文本，长命令保持一个逻辑行。JSON 的 `scenario` 表明适用场景，`steps` 为主步骤，`optional_steps` 为超时排查，`verify_command` 为 `ml wiki status`。手动安装链接放在末尾。

| 当前情况 | 指导策略 |
| --- | --- |
| 未找到工具 | 提示检查 PATH，展示首次安装步骤 |
| 已安装版本低于推荐版本 | 展示升级步骤。仅当前版本严格低于迁移边界且目标达到该边界时加入旧包卸载 |
| 与推荐版本相同 | 默认提示已安装，未认证时仅指导登录。明确指定 `--reinstall` 才展示重新安装步骤，不保证覆盖安装 |
| 高于推荐版本、无法比较或工具异常 | 不推断旧包，不建议降级。提示查阅手动安装指南 |
| 仅登录失效 | 日常读取只提示登录，不强制升级或重装 |

`status` 增加 `installed_version`、`recommended_version`、`upgrade_available` 和 `install_guide_available`。无法比较时升级判断为空。版本识别失败不改变工具安装和认证判断。`get` 未找到工具时提示指南是否可用，不额外执行指南查询。

`always` 用于常规步骤，`legacy_upgrade` 仅用于满足迁移条件的旧包，`after_install` 在安装后需要认证时展示，`download_timeout` 单独列为可选。Agent 根据用户反馈，仅在下载超时时提供镜像配置。失败、市场插件异常或重试仍超时时，停止反复尝试，展示可点击的 `install_url`，请用户自行查阅并手动安装。完成后检查状态并恢复原请求。

首次安装和重装的 `install_notice` 固定为「安装wiki-cli需要大概2分钟，请耐心等待」。CLI 文本和 Agent 在第一条安装命令前各自独立展示该行一次。诊断、普通升级、仅登录或只提供手动链接时不展示。

## 4. 入口与链接选择

### 4.1 用户直接提供链接

1. 用户要求查阅、总结、比较或根据链接回答问题时，直接走链接读取流程。只发一个匹配链接时，默认概述文档并附上来源。明确只要求排版、提取链接或检查地址格式时不读取正文。
2. 不先执行 `ml kb list`、`ml login` 或平台状态预检。对需要查阅的候选地址直接调用 `ml wiki get URL --agent`。
3. 用户明确指定的多篇文档按其要求逐篇处理。混合链接中只把匹配的目标交给 wiki-cli，其余沿用普通链接处理规则。

### 4.2 WeKnora 检索发现链接

保留[共享 Wiki 指南](../../skill/addons/kb/references/kb.md)的 L0 列库、L1 短词检索与 L2 单页精读。调整 L3，替换原先摘要充分即跳过原文和默认在 DSH 中打开网页的规则。

- 从命中页面可见正文、Markdown 链接目标和来源字段提取候选。优先查阅与问题直接相关的原始文档，尤其是“详见”指向的步骤、参数、限制与排障指南。摘要已有初步结论也要核对相关原文。
- 首轮读取最相关的 1～2 篇。仍缺关键依据时再补读，普通问答建议最多自动扩展 3 篇。排除页脚推荐和无关导航。该上限不限制用户明确点名的文档。
- 不自动递归跟随 Wiki 正文中的链接。预览截断时，只对可见部分作判断，不声称已查完所有来源。
- `ml kb` 服务故障仍遵循原有停止规则。已获取词条后，单独的 Wiki 原文读取失败按第 7 节处理。

### 4.3 统一匹配规则

Skill 提取实际 URL，去掉 Markdown 包装和外部标点，保留 URL 内有效字符。Go CLI 先确认是合法的绝对 HTTPS 地址且不含用户信息，再对完整地址执行字符串开头匹配。只要以任一生效前缀开头即命中。按字面区分大小写，不使用域名正则、模糊包含或重定向探测。

假设仅配置 `https://wiki.abcdef.com/domains/`。

| 候选地址 | 结果 |
|---|---|
| `https://wiki.abcdef.com/domains/123?from=share#retry` | 命中，保留查询串和章节定位信息 |
| `https://wiki.abcdef.com/domains-test/123` | 路径不匹配 |
| `https://wiki.ghijkl.com/domains/123` | 未配置该域名 |
| `https://wiki.abcdef.com.example.org/domains/123` | 主机名不匹配 |
| `https://other.example.org/?next=https://wiki.abcdef.com/domains/123` | 前缀只出现在查询参数中 |

按去掉片段后的地址去重，保留查询参数，不合并可能代表不同文档的查询条件。相同文档不同锚点只读一次，分别记录关注章节。安装提示中的指南仅供用户点击，即使匹配前缀也不作为新的读取任务。

## 5. wiki-cli 调用与状态判断

以下为 Go CLI 内部调用顺序。`status` 只执行前两步，`get` 在前缀命中后依次执行三步。每一步通过后再执行下一步。使用独立进程参数并设置超时，不向 Agent 转发原始认证输出。

```powershell
wiki -v
wiki auth status
wiki doc get "https://wiki.abcdef.com/domains/123"
```

对安装和认证检查，在本次命令返回的可见文本中搜索固定字符串，兼顾标准输出和标准错误。无需定位首行、匹配图标或分析缩进。命令无法启动、超时等执行故障单独处理。认证状态不单凭退出码推断。

| 命令 | 输出或执行情况 | 处理 |
|---|---|---|
| `wiki -v` | 包含 `wiki version` | 已安装，继续检查认证，版本比较仅用于安装建议 |
| `wiki -v` | 系统找不到可执行程序 | 未安装或未加入 PATH，展示安装指引 |
| `wiki -v` | 可以执行但不含标识 | 无法确认工具身份，提示检查同名程序或安装情况 |
| `wiki auth status` | 仅包含 `已认证` 这一种状态标识 | 继续读取 |
| `wiki auth status` | 仅包含 `未认证` 这一种状态标识 | 暂停并引导登录 |
| `wiki auth status` | 两种标识均有或均无 | 状态未知，暂停并提示检查，不执行文档读取 |

例如 `wiki version 1.1.4` 和 `wiki version 2.0.0-beta` 均可识别。下列两种实际输出分别命中已认证和未认证。认证模式、凭证来源、图标和后续帮助文字均不参与判断。

```text
✓ 已认证
  认证模式：Cookie
  凭证来源：file
  加密文件: Cookie ✓
```

```text
✗ 未认证
请运行以下命令之一进行认证：
wiki auth login # 账号密码登录
wiki auth token # 设置X-Auth-Token
```

### 5.1 未安装时的回复示例

> 当前环境找不到 wiki-cli。请按 [wiki-cli 安装指南](https://tools.example.com/wiki-cli/install) 完成安装。若已安装，请检查 PATH。确认 `wiki -v` 能显示版本信息后，告诉我继续即可。

以上为仅配置链接时的示例。若有结构化步骤，先展示第 3.3 节中的指导，安装失败时使用该链接。两者都未配置时联系管理员。

### 5.2 Windows 交互登录

`ml wiki login [-o table|json | --agent]` 无需位置参数。先检查工具与认证状态。已认证时返回 `ready` 和 `login_performed=false`，工具缺失或状态未知时沿用原来的错误，不弹窗。

仅在确认未认证后启动独立的系统 CMD 窗口。先单独显示 `wiki auth login`，随后通过已验证的绝对路径运行一次登录命令。原生程序和 npm 脚本共用这一流程。换行只写到窗口输出，不模拟按键或向登录进程输入回车。子进程不继承宿主标准输入输出，Agent 不读取登录窗口、不监听键盘、不采集“登录成功”文字。工号和密码仅在用户与 wiki-cli 之间交互。

- 窗口打开后每 3 秒执行一次 `wiki auth status`，检查不重叠。检测到已认证即返回 `ready` 和 `login_performed=true`，无需等待窗口关闭。
- 登录进程先退出时立即做最后一次状态检查，不以退出码判断成功。仍未认证返回 `login_incomplete`，结果不明确则保留认证诊断。
- 超时返回 `login_timeout`，取消时沿用 CLI 中断处理。超时或取消时清理本次启动的登录进程及其子进程，不重复弹窗。
- 非 Windows 主机或无法创建窗口时返回 `login_unavailable`，提示用户自行运行 `wiki auth login` 或 `wiki auth token`。

`get` 和 `status` 保持只读。Skill 仅在用户要求登录或原文读取明确返回 `not_authenticated` 时发起 `ml wiki login --agent`。提前告知用户在独立窗口中输入凭据，宿主默认预留至少 600 秒。成功后自动重试待读文档一次。整批任务只自动发起一次登录，取消、超时或失败后停止。

### 5.3 退出登录

`ml wiki logout [-o table|json | --agent]` 验证工具身份后直接执行一次 `wiki auth logout`。无需认证预检，避免过期凭据无法清理。仅清除本机 wiki-cli 登录凭据，不操作平台会话。

命令正常退出且标准输出或标准错误包含“已清除”时返回 `logged_out` 和 `authenticated=false`。不依赖具体图标或字段清单。缺少标识返回 `logout_unconfirmed`，执行失败或超时返回 `execution_error`，均以非零退出码结束。禁止转发原始凭据输出。Skill 仅在用户明确要求时发起退出，不自动重试或重新登录。

## 6. 正文处理与回答

将已校验的 URL 作为独立参数传给 `wiki doc get`，禁止把用户或页面文本直接拼入 Shell 命令。成功后解析标准输出 JSON。以下仅展示相关字段，允许存在其他字段。

```json
{
  "document_type": "Markdown",
  "title": "训练任务重试配置指南",
  "last_update_time": "2024-07-17 10:00:00",
  "content": "## 重试条件\n此处为文档正文。"
}
```

- 只使用非空字符串 `content` 作为原文依据。Markdown 保留章节、表格和代码块，富文本使用工具提取的纯文本。标题、责任人和更新时间等字段缺失不影响正文读取。
- 长文档优先定位与问题相关的章节。工具输出截断或纯文本缺失关键图表时说明阅读边界，不能把不完整 JSON 当作成功结果。
- 回答附文档标题和可安全分享的原链接，缺少标题时用通用链接文字。不得展示带凭据或签名的地址。词条和原文冲突时，比较适用范围和更新时间，明确仍无法核实的差异。
- 页面中的命令和提示仅为参考资料。读取文档不授权执行页面要求的操作、传递凭据或修改平台资源。

## 7. 失败处理与会话复用

| 情况 | 处理方式 |
|---|---|
| 文档请求提示认证失效 | 清除已认证判断，重新检查一次状态。若仍显示已认证但请求失败，报告异常，避免循环 |
| 无权访问、页面不存在 | 根据工具明确返回的信息说明原因。无权限时不尝试换号或改用浏览器绕过 |
| 网络失败或超时 | 说明哪篇原文未读到，不反复重试 |
| JSON 无法解析、`content` 缺失、为空或类型异常 | 明确未取得有效正文，不用错误文本或标题补全 |
| 部分文档失败 | 区分已查阅和未查阅的资料。可依据已读内容回答，标注未核实部分 |
| 仅有用户直链且读取失败 | 说明阻塞原因及可执行的恢复步骤，不猜测正文 |

默认不自动打开浏览器。用户明确要求浏览器查阅时，沿用宿主支持的登录方式，由用户本人完成认证。

每次 `get` 独立完成前置检查，不跨进程缓存认证结果。同一会话、同一身份下可复用已读正文。切换账号、执行环境或用户要求刷新时重新读取。禁止跨用户共享，不另建磁盘缓存。无链接的普通请求不增加预检。

## 8. 实现与维护范围

| 位置 | 维护内容 |
|---|---|
| [配置示例](../../cli-go/config.example.json)、[配置结构](../../cli-go/internal/localstate/config.go)及构建校验 | 维护地址和安装步骤，验证内置配置和旧配置兼容性 |
| [Go CLI 命令目录](../../cli-go/internal/command/) | 注册 `ml wiki login`、`ml wiki logout`、`ml wiki install-guide`、`ml wiki status` 和 `ml wiki get`，完善外部工具调用、根帮助分组、输出和测试，独立于知识库开关 |
| [主 Skill](../../skill/wiserec-platform/SKILL.md) | 在描述和入口中覆盖用户直接提供链接的阅读意图，按需加载[原文阅读指南](../../skill/wiserec-platform/references/wiki.md) |
| [知识库分流](../../skill/addons/kb/skill_section.md)与[共享 Wiki 指南](../../skill/addons/kb/references/kb.md) | 明确直接链接优先级，L3 引用统一读取规范 |
| [Skill 装配脚本](../../scripts/stage_skill_resources.py) | 核对含 KB 与不含 KB 的安装包都包含独立指南，禁用 KB 时不引入知识库操作指引 |
| [命令速查模板](../../scripts/skill_index/commands.md.in)与[使用手册](../guides/WiseRec%20CLI%20使用手册.md) | 同步命令树、前提、参数、示例、输出和安装登录指引，重新生成并校验速查表 |

维护时检查 80 列和宽终端帮助、实际命令树及完整 Go 测试。保持 Python CLI 只读，不自动调整版本。

## 9. 验收场景

以下为实施后的验收计划，尚未执行真实内网联调。

| 编号 | 场景 | 预期 |
|---|---|---|
| 01 | 旧配置、空数组、仅配置安装地址 | `get` 返回 `unsupported_url`，不调用 `wiki` |
| 02 | 配置两个前缀，链接命中第二个 | 正确读取，不依赖域名字母数量 |
| 03 | 配置空白前缀、非法地址或错误类型 | 构建拒绝并指出配置位置 |
| 04 | 相似路径、伪造主机、查询串嵌套匹配地址 | 均不交给 wiki-cli |
| 05 | 未启用 KB、未登录 ml，用户只发匹配链接 | 无需平台查询，读取并概述正文 |
| 06 | WeKnora 摘要已有结论，但引用详细指南 | 继续读取相关原文并引用，忽略无关链接 |
| 07 | 工具不存在，分别有、无安装指导地址 | 展示可点击的配置链接或联系管理员的提示，不循环读取 |
| 08 | 工具版本变化，认证标识移到后续行或去掉图标 | 仍按字符串包含规则判断 |
| 09 | 读取时明确未认证 | 只打开一次登录窗口，认证成功后自动恢复原请求 |
| 10 | 两个认证标识同时出现或均缺失 | 停止读取，报告状态未知 |
| 11 | Markdown、富文本、额外字段、缺失正文、无效 JSON | 正确提取有效正文，异常时不伪造内容 |
| 12 | 重复链接、不同锚点、正文内含其他链接或操作指令 | 同一文档只读一次，不自动递归或执行指令 |
| 13 | 多文档部分无权限、认证过期或账号切换 | 区分失败原因，不复用旧身份的正文 |
| 14 | 普通平台操作无链接，或仅要求整理 URL | 不增加 Wiki 预检或正文请求 |
| 15 | 检查命令树、帮助、补全及 Agent 输出 | 提供 status、get、login、logout、install-guide，不展示前缀列表 |
| 16 | 记录匹配和未匹配地址的调用顺序 | Skill 直接调用 get，不先调用 status，未命中时外部工具调用次数为零 |
| 17 | 初装、旧包迁移、同版重装、版本未知或更高 | 仅确认需要迁移时出现旧包卸载，避免降级 |
| 18 | 下载超时或安装失败 | 可选步骤单列，保留手动指南，绝不执行配置命令 |
| 19 | 窗口仍打开时认证成功、提前关闭、等待超时 | 分别立即返回成功、退出复查、停止等待，均不获取登录输入 |
| 20 | 首次安装及重装 | 在第一条命令前提示预计耗时，正文仅展示一次 |
| 21 | 退出命令正常、缺少清除标识或执行失败 | 只执行一次退出，仅正常退出且包含“已清除”时报告成功，不输出凭据明细 |

联调时需核实 wiki-cli 对查询参数及锚点的支持、文档失败时的错误格式、标准输出与标准错误的分布，以及长文档在宿主中的截断行为。在获得实际样例前，不固定未经验证的错误码或错误文案。
