# WiseRec Go CLI v1.1.0 版本说明

**v1.1.0** 是 WiseRec CLI Go 客户端（`ml`）面向 Windows x64 用户的首个完整交付版本，通过**每用户 MSI 安装包**分发，覆盖搜推广平台核心研发链路，并具备免依赖运行、多会话隔离及 AI Agent Skill 自动部署等特性。

---

## 一、核心交付与安装特性

1. **原生 Go 单文件、零运行时依赖**
   - 编译为独立 Windows x64 原生程序（`ml.exe`），安装和使用无需本地 Python 或 Go 环境。
   - 平台环境与权限服务配置在打包时校验并内置到可执行文件中，终端用户开箱即用。
2. **Windows x64 每用户 MSI 安装器**
   - 交付文件：`wiserec-cli-1.1.0-windows-x64.msi`（每用户范围安装，无需管理员权限）。
   - 程序安装至 `%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`，并自动注册当前用户 `PATH`；在 Windows“已安装的应用”中显示为 **WiseRec CLI**。
   - **完善的生命周期管理**：支持单一进度条显示、完成界面展示当前安装版本、同版本重复安装确认（“卸载并安装”或“重新安装”，均保留环境配置与登录数据）、高版本覆盖升级、修复（`msiexec /fa`）、静默安装（`/qn`）、卸载（`msiexec /x`）以及低版本降级拒绝。
   - **自动部署 AI Agent 资源**：MSI 安装完成后自动将 `wiserec-platform` Skill 写入 `~/.agents/skills/wiserec-platform` 和 `~/.cac/skills/wiserec-platform`，并将 `/ml` 快捷指令写入 `~/.config/opencode/commands/ml.md` 和 `~/.cac/commands/ml.md`。

---

## 二、主要功能特性

### 1. 多会话上下文隔离
- 支持通过 DeepSeek Harness 托管环境，隔离不同会话的环境与业务绑定，防止多窗口或并发操作出现上下文串台（需结合DSH插件使用）。
- 可通过 `ml context` 查看当前运行模式、上下文模式（全局 / 会话隔离）、会话 ID 及配置状态路径。

### 2. 环境、认证与业务管理
- **环境管理（`ml env`）**：支持 `list`、`show`、`use`，自动识别 WiseRec 与 MLOps 管理台类型，按环境策略动态控制可用命令。
- **Edge 浏览器登录与终端自动保活**：`ml login` 打开 Microsoft Edge 完成登录并本地保存凭证，`ml logout` 清除凭证；`ml auth status` 查看认证有效期与保活状态，`ml auth ping start|stop|status` 管理后台自动保活。
- **业务与租户管理（`ml business`）**：支持 `list`、`show`、`use [TENANT_ID]`、`refresh`，按部门 / 租户 / 团队层级切换业务上下文。
- **在线权限与命令树**：`ml access status` 实时检查当前账号及环境的在线访问授权；`ml user info` 查询当前登录用户信息；`ml tree` / `ml tree --all` 展示当前环境支持的完整命令树。

### 3. 训练任务与执行实例日志（`ml train`）
- **任务全生命周期**：支持训练任务分页查询（`list`）、详情查看（`detail`）、立即启动（`start`）、取消全部执行实例（`cancel`）、软删除（`delete`）、任务克隆（`clone`）、YAML 配置导出（`export`）以及自定义参数更新（`config update`）。
- **执行实例与历史记录**：支持运行中执行实例查询（`ml train instance`）及历史执行记录与分布式角色列表查询（`ml train history`）。
- **执行实例日志归档与下载**：支持 `ml train instance logs download TASK_ID JOB_ID`，内置代理感知（适配 OBS 签名下载）与实时下载进度展示。

### 4. 算法仓、离线实验与训练看板
- **算法仓（`ml algorithm`）**：支持算法仓列表查询、文件下载（`download`）及按指定名称和版本克隆（`clone`）。
- **离线实验（`ml offline`，WiseRec 平台）**：支持离线实验（`experiment`）与 Trial（`trial`）查询，以及源实验同步克隆（`clone`）。
- **MTP 训练看板（`ml mtp swanboard`，WiseRec 平台）**：支持项目、项目空间、实验列表及实验特性、环境、配置数据查询。

### 5. 数据集、特征、样本与质量监控
- **数据集（`ml dataset`）**：支持数据集查询、目录文件浏览（`files list`）及本地文件追加上传（`files upload`）。
- **特征集（`ml featureset`）**：支持特征集查询、解析后的 JSON 配置查询（`config`）及特征导出为 CSV（`export`）。
- **特征任务（`ml feature-task`）**：支持任务详情、执行记录查询与执行日志搜索（`execution logs search`）。
- **样本任务（`ml sample-task`）**：支持样本任务列表、执行周期（`period`）与执行记录（`execution`）查询。
- **质量监控（`ml quality`，WiseRec 平台）**：支持特征质量、宽表特征集质量及样本特征定义列表查询。

### 6. 模型管理、一键部署与在线服务
- **模型管理（`ml model`）**：支持模型列表、详情查询（`detail`）、模型溯源 / 关联训练任务查询（`source`）及基于部署模板一键部署为服务（`deploy`）。
- **资源与部署模板**：支持 `ml resource template` 与 `ml deployment template` 列表及详情查询。
- **在线服务（`ml service`）**：支持服务列表、部署视图（`deployment`）、服务主机查询（`host`）、服务/主机模拟调用测试（`mock`）以及主机业务日志查看（`ml service logs SERVICE_ID`）。

### 7. Web Studio 与远程 Jupyter 开发
- **Web Studio 管理（`ml webstudio`）**：支持实例列表、启动、停止及动态建立并验证 Jupyter 连接（`login`、`show`）。
- **Jupyter 远程开发（`ml jupyter`）**：
  - `doctor`：检测 Token、业务上下文、Kernel 与 Terminal 接口连通性。
  - `files`：远端单文件与目录操作。
  - `exec`：在独立 Python Kernel 中执行非交互命令。
  - `notebook run`：上传并顺序执行 `.ipynb` 并保存结果到本地。
  - `terminal`：支持 `open`、`list`、`attach`、`close` 远程交互式终端（按 `Ctrl+]` 断开本地连接而不关闭远端 Shell）。

### 8. 终端体验与工具能力
- 提供清晰统一的各级 `--help` 面板布局与中文说明文案，便于随时查阅子命令与参数。
- 支持表格与 JSON 双格式输出（`-o table` / `-o json`），首列 ID 固定完整展示不截断，时间字段自动转换为北京时间（`YYYY-MM-DD HH:mm:ss`）。
- 支持 Shell 自动补全（`ml --install-completion` / `--show-completion`，兼容 PowerShell、Bash、Zsh、Fish）与本地命令历史管理（`ml history`、`ml history clear`，可通过 `ML_HISTORY=0` 关闭）。
- 移除未公开的 `mep` 命令，统一平台 CLI 命令边界。

---

## 三、快速安装与验证

双击 `wiserec-cli-1.1.0-windows-x64.msi` 完成安装，或执行：

```powershell
msiexec /i "wiserec-cli-1.1.0-windows-x64.msi"
```

安装完成后**重新打开终端**并验证：

```powershell
where.exe ml
ml --version
ml context
ml env list
ml env use <环境名>
ml login
ml business use
```

---

## 四、升级与使用注意事项

- **本地状态目录**：配置、登录态、业务选择、浏览器会话及命令历史保存在 `%APPDATA%\ml-go-preview\`；首次安装完成后，请确认目标环境并执行 `ml login` 完成登录。
- **运行依赖**：Windows 交互式浏览器登录（`ml login`）依赖已安装的 **Microsoft Edge**；业务命令需具备可访问的平台环境与在线权限服务。
- **升级 / 卸载前准备**：请先结束正在运行的 `ml` 命令，并对正在保活的环境执行 `ml auth ping stop`。
- **版本范围说明**：本文档仅对应 Go CLI `1.1.0` 的能力范围；后续版本新增的 `ml service host pod-event` / `log-stdout`（1.1.1）、DeepSeek Harness 宿主插件托管保活（1.1.1）、`ml kb` 共享知识库（1.1.2 / 1.1.3）、`--agent` 紧凑输出、`-A` 全租户查询及 `ml train logs download` 统一日志下载（1.1.3）不包含在 1.1.0 中。
