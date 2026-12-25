# WiseRec CLI v1.1.8 版本说明

**v1.1.8** 以 **v1.1.6** 为基线，面向 Windows x64 用户，累计涵盖 v1.1.7 和 v1.1.8 的变化。本版扩展了大模型服务、模型网关和推理资源集群查询，支持模型发布与输出版本查询、数据集关联任务查询、部署 YAML 模板检查和全库知识问答，并改进登录、保活和升级流程。

---

## 一、核心交付与安装特性

1. **Windows x64 交付**。用户安装包为 `wiserec-cli-1.1.8-windows-x64.msi`，MSI 将程序安装至 `%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`，注册当前用户的 `PATH`，并部署 Skill 与 `/ml` 快捷命令。
2. **安装前确认使用规范**。首次安装、升级和主动重装时，MSI 显示「WiseRec CLI 与 Skill 使用规范」。页面分三条说明规范使用、操作责任和 Agent 使用责任。勾选同意后可继续，选择「不同意并退出」会取消本次安装。

---

## 二、主要功能特性

> **特别说明**
>
> 生产环境、探索环境和研发环境的安全要求不同，部分命令禁止在生产环境和探索环境中使用。请切换并登录目标环境，然后执行 `ml tree` 查看该环境支持的命令。

### 1. 多会话上下文隔离与托管保活
- 支持通过 DeepSeek Harness 托管环境，隔离不同会话的环境与业务绑定，防止多窗口或并发操作出现上下文串台（需配合 DSH 插件使用）。
- 支持 `ml auth ping tick` 接口，由 DeepSeek Harness 宿主插件统一调度会话保活并记录保活活动日志与会话健康状态（需配合 DSH 插件使用）。
- 可通过 `ml context` 查看当前运行模式、上下文模式（全局 / 会话隔离）、会话 ID 及配置状态路径。

### 2. 环境、认证与业务管理
- **受控命令**。权限系统按环境策略和人员渠道授权。DSH 使用会话内审批卡片，普通终端需输入完整小写 `yes`。同次调用可合并确认关联查询。终端按环境配色显示确认卡片。批准后再次检查权限并上报执行结果。
- **环境管理（`ml env`）**：支持 `list`（按默认可见与实时授权范围展示，终端彩色高亮当前生效环境）、`show`、`use`（切换环境时直接返回当前共享登录状态，并在目标环境已有有效业务上下文时自动复用）。 `ml env connect [NAME]` 连接当前或指定的登录环境，复用有效登录状态，必要时打开 Edge。
- **Edge 浏览器登录与自动保活**：`ml login` 打开 Microsoft Edge 完成登录并本地保存凭证（自动保留/恢复上次仍有效的业务选择），`ml logout` 清除凭证；`ml auth status` 查看认证有效期与保活时间详情，`ml auth ping start|stop|status` 管理后台自动保活。
- **登录预检**。需要打开 Edge 时，`ml login`、`ml env connect` 和 `ml business refresh` 仅检查目标 TCP 端口能否连接，最多等待 5 秒。支持 HTTP 和 HTTPS 地址，省略协议的 `IP:端口` 按 HTTP 打开。首次导航最多等待 15 秒，证书警告由用户在 Edge 中核实处理。复用有效凭据时跳过预检。
- **恢复保活**。启用自动保活时，重新登录或执行 `ml env connect` 成功后会清除当前环境的手动停止标记，复用有效凭据时也适用。DSH 会话仍由宿主插件调度。
- **业务与租户管理（`ml business`）**。支持 `list`、`show`、`use` 和 `refresh`。`ml business TENANT_ID` 仅按 ID 切换。使用 `ml business use TENANT` 按租户名称或 ID 切换，用 `--team` 指定团队。多个精确匹配或仅部分匹配时，终端可按序号选择，Agent 返回候选并保留原业务。
- **超级管理员跨租户查询（`-A` / `--all-business`）**：具备超级管理员或超级管理员只读权限的账号，可在支持 `-A` 的列表命令中跨当前环境全部租户查询，表格显示业务编码。
- **在线权限与命令树**：`ml access status` 实时检查当前账号及环境的在线访问授权；`ml user info` 查询当前登录用户信息；`ml tree` / `ml tree --all` 展示当前环境支持的完整命令树并自动标注 `支持 -A` 的命令。 可指定命令子树，使用 `-s` 搜索或用 `-l` 限制深度。查看完整层级请执行 `ml tree -l 0`。

### 3. 训练任务与统一日志下载（`ml train`）
- **任务全生命周期**：支持训练任务分页查询（`list`，周期性任务支持默认排序）、详情查看（`detail`）、立即启动（`start`）、取消全部执行实例（`cancel`）、软删除（`delete`）、任务克隆（`clone`）、YAML 配置导出（`export`）以及自定义参数更新（`config update`）。
- **执行实例与历史记录**：支持查询运行中及历史训练执行实例（`ml train instance list`，`--agent` 模式补充暴露 `jobType` 与 `roleJobInfo`），以及历史执行记录与分布式角色列表查询（`ml train history list` 支持状态筛选与排序）。 `ml train history logs show JOB_ID` 按作业 ID 分页查看日志。
- **训练依赖**。`ml train dependency up TASK_ID` 查询上游依赖，`ml train dependency down TASK_ID` 查询下游任务。CLI 按当前训练任务 ID 核对关系，并展示另一端的实际关联任务。表格以中文显示任务类型、依赖类型和错误处理方式，并完整显示任务 ID 和子数据域 ID。
- **统一训练日志下载（`ml train logs download TASK_ID [JOB_ID]`）**：
  - 按作业当前状态自动适配历史普通日志或执行实例归档日志（原 `ml train instance logs download` 入口继续兼容）。
  - 支持限时轮询等待并逐轮提示执行实例归档状态；归档失败时支持确认并配合 `--retry` 触发服务端作业级重新下载。
  - 统一展示作业信息、分布式角色与下载结果，内置代理感知与实时下载进度；`dps-train` 类分布式训练日志默认开启 `--all`。

### 4. 算法仓、离线实验与训练看板
- **算法仓（`ml algorithm`）**：仅在 WiseRec 管理台支持算法仓列表查询、文件下载（`download`）及按指定名称和版本克隆（`clone`）。
- **离线实验（`ml model-build exp`，搜推广平台）**。支持分页查询离线实验和同步克隆实验。列表显示是否已转持续训练、trial 数量和模型身份。已转持续训练的记录以绿色显示「是」，查询支持 `--agent`。 `trial list` 显示实验下的 Trial 及关联持续训练。
- **持续训练（`ml model-build ct`，搜推广平台）**。`list` 支持按名称、类型、创建者和修改者分页查询。表格用中文显示流量类型和调度状态。`exec detail latest` 可按实验 ID 或完整名称查看最近一次执行。
- **执行诊断**。在 `ml model-build exp trial` 和 `ml model-build ct` 下使用 `exec list` 查询执行记录、`exec detail` 查看指定执行、`exec logs show` 分页查看节点日志。链路图展示节点状态、耗时及模型输出，支持指定 HTML 保存目录、导出 Mermaid 或返回 Agent 数据。
- **MTP 训练看板（`ml mtp swanboard`，搜推广平台）**：支持项目、项目空间、实验列表及实验特性、环境、配置数据查询。

### 5. 数据集、特征、样本与质量监控
- **数据集（`ml dataset`）**：支持数据集查询、目录文件浏览（`files list`）及本地文件追加上传（`files upload`）。使用 `ml dataset related task DATASET_ID` 分页查询关联任务，使用 `ml dataset related data-task DATASET_ID` 分页查询关联数据任务。
- **特征集（`ml featureset`）**：支持特征集查询、解析后的 JSON 配置查询（`config`）及特征导出为 CSV（`export`）。
- **特征任务（`ml feature-task`）**：支持任务列表（按当前业务作用域隔离）、任务详情、执行记录查询与执行日志搜索（`execution logs search`）。
- **样本任务（`ml sample-task`）**：支持样本任务列表、执行周期（`period`）与执行记录（`execution`）查询。
- **质量监控（`ml quality`，搜推广平台）**：支持特征质量、宽表特征集质量及样本特征定义列表查询。

### 6. 数据任务查询（`ml data-task`）

- **列表**。`ml data-task list` 支持按名称、任务类型、创建者和修改者筛选，可通过 `--exact` 精确查询，并指定排序字段和方向。默认查询当前租户第 1 页，每页 10 条，最多 200 条。具备超级管理员或超级管理员只读权限的账号可用 `-A` 跨租户查询。表格中的「调度启动」显示为绿色，「调度停止」显示为黄色。
- **详情**。`ml data-task detail TASK_ID` 显示租户、团队、任务名称及直接上下游依赖。`--agent` 在 `up` 和 `down` 中返回对应记录，`-o json` 返回完整接口响应。若从跨租户列表定位到任务，请先切换至任务所属业务再查详情。
- **独立依赖查询**。`ml data-task dependency up TASK_ID` 查询直接上游，`ml data-task dependency down TASK_ID` 查询直接下游。单表展示关联任务、依赖类型和错误处理方式，任务类型代码 `3` 显示为「数据任务」。`--agent` 将所查方向的记录放在 `items`，并提供 `fields` 字段说明。

### 7. 模型管理、一键部署与在线服务诊断
- **模型管理（`ml model`）**。支持模型列表、详情查询（`detail`）及基于部署模板部署服务（`deploy`）。`source MODEL_ID` 查询模型输出版本及关联训练任务。`trace MODEL_NAME [MODEL_VERSION]` 按模型名称和版本定位唯一模型，汇总模型来源、训练详情与上下游依赖。依赖方向按关联训练任务 ID 核对。
- **模型发布（`ml model-publish`）**。`list` 分页查询模型发布记录，`version list` 分页查询指定输出的版本及状态。
- **资源与部署模板**：支持 `ml resource template` 与 `ml deployment template` 列表及详情查询。
- **部署 YAML 模板**。在 WiseMLOps 超级管理台使用 `ml yaml list` 查看模板及引用数量，`ml yaml detail` 按名称和版本查看或保存正文，`ml yaml risk` 查询风险项。
- **大模型服务（`ml lm-service list`）**。按服务名称、模型名称、服务类型、服务版本、部署方式、推理类型及归属者组合查询。支持跨租户、分页、JSON 和 Agent 输出。角色实例数与角色 Pod 数按返回顺序显示。普通服务仍用 `ml service list`。
- **大模型服务诊断**。`ml lm-service detail` 查看服务概览，`group`、`deployment` 和 `pod` 分别查询分组、部署和 Pod。支持查看或保存部署 YAML，按部署或分组定位 Pod，查询容器标准输出和检索业务日志。`ml lm-service metrics` 查看近 24 小时的网关请求数、成功率和时延。
- **模型网关（`ml msg`）**。仅限超级管理员和超级管理员（只读）。`ml msg list` 默认查询当前租户，用 `-A` 查询全部租户，或用 `--business-id` 指定租户，两者互斥。
  - `ml msg host list` 查询主机，支持按多个地址筛选。`ml msg host log-search` 检索主机业务日志。
  - `ml msg deployment` 查询部署列表、YAML 模板、环境变量和主机映射。`block list` 和 `block yaml` 查看 Block 工作负载和部署 YAML，`node list` 和 `node log-search` 查询部署节点和检索节点业务日志。
- **推理资源集群（`ml mep-cluster`）**。查询集群、主机节点和持久卷，查看资源容量与使用进度。`ml mep-cluster assign` 查询租户资源分配、团队配额以及普通服务和大模型服务的资源占用。
- **普通服务部署**。`ml service list` 支持按部署方式筛选。`ml service deployment` 可查询部署列表、Block 详情、环境变量和主机映射，查看或保存部署 YAML。
- **在线服务与主机诊断（`ml service`）**：支持服务列表、部署视图（`deployment`）、服务主机查询（`host`）、服务和主机模拟调用测试（`mock`，非零业务响应码以警告显示），以及统一收口在 `ml service host` 下的主机诊断能力：
  - `ml service host pod-event [SERVICE_ID]`：查询指定服务主机的 Pod 事件。
  - `ml service host log-stdout [SERVICE_ID]`：查看服务主机容器标准输出日志。
  - `ml service host log-search SERVICE_ID` 检索指定主机的业务日志文件。`algo` 实例支持 `run`、`interface`、`interface_manager`、`gc` 和 `metrics`。指定 Pod 和集群时按匹配实例判断主机类型。交互模式用编号表格依次选择主机、日志类别和文件。
- **服务主机分页与筛选**。`ml service host list SERVICE_ID` 支持按状态、集群名和 Pod IP 筛选，默认查询第 1 页，每页 10 条，最多 200 条。表格用中文和颜色显示主机状态。
- **服务监控报告**。`ml service metrics MODEL_NAME [MODEL_VERSION]` 查询近 24 小时的监控，省略模型版本时使用 `1.0.0`。默认生成离线 HTML 并打开浏览器，报告提供 12 张可联动缩放的图，数值图显示当前可见范围内的最大值和最小值。
  - 优先保存到 `D:\tmp\cli_service_metrics`。默认目录不可用时改存到当前目录，跳过历史清理。
  - 默认目录达到 10 份时，清理须二次确认。加 `--keep-history` 可保留历史并继续生成。
  - `-o table` 查看逐点数据。`-o json` 和 `--agent` 输出完整接口响应，原始采样点位于 `result.data`。

### 8. 组件包管理

组件包管理仅支持研发环境，生产环境和探索环境均不支持。

- `ml component-pkg list` 按环境动态权限策略分页查询组件包，支持名称、版本和类型筛选。具备相应权限的账号可用 `-A` 跨租户查询。
- `ml component-pkg clodeye-pkg list` 查询云眼软件包，可按服务、模块、领域、来源和软件包版本筛选。
- `ml component-pkg import` 支持交互查重与选包，也可显式传参供脚本调用。交互选择软件包后自动填写对应版本和 SHA256，`--dry-run` 可预览导入。

### 9. Web Studio 与远程 Jupyter 开发
- **Web Studio 管理（`ml webstudio`）**：支持实例列表、启动、停止及动态建立并验证 Jupyter 连接（`login`、`show`）。
- **Jupyter 远程开发（`ml jupyter`）**：
  - `doctor`：检测 Token、业务上下文、Kernel 与 Terminal 接口连通性。
  - `files` 支持远端单文件与目录操作。`ml jupyter files write` 在写入前通过标准错误提示合规要求，禁止借助 Base64 等编码传输二进制文件或其他未经批准的内容，并提示相关写入操作纳入审计。
  - `exec`：在独立 Python Kernel 中执行非交互命令。
  - `notebook run`：上传并顺序执行 `.ipynb` 并保存结果到本地。
  - `terminal`：支持 `open`、`list`、`attach`、`close` 远程交互式终端（按 `Ctrl+]` 断开本地连接而不关闭远端 Shell）。

### 10. AI Agent 友好与终端效率能力
- **CLI 升级**。登录并选择业务后，使用 `ml upgrade --check` 仅检查更新，`ml upgrade` 按升级策略下载安装包，`ml upgrade --force` 允许同版本重装。禁止降级。
- **Agent 使用责任**。MSI 在安装前要求确认使用规范，其中说明使用人对 Agent 操作结果的责任及启用自动化前须满足的权限约束。
- **AI Agent 紧凑输出模式**。业务命令可使用 `--agent` 获取紧凑 JSON。支持结构化列表输出的命令通过字段说明及分页信息帮助 Agent 解析结果。 列表提供与终端对应的展示列和格式化值。根命令帮助按业务域分组，子命令帮助列出参数、限制与示例。
- **统一展示字段与枚举筛选**：训练、样本、特征任务及质量监控等模块统一表格展示文案、`--agent` 字段映射、枚举筛选入参别名及 `--help` 说明，体验更一致。
- **精确名称查询与自愈用法提示**：部分列表命令支持 `--exact` 精确名称匹配；参数或子命令输入有误时自动输出简明用法纠正提示（退出码 `2`）。
- **终端展示与辅助工具**。各级命令使用 `--help` 或 `-h` 查看帮助。支持表格输出的命令完整显示首列 ID，表格时间按北京时间展示。多区块输出使用编号和彩色标题，支持颜色的终端以红色显示错误。支持 Shell 补全和本地命令历史管理，可通过 `ML_HISTORY=0` 关闭历史记录。

### 11. 知识库与内网 Wiki
- `ml kb` 可查询授权知识库并区分正式库与灰度库，还可搜索和读取页面、列出并下载原始文件。
- `ml kb search` 支持 1～3 个独立关键词，命中任一词即可。使用 `--all-kb` 搜索全部可见库，或用 `--kb` 限定目标库。每库默认返回 5 条候选，`--include-content` 可为每库附带最多 3 篇正文预览及来源，不能超过每库结果数。
- 知识问答 Skill 结合用户原词和业务指南选词。未限定库时覆盖全部可见库，依据不足时按候选线索补查，普通问答最多两轮关键词搜索。采用内网 Wiki 资料时核对并展示有效原文地址，无法核实时说明范围。
- `ml wiki get URL` 读取配置前缀匹配的内网文档正文。`ml wiki status` 检查本机工具和认证状态，`ml wiki login` 打开独立窗口登录，`ml wiki logout` 清除本机 Wiki 凭据。
- `ml wiki install` 经确认后全局安装市场插件、设置 npm 的市场源并按需卸载旧包。加 `--reinstall` 可重装同版。任一步骤失败立即停止，提示查阅手动安装指导。

---

## 三、快速安装与升级验证

双击 `wiserec-cli-1.1.8-windows-x64.msi`，或在 PowerShell 中执行以下命令。阅读并确认使用规范后继续安装。

```powershell
msiexec /i "wiserec-cli-1.1.8-windows-x64.msi"
```

安装完成后重新打开终端，核对命令入口、版本和环境。

```powershell
where.exe ml
ml --version
ml context
ml env list
ml tree
ml dataset related --help
ml lm-service --help
ml msg --help
```

确认 `ml --version` 显示 1.1.8。启用知识库的用户可在登录并选择业务后执行以下只读检查，对照可见库清单核实覆盖范围。

```powershell
ml kb list --agent
ml kb search "显存不足" "OOM" --all-kb --include-content 2 --agent
```

---

## 四、升级与使用注意事项

- **Wiki 安装条件**。自动安装需要 Node.js、npm、npx 以及打包时配置的市场源。仅配置旧版安装步骤时，请按手动安装指导操作。
- **运行前提**。交互式浏览器登录需 Microsoft Edge。使用业务命令前，请切换到目标环境、登录并选择业务。
- **在线升级**。自动安装仅支持 Windows x64 的 MSI 安装方式，须在安装窗口手动确认使用规范。安装会替换 `wiserec-platform` 目录并更新 `/ml` 快捷命令，请提前备份自行修改的内容。
- **升级与卸载准备**。结束正在执行的 `ml` 命令，并对正在保活的环境执行 `ml auth ping stop`。

---

## 五、更新日志（相较 v1.1.6）

### 新增特性

- 新增 `ml lm-service`，支持七项组合筛选、跨租户查询、服务概览、分组、部署、Pod 日志及近 24 小时网关监控。Skill 根据用户是否明确指定大模型服务选择查询命令。
- 扩展普通服务的部署方式筛选和部署视图，支持查询 Block 详情、环境变量和主机映射，查看或保存部署 YAML。
- 新增 `ml mep-cluster`，支持推理集群、节点、持久卷、租户和团队配额及服务资源占用查询。
- 新增 `ml model-publish`，支持模型发布记录和输出版本查询。
- 新增 `ml dataset related task` 和 `ml dataset related data-task`，分页查询数据集关联的任务和数据任务。
- 增加 WiseMLOps 超级管理台的部署 YAML 模板列表、详情和风险项查询。
- `ml kb list` 区分正式库和灰度库，Agent 输出同步提供类型说明。`ml kb search` 支持多关键词、搜索全部可见库和按库返回正文预览及来源。
- `ml business use` 支持按租户名称或 ID 快速切换，匹配不唯一时返回候选。

### 问题修复

- 修复按主机筛选推理集群节点时筛选条件未生效的问题。
- 修复模型网关主机和部署节点日志检索未携带网关所属业务编码的问题。
- 修复手动停止保活后，重新登录或复用凭据连接环境仍无法恢复自动保活的问题。

### 优化与兼容性变化

- 模型构建仅保留 `exp` 和 `ct` 分组。旧脚本需同步更新分组名和最近执行查询命令。
- 受控命令的终端确认卡片适配窗口宽度和环境配色，同次调用的关联查询可合并确认。组件包列表采用动态权限策略。
- 优化 DSH 会话标题、状态刷新和保活提示。
- 命令审计保留完整命令，仅对超长内容截断。
- 统一 MSI 升级流程，支持检查更新和强制同版本重装。
- 打开 Edge 前仅检查 TCP 连通性，支持 `--skip-preflight` 单次跳过直连检查。保留证书警告页，连接失败时 Agent 停止自动重试。
- 知识问答复用搜索正文，减少重复读页。Skill 按检索结果补查并在回答中提供原文地址。
