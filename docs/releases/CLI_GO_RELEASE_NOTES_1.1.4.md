# WiseRec CLI v1.1.4 版本说明

**v1.1.4** 以 **v1.1.3** 为升级基线，面向 Windows x64 用户。本次更新新增数据任务列表、详情和独立依赖查询，修正训练任务与模型溯源的依赖方向，并完善服务日志检索和 MSI 安装确认。

---

## 一、核心交付与安装特性

1. **Windows x64 交付**。每用户安装包为 `wiserec-cli-1.1.4-windows-x64.msi`，便携包为 `wiserec-cli-1.1.4-windows-x64.zip`。原生程序 `ml.exe` 无需本地 Python。MSI 将程序安装至 `%LOCALAPPDATA%\Programs\WiseRecCLIGo\ml.exe`，注册当前用户的 `PATH`，并部署 Skill 与 `/ml` 快捷命令。
2. **安装前确认使用规范**。首次安装、升级和主动重装时，MSI 显示「WiseRec CLI 与 Skill 使用规范」。页面分三条说明规范使用、操作责任和 Agent 使用责任。勾选同意后可继续，选择「不同意并退出」会取消本次安装。批量静默安装或升级时，部署方须先阅读并确认，再显式传入 `WISECLI_ACCEPT_USAGE_TERMS=1`。修复和卸载可直接执行。[MSI 安装说明](../../cli-go/MSI_README.md)

---

## 二、主要功能特性

> **特别说明**
>
> 生产环境、探索环境和研发环境的安全要求不同，部分命令禁止在生产环境和探索环境中使用。请切换并登录目标环境，然后执行 `ml tree` 查看该环境支持的命令。

### 1. 数据任务查询（`ml data-task`）

- **列表**。`ml data-task list` 支持按名称、任务类型、创建者和修改者筛选，可通过 `--exact` 精确查询，并指定排序字段和方向。默认查询当前租户第 1 页，每页 10 条，最多 200 条。具备超级管理员或超级管理员只读权限的账号可用 `-A` 跨租户查询。表格中的「调度启动」显示为绿色，「调度停止」显示为黄色。[数据任务列表](../guides/WiseRec%20CLI%20使用手册.md#数据任务列表)
- **详情**。`ml data-task detail TASK_ID` 显示租户、团队、任务名称及直接上下游依赖。`--agent` 在 `up` 和 `down` 中返回对应记录，`-o json` 返回完整接口响应。若从跨租户列表定位到任务，请先切换至任务所属业务再查详情。[数据任务详情](../guides/WiseRec%20CLI%20使用手册.md#数据任务详情)
- **独立依赖查询**。`ml data-task dependency up TASK_ID` 查询直接上游，`ml data-task dependency down TASK_ID` 查询直接下游。单表展示关联任务、依赖类型和错误处理方式，任务类型代码 `3` 显示为「数据任务」。`--agent` 将所查方向的记录放在 `items`，并提供 `fields` 字段说明。[数据任务依赖查询](../guides/WiseRec%20CLI%20使用手册.md#数据任务依赖查询)

### 2. 训练任务依赖与模型溯源

`ml train dependency up` 和 `ml train dependency down` 按当前训练任务 ID 核对返回的关系，展示实际关联任务。上游显示当前任务所依赖的一方，下游显示依赖当前任务的一方。`ml model trace` 复用同一判断逻辑。[训练任务](../guides/WiseRec%20CLI%20使用手册.md#11-训练任务)

### 3. 服务主机日志检索

`ml service host log-search SERVICE_ID` 新增对 `algo` 实例的支持，可查询 `run`、`interface`、`interface_manager`、`gc` 和 `metrics` 日志。指定 Pod 和集群时，CLI 根据匹配实例判断主机类型。交互模式下，主机、日志类别和日志文件均以编号表格展示，可按编号选择。[服务管理](../guides/WiseRec%20CLI%20使用手册.md#13-服务管理)

### 4. Jupyter 文件写入提示

`ml jupyter files write` 在写入前提示使用人遵守文件写入规范，禁止借助 Base64 等编码传输二进制文件或其他未经批准的内容，并提示相关写入操作纳入审计。提示写入标准错误，便于脚本继续读取标准输出中的结构化结果。[Jupyter 文件操作](../guides/WiseRec%20CLI%20使用手册.md#18-jupyter-文件操作)

---

## 三、快速安装与升级验证

双击 `wiserec-cli-1.1.4-windows-x64.msi`，或在 PowerShell 中执行以下命令。阅读并确认使用规范后继续安装。

```powershell
msiexec /i "wiserec-cli-1.1.4-windows-x64.msi"
```

安装完成后重新打开终端，核对命令入口、版本和环境。

```powershell
where.exe ml
ml --version
ml context
ml env list
ml tree
```

---

## 四、升级与使用注意事项

- **本地状态**。从 v1.1.3 升级会保留用户环境配置和登录数据。本地状态目录为 `%APPDATA%\ml-go-preview\`。若旧版 CLI 发起升级时提示需确认使用规范，请下载并双击 MSI 完成升级。
- **运行前提**。交互式浏览器登录需 Microsoft Edge。使用业务命令前，请切换到目标环境、登录并选择业务。
- **升级与卸载准备**。结束正在执行的 `ml` 命令，并对正在保活的环境执行 `ml auth ping stop`。
- **验证范围**。Go 全量测试和 Windows x64 MSI 构建通过，使用规范文案及静默安装的确认检查已验证。完整安装验证在卸载后发现 `.cac\commands\ml.md` 残留。交互确认页尚未实机点击验证，数据任务和服务日志接口尚未在目标环境联调。[Windows 验证记录](https://github.com/mossexplore/platform-cli/actions/runs/47980543420)

---

## 五、更新日志（相较 v1.1.3）

### 新增特性

- 新增数据任务列表、详情及独立上下游查询。支持表格和 JSON 输出。
- 新增 `algo` 实例的业务日志检索及 MSI 使用规范确认页。

### 问题修复与优化

- 训练任务上下游和模型溯源按当前任务 ID 匹配真实关联任务。
- 指定 Pod 和集群检索日志时，使用所匹配实例的类型。统一日志检索交互列表的表格样式。
- 优化数据任务调度状态展示与字段说明，补充 Jupyter 文件写入合规提示。
