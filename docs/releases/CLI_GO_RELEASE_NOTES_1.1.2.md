# WiseRec CLI v1.1.2 版本说明

**v1.1.2** 是 WiseRec CLI（`ml`）面向 Windows x64 用户的完整交付版本，通过**每用户 MSI 安装包**分发，覆盖搜推广平台核心研发链路，并具备免依赖运行、多会话隔离、超级管理员跨租户查询、服务主机诊断、AI Agent 紧凑输出模式、共享知识库查询（可选）及 AI Agent Skill 自动部署等特性。

---

## 一、核心交付与安装特性

1. **原生单文件、零运行时依赖**
   - 编译为独立 Windows x64 原生程序（`ml.exe`），安装和使用无需本地 Python 或其他运行时环境，并剥离调试符号进一步减小安装包体积。
   - 平台环境与权限服务配置在打包时校验并内置到可执行文件中，终端用户开箱即用。
2. **Windows x64 每用户 MSI 安装器**
   - 交付文件：`wiserec-cli-1.1.2-windows-x64.msi`（每用户范围安装，无需管理员权限）。
   - 程序安装至 `%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`，并自动注册当前用户 `PATH`；在 Windows“已安装的应用”中显示为 **WiseRec CLI**。
   - **完善的生命周期管理**：支持单一进度条显示、完成界面展示当前安装版本、同版本重复安装确认（“卸载并安装”或“重新安装”，均保留环境配置与登录数据）、高版本覆盖升级、修复（`msiexec /fa`）、静默安装（`/qn`）、卸载（`msiexec /x`）以及低版本降级拒绝。
   - **自动部署 AI Agent 资源与容错隔离**：MSI 在主体程序安装完成后，分阶段独立部署 `wiserec-platform` Skill（`~/.agents/skills/wiserec-platform`、`~/.cac/skills/wiserec-platform`）并注册 `/ml` 快捷指令（`~/.config/opencode/commands/ml.md`、`~/.cac/commands/ml.md`），单个可选目录写入失败不会影响 CLI 主体与 `PATH` 正常使用。

---

## 二、主要功能特性

### 1. 多会话上下文隔离与托管保活
- 支持通过 DeepSeek Harness 托管环境，隔离不同会话的环境与业务绑定，防止多窗口或并发操作出现上下文串台（需结合DSH插件使用）。
- 支持 `ml auth ping tick` 接口，由 DeepSeek Harness 宿主插件统一调度会话保活并记录保活活动日志与会话健康状态（需结合DSH插件使用）。
- 可通过 `ml context` 查看当前运行模式、上下文模式（全局 / 会话隔离）、会话 ID 及配置状态路径。

### 2. 环境、认证与业务管理
- **环境管理（`ml env`）**：支持 `list`（按默认可见与实时授权范围展示，终端彩色高亮当前生效环境）、`show`、`use`（切换环境时直接返回当前共享登录状态，并在目标环境已有有效业务上下文时自动复用）。
- **Edge 浏览器登录与自动保活**：`ml login` 打开 Microsoft Edge 完成登录并本地保存凭证（自动保留/恢复上次仍有效的业务选择），`ml logout` 清除凭证；`ml auth status` 查看认证有效期与保活时间详情，`ml auth ping start|stop|status` 管理后台自动保活。
- **业务与租户管理（`ml business`）**：支持 `list`、`show`、`use [TENANT_ID]`、`refresh`，并支持通过 `ml business [TENANT_ID]` 或 `ml business use [TENANT_ID]` 直接传入租户 ID 快速切换。
- **超级管理员跨租户查询（`-A` / `--all-business`）**：具备超级管理员或超级管理员只读权限的账号，可在支持 `-A` 的列表命令中跨当前环境全部租户查询，表格自动追加“业务编码”列。
- **在线权限与命令树**：`ml access status` 实时检查当前账号及环境的在线访问授权；`ml user info` 查询当前登录用户信息；`ml tree` / `ml tree --all` 展示当前环境支持的完整命令树并自动标注 `支持 -A` 的命令。

### 3. 训练任务与执行实例日志（`ml train`）
- **任务全生命周期**：支持训练任务分页查询（`list`）、详情查看（`detail`）、立即启动（`start`）、取消全部执行实例（`cancel`）、软删除（`delete`）、任务克隆（`clone`）、YAML 配置导出（`export`）以及自定义参数更新（`config update`）。
- **执行实例与历史记录**：支持查询运行中及历史训练执行实例（`ml train instance list`），以及历史执行记录与分布式角色列表查询（`ml train history`）。
- **执行实例日志归档与下载**：支持 `ml train instance logs download TASK_ID JOB_ID`，日志归档列表采用表格展示，内置代理感知（适配 OBS 签名下载）与实时下载进度展示，并兼容历史实例及分布式多角色日志选择。

### 4. 算法仓、离线实验与训练看板
- **算法仓（`ml algorithm`）**：支持算法仓列表查询、文件下载（`download`）及按指定名称和版本克隆（`clone`）。
- **离线实验（`ml offline`，搜推广平台）**：支持离线实验（`experiment`）与 Trial（`trial`）查询，以及源实验同步克隆（`clone`）。
- **MTP 训练看板（`ml mtp swanboard`，搜推广平台）**：支持项目、项目空间、实验列表及实验特性、环境、配置数据查询。

### 5. 数据集、特征、样本与质量监控
- **数据集（`ml dataset`）**：支持数据集查询、目录文件浏览（`files list`）及本地文件追加上传（`files upload`）。
- **特征集（`ml featureset`）**：支持特征集查询、解析后的 JSON 配置查询（`config`）及特征导出为 CSV（`export`）。
- **特征任务（`ml feature-task`）**：支持任务列表（按当前业务作用域隔离）、任务详情、执行记录查询与执行日志搜索（`execution logs search`）。
- **样本任务（`ml sample-task`）**：支持样本任务列表、执行周期（`period`）与执行记录（`execution`）查询。
- **质量监控（`ml quality`，搜推广平台）**：支持特征质量、宽表特征集质量及样本特征定义列表查询。

### 6. 模型管理、一键部署与在线服务诊断
- **模型管理（`ml model`）**：支持模型列表、详情查询（`detail`）、模型溯源 / 关联训练任务查询（`source`）及基于部署模板一键部署为服务（`deploy`）。
- **资源与部署模板**：支持 `ml resource template` 与 `ml deployment template` 列表及详情查询。
- **在线服务与主机诊断（`ml service`）**：支持服务列表、部署视图（`deployment`）、服务主机查询（`host`）、服务/主机模拟调用测试（`mock`），以及统一收口在 `ml service host` 下的主机诊断能力：
  - `ml service host pod-event [SERVICE_ID]`：查询指定服务主机的 Pod 事件。
  - `ml service host log-stdout [SERVICE_ID]`：查看服务主机容器标准输出日志。
  - `ml service host log-search SERVICE_ID`：检索指定主机的业务日志文件。

### 7. Web Studio 与远程 Jupyter 开发
- **Web Studio 管理（`ml webstudio`）**：支持实例列表、启动、停止及动态建立并验证 Jupyter 连接（`login`、`show`）。
- **Jupyter 远程开发（`ml jupyter`）**：
  - `doctor`：检测 Token、业务上下文、Kernel 与 Terminal 接口连通性。
  - `files`：远端单文件与目录操作。
  - `exec`：在独立 Python Kernel 中执行非交互命令。
  - `notebook run`：上传并顺序执行 `.ipynb` 并保存结果到本地。
  - `terminal`：支持 `open`、`list`、`attach`、`close` 远程交互式终端（按 `Ctrl+]` 断开本地连接而不关闭远端 Shell）。

### 8. 共享知识库查询（`ml kb`，可选）
- 若当前分发的安装包已启用知识库配置（需配套权限服务与知识库网关），可在终端直接检索团队 Wiki 并下载获授权的原始文件：
  - `ml kb list`、`ml kb search QUERY`、`ml kb page list`、`ml kb page show SLUG`：列出可见知识库、按关键词检索并预览已发布 Wiki 页面及来源。
  - `ml kb file list`、`ml kb file download KNOWLEDGE_ID`：分页或全量列出知识库原始文件，按 ID 下载原始文件并保留原字节（本地重名时自动加序号）。

### 9. AI Agent 友好与终端效率能力
- **AI Agent 紧凑输出模式**：全局支持 `--agent` 参数，在全命令树输出紧凑结构化 JSON 及精简字段说明与统一分页契约，降低 Agent 解析成本。
- **精确名称查询与自愈用法提示**：列表命令支持 `--exact` 精确名称匹配；参数或子命令输入有误时自动输出简明用法纠正提示（退出码 `2`）。
- **终端展示与辅助工具**：提供统一的各级 `--help` 单表对齐布局；支持表格与 JSON 双格式输出（`-o table` / `-o json`），首列 ID 固定完整展示不截断，时间字段自动转换为北京时间（`YYYY-MM-DD HH:mm:ss`）；支持 Shell 自动补全（`ml --install-completion` / `--show-completion`）与本地命令历史管理（`ml history`、`ml history clear`，可通过 `ML_HISTORY=0` 关闭）。

---

## 三、快速安装与升级验证

双击 `wiserec-cli-1.1.2-windows-x64.msi` 完成安装或从旧版本直接覆盖升级，或执行：

```powershell
msiexec /i "wiserec-cli-1.1.2-windows-x64.msi"
```

安装或升级完成后**重新打开终端**并验证：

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

- **本地状态目录与平滑升级**：配置、登录态、业务选择、浏览器会话及命令历史保存在 `%APPDATA%\ml-go-preview\`；从 `v1.1.0` / `v1.1.1` 直接运行 `v1.1.2` MSI 覆盖升级会自动保留本地状态。首次安装完成后，请确认目标环境并执行 `ml login` 完成登录。
- **共享知识库启用前提**：`ml kb` 属于按打包配置可选启用的能力，启用后需已登录、已选业务且配套部署对应版本的权限服务与知识库网关。
- **运行依赖**：Windows 交互式浏览器登录（`ml login`）依赖已安装的 **Microsoft Edge**；业务命令需具备可访问的搜推广平台环境与在线权限服务。
- **升级 / 卸载前准备**：请先结束正在运行的 `ml` 命令，并对正在保活的环境执行 `ml auth ping stop`。

---

## 五、更新日志（相较 v1.1.1）

### 新增特性
- **共享 Wiki 知识库与原始文件下载（可选）**：新增 `ml kb list`、`ml kb search`、`ml kb page list|show` 与 `ml kb file list|download`，支持 Wiki 检索预览以及获授权知识库原始文件列表与下载。
- **AI Agent 紧凑输出模式**：全局新增 `--agent` 参数，全命令树支持紧凑结构化 JSON 输出、字段说明与统一分页契约。
- **用法自愈提示与 Skill 提速**：命令参数或子命令有误时自动输出简明纠正提示；精简内置 `wiserec-platform` Skill 规则与索引，提升 Agent 执行效率。
- **精确名称查询与环境切换增强**：列表查询新增 `--exact` 精确名称匹配；`ml env use` 切换环境时直接返回共享登录状态，并自动复用目标环境已有的有效业务上下文。

### 问题修复与优化
- **环境可见性收紧**：`ml env list` 严格按默认可见环境配置与实时授权结果展示，避免暴露未授权环境。
- **平台请求认证标识修复**：明确标记 Cookie 认证的平台请求，修复接口鉴权边界问题。
- **Edge 登录体验修复**：抑制 Edge 启动时已知的地址空间事件日志噪音，并抑制 Edge 异常关闭后的“恢复页面”弹窗。
- **MSI 安装器容错隔离**：将 Agent Skill 安装与 `/ml` 快捷命令注册拆分为独立阶段，并隔离可选 Skill 目录写入失败，不影响 CLI 主体与 `PATH` 正常使用。
- **Agent 输出契约对齐**：统一各命令在 `--agent` 模式下的字段定义与分页格式。
