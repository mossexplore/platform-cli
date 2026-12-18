# 知识库维护规范（LLM Wiki + WeKnora）

本目录是知识库的唯一事实源。`raw/` 存放不可变原始资料，`wiki/` 存放编译后的标准 Markdown，并通过 `wk_sync.py` 增量同步到 WeKnora。

## 目录约定

- `raw/YYYY-MM/`：原始素材（Word / PDF / PPT / 群聊 / 工单），只增不改；已废止原件移至 `raw/archive/`。
- `wiki/01-concepts/`：概念、架构、原理与名词定义（推荐 `slug` 前缀 `concepts/`）。
- `wiki/02-guides/`：操作指南、SOP、接入与发布流程（推荐 `slug` 前缀 `guides/`）。
- `wiki/03-reference/`：参数手册、命令/接口/配置速查（推荐 `slug` 前缀 `reference/`）。
- `wiki/04-troubleshooting/`：报错排障、FAQ、事故复盘（推荐 `slug` 前缀 `troubleshooting/`）。
- `wiki/index.md`、各分类 `_index.md` 与 `wiki/_nav/` 分页：**由 `wk_sync.py build-index` 自动生成，禁止手工修改**。

## 文档强制头部（YAML Frontmatter）

使用单行 `key: value` 和行内数组，含英文逗号的数组项用引号包裹。注释另起一行，不支持嵌套、多行值、重复键或行内注释。必填项为 `title`、`slug`、`category`、`summary` 和 3 至 8 个 `keywords`。分类必须与一级目录一致。省略 `status` 时默认为 `active`，仅接受 `active` 和 `archived`。省略 `page_type` 时默认为 `concept`。

示例如下

```yaml
---
title: 训练超时排查
slug: troubleshooting/train-timeout
category: 04-troubleshooting
page_type: concept
summary: 如何定位训练超时原因并恢复任务
keywords: [关键词1, 关键词2, 报错码, 英文简称, 命令名]
aliases: [常见别名1, 简称2]
status: active
updated_at: YYYY-MM-DD
sources: [raw/YYYY-MM/原始文件名]
---
```

摘要最多 80 字。导航保留 `index`、分类及 `glossary` 下的 `index` 和 `index-编号`。根导航正文须小于 5 KB，其他导航正文须小于 15 KB，超长表格按行自动分页。单行或分页链接清单仍然超限时请缩短元数据。

## 写作红线

1. **一篇一主题，体积严控**：正文控制在 **5 KB ~ 30 KB**，`lint` 在 **> 45 KB** 发出警告、**> 60 KB** 阻断同步（防止触发 `kb-gateway` 的 64 KB 截断上限）。
2. **面向无 Embedding 字面搜索**：关键词须包含中文业务名、英文简称、命令/系统名与脱敏报错码；术语首次出现写清「中文名（英文/简称）」。
3. **自包含、无模糊指代**：禁止“同上”“参考前文”等模糊指代；跨篇引用注明目标 `slug` 或文档标题。
4. **安全脱敏与清理废弃内容**：严禁写入真实密码、Token、Cookie、API Key、私钥或敏感业务数据；下线文档将 `status` 改为 `archived` 或直接删除文件（不留草稿）。

## 四大标准动作（配合本地 Agent / DSH）

- **新增（Ingest）**：原始资料放入 `raw/YYYY-MM/` → 按本规范拆分成 `< 30 KB` 的标准 Markdown 写入 `wiki/` → 在 `_meta/log.md` 追加 `ingest` 记录 → 运行 `lint` 与 `push`。
- **更新（Update）**：新版原件放入 `raw/YYYY-MM/`（保留旧原件）→ 原地修订 `wiki/` 文档并更新 `updated_at` 与 `sources` → 追加 `update` 记录 → 运行 `push`。
- **下线 / 删除（Archive / Delete）**：将文档 `status` 改为 `archived`（或删除 `wiki/` 文件、原件移入 `raw/archive/`）→ 追加 `archive` / `delete` 记录 → 运行 `push`（移除文件后加 `--prune`，仅清理已管理页。最后一篇请保留归档文件，删除至少 5 页须加 `--confirm-delete KB_ID`）。
- **体检（Lint）**：先运行 `wk_sync.py lint` 完成 L1 规则体检，再由 Agent 扫描 `wiki/` 检查跨文档结论冲突、重复主题与过时内容，输出报告并追加至 `_meta/log.md`。
