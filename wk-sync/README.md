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

# 6) 同步并清理远端已不在本地的孤儿页（建议先加 --dry-run 确认）
python path\to\wk-sync\wk_sync.py --root D:\MyKB push --prune --dry-run
python path\to\wk-sync\wk_sync.py --root D:\MyKB push --prune

# 7) 导出远端已发布页面快照（加 --with-content 可同时导出正文）
python path\to\wk-sync\wk_sync.py --root D:\MyKB pull
```

## 运行测试

```bash
python3 -m unittest discover -s wk-sync/tests -v
```
