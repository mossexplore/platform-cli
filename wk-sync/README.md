# `wk-sync` — WeKnora LLM-Wiki 自动索引、体检与增量同步工具

基于 [WeKnora LLM-Wiki 知识库目录架构与自动同步设计方案](../docs/design/WeKnora%20LLM-Wiki知识库目录架构与自动同步设计方案.md) 实现的管理员侧同步工具，纯 Python 3 标准库，零第三方依赖。

> **安全边界**：本工具仅面向管理员内网机或内网 CI，直连 WeKnora 后端 API；严禁与员工侧只读 `kb-gateway` 共用 API Key，严禁将真实 `wk-sync.env` 提交至 Git。

## 快速开始

### 1. 初始化知识库目录

```powershell
# 在新建的知识库目录中初始化 raw/、wiki/、_meta/、SCHEMA.md 与 wk-sync.env.example
python path\to\wk-sync\wk_sync.py --root D:\MyKB init
```

### 2. 拷贝并填写连接配置

将知识库根目录下的 `wk-sync.env.example` 复制为 `wk-sync.env`，填入真实连接信息（`wk-sync.env` 已被 `.gitignore` 忽略）：

```powershell
Copy-Item D:\MyKB\wk-sync.env.example D:\MyKB\wk-sync.env
```

支持同时维护多个环境配置（如 `wk-sync.preview.env` 灰度库与 `wk-sync.prod.env` 正式库），通过 `--config` 指定。参数优先级为：**命令行参数 > 进程环境变量 > 配置文件**。

### 3. 日常维护与同步命令

```powershell
# 1) 重建两级导航（wiki/index.md、wiki/*/_index.md 与 _meta/kb_description.txt）
python path\to\wk-sync\wk_sync.py --root D:\MyKB build-index

# 2) 本地规则体检（体积、slug、必填头、代码围栏、疑似明文凭据）
python path\to\wk-sync\wk_sync.py --root D:\MyKB lint

# 3) 比对本地与远端 WeKnora 差异
python path\to\wk-sync\wk_sync.py --root D:\MyKB status

# 4) 预览增量同步计划（不修改远端）
python path\to\wk-sync\wk_sync.py --root D:\MyKB push --dry-run

# 5) 正式增量同步（自动建索引 -> 体检 -> 新增/更新/下线）
python path\to\wk-sync\wk_sync.py --root D:\MyKB push

# 6) 清理本目标曾同步、现已移除本地文件的页面（建议先加 --dry-run 确认）
python path\to\wk-sync\wk_sync.py --root D:\MyKB push --prune --dry-run
python path\to\wk-sync\wk_sync.py --root D:\MyKB push --prune

# 7) 导出远端页面快照（加 --with-content 可同时导出正文）
python path\to\wk-sync\wk_sync.py --root D:\MyKB pull
```

## 旧工作区与多环境

在已有工作区再运行一次 `init` 补齐 `_meta/workspace` 标记，保留现有业务文档与配置。如果工作区已有自己的 `.gitignore`，请核对已忽略 `wk-sync.env`、`wk-sync.*.env`、`_meta/targets/` 和 `_meta/remote_snapshot/`。

每个服务器地址与知识库 ID 组合单独使用 `_meta/targets/<摘要>.json`。请持久保存这些文件，CI 中同一目标串行运行。旧 `_meta/sync_state.json` 没有目标身份，保留原文件但不作为覆盖或删除依据。首次连接已有知识库时，同名页会报冲突。先导出快照、逐项核对，再决定是否接管。

```powershell
python path\to\wk-sync\wk_sync.py --root D:\MyKB --config D:\MyKB\wk-sync.preview.env pull --with-content
python path\to\wk-sync\wk_sync.py --root D:\MyKB --config D:\MyKB\wk-sync.preview.env push --force --dry-run
```

核对输出的服务器、知识库 ID 和所有变更。确认本地内容应覆盖**全部冲突的活跃页**后，去掉 `--dry-run` 执行。请勿在日常自动发布中固定加 `--force`。切换正式库前确认进程环境变量没有覆盖配置文件。

## 如何处理差异与失败

- `status` 和 `push --dry-run` 在内存中生成导航并预览计划，不落盘。未初始化、无业务文档、校验失败或出现冲突时返回非零退出码。`--skip-index` 仅允许使用与当前文档一致的现有导航。
- `CREATE` 和 `UPDATE` 表示新增和更新。`CONFLICT` 表示远端被修改、删除、尚未接管或页面类型不一致。先比对远端快照。变更已有页面的 `page_type` 需使用新 slug，核对后再归档旧页。
- `DELETE` 会永久删除页面。只有明确写入 `status: archived` 或加 `--prune` 清理已移除文件时，才会下线已管理的业务页。失效的已管理导航自动清理。下线最后一篇时保留带归档标记的本地文档。未接管页显示 `KEEP`，远端有改动的待删除页会阻断整个计划，`--force` 不解除删除保护。
- 一次删除 **5 页及以上**（含导航页）须先预览，再执行 `push --prune --confirm-delete KB_ID`，把 `KB_ID` 换成目标库 ID。仅归档时可省略 `--prune`。
- 发生异常时停止后续操作，已完成的写入不会回滚。重新执行 `status`，再预览并重试。写入已生效但未完成回读或保存状态时，先核对冲突，不要盲目强制覆盖。

## 运行测试

```bash
python3 -m unittest discover -s wk-sync/tests -v
```
