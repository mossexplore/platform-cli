# WeKnora LLM-Wiki 知识库目录架构与自动同步设计方案

## 1. 背景与设计目标

### 1.1 现状与痛点

当前项目已完成 WeKnora `v0.9.0`（Wiki 知识库模式，内网无 Embedding 模型）与独立只读网关 `kb-gateway`、Go CLI `ml kb` 的集成（参见 [WeKnora Wiki 知识库集成与网关只读转发设计方案](WeKnora%20Wiki知识库集成与网关只读转发设计方案.md)）。在实际将内网存量知识（单库 40~50+ 篇、5 个以上业务目录）持续导入和维护的过程中，暴露出以下核心痛点：

1. **手工维护成本高**：直接在 WeKnora Web UI 上传、替换、删除文档，难以追踪哪些页面已更新、哪些已过时。
2. **源文档与 Wiki `slug` 脱节**：通过「添加文档」上传原始文件触发后台异步蒸馏时，生成的 `slug` 不可控，且 1 份原文件可能拆成多个 Wiki 页，无法稳定构建导航页。
3. **无 Embedding 场景下的字面检索瓶颈**：`ml kb search` 依赖字面关键词匹配，缺少统一目录地图和术语/简称对照时，宽泛提问容易出现 0 命中。
4. **单页截断与草稿污染风险**：`kb-gateway` 对单页正文有 **64 KB** 预览上限；搜索超采候选窗口上限为 50 条，残留草稿会挤占已发布页的召回名额。

### 1.2 设计目标

借鉴业界成熟的 **LLM Wiki 架构**（`raw/` + `wiki/` + `index` + `log` + `Ingest / Query / Lint`）与 **Diátaxis 文档四象限分类法**，结合 Knowledge-as-Code 思路，建立一套长期可持续演进的知识库治理方案：

1. **本地/Git 作为唯一事实源**：原始素材（`raw/`）与结构化知识（`wiki/`）彻底分离，WeKnora 仅作为只读发布与消费层。
2. **读写通道严格物理隔离**：不破坏员工侧 `kb-gateway` 的纯只读边界，管理员侧通过独立同步工具直连 WeKnora 后端写接口。
3. **确定性 1:1 `slug` 映射**：直接通过 WeKnora Wiki 页面 API 写入，本地维护的 `slug` 与远端完全一致，秒级生效。
4. **索引全自动生成与维护**：由文档 YAML Frontmatter 自动生成根导航 `index` 与各目录子导航 `<dir>/index`，自动清理失效的已管理导航。
5. **全生命周期闭环治理**：标准化覆盖读取、新增（Ingest）、更新（Update）、下线（Archive）、删除（Delete）与双层体检（Lint）。

---

## 2. 总体架构与读写分离安全边界

### 2.1 端到端双通道架构

```mermaid
flowchart LR
    subgraph Admin["管理员侧 / 内网 CI（写通道）"]
        Raw["raw/ 不可变原始素材<br/>(Word / PDF / 群聊 / 工单)"]
        Agent["本地 Agent (DSH)<br/>按 SCHEMA.md 执行 Ingest / Update / Lint"]
        Wiki["wiki/ 标准 Markdown<br/>(Frontmatter + < 30KB 正文)"]
        Meta["_meta/ 治理元数据<br/>(log.md / targets/)"]
        Sync["wk-sync 自动同步工具<br/>build-index / lint / status / push / pull"]

        Raw -->|"编译与溯源"| Agent
        Agent -->|"写入/修订"| Wiki
        Agent -->|"追加审计"| Meta
        Wiki --> Sync
        Meta <--> Sync
    end

    subgraph WeKnora["WeKnora v0.9.0 服务端 (Linux amd64)"]
        App["weknora-app (:8089 / :8080)<br/>Wiki Pages REST API"]
        PG[("ParadeDB (PG17)")]
        App <--> PG
    end

    subgraph Employee["员工终端 / DSH（只读消费通道，保持不变）"]
        ML["ml kb list / page list / search / page show"]
        AS["access-service<br/>(300s HMAC 动作票据)"]
        KBGW["kb-gateway<br/>(仅 GET · 只读 retrieve Key)"]
        ML -->|"1. 准入取票"| AS
        ML -->|"2. 携票只读查询"| KBGW
        KBGW -->|"GET /api/v1/..."| App
    end

    Sync -->|"POST / PUT / DELETE / GET<br/>(管理员写权限 X-API-Key)"| App
```

### 2.2 职责与凭据边界

| 角色 / 组件 | 允许操作 | 凭据来源 | 禁止事项 |
| --- | --- | --- | --- |
| **`kb-gateway`（员工只读面）** | 仅 `GET`（列表、搜索、单页预览、授权原文件下载） | 仅具 `retrieve` 权限的 Scoped API Key | 严禁暴露任何写接口或使用管理员 Key |
| **`wk-sync`（管理员写面）** | `GET` / `POST` / `PUT` / `DELETE` Wiki 页面 | 管理员复制 `wk-sync.env.example` 为本地 `wk-sync.env` 并填写独立管理员/写权限 Key（支持 `--config` 指向多环境副本；`wk-sync.env` 必须加入 `.gitignore`） | 严禁将真实 `wk-sync.env` 或 Key 提交到 Git、MSI 安装包或员工电脑 |
| **本地 Agent（DSH）** | 读取 `raw/`、按 `SCHEMA.md` 编辑 `wiki/` 与 `_meta/log.md`、执行本地 `lint` | 无远端写凭据 | 不绕过 `lint` 门禁直接推送 |

---

## 3. 知识库目录与文档规范设计

### 3.1 本地目录树（与 WeKnora 1:1 镜像）

放弃按组织架构、部门或人名建目录（组织调整即失效），统一采用 **Diátaxis 四象限**划分顶级目录，确保结构长期稳定：

```text
<知识库根目录>/
├── .gitignore                     # 强制忽略 wk-sync.env、wk-sync.*.env（保留 *.example）
├── SCHEMA.md                      # 给本地 Agent 的维护宪法（Ingest / Update / Delete / Lint 规则）
├── wk-sync.env.example            # 【入库模板】连接配置示例文件，不含任何真实密钥
├── wk-sync.env                    # 【本地自建，不入库】由管理员拷贝示例文件并填写真实连接信息
├── raw/                           # 【不上 WeKnora】原始不可变素材（只增不改）
│   ├── 2026-12/                   # 按月份归档新收到的 Word/PDF/PPT/群聊/工单
│   └── archive/                   # 已废止、被替代的旧资料原件归档
├── wiki/                          # 【1:1 镜像同步到 WeKnora】唯一消费层
│   ├── index.md                   # 根导航页（slug: index，< 5 KB，脚本自动生成）
│   ├── 01-concepts/               # 概念、架构、核心原理与名词定义
│   │   ├── _index.md              # 目录子导航（slug: concepts/index，自动生成）
│   │   └── ...
│   ├── 02-guides/                 # 操作指南、SOP、接入与发布流程（最多再拆 1 层业务子目录）
│   │   ├── _index.md              # slug: guides/index
│   │   └── ...
│   ├── 03-reference/              # 参数手册、命令/接口/配置速查
│   │   ├── _index.md              # slug: reference/index
│   │   └── ...
│   └── 04-troubleshooting/        # 报错排障、FAQ、事故复盘（Agent 检索最高频）
│       ├── _index.md              # slug: troubleshooting/index
│       └── ...
├── _meta/                         # 【不上 WeKnora】自动化与审计元数据
│   ├── log.md                     # 只追加的变更日志
│   ├── workspace                  # init 创建的工作区标记
│   ├── targets/                   # 分目标存储哈希、版本、类型及导航归属
│   └── kb_description.txt         # 自动生成的 WeKnora 知识库描述建议文案
└── wk-sync/
    └── wk_sync.py                 # 自动索引、体检与增量同步工具（纯 Python 标准库）
```

**目录深度约束**：`wiki/` 下建议保持 **1 层分类目录**；单分类超过 30 篇时允许按产品/模块再拆 1 层，**严格不超过 2 层**，避免导航跳转过深。

### 3.2 单篇文档元数据规范（YAML Frontmatter）

每篇 `wiki/` 下的业务 Markdown 顶部强制包含标准 Frontmatter，用于驱动自动建索引、字面检索与增量同步：

```yaml
---
title: 训练日志下载失败排障
slug: troubleshooting/train-logs-download
category: 04-troubleshooting
page_type: concept
summary: 排查 dps-train 归档超时、代理拦截及分布式角色日志缺失问题
keywords: [日志下载, dps-train, 归档超时, HTTPS_PROXY, ml train logs]
aliases: [日志拉不下来, plog下载失败]
status: active
updated_at: 2026-12-18
sources: [raw/2026-12/训练排障记录.docx]
---
```

| 字段 | 必填 | 约束与说明 |
| --- | --- | --- |
| `title` | 是 | 明确、自包含的中文/中英标题 |
| `slug` | 是 | 全局唯一，建议 `<分类前缀>/<短横线英文或中文名>`，逐段仅允许中英文、数字、`-`、`_`，禁止空段、`.`、`..`、空格与反斜杠 |
| `category` | 是 | 对应 `wiki/` 一级目录名（如 `04-troubleshooting`） |
| `page_type` | 否 | 默认 `concept`（与 WeKnora `v0.9.0` 实测新建接口一致） |
| `summary` | 是 | 1 句话概括本文解决什么问题（≤ 80 字），直接写入 WeKnora 摘要与索引表 |
| `keywords` | 是 | 3~8 个高频字面检索短词（业务名、英文简称、命令名、报错码） |
| `aliases` | 否 | 常见口语别名或简称，自动汇总进入根导航 `index.md` 的术语对照表 |
| `status` | 否 | `active`（默认，参与索引并推送发布）或 `archived`（下线，从索引剔除并删除远端页面） |
| `updated_at` | 否 | `YYYY-MM-DD` 最后修订日期 |
| `sources` | 否 | 对应的 `raw/` 原始素材相对路径，保证知识可溯源 |

### 3.3 面向无 Embedding 与 64 KB 截断的写作红线

1. **一篇一主题，体积严控**：正文控制在 **5 KB ~ 30 KB**；`lint` 在 **> 45 KB** 发出警告，**> 60 KB** 直接阻断推送（为 `kb-gateway` 的 64 KB 截断线留足安全余量）。
2. **字面关键词完备**：面向无向量检索场景，术语首次出现写清「中文名（英文/简称）」，排障文档保留脱敏后的原始错误码与报错关键词。
3. **段落自包含**：禁止“同上”“参考前文”等模糊指代；跨篇引用统一注明目标 `slug` 或文档标题，不使用失效的本地相对路径。
4. **安全脱敏红线**：严禁出现真实密码、Token、Cookie、API Key、AK/SK、私钥或敏感生产数据，统一使用占位符。

---

## 4. 两级自动索引与多库自适应路由设计

### 4.1 自动索引生成机制（零手工维护）

`wiki/index.md` 与各目录 `wiki/<category>/_index.md` **禁止手工编辑**，由 `wk-sync build-index` 扫描所有 `status: active` 文档的 Frontmatter 自动生成：

1. **根导航页（`wiki/index.md` → `slug: index`，严格 `< 5 KB`）**：
   - 第 1 节「分类目录路由表」：列出每个分类名称、覆盖范围、高频检索词、子导航 `slug`（如 `troubleshooting/index`）及文档数；
   - 第 2 节「高频术语与简称对照表」：自动聚合全库文档的 `aliases` 字段并指向所属子导航 `slug`。
2. **分类子导航页（`wiki/<dir>/_index.md` → `slug: <dir_prefix>/index`，严格 `< 15 KB`）**：
   - 分类表或根导航术语表超限时按完整行拆到 `wiki/_nav/`，通过 `<分类前缀>/index-001` 或 `glossary/index-001` 等页面访问，每页小于 15 KB。单行或链接清单超限则阻断发布。分类表列出本分类下全部活跃文档的序号、标题、一句话 `summary`、高频 `keywords` 与**真实 `slug`**。
3. **知识库描述文案（`_meta/kb_description.txt`）**：
   - 自动汇总分类与总篇数，末尾固定附加 `提供两级导航页 index，首次查阅或定位主题时优先读取 index。`

### 4.2 多知识库共存的自适应检索策略

内网通常同时存在「无导航小库」「单层 `index` 库」「两级 `index` 大库」。**不在 Skill 中硬编码任何 `kb_id`**，而是通过 **WeKnora 库描述自声明 + Skill 静默回退** 实现无缝共存：

| 知识库形态 | WeKnora `description` 约定 | Agent 检索路径 |
| --- | --- | --- |
| **普通小库（无 `index`）** | 正常写业务说明，不提 `index` | 直接 `ml kb search "<短词>"` → 未命中再 `ml kb page list`（0 额外请求） |
| **单层导航库（≤ 40 篇）** | 末尾注明：`提供导航页 index` | 会话首次读 `index`（缓存复用）→ 直接 `ml kb page show <slug>`（2 跳） |
| **两级导航大库（> 40 篇）** | 末尾注明：`提供两级导航页 index` | 会话首次读 `index` → 仅展开最相关的 **1 个** `<dir>/index` → `ml kb page show <slug>`（3 跳） |

- **异常回退**：若 `index` 返回 `404`，自动静默回退到 `ml kb search` / `ml kb page list`，不中断用户问答；
- **精确直搜**：当用户给出明确报错码或命令名时，允许直接 `ml kb search` 一步命中，未命中再回退到 `index`。

---

## 5. WeKnora `v0.9.0` 同步接口契约与 `wk-sync` 设计

### 5.1 已实测对齐的 WeKnora `v0.9.0` Wiki 接口契约

以下接口已对照 WeKnora `v0.9.0` 实际请求抓包确认（均使用 `X-API-Key` 管理员/写权限凭据，含 `/` 的 `slug` 按段 `URL PathEscape`）：

| 动作 | HTTP 方法与路径 | 请求体与关键行为 |
| --- | --- | --- |
| **分页列出** | `GET /api/v1/knowledgebase/{kb_id}/wiki/pages?page=N&page_size=50` | 获取远端全量页面清单（用于状态比对与孤儿页检测） |
| **单页读取** | `GET /api/v1/knowledgebase/{kb_id}/wiki/pages/*slug` | 获取远端当前正文、摘要与乐观锁版本号 `version` |
| **新建页面** | `POST /api/v1/knowledgebase/{kb_id}/wiki/pages` | `{"slug":"...","title":"...","page_type":"concept","content":"..."}`；实测响应默认 `status: "published"`，无需额外发布调用。若 `POST` 未持久化 `summary`，脚本自动紧跟一次 `PUT` 补写 `summary` |
| **更新页面** | `PUT /api/v1/knowledgebase/{kb_id}/wiki/pages/*slug` | `{"title":"...","summary":"...","content":"...","version":N}`；使用计划阶段比对通过的版本，写入冲突时停止 |
| **下线/删除** | `DELETE /api/v1/knowledgebase/{kb_id}/wiki/pages/*slug` | 彻底移除远端页面（下线与删除统一走 `DELETE`，确保远端零草稿残留，不挤占搜索候选窗口） |

> 说明：WeKnora `v0.9.0` 界面新建页面提供「概念、实体、综合、对比」4 种 `page_type`，同步工具默认使用已验证的 `concept`，并允许单篇文档通过 Frontmatter 覆盖。

### 5.2 连接配置规范（`wk-sync.env.example` → `wk-sync.env`）

工具采用「**模板入库、本地拷贝填写**」的连接配置方式：仓库仅提交无真实凭据的 `wk-sync.env.example`，管理员首次使用前必须将其复制为本地 `wk-sync.env`（已由 `.gitignore` 忽略），填入实际连接信息后运行工具。

```dotenv
# 复制本文件为 wk-sync.env 并填写真实连接信息（严禁将 wk-sync.env 提交至 Git）

# WeKnora 后端访问地址（不含末尾 /）
WEKNORA_BASE_URL=http://<宿主机IP>:8089

# WeKnora 具备 Wiki 写权限的管理员 API Key（禁止与员工侧只读 kb-gateway 共用 Key）
WEKNORA_ADMIN_API_KEY=

# 目标同步知识库 ID
WEKNORA_KB_ID=

# 可选：知识库展示名称（用于生成根导航 index 标题与 kb_description.txt，留空时取根目录名）
WEKNORA_KB_NAME=

# 可选：单次 HTTP 请求超时秒数（默认 15）
WEKNORA_TIMEOUT_SECONDS=15
```

- **配置加载规则**：默认读取工作根目录下的 `wk-sync.env`；需要同时管理灰度库与正式库时，可分别拷贝为 `wk-sync.preview.env`、`wk-sync.prod.env`，通过 `--config wk-sync.preview.env` 显式指定。
- **参数优先级**：命令行显式参数 > 当前进程环境变量 > 配置文件（`wk-sync.env`）。
- **防误提交保护**：`.gitignore` 强制忽略 `wk-sync.env` 与 `wk-sync.*.env`（放行 `*.example`）；缺失配置文件时脚本明确提示「请先复制 `wk-sync.env.example` 为 `wk-sync.env` 并填写配置」。

### 5.3 `wk-sync` 子命令与增量同步机制

`wk-sync/wk_sync.py` 采用纯 Python 3 标准库实现（零外部依赖，跨 Windows / macOS / Linux），提供 6 个子命令：

| 子命令 | 用途 | 核心逻辑 |
| --- | --- | --- |
| `wk_sync.py init` | 初始化目录 | 创建 `raw/`、`wiki/01~04/`、`_meta/log.md` |
| `wk_sync.py build-index` | 重建索引 | 扫描活跃文档 Frontmatter，自动重写 `wiki/index.md`、`*/_index.md` 与 `_meta/kb_description.txt` |
| `wk_sync.py lint` | 规则体检 | 校验必填头、`slug` 合法性与唯一性、体积（45 KB 警告 / 60 KB 阻断）、代码块闭合、疑似明文凭据 |
| `wk_sync.py status` | 差异盘点 | 比对本地、目标状态和远端，输出 `CREATE / UPDATE / DELETE / KEEP / CONFLICT` |
| `wk_sync.py push` | 增量同步 | 依次执行 `build-index` → `lint`（有错阻断）→ 增量 `POST`/`PUT`/`DELETE` → 逐页保存目标状态，完成后追加 `log.md`。支持 `--dry-run`（仅预览）与 `--prune`（仅清理当前目标已管理的孤儿页） |
| `wk_sync.py pull` | 远端快照 | 导出远端全部页面元数据至 `_meta/remote_snapshot/remote_pages.json` 供盘点或备份 |

### 5.4 发布顺序、冲突和恢复

1. `init` 写入工作区标记。旧工作区需重跑一次。拒绝从无业务文档的目录推送。Frontmatter 仅支持单行字段与行内数组，重复键、多行值、未知状态和状态行尾注释均阻断发布。
2. 按服务器地址和知识库 ID 隔离 `_meta/targets/<摘要>.json`。旧 `sync_state.json` 无法证明归属，不自动导入。每页记录标题、摘要、正文和类型的联合哈希，以及远端版本、页面类型和导航标记。列表缺少版本时读取详情。
3. 仅本地变化时增量更新。远端版本变化、已管理的活跃页被删除或首次遇到同名页时中止整个计划。先 `pull --with-content` 核对，管理员可用 `push --force --dry-run` 预览，再去掉预览参数接管或覆盖活跃页。页面类型变化需迁移到新 slug。
4. 先写业务页，再写分页、分类和根导航，最后删除。普通推送清理显式归档的已管理页面和失效的已管理导航。`--prune` 才清理本地文件已移除的已管理业务页。未接管的远端孤儿页保留。至少删除 5 页时须指定 `--confirm-delete KB_ID`。删除前再次比对版本，强制覆盖不绕过删除冲突。DELETE 缺少条件版本参数，仍需避免并发编辑。
5. 写入后回读核对内容及版本，删除后回读须返回 404。其他 HTTP 404 均失败。逐页用临时文件原子替换目标状态，新建后待补摘要的页面记录为未完成。失败时保留已完成进度，重试前核对差异。同一目标应串行发布并持久保留状态目录。


---

## 6. 全生命周期治理流程

### 6.1 五大日常操作 SOP

| 生命周期动作 | 本地操作（人 + DSH） | 自动化同步动作 |
| --- | --- | --- |
| **新增（Ingest）** | 1. 原始素材放入 `raw/YYYY-MM/`；<br>2. DSH 按 `SCHEMA.md` 编译拆分（每篇 `< 30 KB`）写入对应 `wiki/` 目录；<br>3. 追加 `_meta/log.md` | `python wk-sync/wk_sync.py push --dry-run` 核对后执行 `push` |
| **更新（Update）** | 1. 新版原件放入 `raw/YYYY-MM/`（保留历史原件）；<br>2. DSH 对比差异原地修订对应 `wiki/` 文件，更新 `updated_at` 与 `sources`；<br>3. 追加 `_meta/log.md` | 执行 `push`（仅增量 `PUT` 变更页及受影响的索引页） |
| **下线（Archive）** | 1. 将目标文档 Frontmatter 的 `status` 改为 `archived`（本地保留记录，不参与索引）；<br>2. 追加 `_meta/log.md` | 执行 `push`（自动从 `index` 移除并 `DELETE` 远端页面） |
| **删除（Delete）** | 1. 删除 `wiki/` 对应文件，原件移入 `raw/archive/`；<br>2. 追加 `_meta/log.md` | 先 `push --prune --dry-run` 确认删除清单，再执行 `push --prune` |
| **体检（Lint）** | 每月/大改版前执行双层体检（见 6.2） | 修复冲突或超长文档后执行 `push` |

### 6.2 双层体检（Lint）设计

1. **L1 规则体检（脚本强制门禁，0 Token，每次 `push` 前自动执行）**：
   - 必填 Frontmatter 完整性（`title`、`slug`、`category`、`summary`、`keywords`）；
   - `slug` 格式合法性与全库唯一性；
   - 正文体积阈值（`> 45 KB` 警告、`> 60 KB` 阻断）；
   - Markdown 代码块围栏闭合；
   - 凭据/密钥正则防泄露扫描（`api_key`、`password`、`Bearer`、`PRIVATE KEY` 等）。
2. **L2 AI 语义体检（定期由 DSH 执行，按需触发）**：
   - 扫描跨文档的**结论冲突**（新旧 SOP 或参数口径不一致）；
   - 识别**高度重复的主题**并提出合并建议；
   - 标记长期未更新且涉及已下线系统/旧命令的过期页面；
   - 产出体检结论并追加至 `_meta/log.md`。

### 6.3 审计日志格式（`_meta/log.md`）

采用只追加（Append-Only）的可解析单行标题格式，便于人工回溯与 Agent 按需 `tail`/`grep` 读取近期变更：

```markdown
## [2026-12-18] ingest | 新增在线服务 502 排障指南 (troubleshooting/service-502)
## [2026-12-18] sync | +3 ~2 -0 (kb=5e05d09f-0e67-499a-9ef6-aaa7f9129233)
## [2026-12-25] archive | 下线旧版集群接入文档 (guides/legacy-cluster)
## [2026-12-31] lint | 修复 2 处超时参数口径冲突，拆分超长部署手册
```

---

## 7. 灰度上线验收与后续演进

### 7.1 新库灰度切换流程（零中断）

1. 在 WeKnora 新建开启 Wiki 模式的知识库，复制 `_meta/kb_description.txt` 到知识库描述，并签发两个隔离的 API Key：
   - **管理员写 Key**：管理员将 `wk-sync.env.example` 复制为本地 `wk-sync.env`（灰度切换期可另建 `wk-sync.preview.env`）并填入地址、写 Key 与目标 `kb_id`；
   - **网关只读 Key**：仅具 `retrieve` 权限，配置到 `kb-gateway.env`。
2. 执行 `python wk-sync/wk_sync.py push --dry-run`（或带 `--config wk-sync.preview.env`）与 `push` 完成首次全量同步。
3. 将新库 `kb_id` 先加入 `kb-gateway.env` 的 `WEKNORA_PREVIEW_KB_IDS` 并配置 `KB_PREVIEW_USERS`，重启 `kb-gateway` 后由管理员通过 `ml kb` 实测验收：
   - `ml kb list` 能看到新库且 `description` 清晰；
   - `ml kb page show index --kb <新kb_id>` 返回正常、`truncated: false`；
   - 抽测 2~3 个子导航 `<dir>/index` 与 5~10 个高频关键词 `ml kb search`，确认 `candidate_window_exhausted: false` 且命中准确。
4. 验收通过后，将 `WEKNORA_ALLOWED_KB_IDS` 从旧库切换为新库 `kb_id` 重建 `kb-gateway`，员工侧无感切换。

### 7.2 后续演进方向

1. **Skill 适配两级自适应导航**：在 [skill/addons/kb/references/kb.md](../../skill/addons/kb/references/kb.md) 中补充多库自适应规则（根据 `description` 是否声明 `index` 决定是否先读 `index`，支持 `<dir>/index` 两级展开，遇 `404` 静默回退）。
2. **内网 Git CI/CD 集成**：将知识库目录托管至内网 Git，MR/PR 自动触发 `wk_sync.py lint` + `push --dry-run`，合入主干后自动推送灰度库，人工审批后推送正式库。
3. **脚本入库复用**：可将 `SCHEMA.md` 模板与 `wk-sync/wk_sync.py` 沉淀为仓库标准工具，供多个内部知识库复用。
