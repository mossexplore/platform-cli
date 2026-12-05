# WiseRec CLI v1.1.3 版本说明

**v1.1.3** 以 **v1.1.1** 为升级基线，面向 Windows x64 用户。本次更新增加统一训练日志下载、完整模型溯源、HTML 服务监控和组件包管理。Agent 支持「WiseMLOps常见问题智能回答」，用户可在对话中询问平台操作和常见故障。Windows 安装支持每用户 MSI，向脚本和 AI Agent 提供紧凑 JSON 输出。

---

## 一、核心交付与安装特性

1. **原生单文件、零运行时依赖**
   - 编译为独立 Windows x64 原生程序（`ml.exe`），安装和使用无需本地 Python 或其他运行时环境，并剥离调试符号进一步减小安装包体积。
   - 平台环境与权限服务配置在打包时校验并内置到可执行文件中，终端用户开箱即用。
2. **Windows x64 每用户 MSI 安装器**
   - 每用户安装包为 `wiserec-cli-1.1.3-windows-x64.msi`，安装无需管理员权限。便携包为 `wiserec-cli-1.1.3-windows-x64.zip`。
   - 程序安装至 `%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`，并自动注册当前用户 `PATH`；在 Windows“已安装的应用”中显示为 **WiseRec CLI**。
   - **完善的生命周期管理**：支持单一进度条显示、完成界面展示当前安装版本、同版本重复安装确认（“卸载并安装”或“重新安装”，均保留环境配置与登录数据）、高版本覆盖升级、修复（`msiexec /fa`）、静默安装（`/qn`）、卸载（`msiexec /x`）以及低版本降级拒绝。
   - **自动部署 AI Agent 资源与容错隔离**：MSI 在主体程序安装完成后，分阶段独立部署 `wiserec-platform` Skill（`~/.agents/skills/wiserec-platform`、`~/.cac/skills/wiserec-platform`）并注册 `/ml` 快捷指令（`~/.config/opencode/commands/ml.md`、`~/.cac/commands/ml.md`），单个可选目录写入失败不会影响 CLI 主体与 `PATH` 正常使用。

---

## 二、主要功能特性

> **特别说明**
>
> 生产环境、探索环境和研发环境的安全要求不同，部分命令禁止在生产环境和探索环境中使用。请切换并登录目标环境，然后执行 `ml tree` 查看该环境支持的命令。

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

### 3. 训练任务与统一日志下载（`ml train`）
- **任务全生命周期**：支持训练任务分页查询（`list`，周期性任务支持默认排序）、详情查看（`detail`）、立即启动（`start`）、取消全部执行实例（`cancel`）、软删除（`delete`）、任务克隆（`clone`）、YAML 配置导出（`export`）以及自定义参数更新（`config update`）。
- **执行实例与历史记录**：支持查询运行中及历史训练执行实例（`ml train instance list`，`--agent` 模式补充暴露 `jobType` 与 `roleJobInfo`），以及历史执行记录与分布式角色列表查询（`ml train history list` 支持状态筛选与排序）。
- **训练依赖**。`ml train dependency up TASK_ID` 查询上游依赖，`ml train dependency down TASK_ID` 查询下游任务。表格以中文显示任务类型、依赖类型和错误处理方式，并完整显示任务 ID 和子数据域 ID。
- **统一训练日志下载（`ml train logs download TASK_ID [JOB_ID]`）**：
  - 按作业当前状态自动适配历史普通日志或执行实例归档日志（原 `ml train instance logs download` 入口继续兼容）。
  - 支持限时轮询等待并逐轮提示执行实例归档状态；归档失败时支持确认并配合 `--retry` 触发服务端作业级重新下载。
  - 统一展示作业信息、分布式角色与下载结果，内置代理感知与实时下载进度；`dps-train` 类分布式训练日志默认开启 `--all`。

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
- **模型管理（`ml model`）**。支持模型列表、详情查询（`detail`）及基于部署模板部署服务（`deploy`）。`source MODEL_ID` 查询模型输出版本及关联训练任务。`trace MODEL_NAME [MODEL_VERSION]` 按模型名称和版本定位唯一模型，汇总模型来源、训练详情与上下游依赖。
- **资源与部署模板**：支持 `ml resource template` 与 `ml deployment template` 列表及详情查询。
- **在线服务与主机诊断（`ml service`）**：支持服务列表、部署视图（`deployment`）、服务主机查询（`host`）、服务/主机模拟调用测试（`mock`），以及统一收口在 `ml service host` 下的主机诊断能力：
  - `ml service host pod-event [SERVICE_ID]`：查询指定服务主机的 Pod 事件。
  - `ml service host log-stdout [SERVICE_ID]`：查看服务主机容器标准输出日志。
  - `ml service host log-search SERVICE_ID`：检索指定主机的业务日志文件。
- **服务主机分页与筛选**。`ml service host list SERVICE_ID` 支持按状态、集群名和 Pod IP 筛选，默认查询第 1 页，每页 10 条，最多 200 条。表格用中文和颜色显示主机状态。
- **服务监控报告**。`ml service metrics MODEL_NAME [MODEL_VERSION]` 查询近 24 小时的监控，省略模型版本时使用 `1.0.0`。默认生成离线 HTML 并打开浏览器，报告提供 12 张可联动缩放的图，数值图显示当前可见范围内的最大值和最小值。
  - 优先保存到 `D:\tmp\cli_service_metrics`。默认目录不可用时改存到当前目录，跳过历史清理。
  - 默认目录达到 10 份时，清理须二次确认。加 `--keep-history` 可保留历史并继续生成。
  - `-o table` 查看逐点数据。`-o json` 和 `--agent` 输出完整接口响应，原始采样点位于 `result.data`。

### 7. 组件包管理
- `ml component-pkg list` 分页查询组件包，支持名称、版本和类型筛选。具备相应权限的账号可用 `-A` 跨租户查询。
- `ml component-pkg clodeye-pkg list` 查询云眼软件包，可按服务、模块、领域、来源和软件包版本筛选。
- `ml component-pkg import` 支持交互查重与选包，也可显式传参供脚本调用。交互选择软件包后自动填写对应版本和 SHA256，`--dry-run` 可预览导入。

### 8. Web Studio 与远程 Jupyter 开发
- **Web Studio 管理（`ml webstudio`）**：支持实例列表、启动、停止及动态建立并验证 Jupyter 连接（`login`、`show`）。
- **Jupyter 远程开发（`ml jupyter`）**：
  - `doctor`：检测 Token、业务上下文、Kernel 与 Terminal 接口连通性。
  - `files`：远端单文件与目录操作。
  - `exec`：在独立 Python Kernel 中执行非交互命令。
  - `notebook run`：上传并顺序执行 `.ipynb` 并保存结果到本地。
  - `terminal`：支持 `open`、`list`、`attach`、`close` 远程交互式终端（按 `Ctrl+]` 断开本地连接而不关闭远端 Shell）。

### 9. WiseMLOps常见问题智能回答
- 能力开通后，可在 Agent 会话中用自然语言提问。Agent 根据问题提供平台操作指引或故障排查建议。
- 例如，可以询问“训练失败后怎么看日志？”或“怎么查看模型服务近 24 小时的成功率？”。

### 10. AI Agent 友好与终端效率能力
- **AI Agent 紧凑输出模式**。业务命令可使用 `--agent` 获取紧凑 JSON。支持结构化列表输出的命令通过字段说明及分页信息帮助 Agent 解析结果。
- **统一展示字段与枚举筛选**：训练、样本、特征任务及质量监控等模块统一表格展示文案、`--agent` 字段映射、枚举筛选入参别名及 `--help` 说明，体验更一致。
- **精确名称查询与自愈用法提示**：列表命令支持 `--exact` 精确名称匹配；参数或子命令输入有误时自动输出简明用法纠正提示（退出码 `2`）。
- **终端展示与辅助工具**。各级命令使用 `--help` 或 `-h` 查看帮助。支持表格输出的命令完整显示首列 ID，表格时间按北京时间展示。多区块输出使用编号和彩色标题，支持颜色的终端以红色显示错误。支持 Shell 补全和本地命令历史管理，可通过 `ML_HISTORY=0` 关闭历史记录。

---

## 三、快速安装与升级验证

双击 `wiserec-cli-1.1.3-windows-x64.msi` 完成安装或从旧版本直接覆盖升级，或执行：

```powershell
msiexec /i "wiserec-cli-1.1.3-windows-x64.msi"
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

- **本地状态目录与升级**。配置、登录态、业务选择、浏览器会话及命令历史保存在 `%APPDATA%\ml-go-preview\`。从 `v1.1.1` 可直接运行 `v1.1.3` MSI 覆盖升级，保留本地状态。首次安装完成后，请确认目标环境并执行 `ml login` 完成登录。
- **Agent 智能回答启用前提**。由管理员开通后，在 Agent 会话中使用「WiseMLOps常见问题智能回答」。
- **运行依赖**：Windows 交互式浏览器登录（`ml login`）依赖已安装的 **Microsoft Edge**；业务命令需具备可访问的搜推广平台环境与在线权限服务。
- **升级 / 卸载前准备**：请先结束正在运行的 `ml` 命令，并对正在保活的环境执行 `ml auth ping stop`。

---

## 五、更新日志（相较 v1.1.1）

### 新增特性
- **训练日志与历史查询**。新增 `ml train logs download TASK_ID [JOB_ID]`，统一下载历史普通日志和执行实例归档日志，支持限时等待以及确认后按作业重试。兼容原有下载入口，`dps-train` 默认下载全部角色。训练历史新增状态筛选和排序，周期性任务支持默认排序，执行实例 JSON 增加 `jobType` 和 `roleJobInfo`。
- **训练依赖与模型溯源**。新增训练上下游查询及 `ml model trace`，可从模型查看关联训练任务、详情及上下游。
- **服务监控与主机查询**。新增 `ml service metrics` 生成近 24 小时的交互式 HTML 报告。主机列表支持分页、状态和集群筛选及中文彩色状态。
- **组件包管理**。新增组件包列表、云眼软件包查询和组件包导入，支持交互查重选包及脚本预览。
- **WiseMLOps常见问题智能回答**。Agent 支持通过自然语言回答平台使用、训练任务和在线服务排查等常见问题。
- **Agent 输出与名称精确查询**。增加全局 `--agent` 紧凑 JSON、列表字段说明和分页信息。支持按名称精确匹配的列表可使用 `--exact`。切换环境会返回共享登录状态，并复用目标环境的有效业务上下文。

### 问题修复与优化
- **终端展示与用法提示**。统一 `--help` 和 `-h` 的帮助描述，修复长说明换行，并在参数或子命令出错时提供简明的用法提示。统一多区块标题及错误颜色。
- **字段与枚举契约**。统一训练、样本、特征任务及质量监控的表格文案、Agent 字段说明、分页格式和枚举筛选别名。
- **环境、鉴权与浏览器登录**。环境列表按默认可见配置和实时授权展示。修复平台请求的 Cookie 认证标记，减少 Edge 启动日志噪音和异常退出后的恢复提示。
- **MSI 安装与 Skill**。将可选 Skill 和 `/ml` 快捷指令的安装分阶段执行，隔离可选路径写入失败。补充 Skill 元数据，精简命令索引，并完善训练、常见问题回答与服务监控指引。
