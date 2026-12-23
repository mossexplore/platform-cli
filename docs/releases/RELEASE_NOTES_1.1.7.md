# v1.1.7 — Go CLI 与权限管理系统

从 1.1.6 升级权限系统时，MySQL 结构保持 **16**。仅更新服务请下载 Linux 离线镜像、[升级与回滚指南](https://github.com/mossexplore/platform-cli/releases/download/v1.1.7/Docker-upgrade-1.1.7.md)、`manifest.json` 和 `SHA256SUMS`。先在独立库演练恢复，停写并最终备份数据库和配置后再切换。无需执行迁移、重建管理员或安装 Windows 客户端。确认数据正常时可停掉新容器并切回 1.1.6。

## 权限管理系统

- 数据看板分阶段加载统计、排行和分析图表，减少首次展示的等待。验收时请等各区块完成加载，核对筛选结果与调用日志。
- 新增 CLI 推荐版本查询，按已生效的策略返回推荐版本和对应的升级地址。使用新版客户端查询前请先更新权限服务，核对授权和版本策略。
- 调用日志保留客户端上报的完整命令，包括知识库命令，超过 16,384 个字符才截断。请勿在命令参数中传入密码、令牌等敏感信息，并限制日志和备份的访问权限。

## Go CLI

- 扩展大模型和普通服务部署视图、推理集群及资源配额查询，新增模型发布与输出版本查询，支持按名称或 ID 切换租户。
- Windows MSI 升级支持查询推荐版本及强制同版本重装。安装前请备份自定义配置，停止保活并结束正在执行的命令。
- Windows x64 客户端无需安装 Python，交互登录需要 Edge。公开包使用示例配置，内网分发请使用获准配置重新构建。离线镜像不含 MySQL 或 Jupyter Server。

## 下载与核验

| 附件 | 用途 |
| --- | --- |
| `wiserec-cli-1.1.7-windows-x64.msi`、`wiserec-cli-1.1.7-windows-x64.zip` | Windows x64 安装包、便携包 |
| `cli-access-1.1.7-linux-amd64.tar.gz` | Linux x86_64 权限系统 Docker 离线镜像，需外部 MySQL 8.x |
| `Docker-upgrade-1.1.7.md`、`Docker-runbook.md`、`README.md`、`service.env.example` | 升级、备份、回滚、安装和配置示例 |
| `CLI-install.md`、`CLI-reference.md`、`RELEASE_NOTES.md` | CLI 安装、命令手册和版本说明 |
| `manifest.json`、`SHA256SUMS` | 源提交、镜像身份、版本和逐文件校验 |

正式构建验证范围包括 Windows 安装、替换及从 1.1.6 升级，Go CLI 与权限服务接口联调、临时 MySQL 授权与日志、有数据的看板和图表数值、镜像离线导入及草稿附件回读。未连接生产库，未验证实际业务写入、DSH 桌面端、内网 Wiki、Jupyter 或实际知识库。发布不会自动部署服务或修改准入策略。
