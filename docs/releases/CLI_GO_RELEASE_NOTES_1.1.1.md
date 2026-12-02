# WiseRec Go CLI v1.1.1 版本说明

**v1.1.1** 是 WiseRec CLI Go 客户端（`ml`）在 `v1.1.0` 基础上的功能增强与稳定性版本，面向 Windows x64 用户通过**每用户 MSI 安装包**分发，进一步完善搜推广平台的服务主机诊断、跨租户查询、训练日志查看与会话保活体验。

---

## 一、主要新增特性

### 1. 服务主机诊断能力增强与子命令重组
- 新增 `ml service host pod-event [SERVICE_ID]`：查询指定服务主机的 Pod 事件，便于定位启动异常与调度问题。
- 新增 `ml service host log-stdout [SERVICE_ID]`：直接查看服务主机容器的标准输出日志。
- 将原 `ml service logs` 重组为 `ml service host log-search SERVICE_ID`，与主机查询、模拟调用及诊断能力统一收口在 `ml service host` 子命令组下。

### 2. 超级管理员跨租户查询（`-A` / `--all-business`）
- 具备超级管理员或超级管理员只读权限的账号，可在支持 `-A` 的列表命令（训练任务、在线服务、模型、数据集、算法仓、模板、Web Studio 等）中使用 `-A` / `--all-business` 跨当前环境全部租户查询。
- 跨租户查询结果表格自动追加“业务编码”列；执行 `ml tree` 时，支持全租户查询的命令会自动标注 `支持 -A`。

### 3. DeepSeek Harness 托管保活与保活状态增强
- 新增 `ml auth ping tick` 接口，支持在 DeepSeek Harness 托管环境下由宿主插件统一调度会话保活，并记录精简保活活动日志与会话健康状态（需结合DSH插件使用）。
- `ml auth status` 新增展示保活时间详情，便于核对当前认证有效期与最近保活确认时间。

### 4. 训练历史实例列表与日志归档表格展示
- `ml train instance list` 支持列出历史训练实例，方便回溯已完成或已结束的训练作业。
- 训练执行实例的日志归档结果改为更直观的表格形式展示，便于快速浏览与核对。

### 5. 租户快速切换与彩色环境列表
- 支持通过 `ml business [TENANT_ID]` 和 `ml business use [TENANT_ID]` 直接传入租户 ID 切换业务上下文，减少多步交互选择。
- `ml env list` 支持终端彩色高亮输出，更清晰地区分当前生效环境。

### 6. 统一帮助排版与安装包体积优化
- 优化各级 `--help` 渲染逻辑，采用清晰统一的中文单表对齐排版，并补全 `--name` 精确查询等参数说明。
- Windows 构建产物剥离调试符号，进一步减小 `ml.exe` 与 MSI 安装包体积。

---

## 二、主要问题修复

1. **登录与业务上下文恢复**
   - 修复 `ml login` 时未能正确从浏览器缓存识别当前登录租户的问题。
   - 修复重新登录或执行 `ml logout` 后再次登录时，未保留或恢复上次仍有效业务选择的问题。
2. **训练日志定位与分布式日志选择**
   - 优化分布式训练多角色场景下的日志选择逻辑。
   - 修复历史训练实例无法正确查找对应训练日志的问题。
3. **特征任务列表作用域**
   - 修复 `ml feature-task list` 未按当前所选业务（`businessId`）隔离查询的问题。
4. **保活与多会话并发稳定性**
   - 修复 DeepSeek Harness 托管会话的保活异常问题。
   - 隔离会话锁与保活锁，避免并发执行时的锁竞争阻塞。
   - 为保活启动确认增加重试机制，降低偶发启动失败率。
5. **MSI 安装器与命令行细节**
   - 修复 Windows“已安装的应用”中 MSI 产品名称显示问题，统一显示为 **WiseRec CLI**。
   - 修复重复打开同一份 MSI 安装包时的同包覆盖重装确认弹窗逻辑。
   - 移除子命令上多余的 history 参数，并完善审计记录以保留脱敏后的完整命令。

---

## 三、快速安装与升级验证

交付文件：`wiserec-cli-1.1.1-windows-x64.msi`（每用户范围安装，无需管理员权限）。

双击 `wiserec-cli-1.1.1-windows-x64.msi` 完成安装或从 `v1.1.0` 直接覆盖升级，或执行：

```powershell
msiexec /i "wiserec-cli-1.1.1-windows-x64.msi"
```

安装或升级完成后**重新打开终端**并验证：

```powershell
where.exe ml
ml --version
ml context
ml tree
```

---

## 四、升级与使用注意事项

- **平滑升级与本地状态保留**：从 `v1.1.0` 直接运行 `v1.1.1` MSI 覆盖升级时，本地配置、登录态、业务选择、浏览器会话及命令历史（位于 `%APPDATA%\ml-go-preview\`）会自动保留。
- **命令路径变更提示**：原 `ml service logs SERVICE_ID` 已调整为 `ml service host log-search SERVICE_ID`，如有脚本或常用命令请同步更新。
- **运行依赖**：Windows 交互式浏览器登录（`ml login`）依赖已安装的 **Microsoft Edge**；业务命令需具备可访问的搜推广平台环境与在线权限服务。
- **升级 / 卸载前准备**：请先结束正在运行的 `ml` 命令，并对正在保活的环境执行 `ml auth ping stop`。
