# AGENTS.md

## Python CLI 已废弃

- `cli-python/` 是只读的历史实现。禁止在该目录新增仓库文件，禁止修改、重命名或删除任何现有受 Git 跟踪的文件，包括源码、测试、配置、版本文件和打包脚本。代码生成、版本同步、格式化与依赖更新同样受此限制。
- 所有 CLI 新功能、修复、命令和帮助更新均在 `cli-go/` 及相关维护目录实施。现有的 Python CLI 帮助、配置示例和测试可作为只读参考。
- `versions.toml` 的 `components.cli` 保留历史 Python CLI 版本。Go CLI 的版本使用 `components.cli_go`。

## CLI 设计强制约束

每次设计或实施 CLI 变更时（包括新增、修改、重命名和删除命令），必须遵守以下约束：

1. **业务请求头**：新增 CLI 命令调用接口时，请求头必须携带 `businessid`。其值必须读取自 `business.json` 中当前具体环境的 `selected.businessId`，不得硬编码或使用其他环境的值。
2. **时间展示**：创建时间、更新时间等字段若采用含 `T`、毫秒、时区偏移等不便阅读的格式，必须转换为适合人类阅读的 `YYYY-MM-DD HH:mm:ss` 格式。按北京时间（UTC+8）展示，并正确转换时区，而非仅替换分隔符。例如，`2026-09-08T06:54:36.000+00:00` 应展示为 `2026-09-08 14:54:36`。
3. **响应示例完整性**：用户提供的响应体可能仅展示部分数据，其他无关数据可能已省略。不得将示例视为完整响应结构，也不得因示例未展示某字段而假定实际接口不存在该字段。
4. **首列 ID 展示**：若第一列展示 ID，该列宽度必须固定为 `36`，不得换行、截断或省略 ID；其他长字段优先换行，以便用户完整复制第一列的 ID。
5. **接口地址来源**：用户给出的请求 URL 若包含 `xxx` 占位符，`xxx` 必须取自 `config.json` 中的 `api_endpoint` 值，不得硬编码为其他地址。
6. **使用手册同步**：若新增或修改 CLI 命令，必须同步更新 `docs/guides/WiseRec CLI 使用手册.md`，检查并更新命令树及对应命令的用途、使用前提、参数与选项、调用示例和输出说明。
7. **CLI 版本只按用户明确要求修改**：新增命令、修复、重构、提交、推送和打包均不得自动递增或修改 CLI 版本号。仅在用户明确要求修改 Go CLI 版本时，按其要求更新 `versions.toml` 的 `components.cli_go`，运行版本同步脚本生成 `cli-go/cmd/ml/version.go`，并同步相关版本测试、README 和发布说明。打包后确认安装包元数据与 `ml --version` 一致。`docs/guides/WiseRec CLI 使用手册.md` 不得写入版本信息。

8. **命令树说明格式**：`ml tree` 输出中，每个命令及命令分组的说明结尾均不得出现任何标点符号；说明正文中的必要标点保留。末尾括注应改写为完整的补充说明，不能仅删除右括号而留下残缺文本。新增命令或修改说明后，必须检查实际命令树输出，确保所有层级遵守此规则。

9. **Skill 同步**：设计或实施 CLI 变更时，必须检查并整理 `skill/` 下的内容，在同一次变更中更新受影响的 Skill 入口、命令速查、操作指引和示例。核对命令名称、参数、支持的管理台、使用前提、输出及操作副作用，清理已失效的说明和示例。涉及命令速查表时，修改 `scripts/skill_index/commands.md.in`，运行 `python scripts/sync_skill_index.py` 重新生成，并运行 `python scripts/sync_skill_index.py --check` 校验。

10. **枚举展示与筛选映射**。新增 Go CLI 命令涉及枚举展示时，使用 `EnumSpec` 统一定义表格文案和 `--agent` 的 `fields` 映射。涉及枚举筛选时，按命令和来源使用 `FilterParamOption` 声明合法入参、别名和请求码，由同一份定义驱动校验、请求参数转换和 `--help`。响应码能否用于筛选，以该命令的入参定义为准。禁止在 `render*` 和 `Args` 中分别手写重复的 `map[string]string`。参见 [field_spec.go](cli-go/internal/command/field_spec.go)。

11. **命令帮助完整性与一致性**：新增或修改 Go CLI 命令、位置参数、选项、默认值、校验规则或帮助渲染时，必须严格遵守下文「Go CLI `--help` 设计强制规范」，并同步检查实际 `--help` 输出、使用手册（第 6 条）和 Skill（第 9 条）。

## Go CLI `--help` 设计强制规范

每次新增或修改 Go CLI 命令、位置参数、选项、默认值、校验规则或帮助渲染逻辑时，必须遵守以下规范：

1. **单一事实来源**：`--help` 内容完全由 Go 代码（Cobra 命令定义、Flag、`help.go`、`help_arguments.go`）生成，禁止引入静态 JSON 或外部文件覆盖运行时定义。
2. **整体版式与顺序**：
   - 顶部固定为 **命令用途说明在前 → 空行 → `Usage:` 在后**；用途不加 `Description:`、`用途：` 等标题前缀，`Usage:` 不套边框。
   - 下方按需依次展示 `Arguments`、`Options`、`Commands`（根命令 `ml --help` 按 `rootCommandGroups` 拆分为业务域分组面板，新增顶级命令须显式归入对应分组，各分组面板共享命令名列宽对齐）→ `Examples:`（无边框）→ 父命令底部引导语（`运行 "<path> <command> --help" 查看子命令的详细用法`，叶子命令不显示）。描述单元格禁止使用 `…` 截断，按中英文混排自然换行。
   - `Options` 顺序固定为：必填业务选项 → 可选业务选项（`--name` 与 `--exact` 相邻成组）→ 分页（`--page`/`--page-size`）→ 输出格式（`--output`/`-o`）→ 跨租户（`--all-business`/`-A`）→ `--agent` → `--help`/`-h`。
   - **`Examples:` 规范**：高频或参数复杂的命令提供 2~3 条典型示例，简单无参命令不凑数；采用 `# 中文说明` + 命令行两行式（多条间空一行），仅使用占位符（不写死真实 ID 或凭据），无边框且不折断命令行，方便直接复制。
3. **命令用途描述（`Short` / `Long`）**：
   - `Short` 用于 `ml tree`、父命令 `Commands` 面板及无 `Long` 时的详情页：一句话动词开头、简明准确，**结尾不得有任何标点**（与第 8 条一致）。
   - `Long` 仅在命令存在额外前提、交互规则、限制或破坏性副作用时补充；首句自成完整概括，关键注意事项单独分段。仅 `wiserec` 支持的命令通过 `Annotations["platform"] = "wiserec"` 自动标注，不手写重复后缀。
4. **参数与选项描述**：
   - `Arguments` 和 `Options` 中每个对外展示的项都必须有简明用途说明，不得仅靠类型、范围或默认值代替；路径参数须区分本地与远端、来源与目标。
   - 请求体/查询条件字段先直接写业务含义（如「模型名称」「任务状态」「单实例最大并发数」），避免满屏「按……筛选」前缀，也不写「（由服务端匹配）」等实现视角的废话；行为开关类选项（如 `--yes`、`--dry-run`、`--no-input`）保持动词开头。
   - **禁止在普通可选筛选项末尾写「，省略时不限」**；仅当省略会触发特定默认值、隐式目标或行为变化（如交互选择、回退默认目录/版本/知识库）时，才明确说明「省略时……」。
   - 不在帮助文案中暴露底层配置字段名或低概率实现细节（如不在每条命令中写 `output_format`，不在 `--exact` 帮助中写英文逗号拼接细节）。
5. **枚举可选值格式**：
   - 统一通过 `setOptionHelp` / `formatEnumValues`（配合 `EnumSpec` / `FilterParamOption`）渲染，与主描述之间统一使用全角逗号连接（`，可选值：`），文字保持终端默认前景色不变（不用 `dim` 弱化）。
   - **≤ 3 项**：行内展示为 `值1（说明1）、值2（说明2）`；无额外说明时直接列 `值1、值2`。
   - **≥ 4 项**：换行顶格展开为 `- 值：说明` 列表（不额外缩进）。
6. **共享选项与输出格式统一**：
   - **输出格式统一用 `-o` / `--output`**，禁止新增独立 `--json` 选项（宿主协议 `auth ping tick` 除外）。所有 `--output` 帮助统一渲染为 `结果输出格式，可选值：...` + `[default: table|text|html]`；业务命令统一使用 `outputFlag(cmd)` 并读取 `authorized` 解析后的 `format`。
   - **分页统一**：`--page` 显示 `INTEGER RANGE [x>=1]` 与「查询页码」；`--page-size` 必须有客户端上限，显示 `INTEGER RANGE [1<=x<=N]` 与「每页条数」（计量单位有特殊含义时明确写出，如 `kb file list`）；默认值统一显示 `[default: …]`。
   - **`--agent` 动态文案**：当前命令含 `-o/--output` 时显示 `输出适合 Agent 的紧凑 JSON（与 -o 互斥）`，不含时显示 `输出适合 Agent 的紧凑 JSON`，忽略 `--agent` 的命令在帮助中隐藏该项。
   - **精确查询 `--exact`**：统一通过 `addExactFlag` 注册，`--name` 为 `<对象>名称（默认模糊匹配，加 --exact 精确查询）`，`--exact` 为 `按完整<对象>名称精确查询，须与 --name 一起使用`。
   - **互斥与至少选一关系**：优先使用 Cobra `MarkFlagsMutuallyExclusive` / `MarkFlagsOneRequired` 声明，由帮助渲染器自动补充提示，且插入在 `，可选值：` 之前。
7. **中英文空格与标点规范**：
   - 中文与英文单词、数字、`--flag` 之间保留 **1 个半角空格**（如 `训练任务 ID`、`加 --exact 精确查询`、`默认 10 条`）。
   - 全角标点（`、`、`：`、`，`、`。`、`（`、`）`）前后不得有多余空格；非面板行不得有行尾空格。
8. **验证门禁**：
   - 逐条检查受影响命令在 80 列及宽终端下的实际 `--help` 输出；修改共享帮助渲染或选项逻辑后，必须运行 `cd cli-go && go test -count=1 ./...`（通过 `TestRegisteredCommandHelp` 全量命令检查、`TestHelpLayout` 与边界校验测试），并同步核对使用手册与 Skill。

### 参考样例（`ml train history list --help`）

以下为标准输出基准（涉及必填选项、文件参数与写操作确认时可对照 `ml model deploy --help`，涉及 `--name`/`--exact`/`-A` 时可对照 `ml train list --help`）：

```text
 分页查询训练任务执行记录

 Usage: ml train history list [OPTIONS] TASK_ID

╭─ Arguments ────────────────────────────────────────────────────────────────────────────────────────────────╮
│ *    task_id      TEXT  训练任务 ID [required]                                                             │
╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯
╭─ Options ──────────────────────────────────────────────────────────────────────────────────────────────────╮
│ --latest-flag          TEXT                       执行记录范围，可选值：true（仅最新实例）、all（包含历史  │
│                                                   实例）                                                   │
│                                                   [default: true]                                          │
│ --status               TEXT                       执行记录状态，可重复指定，可选值：                       │
│                                                   - COMPLETED：执行完成                                    │
│                                                   - FAILED：执行失败                                       │
│                                                   - TIMEOUT：超时                                          │
│                                                   - CANCELED：取消                                         │
│ --sort-field           TEXT                       排序字段，省略时周期任务默认 periodDate、非周期任务默认  │
│                                                   createTime，可选值：                                     │
│                                                   - fileSize：大小                                         │
│                                                   - checkTime：检查时间                                    │
│                                                   - createTime：创建时间（仅非周期任务）                   │
│                                                   - periodDate：周期日期（仅周期任务）                     │
│                                                   - statusTime：结束时间                                   │
│ --sort-order           TEXT                       排序方向，可选值：ascend（升序）、descend（降序）        │
│                                                   [default: descend]                                       │
│ --page                 INTEGER RANGE [x>=1]       查询页码 [default: 1]                                    │
│ --page-size            INTEGER RANGE [1<=x<=200]  每页条数 [default: 10]                                   │
│ --output       -o      TEXT                       结果输出格式，可选值：table（表格）、json（JSON）        │
│                                                   [default: table]                                         │
│ --agent                                           输出适合 Agent 的紧凑 JSON（与 -o 互斥）                 │
│ --help         -h                                 显示当前命令的帮助信息                                   │
╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯

 Examples:
   # 查询任务最新执行记录
   ml train history list TASK_ID

   # 查询包含历史实例在内的失败记录
   ml train history list TASK_ID --latest-flag all --status FAILED
```

## 产品版本来源

- Go CLI、权限管理系统、Agent、权限通知助手的版本由根目录 `versions.toml` 人工维护，各组件独立管理。Go CLI 版本调整须由用户明确提出。
- 修改版本后运行 `python scripts/sync_versions.py`，再运行 `python scripts/sync_versions.py --check`；派生的 `project.version`、`__version__`、`VERSION` 与 `_version.py` 必须一起提交，不分别手改。
- 各产品运行时读取自身包内版本，不使用其他产品版本替代。Agent 的已验证 CLI 搭配版本单独记录在 `compatibility.agent_cli`。
- 不因源文件版本更新宣称已正式发布；正式交付继续遵守原发布门禁。具体来源与打包规则见 `docs/maintenance/版本号管理说明.md`。

## Go CLI 发布说明强制规范

- 第二章“主要功能特性”以上一版本发布说明的同章内容为基线，覆盖当前版本的全部特性，并将本版新增和变更并入对应小节。第五章“更新日志”仅列出相较基线版本的新增特性、问题修复和优化。
- 新增或修改 `docs/releases/CLI_GO_RELEASE_NOTES_*.md` 时，正文全文不得包含超链接，包括 Markdown 行内链接、引用式链接、HTML 链接、章节锚点链接及可自动转换为链接的裸 URL。需要提及其他资料或验证记录时，使用纯文本名称或编号。
- 提交前检查发布说明全文，确认没有残留的链接语法或裸 URL。

## 用户使用手册强制规范

`docs/guides/WiseRec CLI 使用手册.md` 是面向用户的命令使用手册，后续新增和修改必须遵守：

1. **不得包含版本信息**：不写 CLI、安装包、镜像或依赖的版本号、当前版本、历史版本、发布状态、变更历史或升级说明。版本与发布信息放在 README 或独立发布说明中，不得因新增命令或发布流程重新写回手册。
2. **每章统一四类内容**：每个章节按顺序且仅包含“命令格式”“参数与选项”“说明”“示例”四个小节。命令树、首次使用、文件操作和执行命令同样遵守；无独立参数时简述“无需参数”，不得新增“实现原理”“验证结果”“发布说明”等小节。
3. **只教用户使用命令**：保留用途、使用前提、参数默认值、输入路径、输出含义和必要限制；不写开发过程、源码结构、测试记录或实现细节。说明简短直接，避免重复参数表或冗长列举输出字段。
4. **示例必须可对应实际命令**：保留命令本身必需的参数名称（例如算法克隆的 `--version VERSION`），参数值使用占位符，不填具体版本信息；不得为删除版本文字而改写真实命令语法。业务 ID、实例 ID、路径等使用明确占位符或说明过的示例值。
5. **修改后检查整份手册**：核对命令树、各章四类小节、命令及参数与实现一致，确保无版本信息或发布内容；纯文档修改采用结构、内容、示例和差异检查，不添加无意义测试。

## 权限系统统计与图表数据类型

v1.0.3.1 数据看板曾因 MySQL 聚合结果包含 `Decimal`，在模板的 `chart|tojson` 处抛出 `TypeError: Object of type Decimal is not JSON serializable`，导致页面返回 500。后续修改统计页面或接口时必须遵守：

1. **不要假定数据库聚合结果类型一致**：`COUNT`、`SUM`、`SUM(CASE ...)` 等结果的 Python 类型可能因数据库驱动而不同，`SUM` 在空集上还可能返回 `None`；SQLite 测试通过不代表 MySQL 渲染安全。
2. **在服务端数据组装边界统一类型**：聚合结果进入模板上下文、`tojson`、API 响应或图表配置前，按字段语义转成可序列化的 Python 内建数值类型。调用次数等整数指标转为 `int`，空集聚合的 `None` 按统计口径处理为 `0`；金额等需要小数精度的字段不得盲目转成整数。
3. **不要用字符串化掩盖类型问题**：不能依赖模板直接输出、`json.dumps(default=str)` 或前端强制转换来处理 `Decimal`，以免图表拿到字符串而出现排序、计算或展示错误。
4. **覆盖真实序列化路径**：新增或修改统计查询时，测试需模拟 MySQL 返回 `Decimal` 和空集返回 `None`，实际渲染包含 `tojson` 的页面或序列化 API 响应，并断言图表数据为数值类型。正式发布前还需在 MySQL 环境访问有数据的数据看板，确认页面正常返回且图表 JSON 可解析。

## Git 提交与 Push

- 代码完成后，必须先完成测试并确认验证通过，再执行 `git commit`。
- Push 到远程时，必须直接 Push 到 `main` 分支。
- 禁止 Push 到其他分支。

## 权限管理系统升级指南强制规范

后续新建或修改权限管理系统升级指南，必须以 [权限管理系统1.0.3.7升级至1.0.5.7指南](docs/upgrades/权限管理系统1.0.3.7升级至1.0.5.7指南.md) 为格式和 Docker 命令基准：

1. **统一部署方式与章节顺序**：采用 Linux x86_64、外部 MySQL、`docker run`、容器名 `cli-access`、配置目录 `/opt/cli-access-config` 的已验证方式。按“核对现状与结构 → 演练、下载与校验 → 维护窗口与最终备份 → 迁移或切换目标版本 → 验收与放行 → 回滚”组织，不擅自改为 Docker Compose 或省略完整启动命令。
2. **Docker 命令保持一致**：导入、镜像 ID/revision 检查、`docker stop --time 30 cli-access`、旧容器 rename、后台启动、健康检查和日志命令必须与基准指南一致。仅替换实际旧版、目标版、镜像附件及旧容器备份名称。完整保留后台启动的 restart、只读目录挂载、端口、read-only、tmpfs、cap-drop、security-opt、日志驱动及日志轮转参数；不得自行新增、删除或改变参数值。实际部署的网络和 TLS 差异应说明沿用原配置，不以另一套命令替代基准。
3. **迁移结论以代码为准**：比较旧版与目标版迁移代码、模型和实际 schema 要求。不能照抄旧指南的“不迁移”结论；有结构变化时，在最终备份之后、启动新服务之前独立列出单进程显式迁移及数据核对步骤。迁移使用目标镜像、原配置目录和同一 `docker run` 方式；无结构变化时明确无需迁移，不添加多余初始化。
4. **备份和回滚不能省略**：先独立库恢复演练，再停写并完成最终数据库和配置备份，之后才迁移、切换与验收放行。保留真实 service.env、外部数据库、已有管理员、旧容器和镜像。明确是否可直接回滚镜像、有无降级迁移，以及恢复备份对新增数据的影响；禁止手改 schema_versions。
5. **逐块检查命令与发布范围**：文档修改后提取并对比基准指南的命令块，确认除版本、附件和备份容器名外参数一致；只允许按真实结构变化增加必要迁移命令。检查链接、章节顺序及差异，不为纯文档修改添加无意义测试。源码文档修订不等于已替换正式 Release 附件；修改已发布附件或说明须有明确授权，不能悄悄替换二进制、镜像或标签。

## 正式版本发布强制流程

后续所有正式版本必须沿用 v1.0.0、v1.0.3 已验证的统一出包方式：**main 上确定发布提交 → GitHub 正式工作流测试与构建 → Release 草稿 → 下载复核 → 发布正式版 → 验证结果**。不得仅创建 Git 标签、上传本地临时包或只触发工作流后就宣称发布完成。

下文的 Python Wheel、Python 联网和离线 ZIP 及其 Windows 验证脚本仅用于核验历史交付。Go CLI 的 Windows 构建和安装验证以 `.github/workflows/cli-go-windows.yml` 为准，正式交付仍须完成上述流程。

### 1. 确认范围、版本与授权

- 明确目标版本、上一正式版本、本次新增能力及兼容性变化。以 GitHub 实际 Release、标签及源码为准，不把源码版本等同于已发布版本。
- 各发布组件须核对 `versions.toml`、对应运行时版本、发布说明及附件版本。Go CLI 核对 `components.cli_go`、`cli-go/cmd/ml/version.go`、Windows MSI 和便携 ZIP。版本已递增到目标值时不重复递增。
- 用户明确要求“发布正式版本”时，授权包含本流程中的 main 提交与推送、构建、草稿核验及最终发布，无需再次确认同一发布动作；只要求分析、准备、出包或草稿时，不擅自正式发布。
- GitHub 发布不等于部署生产。没有另行授权，不连接生产库执行迁移、不替换生产容器、不调整业务版本准入策略。

### 2. 发布前检查

- 检查分支、工作区、远程、待推送提交。仅向 `main` 推送；明确纳入的文件，不使用不加选择的 `git add .`，不提交个人文件、临时验证文件、真实配置、密码或 Token。
- 用 `gh release view`、远程标签和镜像仓库检查目标版本是否已存在。正式 Release、正式标签和正式镜像不得覆盖、移动或删除重发；同版本已有草稿时先核对其源提交与原工作流，不直接重复创建。
- 核对上一正式版本的附件清单与 `.github/workflows/release.yml`、`access-image.yml`、`release-recover.yml`、`scripts/releasing/prepare-assets.py`、`cli-python/scripts/windows/verify-windows.ps1`。
- 工作流必须读取目标版本的发布说明，不得固定引用旧版说明。Windows 升级测试必须使用明确的上一正式版本提交，并同步升级前版本断言和 manifest 的验证描述。
- 检查组装脚本中的升级指南文件名、附件名及版本常量，按本次发布更新。v1.0.3 时这些地方曾固定为 1.0.0 升级基线及 `Docker-upgrade-1.0.3.md`，后续不得照搬旧值。
- 检查 GitHub 凭据权限。若 HTTPS 推送因缺少 `workflow` scope 被拒，可使用本机**已有且有权访问同一仓库**的 SSH 身份，不改变账号授权或安全设置；没有可用身份时说明具体缺失权限。不得输出 Token、私钥或自动扩大凭据权限。

### 3. 文档必须先于构建完成

- 新建 `docs/releases/RELEASE_NOTES_<版本>.md`，说明相较上一正式版本的能力、下载附件与平台要求、使用前提、升级影响、验证范围和未验证限制。不得把跳过的真实业务/Jupyter 联调写成已验证。
- 同步 `README.md`、`access-service/README.md` 中的当前版本和下载入口；同步 `docs/guides/WiseRec CLI 使用手册.md` 中的命令名称、参数、配置要求和示例，手册不得写入版本信息。保留历史发布说明，不批量改写历史版本含义。
- 更新以下部署资料，避免结构版本、示例镜像标签和迁移要求互相矛盾：
  - `docs/deployment/权限管理系统Docker安装部署与调试指南.md`（Release 的 `Docker-runbook.md` 来源）；
  - `docs/deployment/权限管理系统Docker离线导入与运行.md`（镜像附件 `README.md` 的生成模板）；
  - `docs/deployment/权限管理系统Docker部署与发布指南.md`；
  - 涉及升级时，提供独立的“旧版本升级至新版本指南”，并加入正式附件和校验清单。
- 数据库升级结论必须比较旧版及目标版迁移代码、实际 schema 版本要求，不能只根据应用版本号推断。明确备份恢复演练、停写后的最终备份、单进程显式迁移、数据核对、验收放行和回滚条件。
- 保留原配置与外部数据库，不指导用户覆盖真实 service.env 或重新创建已有管理员。停止服务、最终备份、执行迁移必须分成清晰步骤，禁止可直接整段复制而跳过备份的命令序列。
- 说明结构变化后能否直接回滚镜像、有无降级迁移，以及恢复备份对新增数据的影响。禁止通过手改 schema_versions 冒充迁移或回滚。
- 发布说明和部署指南定稿后再启动正式构建；如果发布提交中的文档或代码仍需修正，应在正式发布前停止未完成的旧构建、提交修正并从新提交重新出包。已有草稿/正式镜像时先按失败恢复规则处理。

### 4. 测试、提交与 main 推送

提交前完成适用的本地测试及差异检查，使用安装了项目依赖的 Python/Node 环境：

```bash
(cd cli-go && go test ./...)
python -m pytest tests -q
PYTHONPATH=access-service python -m pytest access-service/tests -q
node --test access-service/tests/test_time_presets.cjs
git diff --check
```

- 检查测试的退出状态，记录通过和跳过的范围；失败先修复，不能绕过测试。
- 仅文档修改可采用文档、路径、示例与差异检查，不为纯文字变更添加无意义测试；正式出包的 CI 门禁仍必须完整通过。
- 按文件提交并推送 `main`，记录待发布完整 commit SHA。未经提交的本地修改不会进入远程构建。

### 5. 启动并跟踪正式工作流

```bash
gh workflow run release.yml --ref main
gh run list --workflow release.yml --limit 5 --json databaseId,headSha,status,conclusion,url
```

- 选择与本次触发和预期 SHA 匹配的 run ID，不凭列表第一项猜测。确认 head_branch 为 main，head_sha 为本次发布提交。
- 跟踪到完成，阶段性告知结果；不反复高频轮询，不在构建仍运行时结束为“发布成功”。
- 正式流程必须包括：
  1. 校验版本和发布说明存在；
  2. CLI、权限服务、浏览器时区测试；
  3. Windows 联网/离线包构建、全新安装、重复安装、禁止联网取包的离线安装，以及上一正式 CLI 升级验证；
  4. 构建 linux/amd64 权限系统候选镜像，测试最终分发的同一镜像摘要；
  5. MySQL 容器健康、管理员登录、授权允许/拒绝、日志落库、重启及目录挂载配置更新验证；
  6. 镜像来源证明、Docker save/load 往返、离线镜像导出；
  7. `prepare-assets.py` 验证与组装、标记已经测试的镜像摘要、上传 Release 草稿。
- 不为正式标签重新构建另一份未经验证的镜像。不能用普通 main 镜像构建成功替代正式工作流的 Windows 与附件组装验证。

### 6. 必须交付的附件

沿用统一命名（以目标版本替换 `<版本>`）：

| 附件 | 必须核对的内容 |
| --- | --- |
| Go CLI Windows x64 MSI 和便携 ZIP | 使用 Go 工作流规定的命名，核对版本、架构、安装与升级验证 |
| `wiserec-cli-<版本>-windows-py3-online.zip`（历史 Python CLI） | 联网安装脚本、配置、release.json、CLI Wheel |
| `wiserec-cli-<版本>-windows-x64-py312-offline.zip`（历史 Python CLI） | Python 3.12 x64 离线依赖、安装脚本及同一 CLI Wheel |
| `wiserec_cli-<版本>-py3-none-any.whl`（历史 Python CLI） | 包元数据、CLI 运行版本及模块内容 |
| `cli-access-<版本>-linux-amd64.tar.gz` | 可由 docker load 导入，镜像平台、版本和源提交正确 |
| `CLI-install.md`、`CLI-reference.md` | 当前安装方式和完整命令指导 |
| `Docker-runbook.md`、适用的 `Docker-upgrade-<版本>.md` | 当前部署及明确的升级、迁移、回滚步骤 |
| `README.md`、`service.env.example` | 离线镜像信息和无真实凭据的配置示例 |
| `manifest.json`、`SHA256SUMS` | 构建来源、平台、镜像身份、附件完整性 |

若以后更改 Python 或 CPU 平台，必须同步文件名、构建/安装验证、manifest 和文档，不能仅改附件名。CLI 离线包不包含 Python/Edge 本体；权限系统镜像不包含 MySQL 或 Jupyter Server，说明中必须明确。

### 7. 下载草稿附件并独立复核

所有构建 job 成功后，检查草稿的 isDraft、isPrerelease、targetCommitish、标题、正文及完整附件清单。下载到新的独立临时目录，至少完成：

- `SHA256SUMS` 中每个文件的哈希匹配，清单覆盖全部预期附件（校验文件自身除外），没有遗漏、额外临时文件或凭据。
- 独立 Wheel 的 METADATA Version、包内 __version__、CI 安装后 `ml --version` 均为目标版本。
- 两个 Windows ZIP 的 release.json 版本与目标一致；离线目标为声明的 Python/架构；包内 CLI Wheel 与独立 Wheel 字节一致。
- manifest 的 image_version、release_tag、image_tag、image_revision 与本次版本和测试提交一致。
- Docker 归档的镜像配置哈希对应 manifest.image_id；版本与 revision 标签、平台及导入标签正确；来源摘要为已通过测试的摘要。
- 文件 SHA256、Docker image ID 和仓库镜像摘要属于不同对象，分别验证，不能混用。
- 附件中的部署指南、升级指南和 CLI 参考与发布提交中的对应文件一致，发布正文引用本次版本的说明。

任一项不通过，保持草稿，修复并重新验证，不能带问题发布。

### 8. 正式发布及最终确认

仅在用户已授权正式发布且以上门禁全部通过后执行发布。将下面变量替换为已核对值；命令中的说明文件必须存在：

```bash
gh release edit "v$RELEASE_VERSION" --draft=false --prerelease=false --latest   --title "$RELEASE_TITLE" --notes-file "docs/releases/RELEASE_NOTES_${RELEASE_VERSION}.md"
gh release view "v$RELEASE_VERSION" --json isDraft,isPrerelease,publishedAt,url,targetCommitish,assets
```

- 对新的最高稳定版本设置 latest；历史维护版本不得无意替换较新的 latest。
- 核实 isDraft=false、isPrerelease=false、publishedAt 非空，正式标签指向测试提交，附件齐全；若设 latest，查询 GitHub latest 接口确认目标版本。
- 在右侧浏览器展示正式 Release 链接，最终说明下载地址、附件类型、验证结果和升级指南入口；涉及数据库变化时强调必须迁移，明确生产未自动升级。
- 最后检查工作区与 main 推送状态，报告有意保留的未提交文件。不得把“已创建草稿”说成“已正式发布”。

### 9. 失败恢复与不可变产物

- 测试或构建失败：先读失败步骤日志并定位原因，不跳过门禁、不拿别的提交产物凑包。只有确定是临时基础设施故障时才重试相同构建。
- CLI 和镜像成功、草稿附件组装失败：核实原 run ID、源提交及成功 job；可以使用 `release-recover.yml` 的 source_run 恢复**已存在且指向该提交的草稿**。该工作流不是任意失败的通用重发工具。
- 恢复必须保留原二进制和已验证镜像摘要，重新校验组装代码、文档及 SHA256SUMS。若修复涉及应用代码，必须重新构建和测试，不得只替换说明冒充新代码。
- 已生成正式镜像标签但没有可恢复草稿时，先确认标签对应的原始 run、commit 和摘要，制定可验证的恢复路径；不得覆盖标签或盲目反复触发创建流程。
- 已发布版本的代码、标签、镜像及二进制附件不可变；修复用新版本发布。修改已发布说明或补充附件需要明确范围和授权，不得悄悄替换。

## 上下文压缩

整理或压缩当前任务上下文时：

- 清理无效信息。
- 删除或标记已废弃的方案。
- 删除已完成且无需继续参考的内容。
- 删除与当前目标无关的历史记录。
- 删除低价值的重复输出。
- 重新生成精简任务摘要，仅保留：
  - 当前目标
  - 核心约束
  - 已确认决策
  - 当前进度
  - 未解决问题
  - 下一步计划
- 后续执行任务时，以最新任务摘要为主要依据，不依赖已失效的历史信息。

## 交互与可见性

- 涉及网页搜索、网页操作或视觉检查时，打开并保持 Codex 右侧浏览器面板可见，以便用户旁观和参与决策。
- 纯本地代码、文件操作和文本搜索可以在后台执行，无需打开浏览器面板。
- 遇到关键方案选择或不可逆操作时：
  1. 先说明可选方案及主要取舍。
  2. 等待用户确认后再执行。
- 每完成一个关键阶段，简短汇报：
  - 当前发现
  - 下一步计划

## Cursor Cloud specific instructions

- 开发用 Python 3.12 虚拟环境位于 `/opt/wiserec-venv`。`python`、`ml` 和 `pytest` 已在 PATH 上。`/usr/local/bin/python` 必须保持为包装脚本；改成指向虚拟环境解释器的符号链接后，Python 会退回系统前缀，已安装的包会无法导入。
- 环境启动后本机 MySQL 8 监听 `127.0.0.1:3306`。连接串和 `COOKIE_SECURE=false` 在 `/opt/cli-access-dev/service.env`。不要提交该文件。
- 在 `access-service` 目录用 `SERVICE_ENV_FILE=/opt/cli-access-dev/service.env python -m app.serve` 启动权限服务。健康检查地址是 `http://127.0.0.1:8008/cli-permission/healthz`。本地超级管理员账号是 `cloud-admin`，密码在 `/opt/cli-access-dev/admin.password`。
- 测试与 CI 相同：先设置 `_TYPER_FORCE_DISABLE_TERMINAL=1`，再执行 `python -m pytest tests -q`、`PYTHONPATH=access-service python -m pytest access-service/tests -q`，以及 `node --test access-service/tests/test_time_presets.cjs access-service/tests/test_environment_pills.cjs`。
- 未预装 Playwright 浏览器。对真实平台执行 `ml login` 之前，先运行 `python -m playwright install chromium`。

## 模块大小与可维护性

- 单个模块原则上必须小于 `500 LoC`，测试代码不计入。
- 单个文件接近 `800 LoC` 时，必须考虑并执行拆分，创建新的 module。
- 拆分时应保持职责清晰，避免通过简单搬移代码制造无意义的模块。
