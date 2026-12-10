# WiseRec WeKnora 知识库语料

本目录存放面向 **WeKnora `v0.9.0` Wiki 知识库模式**拆分整理后的首批 Markdown 语料，均已控制单篇体积在 **5 KB ~ 28 KB**（远低于 `kb-gateway` 64 KB 单页截断上限），并在文首补充了适用主题、核心命令与字面检索关键词头部，适配无 Embedding 模型场景下的字面搜索与 DeepSeek Harness（DSH）阅读。

## 文档清单

| 序号 | 文件 | 覆盖范围 |
| --- | --- | --- |
| 1 | [01-安装登录与环境业务切换.md](01-安装登录与环境业务切换.md) | 安装与首次使用、全局用法、登录退出、环境/业务切换、访问授权、运行上下文、会话隔离与 PowerShell 避坑 |
| 2 | [02-训练任务与日志下载.md](02-训练任务与日志下载.md) | 训练看板、训练任务、执行实例与执行记录、上下游依赖、`dps-train` 日志下载、算法仓 |
| 3 | [03-模型构建与样本任务.md](03-模型构建与样本任务.md) | 模型构建、离线实验、持续训练、样本任务列表/执行周期/执行记录 |
| 4 | [04-模型查询部署与组件包.md](04-模型查询部署与组件包.md) | 模型查询与溯源、资源模板、部署模板、模型部署、组件包管理 |
| 5 | [05-在线服务与主机诊断.md](05-在线服务与主机诊断.md) | 在线推理服务、24 小时监控、主机列表、mock 测试、Pod 事件与日志检索 |
| 6 | [06-数据集特征与质量监控.md](06-数据集特征与质量监控.md) | 数据集、特征集、特征任务、数据任务与依赖、质量监控 |
| 7 | [07-Jupyter与WebStudio开发.md](07-Jupyter与WebStudio开发.md) | Web Studio、Jupyter 远程终端、文件操作、非交互执行与本地 IDE 开发指南 |
| 8 | [08-命令树历史与知识库用法.md](08-命令树历史与知识库用法.md) | `ml tree` 命令树、`ml history` 本地历史、`ml kb` 共享 Wiki 知识库 |
| 9 | [09-常见报错与排障手册.md](09-常见报错与排障手册.md) | 环境禁用与权限拒绝、常见报错分类、自动保活与 Harness 插件状态、CA 证书排障 |

## 导入 WeKnora 与灰度验收步骤

1. **新建 Wiki 知识库**：在 WeKnora Web UI（默认 `http://<宿主机IP>:8090`）新建知识库并勾选启用 **Wiki 知识库**（`wiki_enabled`），记录 `kb_id`。
2. **上传语料**：先上传 `01-安装登录与环境业务切换.md` 与 `09-常见报错与排障手册.md` 试跑蒸馏效果，确认无误后上传其余 7 篇。
3. **发布与清理草稿**：校对生成的 Wiki 页面标题、摘要与正文，将确认页面设为 `published`，删除或归档无用草稿（避免挤占搜索候选窗口）。
4. **灰度验证**：在 `kb-gateway.env` 先将该 `kb_id` 加入 `WEKNORA_PREVIEW_KB_IDS` 并配置 `KB_PREVIEW_USERS`，用 `ml kb list`、`ml kb search`、`ml kb page show` 验证命中效果，确认 `candidate_window_exhausted` 与 `truncated` 均为 `false`。
5. **转正式库**：验收通过后将 `kb_id` 移至 `WEKNORA_ALLOWED_KB_IDS` 并重建 `kb-gateway`。详细网关配置见 [kb-gateway 配置部署与使用指南](../deployment/kb-gateway配置部署与使用指南.md)。
