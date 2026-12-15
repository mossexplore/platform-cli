# WiseRec CLI（Windows MSI 分发使用说明）

**WiseRec CLI（`ml`）** 是面向**搜推广平台**的原生命令行工具，用于在终端中高效完成环境切换、账号登录、算法与训练任务管理、日志下载、数据集与特征查询、模型部署、在线服务诊断以及 Web Studio / Jupyter 远程开发，并内置对 AI Agent 的开箱即用支持。

---

## 核心特性亮点

- **零依赖、原生高性能**：编译为单个原生可执行文件（`ml.exe`），无需安装 Python 或其他运行环境，启动响应快。
- **免管理员权限安装**：MSI 为当前用户级安装（`perUser`），双击即可完成安装、注册用户 `PATH` 及配置 AI Agent 资源，不修改系统全局环境。
- **研发全流程覆盖**：涵盖环境与租户管理、训练任务全生命周期、分布式日志统一下载、算法仓、数据集与特征/样本任务、模型溯源与一键部署、在线服务模拟调用与主机诊断、Web Studio 远程开发等完整能力。
- **开箱即用的 AI Agent 集成**：
  - 安装 MSI 时自动部署 `wiserec-platform` Agent Skill 及 `/ml` 快捷指令。
  - 支持全局 `--agent` 参数，输出紧凑结构化 JSON，便于 AI Agent 与自动化脚本解析。
  - 支持通过 DeepSeek Harness 托管环境，隔离不同会话的环境与业务绑定，防止多窗口或并发操作出现上下文串台（需结合DSH插件使用）。
- **便捷登录与自动保活**：通过 Microsoft Edge 浏览器一键完成平台登录，支持后台自动保活（`ml auth ping`），减少长会话中途掉线。
- **友好的终端交互体验**：支持表格与 JSON 双格式输出、首列 ID 完整展示不截断（方便直接复制）、时间字段自动转换为北京时间（`YYYY-MM-DD HH:mm:ss`）、Shell 命令补全及本地命令历史记录。

---

## 运行前提

- **操作系统**：Windows 10 / Windows 11（x64 / `amd64`）。
- **浏览器**：已安装 **Microsoft Edge**（用于 `ml login` 登录及 `ml business refresh` 刷新业务目录）。
- **网络与账号**：能够访问对应的搜推广平台环境，并拥有相应平台账号及使用权限（环境地址与权限服务配置已随本次分发的 MSI 内置，无需手动编辑配置）。

---

## 安装与验证

### 1. 安装 MSI

直接双击获取到的 `wiserec-cli-<版本>-windows-x64.msi` 按提示完成安装，或在 PowerShell / CMD 中执行：

```powershell
msiexec /i "wiserec-cli-<版本>-windows-x64.msi"
```

安装器首先显示「WiseRec CLI 与 Skill 使用规范」。阅读正文并勾选「我已阅读并同意遵守上述使用规范」后，才能点击「继续安装」。选择「不同意并退出」会取消本次安装。

安装完成后：
- 程序位置：`%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`
- 控制面板 / Windows“已安装的应用”显示名称：**WiseRec CLI**
- 自动部署的 AI Agent 资源：
  - Skill 目录：`~/.agents/skills/wiserec-platform`、`~/.cac/skills/wiserec-platform`
  - `/ml` 快捷命令：`~/.config/opencode/commands/ml.md`、`~/.cac/commands/ml.md`

Windows 安装程序会解析程序目录、Skill 和快捷命令父目录中的目录联接、符号链接及同名 `.lnk` 快捷方式。CLI 也会解析 `%APPDATA%\ml-go-preview` 及其上级目录。真实目录优先，快捷方式目标须已存在且可访问。请将登录数据保存在仅本人可访问的目录。使用 `where.exe ml` 和 `ml context` 核对实际路径。Agent 还需能读取重定向后的目录。

**请将个人文件放在 `wiserec-platform` 之外。** 安装、修复和升级会整体替换该目录，卸载会清理整个目录，包括自行添加的文件。可以重定向 `skills`，请勿将 `wiserec-platform` 本身设为链接。共享的 `commands` 目录只清理 `ml.md` 和历史入口 `ml-lab.md`。旧资源优先移入 Windows 回收站，系统不支持回收时会直接删除。卸载保留 CLI 配置和登录数据。

### 2. 验证安装

**关闭并重新打开** PowerShell 或 CMD（让新的 `PATH` 生效；如使用 AI Agent 也建议重启），运行：

```powershell
where.exe ml
ml --version
ml context
```

若能正确输出 `ml.exe` 路径、当前版本号以及运行上下文表格，即表示安装成功。

---

## 5 分钟快速上手

```powershell
# 1. 查看可见环境并切换目标环境
ml env list
ml env use <环境名称>

# 2. 打开 Edge 浏览器完成登录（登录成功后默认自动开启会话保活）
ml login

# 3. 交互式选择部门 / 租户 / 团队（也可直接传入租户 ID）
ml business use

# 4. 查看当前登录态、权限状态以及当前环境可用命令树
ml context
ml access status
ml tree

# 5. 开始业务操作，例如查看训练任务列表
ml train list
```

> 提示：随时可以使用 `ml tree --all` 查看完整命令树，或使用 `ml <命令> --help` 查看具体子命令和参数说明。

---

## 主要功能模块介绍

> 不同管理台（WiseRec / MLOps）及环境权限策略下，具体可见命令会动态调整，可通过 `ml tree --all` 核对当前环境的支持状态。

### 1. 环境、认证与上下文管理

| 命令组 | 功能说明 | 常用命令示例 |
| --- | --- | --- |
| `ml env` | 查看默认可见与已授权环境、显示/切换当前环境 | `ml env list`、`ml env use <环境名>`、`ml env show` |
| `ml login` / `logout` | 打开 Edge 浏览器登录平台 / 清除本地认证信息 | `ml login`、`ml logout` |
| `ml auth` | 查看认证有效期与保活状态；管理终端及 Harness 自动保活 | `ml auth status`、`ml auth ping start\|stop\|status` |
| `ml business` | 查看、切换、刷新当前环境的部门/租户/团队业务上下文 | `ml business list`、`ml business use [TENANT_ID]`、`ml business show`、`ml business refresh` |
| `ml context` / `user` / `access` / `tree` | 查看生效配置与会话模式、用户信息、在线授权状态与命令树 | `ml context -o json`、`ml user info`、`ml access status`、`ml tree --all` |

### 2. 训练任务与日志管理（`ml train`）

- **任务全生命周期管理**：支持训练任务列表查询、详情查看（`detail`）、立即启动（`start`）、批量取消执行实例（`cancel`）、软删除（`delete`）、任务克隆（`clone`）、YAML 配置导出（`export`）以及自定义参数更新（`config update`）。
- **在线查看执行记录日志**：使用 `ml train history logs show JOB_ID` 查看最后一页日志，或用 `--page` 和 `--page-size` 指定页码和每页行数。
- **执行实例与历史记录**：支持查询运行中的执行实例（`ml train instance`）与历史执行记录及分布式角色列表（`ml train history`）。
- **统一训练日志下载**：新增 `ml train logs download TASK_ID [JOB_ID]`，按作业状态自动适配历史普通日志或执行实例归档日志，支持限时等待、代理感知、归档失败重试（`--retry`）与下载进度展示。

```powershell
ml train list
ml train detail <TASK_ID>
ml train start <TASK_ID>
ml train logs download <TASK_ID> [JOB_ID]
```

### 3. 算法仓、离线实验与训练看板

| 命令组 | 功能说明 | 适用说明 |
| --- | --- | --- |
| `ml algorithm` | 算法仓查询、文件下载（`download`）及按名称/版本克隆（`clone`） | 通用 |
| `ml model-build exp` | 分页查询和克隆离线实验 | 搜推广平台 |
| `ml model-build ct list` | 分页查询持续训练 | 搜推广平台 |
| `ml model-build ct exec list` | 分页查询持续训练执行记录 | 搜推广平台 |
| `ml model-build ct exec detail` | 按 JobId 查看执行链路与模型输出，默认生成 HTML | 搜推广平台 |
| `ml model-build ct exec detail latest` | 查看持续训练最新执行链路，默认生成 HTML | 搜推广平台 |
| `ml mtp swanboard` | 训练看板项目、项目空间、实验列表、实验特性/环境/配置查询 | 搜推广平台 |

### 4. 数据集、特征、样本与质量监控

| 命令组 | 功能说明 |
| --- | --- |
| `ml dataset` | 数据集查询、目录文件查看（`files list`）及本地文件追加上传（`files upload`） |
| `ml featureset` | 特征集查询、解析后的配置 JSON 查看（`config`）及特征导出为 CSV（`export`） |
| `ml feature-task` | 特征任务详情、执行记录查询及执行日志检索（`execution logs search`） |
| `ml sample-task` | 样本任务分页查询、执行周期（`period`）与执行记录（`execution`）查询 |
| `ml quality` | 特征质量、宽表特征集质量及样本特征列表查询（搜推广平台） |

### 5. 模型管理、部署与在线服务诊断

| 命令组 | 功能说明 | 常用命令示例 |
| --- | --- | --- |
| `ml model` | 模型列表、详情查询、模型溯源/关联训练任务查询、基于部署模板一键发布为在线服务 | `ml model list`、`ml model source <MODEL_ID>`、`ml model deploy <MODEL_ID>` |
| `ml resource` / `ml deployment` | 资源模板与部署模板列表及详情查询 | `ml resource template list`、`ml deployment template detail <ID>` |
| `ml service` | 在线服务查询、部署视图查看、**模拟调用测试（`mock`）**、主机诊断（Pod 事件、标准输出日志、业务日志文件检索） | `ml service mock <SERVICE_ID>`、`ml service host pod-event`、`ml service host log-stdout`、`ml service host log-search <SERVICE_ID>` |

### 6. Web Studio 与远程 Jupyter 开发

无需切出终端即可管理 Web Studio 实例并远程执行代码、跑 Notebook 或操作远端文件：

```powershell
# 查看并登录在线 Web Studio 实例
ml webstudio list --status online
ml webstudio login <ENV_ID>

# 检查 Token、Kernel 与 Terminal 接口连通性
ml jupyter doctor

# 远端文件操作、独立 Kernel 执行命令、上传并运行 Notebook
ml jupyter files list /
ml jupyter exec -- python -c "print('hello')"
ml jupyter notebook run .\analysis.ipynb --download .\results

# 打开或重连远程交互式终端（按 Ctrl+] 仅断开本地连接，exit 关闭远端 Shell）
ml jupyter terminal open
ml jupyter terminal list
ml jupyter terminal attach <终端名称>
ml jupyter terminal close <终端名称>
```

> 提示：临时操作其他实例时，可在 `ml jupyter` 命令后加 `--studio-id <ENV_ID>`，不会修改当前默认实例。

### 7. 共享知识库查询（`ml kb`，可选）

若当前分发的安装包已启用共享知识库功能，可直接在终端检索团队 Wiki 与下载授权原始文件：

```powershell
ml kb list
ml kb search "关键词"
ml kb page list
ml kb page show <SLUG>
ml kb file list
ml kb file download <KNOWLEDGE_ID>
```

---

## 进阶效率特性

- **AI Agent 模式**：任意业务命令可附加 `--agent` 输出紧凑 JSON，方便与 OpenCode、DeepSeek Harness 等 AI Agent 配合使用。
- **超级管理员跨租户查询**：具备超级管理员或超级管理员只读权限的账号，在 `ml tree` 标记“支持 -A”的列表命令中可使用 `-A` / `--all-business` 跨当前环境全租户查询。
- **多会话上下文隔离**：支持通过 DeepSeek Harness 托管环境，隔离不同会话的环境与业务绑定，防止多窗口或并发操作出现上下文串台（需结合DSH插件使用）。
- **Shell 命令自动补全**：支持 PowerShell、Bash、Zsh、Fish：
  ```powershell
  ml --install-completion
  ```
  安装后重开终端即可使用 `Tab` 键补全子命令和选项。
- **本地命令历史**：使用 `ml history` 查看近期执行记录，`ml history clear` 清理历史；如需关闭自动记录，可设置环境变量 `ML_HISTORY=0`。

---

## 升级、修复与卸载

> 执行升级、修复或卸载前，请先结束正在运行的 `ml` 命令，并对正在保活的环境执行 `ml auth ping stop`。

- **版本升级**：直接双击更高版本的 MSI，确认使用规范后继续。若旧版 CLI 发起的升级提示需要确认使用规范，请下载并双击 MSI 完成升级。升级会保留环境选择与登录态。
- **同版本重装 / 修复**：
  - 再次打开同版本 MSI 时，先确认使用规范，再选择“卸载并安装”或“重新安装”。两种方式均会保留环境配置与登录数据。
  - 也可在 Windows“已安装的应用”中选择修复，或执行：`msiexec /fa "wiserec-cli-<版本>-windows-x64.msi"`。
- **卸载**：
  - 在 Windows“已安装的应用”中找到 **WiseRec CLI** 点击卸载，或执行：`msiexec /x "wiserec-cli-<版本>-windows-x64.msi"`。
  - 卸载会清理程序文件、用户 `PATH`、Agent Skill 及 `/ml` 快捷命令，但保留本地配置和登录数据。
- **静默安装与日志记录**（适合批量部署或排障）：部署方须先阅读并确认使用规范，再显式传入 `WISECLI_ACCEPT_USAGE_TERMS=1`。
  ```powershell
  msiexec /i "wiserec-cli-<版本>-windows-x64.msi" WISECLI_ACCEPT_USAGE_TERMS=1 /qn /norestart /l*v ".\wiserec-cli-install.log"
  ```

---

## 常见问题（FAQ）

1. **安装完成后，终端输入 `ml` 提示“无法识别”或仍指向旧版本？**
   - 请先关闭所有已打开的终端窗口再重新打开。
   - 运行 `where.exe ml`（PowerShell 中可再运行 `Get-Command ml -All`）检查是否存在系统 PATH 冲突或 PowerShell 别名/函数覆盖。
2. **为什么 `ml env list` 里看不到某个环境，或部分命令提示被禁用？**
   - 环境可见性与命令可用性受权限服务动态控制，未授权环境默认不展示；不同管理台（WiseRec / MLOps）支持的能力范围也有差异，可用 `ml tree --all` 和 `ml access status` 排查。
3. **本地配置和登录信息保存在哪里？**
   - 客户端的状态目录位于 `%APPDATA%\ml-go-preview\`，包含当前环境选择、登录态、业务选择、浏览器会话及命令历史。请勿将本地认证文件或包含 Token 的输出分享给他人。
