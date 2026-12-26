# WiseRec CLI 使用手册

`ml` 用于管理 WiseRec 平台的环境、业务、训练任务、样本任务、特征任务、算法仓、模型发布、服务、大模型服务、数据集、特征集、质量监控报告和开发工作空间。本手册面向命令使用者。示例中的 `TASK_ID`、`JOB_ID`、`PROJECT_ID`、`EXPERIMENT_ID`、`SET_ID`、`SERVICE_ID`、`DATASET_ID` 等占位符，需要替换成列表查询得到的实际 ID。

## 1. 命令树

### 1.1 命令格式

```text
ml                                              WiseRec 平台命令行工具
├── kb                                          查询共享 Wiki 知识库
│   ├── file                                    查询和下载知识库原始文件
│   │   ├── download                            下载知识库原始文件
│   │   └── list                                列出知识库原始文件
│   ├── list                                    列出可见知识库
│   ├── page                                    浏览知识库 Wiki 页面
│   │   ├── list                                列出知识库页面目录
│   │   └── show                                查看 Wiki 页面预览及来源
│   └── search                                  按关键词检索已发布的知识库页面
├── message                                     管理通信工具登录、联系人和消息
│   ├── install                                 安装或更新通信工具 CLI
│   ├── login                                   登录通信工具
│   ├── pick                                    选择通信工具接收对象并预览消息
│   ├── search                                  搜索通信工具联系人和群组
│   │   ├── group                               搜索通信工具群组
│   │   └── person                              搜索通信工具联系人
│   ├── send                                    发送文本、图片或文件
│   │   ├── group                               向群组发送通信工具消息
│   │   └── user                                向个人发送通信工具消息
│   └── status                                  检查通信工具安装和登录状态
├── wiki                                        查阅内网 Wiki 文档
│   ├── get                                     读取内网 Wiki 文档正文
│   ├── install                                 安装或重新安装 wiki-cli
│   ├── login                                   打开独立窗口登录 wiki-cli
│   ├── logout                                  清除本机 wiki-cli 登录凭据
│   └── status                                  检查 wiki-cli 安装和登录状态
├── context                                     查看当前运行模式及生效配置路径
├── upgrade                                     检查并升级 WiseRec CLI
├── login                                       打开 Edge 登录并刷新当前环境的本地认证信息
├── logout                                      清除当前环境的本地认证信息
├── tree                                        显示当前环境下可用的命令树
├── history                                     查看和管理本地命令历史
│   ├── clear                                   清理本地命令历史记录
│   └── list                                    查询本地命令执行历史
├── auth                                        查看认证状态与管理会话保活
│   ├── ping                                    管理终端与 Harness 自动保活
│   │   ├── start                               启动终端保活或恢复 Harness 插件调度
│   │   ├── status                              查看自动保活状态，不触发保活请求
│   │   ├── stop                                停止当前环境的自动保活
│   │   └── tick                                供外部插件 Harness 调用的单次保活检查
│   └── status                                  查看当前环境的认证有效期和保活状态
├── access                                      检查 CLI 在线访问授权
│   └── status                                  实时检查当前平台账号及环境的访问授权
├── business                                    管理部门、租户和团队
│   ├── list                                    列出当前环境可见的部门、租户和团队目录
│   ├── refresh                                 打开 Edge 刷新当前环境的业务目录
│   ├── show                                    查看当前租户或团队上下文
│   └── use                                     按租户名称或 ID 切换租户和团队
├── env                                         查看与切换运行环境
│   ├── connect                                 连接登录环境并复用有效登录态
│   ├── list                                    列出默认可见和已授权的运行环境
│   ├── show                                    查看当前运行环境
│   └── use                                     切换当前运行环境
├── user                                        查看当前登录用户信息
│   └── info                                    查询当前登录用户信息
├── component-pkg                               查询与导入组件包
│   ├── clodeye-pkg                             查询可导入的云眼软件包
│   │   └── list                                查询可导入的云眼软件包
│   ├── import                                  从云眼软件包导入组件包
│   └── list                                    分页查询组件包
├── mtp                                         查询 MTP 训练看板数据
│   └── swanboard                               查询训练看板项目与实验数据
│       ├── experiment                          查询训练看板实验详情与指标
│       │   ├── config                          查询训练看板实验配置
│       │   │   └── list                        查询训练看板实验配置
│       │   ├── environment                     查询训练看板实验运行环境
│       │   │   └── get                         查询训练看板实验运行环境
│       │   ├── feature                         查询训练看板实验特性
│       │   │   └── list                        查询训练看板实验特性
│       │   ├── inspect                         汇总查询训练看板实验的特性、环境、指标和配置
│       │   └── metrics                         查询训练看板实验指标统计
│       └── project                             查询训练看板项目、空间与实验
│           ├── experiment                      查询训练看板项目空间下的实验
│           │   └── list                        列出项目空间下的全部实验
│           ├── list                            分页查询训练看板项目
│           └── namespace                       查询训练看板项目空间
│               └── list                        列出训练看板项目下的全部项目空间
├── model-build                                 管理持续训练与离线实验
│   ├── ct                                      查询持续训练及执行记录
│   │   ├── exec                                查询持续训练执行记录
│   │   │   ├── detail                          查询指定执行记录的执行链路与模型输出
│   │   │   │   └── latest                      查询持续训练的最新执行详情
│   │   │   ├── list                            分页查询持续训练执行记录
│   │   │   └── logs                            查询执行链路节点日志
│   │   │       └── show                        查看持续训练执行链路节点日志
│   │   └── list                                分页查询持续训练列表
│   └── exp                                     查询与克隆离线实验
│       ├── clone                               克隆指定离线实验
│       ├── list                                分页查询离线实验列表
│       └── trial                               查询离线实验的 Trial 及执行记录
│           ├── exec                            查询 Trial 执行记录
│           │   ├── detail                      查询指定执行记录的执行链路与模型输出
│           │   │   └── latest                  查询 Trial 的最新执行详情
│           │   ├── list                        分页查询 Trial 执行记录
│           │   └── logs                        查询执行链路节点日志
│           │       └── show                    查看 Trial 执行链路节点日志
│           └── list                            分页查询指定离线实验的 Trial 列表
├── train                                       管理训练任务、执行实例与日志
│   ├── cancel                                  取消训练任务下正在执行或排队中的全部实例
│   ├── clone                                   基于已有训练任务创建副本
│   ├── config                                  导出与更新训练任务自定义参数
│   │   ├── export                              导出并下载训练任务的 YAML 配置
│   │   └── update                              更新训练任务的自定义参数
│   ├── delete                                  软删除当前业务下的训练任务
│   ├── dependency                              查询训练任务的上下游依赖
│   │   ├── down                                查询训练任务的下游任务
│   │   └── up                                  查询训练任务的上游依赖
│   ├── detail                                  查询训练任务详情
│   ├── history                                 查询训练任务历史执行记录与日志
│   │   ├── detail                              查询执行记录详情及分布式角色列表
│   │   ├── list                                分页查询训练任务执行记录
│   │   └── logs                                查看与下载训练任务执行记录日志
│   │       ├── download                        检查归档并下载执行记录日志
│   │       └── show                            查看训练任务执行记录日志
│   ├── instance                                查询训练任务运行中执行实例与日志
│   │   ├── list                                分页查询训练任务运行中执行实例
│   │   └── logs                                归档并下载执行实例日志
│   │       └── download                        归档并下载运行中执行实例日志
│   ├── list                                    分页查询当前业务下的训练任务
│   ├── logs                                    统一查询与下载训练日志
│   │   └── download                            按作业状态自动下载训练日志
│   └── start                                   立即启动指定训练任务并返回作业 ID
├── sample-task                                 查询样本任务、执行周期与执行记录
│   ├── execution                               查询样本任务执行记录
│   │   └── list                                分页查询样本任务的执行记录
│   ├── list                                    分页查询样本任务列表
│   └── period                                  查询样本任务执行周期
│       └── list                                分页查询样本任务的执行周期
├── data-task                                   查询数据任务详情与上下游依赖
│   ├── dependency                              查询数据任务的上下游依赖
│   │   ├── down                                查询数据任务的下游直接依赖
│   │   └── up                                  查询数据任务的上游直接依赖
│   ├── detail                                  查询当前业务下的数据任务详情及直接上下游依赖
│   └── list                                    分页查询当前业务下的数据任务
├── model-publish                               管理模型发布
│   ├── list                                    分页查询模型发布列表
│   └── version                                 管理输出版本
│       └── list                                分页查询指定输出的版本列表
├── model                                       查询、溯源与部署模型
│   ├── deploy                                  使用部署模板将模型部署为服务
│   ├── detail                                  查询模型详情
│   ├── list                                    分页查询当前业务下的模型列表
│   ├── source                                  按模型 ID 查询输出版本及关联训练任务
│   └── trace                                   溯源模型的训练来源与上下游依赖
├── resource                                    查询资源模板
│   └── template                                查询资源模板列表与详情
│       ├── detail                              查询资源模板详情
│       └── list                                分页查询资源模板列表
├── deployment                                  查询部署模板
│   └── template                                查询部署模板列表与详情
│       ├── detail                              查询部署模板详情
│       └── list                                分页查询部署模板列表
├── algorithm                                   查询、下载与克隆算法仓
│   ├── clone                                   按指定名称和版本克隆算法仓
│   ├── download                                下载算法仓文件
│   └── list                                    分页查询当前业务的算法仓
├── dataset                                     查询数据集及管理目录文件
│   ├── detail                                  查询指定数据集的详情
│   ├── files                                   管理数据集目录和文件
│   │   ├── list                                列出数据集指定目录的内容
│   │   └── upload                              上传本地文件到数据集指定目录
│   ├── list                                    分页查询当前业务下的数据集
│   └── related                                 查询数据集关联的任务
│       ├── data-task                           分页查询数据集的关联数据任务
│       └── task                                分页查询数据集的关联任务
├── service                                     查询服务、监控指标、模拟调用与主机诊断
│   ├── deployment                              查询服务部署视图
│   │   ├── block                               分页查询指定部署的 Block 详情
│   │   ├── env                                 查看指定部署的环境变量
│   │   ├── hosts                               查看指定部署的主机映射
│   │   ├── list                                分页查询指定服务的部署视图
│   │   └── yaml                                查看指定部署的部署 YAML
│   ├── host                                    查询、测试与诊断服务主机
│   │   ├── list                                分页查询指定服务的主机视图
│   │   ├── log-search                          检索指定服务主机的业务日志文件
│   │   ├── log-stdout                          查询指定服务主机的标准输出日志
│   │   ├── mock                                使用样例报文测试指定服务主机
│   │   └── pod-event                           查询指定服务主机的 Pod 事件
│   ├── list                                    分页查询当前业务下的服务列表
│   ├── metrics                                 查看模型服务最近 24 小时的监控指标
│   └── mock                                    使用样例报文测试服务响应
├── lm-service                                  查询大模型服务
│   ├── deployment                              查询大模型服务的部署信息
│   │   ├── list                                分页查询大模型服务的部署视图
│   │   └── yaml                                查看大模型服务的部署 YAML
│   ├── detail                                  查看大模型服务概览
│   ├── group                                   查询大模型服务的分组信息
│   │   └── list                                分页查询大模型服务的 Group 视图
│   ├── list                                    分页查询当前业务下的大模型服务列表
│   ├── metrics                                 查看大模型服务的模型网关最近 24 小时的监控指标
│   └── pod                                     查询大模型服务的 Pod 信息
│       ├── list                                分页查询大模型服务的 Pod 视图
│       ├── log-search                          检索大模型服务 Pod 的业务日志文件
│       └── log-stdout                          查询大模型服务 Pod 的标准输出日志
├── msg                                         查询模型网关
│   ├── deployment                              查询模型网关部署视图
│   │   ├── block                               查询模型网关 Block 工作负载
│   │   │   ├── list                            分页查询指定 Block 的工作负载
│   │   │   └── yaml                            查看指定工作负载的部署 YAML
│   │   ├── env                                 查看指定模型网关部署的环境变量
│   │   ├── hosts                               查看指定模型网关部署的主机映射
│   │   ├── list                                查询指定模型网关的部署视图
│   │   ├── node                                查询模型网关部署节点
│   │   │   ├── list                            分页查询指定部署的节点
│   │   │   └── log-search                      检索模型网关部署节点的业务日志文件
│   │   └── yaml                                查看指定模型网关部署的 YAML 模板
│   ├── host                                    查询模型网关主机
│   │   ├── list                                分页查询指定模型网关的主机视图
│   │   └── log-search                          检索模型网关主机的业务日志文件
│   └── list                                    分页查询模型网关列表
├── yaml                                        管理部署 YAML 模板
│   ├── detail                                  查看 YAML 模板内容
│   ├── list                                    分页查询 YAML 模板列表
│   └── risk                                    查看 YAML 模板风险项
├── mep-cluster                                 查询推理资源集群
│   ├── assign                                  查询集群资源分配
│   │   ├── list                                分页查询集群资源分配列表
│   │   ├── lm-service                          查询租户大模型服务资源占用
│   │   │   └── list                            分页查询租户大模型服务资源占用列表
│   │   ├── service                             查询租户服务资源占用
│   │   │   └── list                            分页查询租户服务资源占用列表
│   │   └── team                                查询团队资源配额
│   │       └── list                            分页查询团队资源配额列表
│   ├── list                                    分页查询推理资源集群列表
│   ├── node                                    查询集群主机节点
│   │   └── list                                分页查询集群主机节点列表
│   └── pv                                      查询集群持久卷
│       └── list                                分页查询集群持久卷列表
├── featureset                                  查询与导出特征集
│   ├── model                                   查询与导出模型特征集
│   │   ├── config                              查询模型特征集配置
│   │   ├── export                              导出模型特征集中的特征为 CSV 文件
│   │   └── list                                分页查询当前业务下的模型特征集
│   └── wide                                    查询与导出宽表特征集
│       ├── config                              查询宽表特征集配置
│       ├── export                              导出宽表特征集中的特征为 CSV 文件
│       └── list                                分页查询当前业务下的宽表特征集
├── feature-task                                查询特征任务、执行记录与日志
│   ├── detail                                  查询特征任务详情
│   ├── execution                               查询特征任务执行记录与日志
│   │   ├── list                                分页查询特征任务的执行记录
│   │   └── logs                                检索特征任务执行记录日志
│   │       └── search                          查看或按关键词搜索特征任务执行日志
│   └── list                                    分页查询当前业务下的特征任务
├── quality                                     查询特征与宽表特征集质量监控
│   ├── feature                                 查询特征质量记录
│   │   └── list                                分页查询当前业务下的特征质量记录
│   └── wide-featureset                         查询宽表特征集及装配质量
│       ├── feature-assemble                    查询特征装配样本定义与特征质量
│       │   ├── feature                         查询特征装配下的特征质量
│       │   │   └── list                        分页查询特征装配样本定义下的特征列表
│       │   └── list                            查询特征装配样本定义列表
│       ├── label-assemble                      查询标签装配样本定义与特征质量
│       │   ├── feature                         查询标签装配下的特征质量
│       │   │   └── list                        分页查询标签装配样本定义下的特征列表
│       │   └── list                            查询标签装配样本定义列表
│       └── list                                分页查询当前业务下的宽表特征集质量记录
├── jupyter                                     管理远端 Jupyter 文件、命令执行、Notebook 与终端
│   ├── doctor                                  检查 Jupyter 连接与接口状态
│   ├── exec                                    在远端 Jupyter 中非交互执行单条命令
│   ├── files                                   管理远端 Jupyter 文件与目录
│   │   ├── copy                                复制远端单文件到已有目录
│   │   ├── delete                              删除远端文件或空目录
│   │   ├── download                            下载远端单文件到本地
│   │   ├── list                                列出远端目录的一层内容
│   │   ├── mkdir                               创建远端目录
│   │   ├── move                                移动或重命名远端文件或目录
│   │   ├── read                                读取远端 UTF-8 文本文件内容
│   │   ├── stat                                查询远端文件或目录元信息
│   │   ├── upload                              上传本地单文件到远端
│   │   └── write                               写入内容到远端 UTF-8 文件
│   ├── notebook                                执行远端 Jupyter Notebook
│   │   └── run                                 上传并顺序执行 Jupyter Notebook
│   └── terminal                                管理远端 Jupyter 交互终端
│       ├── attach                              连接已有的远端交互终端
│       ├── close                               关闭指定远端终端及其 Shell
│       ├── list                                列出当前 Jupyter 身份可见的远端终端
│       └── open                                创建并连接新的远端交互终端
└── webstudio                                   管理 Web Studio 实例与 Jupyter 登录
    ├── list                                    分页查询当前业务下的 Web Studio 实例
    ├── login                                   建立并验证 Jupyter 连接，保存默认实例
    ├── show                                    查看当前绑定的默认 Web Studio 实例
    ├── start                                   启动指定 Web Studio 实例
    └── stop                                    停止指定 Web Studio 实例
```

### 1.2 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `[COMMAND]...` | 要局部展开的命令路径（如 `train` 或 `service host`），省略时从根命令开始 |
| `-l` / `--level N` | 展开层级深度（`0` 表示展开全部）；未指定命令路径或 `--search` 时默认展示前 2 层 |
| `-s` / `--search KEYWORD` | 按命令路径或说明关键词筛选（不区分大小写） |
| `--all` | 显示全部命令，当前管理台不支持或环境禁用的命令在末尾显示红色 `[不支持]` 或 `[当前环境禁用]` |

各命令的参数与选项见对应章节。

### 1.3 说明

部署 YAML 模板管理仅在 WiseMLOps 提供，WiseRec 下即使指定 `--all` 也不显示 `ml yaml`。有效的超级管理员或超级管理员只读账号可看到 `支持 -A`。标记按当前管理台和环境策略展示，角色取自本地登录信息。

默认仅展示当前环境支持的命令，无参数执行 `ml tree` 时默认展开前 2 层，被折叠的分支在末尾标注 `[+N 个子命令]`；传入命令路径或 `-s` 搜索时自动展开命中子树，传 `-l 0` 展开全部层级。MLOps 支持训练任务、特征任务、保活、用户信息、模型、资源模板、部署模板、数据集、Web Studio、Jupyter 和服务管理。`ml tree --all` 可查看全部命令，不支持的命令在描述末尾显示红色 `[不支持]`。

从上到下按顺序输入命令层级；使用 `--help` 查看具体用法。`ml tree` 中各命令的说明结尾不显示标点符号。

### 1.4 示例

```bash
ml tree
ml tree train
ml tree -s 日志
ml tree -l 0
ml train history logs download --help
```

## 2. 安装与首次使用

### 2.1 命令格式

```text
install.cmd
msiexec /i PATH_TO_MSI
ml env connect NAME
ml business use
```

### 2.2 参数与选项

`/ml [任务描述]` 使用正式 skill，任务描述可省略。它是 Agent 斜杠命令，不属于 `ml tree` 的 CLI 子命令。

`PATH_TO_MSI` 为 Go 安装包路径，含空格时用双引号。

`NAME` 为 `ml env list` 中的“环境标识”。

### 2.3 说明

制作 Python 安装包前，将 `cli-python/config.example.json` 复制为同目录的 `config.json` 并填写实际环境。打包需要正式配置。安装包内及安装后的正式配置均使用 `config.json`，CLI 运行时从当前用户的配置目录读取 `config.json`。Windows 路径为 `%APPDATA%\ml\config.json`，macOS 为 `~/Library/Application Support/ml/config.json`，Linux 为 `${XDG_CONFIG_HOME:-~/.config}/ml/config.json`。缺少配置时先运行安装程序初始化。

首次安装采用包内默认环境。每次运行安装程序都会覆盖用户默认配置文件，仅保留原文件的 `current` 值。其余字段全部采用安装包内容，包括环境定义、管理台类型、地址、自动保活、本地禁止命令策略和权限系统配置；本地新增的字段、环境也会被移除。若原文件无法读取、不是 JSON 对象、`current` 无效或所选环境已被新包删除、改名，则自动采用安装包指定的默认 `current`，不因此中断安装。安装包配置无效或目标文件无法写入时会报错。

Python 安装的 OpenCode/codeagent 集成分两个阶段：先安装并验证 CLI，再安装正式 skill `wiserec-platform` 和 `/ml` 快捷入口。不安装 `skill-lab` 详细版。第二阶段失败时 CLI 仍可使用，修复文件权限或占用问题后重新运行安装程序。

MSI 将 OpenCode 的 Skill 安装到 `~/.agents/skills/wiserec-platform`，将 `/ml` 快捷命令写入 `~/.config/opencode/commands/ml.md`。codeagent 使用 `~/.cac/skills/wiserec-platform` 和 `~/.cac/commands/ml.md`。安装无需设置 `OPENCODE_CONFIG_DIR`。遇到 Skill 写入或快捷命令注册警告时，仍可在终端使用 `ml`。

完成后重新打开 Agent 会话，输入 `/ml 查询当前业务下的模型` 使用正式 skill；不带需求时可查看上下文和用法。直接通过 pip 安装 Wheel 不自动安装 Agent 资源，自动安装入口为官方 Windows 安装包。

历史安装若使用过其他自定义 OpenCode 配置目录，需在该目录重新运行安装程序才能清理对应旧副本。

Go 用户可双击 MSI 或通过 `msiexec` 安装。若 Skill 安装失败，按提示手动安装，仍可继续使用 CLI。安装后重新打开终端和 Agent，即可使用 `ml` 和 `/ml`。Go 使用 EXE 内置的部署配置，当前环境保存在 `%APPDATA%\\ml-go-preview\\config.json`。Go 业务命令需要在线权限校验。便携 ZIP 解压后可用 `.\\ml.exe` 或绝对路径运行，也可以把解压目录加入当前终端的 PATH。详见 [Go Windows 安装说明](../../cli-go/README.md)。

Windows 安装程序会解析程序目录、Skill 和快捷命令父目录中的目录联接、符号链接及同名 `.lnk` 快捷方式。CLI 也会解析 `%APPDATA%\ml-go-preview` 及其上级目录。真实目录优先，快捷方式目标须已存在且可访问。请将登录数据保存在仅本人可访问的目录。使用 `where.exe ml` 和 `ml context` 核对实际路径。Agent 还需能读取重定向后的目录。

**请将个人文件放在 `wiserec-platform` 之外。** 安装、修复和升级会整体替换该目录，卸载会清理整个目录，包括自行添加的文件。可以重定向 `skills`，请勿将 `wiserec-platform` 本身设为链接。共享的 `commands` 目录只清理 `ml.md` 和历史入口 `ml-lab.md`。旧资源优先移入 Windows 回收站，系统不支持回收时会直接删除。卸载保留 CLI 配置和登录数据。

Python 客户端需要 Python 运行环境。浏览器登录需要 Microsoft Edge。首次使用可通过 `ml env connect NAME` 选择环境并登录，若尚未绑定业务，再选择业务。

安装器提示覆盖时，选择「卸载并安装」或「重新安装」即可自动完成覆盖，并保留环境配置和登录数据。点击「取消」可保留现有安装。

### 2.4 示例

```bash
ml env list
ml env connect ENV_NAME
ml business use
ml business show
ml train list
```

在 OpenCode 或 codeagent 会话中输入，后面的文字为任务描述，不是 shell 参数：

```text
/ml 查询当前业务下的模型
```

## 3. 全局用法

### 3.1 命令格式

```text
ml [OPTIONS] COMMAND [ARGS]...
ml tree
ml --agent COMMAND [ARGS]
ml COMMAND [ARGS] --agent
```

### 3.2 参数与选项

| 选项 | 用途 |
| --- | --- |
| `--help` / `-h` | 放在各级命令后查看帮助。也可用 `ml help COMMAND`，其中 `COMMAND` 可以是多级子命令 |
| `--show-completion` | 输出当前 shell 的补全脚本 |
| `--install-completion` | 为当前用户的 shell 安装补全，重新打开终端后生效 |
| `ml tree` | 显示当前环境支持的命令树（默认前 2 层）；支持 `[COMMAND]...`、`-s` 搜索、`-l` 层数与 `--all`，无需登录或选择业务 |
| `--output` / `-o` | 部分查询命令支持 `table` 或 `json`，以对应命令帮助为准 |
| `--agent` | 启用 Agent 精简输出 |
| `--page`、`--page-size` | 分页列表的查询页码和每页条数。页码从 1 开始，默认 1。每页条数的范围和默认值见各命令的 `--help` |
| `--name`、`--exact` | 支持这两个选项的列表默认按名称模糊匹配。按完整名称精确查询时，将 `--exact` 与 `--name` 或该命令的名称别名一起使用 |

`--agent` 启用精简输出，也可由宿主设置 `ML_AGENT=1`。显式传入 `-o` 或 `--output` 时，使用该命令指定的格式。显式启用 `--agent` 与 `-o`/`--output` 同传会以退出码 2 报错。`--agent=false` 可覆盖环境变量。向 `jupyter exec` 传程序参数时，把 CLI 选项放在 `--` 之前。

### 3.3 说明

**受控命令每次执行都需要人工确认。** 环境禁止的命令不能执行。命中需确认清单时，须同时具备当前环境的访问权限和本次执行渠道的授权。查询也可能需要确认。请核对标题、环境、租户、将执行的命令和影响范围。

- 一次 `ml` 调用只需人工确认一次。受控关联查询会列在同一张卡片的影响范围中。任一项未获授权，操作停止。再次执行命令需重新确认。
- DSH 及其启动的脚本使用当前会话的审批卡片，在 60 秒内选择「仅允许本次」。插件缺失、不兼容或确认失败时立即停止。
- 普通终端出现“等待确认”卡片后，核对环境、租户、命令和影响范围，在输入箭头后手动输入完整小写 `yes` 并回车。无颜色时按方括号内的文字识别环境和租户。没有独立的 60 秒倒计时，审批从创建起 10 分钟内有效。其他输入会取消，无人值守、管道和重定向不能代替确认。
- `--yes`、`-y` 仅跳过普通提示，`--agent` 仅改变输出。部署模型、导入组件包和克隆离线实验的 `--dry-run` 仍检查权限，安全预览不提交。实际提交时重新核对。
- 批量取消训练只确认一次，逐个执行前复查授权。中途停止时先核对已处理的实例，结果未知时先查询状态，避免重复提交。渠道未授权请联系管理员，勿切换渠道绕过确认。

不传命令时显示帮助。`ml tree` 无需登录；各级 `--help` 无需登录或联网。帮助先显示命令说明和 `Usage`，再按需展示 `Arguments`、`Options` 和子命令分组面板（根命令按业务域分组），高频或复杂命令底部附 `Examples` 示例，父命令底部附子命令帮助查询提示。必填项标有 `*` 和 `[required]`，默认值写在选项说明里，或标为 `[default: …]`。单独列出的可选值以「可选值：」开头。终端较窄时，内容会换行。带 `--output` 的命令可切换输出格式；业务命令在未指定 `--output` 时优先读取当前环境配置中的 `output_format`，未配置时默认 `table`。

普通只读查询可直接执行，无需先查登录状态。使用 `--agent` 时，业务结果的 `context.environment`、`context.businessId` 和 `context.tenant` 分别表示本次请求的登录环境、当前业务和租户。跨租户命中的资源可能属于其他业务。服务记录中的 `env` 表示服务环境，不能作为切换登录环境的依据。若原结果不是对象或已有顶层 `context`，原结果放入 `data`。

收到 `ENV_UNREACHABLE` 或 `EDGE_START_FAILED` 时，`error.retryable` 为 `false`。按 `error.message` 和 `error.reason` 检查网络、证书、登录服务或浏览器。Agent 应停止操作，等待用户确认恢复后再执行原命令，不能自动重试、改用其他登录命令或切换环境。

遇到非零退出码时，检查标准错误和可用的 `error.code`。`ENV_NOT_BOUND`、`ENV_NOT_FOUND` 或 `ENV_AMBIGUOUS` 时先核对环境。`AUTH_REQUIRED` 或 `AUTH_EXPIRED` 时执行 `ml env connect --agent`，若 `error.refreshRequired=true` 则用 `ml login --agent` 刷新凭据。`BUSINESS_NOT_BOUND` 时选择业务。`PERMISSION_DENIED` 和 `NETWORK_ERROR` 分别检查授权和网络。恢复后仅重试只读查询，写操作先核对实际结果。

使用 `--agent` 时，业务命令向标准输出写单行 JSON，进度与诊断写入标准错误。仍需满足该命令原有的平台、登录、业务选择和确认条件。帮助、版本、Shell 补全脚本、宿主保活协议与交互终端使用各自原有格式。批量操作同时检查退出码与逐项结果。

列表命令使用 `--agent` 时返回有序的 `columns`。有默认表格的列表沿用其列名和顺序。用 `title` 作表头，按 `key` 从每条记录取值。若该行的 `display` 中有对应字段，优先展示其中的文案。空值或缺失字段显示 `-`。没有需要转换的字段时，该行省略 `display`。原有字段仍可用于后续查询，数字 0 和布尔值 false 都是有效值。

业务目录用 `childColumns` 分别说明租户和团队的列，`selected` 表示当前选择。样本执行周期按周期和状态逐行读取。Jupyter 文件列表提供名称、类型、大小、更新时间和远端路径五列。

Agent 列表在顶层提供一次 `fields` 字典，说明 `items` 的字段含义、单位和适用的枚举映射。空列表也提供字典，嵌套字段用点号路径表示，例如 `roleJobInfo.status`。没有列定义时优先使用记录中的后端展示文案，缺失时参考 `fields`，未收录时显示原码。筛选值以命令参数说明为准。

列表的 `returnedCount` 是本次返回数，`total` 是接口提供的匹配总数。在 WiseRec 或 MLOps 中，只想了解当前业务的模型数量时，运行 `ml model list --page-size 1 --agent`，读取顶层 `total`。筛选后该值表示符合条件的总数。值为 0 表示没有匹配记录，缺少该字段时总数未知，不能从本页条数推断。`pagination` 为 `paged` 时可翻页，`fixedFirstPage` 表示仅能查询首页。训练看板实验列表的接口未报告容量时，`pageSize` 为 `null`。`limited` 表示受条数上限约束，`unpaged` 表示无分页。`unpaged` 和 `limited` 省略页码和容量。文件列表提供 `hasMore` 或 `has_more` 时以该值核对结果范围。数值和状态保留源单位和代码，时间按北京时间展示。训练记录的 `runningTime`、`queueTime` 单位为分钟，`waitTime` 为秒。数据集描述超过 256 个字符时，`_truncated.description` 给出原长度，可用相同筛选和页码加 `-o json` 获取全文。

分布式作业从目标角色的 `roleJobInfo` 条目读取 `roleJobId` 和 `plogReady`；普通作业从记录本身读取 `plogReady`。

表格中的时间按北京时间显示，格式为 `YYYY-MM-DD HH:mm:ss`，不额外打印时区提示行。

详情或预览包含多个信息区块时，使用 `1.`、`2.` 等标题编号，子区块使用 `1.1`、`1.2` 等编号。支持配色的终端以粗体亮青色显示一级标题，以普通亮青色显示二级标题。单表沿用原有表格布局和表头样式。重定向或设置 `NO_COLOR` 时，编号以纯文本显示。

分页统计、空结果、目录位置、字段、诊断结果、进度和交互确认直接显示正文，不加消息前缀。需要额外关注的操作提示使用青色 `[提示]`，操作完成使用绿色 `[成功]`，异常但不阻断主操作的情况使用 `[警告]`。支持配色的终端将 `[警告]` 及其正文显示为黄色加粗，将 `[错误]` 及其正文显示为红色加粗。另起行的 `[用法]`、`[子命令]` 和 `[选项]` 使用默认颜色。

结果正文和表格输出到标准输出流；操作提示、进度、交互输入、警告及错误输出到标准错误流。JSON、文件内容及远端程序输出保留原格式。未知命令或参数错误显示简短错误和对应的 `--help` 用法，不显示异常堆栈。重定向消息到文件时自动关闭颜色，设置 `NO_COLOR` 环境变量也可关闭颜色。警告不单独改变退出码；操作成功返回 `0`，失败返回非零，已有超时及中断退出码保持不变。

提示未登录时执行 `ml env connect`。未选择业务时，用 `ml business TENANT_ID` 直接切换，或用 `ml business use` 交互选择。查询不到目标时核对环境、业务和页码；操作超时后先查询远程状态，再决定是否重试。

在支持多会话隔离的运行环境中（如 DeepSeek Harness 自动注入 `DSH_SHELL=1` 与 `DSH_SESSION_ID`，或显式设置环境变量 `ML_SESSION_ID`），每个会话独立保存环境与业务选择，不改写全局默认状态，也互不覆盖其他会话；新会话默认未绑定环境与业务，先用 `ml env connect NAME` 连接，若业务仍未绑定，再运行 `ml business use`。同一环境的登录凭据与业务目录在多会话间共享。可用 `ml context` 或 `ml context -o json` 核对当前上下文模式、会话 ID、环境及业务。

### 3.4 示例

```bash
ml --help
ml tree
ml train --help
ml train list --help
ml train list -o json
ml model list --page-size 1 --agent
ml train list --agent
ml business list --agent
ml dataset list --name DATASET_NAME --page 1 --agent
ml --agent service host list SERVICE_ID
ml train history list TASK_ID --latest-flag all --agent
```

## 4. 登录与退出

### 4.1 命令格式

```text
ml login [OPTIONS]
ml logout [OPTIONS]
ml auth status
ml auth ping start
ml auth ping status
ml auth ping stop
ml auth ping tick --capabilities
ml auth ping tick --json
```

### 4.2 参数与选项

| 命令或选项 | 用途 |
| --- | --- |
| `ml login` | 打开 Edge 完成登录 |
| `ml login --skip-preflight` | 仅本次跳过 TCP 直连检查，直接用 Edge 登录 |
| `ml login --show-secrets` | 登录后显示敏感认证信息，仅在确需排查时使用 |
| `ml logout` | 清除当前环境的登录状态 |
| `ml logout --all` | 清除所有环境的登录状态 |
| `ml logout --forget-browser` | 同时清除浏览器登录会话 |
| `ml auth status` | 查看当前账号、登录剩余有效时长和保活状态 |
| `ml auth ping start` | 为当前终端或 DeepSeek Harness 会话启动自动保活 |
| `ml auth ping status` | 查看终端或插件的保活状态和最近请求结果，不发送请求 |
| `ml auth ping stop` | 停止当前环境的终端与插件保活 |
| `ml auth ping tick --capabilities` | 查看插件协议、调用预算和 Windows 确认通道信息，无需登录 |
| `ml auth ping tick --json` | 由插件检查宿主会话，返回保活状态及已知的环境、续期时间和请求 ID |

### 4.3 说明

`ml login` 和 `ml auth status` 显示当前账号的权限角色。旧登录信息尚未记录角色时显示“未获取”，首次跨租户查询时可自动补全。

需要打开 Edge 时，`ml login`、`ml env connect` 和 `ml business refresh` 只检查能否建立 TCP 连接，最多等待 5 秒，不发送 HTTP 请求，也不做 TLS 握手。使用地址中指定的端口，未指定时 HTTP 用 80，HTTPS 用 443。检查失败时不会打开 Edge。若环境依赖企业 VPN，请先确认已连接。首次导航请求最多等待 15 秒。若 Edge 显示证书警告，CLI 会保留窗口，等待你核实地址和证书。无法确认时请关闭窗口并联系管理员。处理警告、扫码和输入密码共用原登录超时，证书警告本身不代表登录成功。

`https://192.0.2.1` 无需域名，默认检查 TCP 端口 443。若同一台电脑的 Edge 能打开相同地址，但 CLI 直连超时或被拒，可在原命令上加 `--skip-preflight`。此选项不改变证书校验、页面超时和登录态复用规则。Agent 仅在用户明确要求跳过检查时使用。

平台地址支持 HTTP、HTTPS 和裸 `IP:端口`。例如 `192.0.2.1:8080` 按 `http://192.0.2.1:8080` 打开。需要加密连接时请显式使用 `https://`。端口可达只表示网络连通，登录页仍由 Edge 加载。

登录前须在 `config.json` 中为当前环境配置非空的 `alias`。提示“正在登录【环境别名】”，交互终端用单行旋转提示展示当前阶段，不显示百分比；非交互输出只显示简短静态提示。登录时隐藏浏览器驱动的 Warning 输出及部分 Edge 版本的地址空间兼容性日志，登录失败等错误仍正常显示。 CLI 启动的专用 Edge 会尝试隐藏“还原页面”提示。若仍看到提示，可关闭提示并继续登录。成功后显示环境别名、账号、中文名、部门和当前选中的 `businessId`，缺失信息显示“未获取”。用户信息默认以表格展示。每次运行 `ml login`，优先恢复同一账号在同一环境和平台下仍有效的上次业务选择。`ml logout` 清除登录状态，保留上次业务选择。没有有效选择时，使用 Edge 缓存中的 `ai-businessId`。缓存中也没有该 ID 时，取 `ai-userInfo` 中 `roles.scopePermissions` 的第一个键作为租户 ID。无法唯一匹配业务时，可用 `ml business list` 查看候选，再运行 `ml business TENANT_ID` 选择。需要申请权限时，按额外提示操作。环境名称不回退显示 `name`，Cookie 和 CSRF Token 仅在显式指定 `--show-secrets` 时显示。

登录取得当前账号后，会查询该账号是否拥有任意环境的有效 CLI 授权。若没有，按提示打开配置的权限服务地址下的 `/apply` 申请权限；地址无法打开时，将 `*.hwcloudtest.cn` 加入代理排除。账号、环境、授权均启用且授权未过期才算有效，申请通过前不会自动启动保活。

登录后用 `auth status` 查看账号、剩余有效时长及当前业务。启用自动保活时，时长后括号内显示当前保活状态。有可用的计划时间时，显示北京时间的下次预计保活时间。业务请求可能推迟预计时间，平台确认续期后才会更新登录有效期。默认空闲 30 分钟后校验登录，持续使用会延长会话；`--forget-browser` 会清除浏览器登录状态。

在交互终端登录并选定业务后，Go CLI 可启动后台保活。DeepSeek Harness 的自动保活由安装并启用的宿主插件调度。先在当前会话绑定环境、登录并选择业务。插件默认每 10 分钟检查一次该会话绑定的环境。环境空闲满一个保活周期才请求平台，默认间隔 10 分钟。

同一环境有近期报到且登录与业务选择有效的 Harness 会话时，插件优先保活，交互终端的后台进程待命。会话关闭、插件连续 12 分钟未报到或失去保活资格后，仍满足保活条件的终端会自动接手，沿用该环境的保活间隔。

`ping status` 只读。终端显示「DSH 托管，终端待命」时仍有进程 ID。在 Harness 中可查看插件最近报到、上次平台确认成功及下一次可探活时间。报到表示插件已执行检查，平台确认成功才表示保活已续期。

在 Harness 会话列表中，保活标识用绿色显示保活正常，红色提示登录过期，黄色表示暂未确认，灰色表示待检查或未满足保活条件。悬浮会话行可查看状态文字和最近检查时间。切换环境或重新登录后，标识在下一次插件检查后更新。

`ping stop` 停止当前环境的共享保活。交互终端用 `ping start` 恢复后台保活。在 Harness 中，先启动插件并等待当前会话登记，再用 `ping start` 恢复调度。插件未登记时请检查宿主是否已安装并启用插件。

`ping tick --json` 是宿主插件接口，由插件提供真实会话身份。用户排查安装时可直接运行 `ping tick --capabilities`，查看插件调度协议。Windows 上还可核对 `confirm_protocol` 和 `confirm_pipe`，分别表示确认协议和当前用户的确认通道。

### 4.4 示例

仅当 Edge 能访问目标地址但 TCP 直连失败时，可单独运行 `ml login --skip-preflight`。

```bash
ml login
ml business use --tenant TENANT_ID
ml auth status
ml auth ping status
ml auth ping tick --capabilities
```

```bash
ml auth ping stop
ml auth ping start
ml logout
```

## 5. 环境管理

### 5.1 命令格式

```text
ml env connect [NAME] [--skip-preflight] [--agent]
ml env list [--output table|json]
ml env show
ml env use NAME
```

### 5.2 参数与选项

| 参数 | 用途 |
| --- | --- |
| `connect --skip-preflight` | 仅本次跳过打开 Edge 前的 TCP 直连检查 |
| `connect [NAME]` | 登录环境标识、环境名或简称，省略时仅连接当前已绑定环境 |
| `--agent` | 输出紧凑 JSON，连接时包含登录复用和业务绑定状态 |
| `use NAME` | 要切换到的环境原始标识，取自 `config.json` 中 `profiles[].name`，不是显示别名 |
| `--output` / `-o` | `env list` 的输出格式为 `table` 或 `json`，默认 `table` |

### 5.3 说明

`connect` 支持两种管理台。精确环境标识直接定位，环境名或简称去掉末尾“环境”后匹配可见候选。匹配多项时查看候选并用标识重新连接，未匹配或有歧义时保持原环境。指定其他环境时先切换，随后复用有效登录态。复用时跳过网络预检，不打开 Edge，也不代表当前网络可达。未登录或本地登录已过期时需要在 Edge 完成登录，取消或失败后仍保留已切换的环境。

连接结果显示登录环境、账号、登录状态和业务。`--agent` 的 `environmentChanged` 表示是否切换，`loginReused` 表示是否复用登录态。`ready` 表示本地登录有效且已选择业务，实际权限以业务请求为准。若为 `false`，用 `ml business list` 查看候选并选择业务。

每个 profile 可通过 `command_policy.deny` 禁止当前环境的业务命令或命令分组。填写包含 `ml` 前缀的完整路径，与权限管理系统一致；兼容已有的不带 `ml` 前缀配置。禁止父命令时，其下所有现有及未来新增子命令同时禁止。例如 `ml jupyter` 禁止全部 Jupyter 命令，`ml jupyter files` 只禁止文件操作分组；`ml jupyter files upload` 仅禁止上传。匹配按完整命令层级判断，不会把 `ml jupyter-other` 视为 `ml jupyter` 的子命令。

```json
"command_policy": {
  "deny": ["ml jupyter"]
}
```

把上面的字段加入需要限制的 profile；切换环境后使用该环境自己的策略。未配置或列表为空时不额外限制。每个环境最多 500 条规则，每条完整路径最多 128 字符；不得重复，不支持参数或通配符。登录、认证、环境切换、命令树、本地历史、业务选择和权限诊断等基础管理入口不能禁用。

安装或重装后，本地策略采用安装包中的配置。`ml tree` 隐藏禁用分组及其子命令，`ml tree --all` 在受影响的分组和命令描述末尾显示红色 `[当前环境禁用]`。直接执行会提示“当前环境 ENV 禁止执行 COMMAND”，在登录、保活和业务请求前报错退出；`--help` 仍可查看。

`list` 显示“当前在用环境”“环境标识”“环境名”“管理台类型”“管理台地址”“状态”六列。管理台类型 `wiserec` 显示为“搜推广工程平台”，`mlops` 显示为“WiseMLOps平台”。“环境标识”显示 profile 的 `name`，“环境名”显示 `alias`，未配置别名时显示 `name`。星号表示当前环境。在支持彩色输出的终端中，表头以加粗青色显示，当前环境整行以加粗绿色显示。重定向或设置 `NO_COLOR` 后，表格以纯文本显示。`show` 显示当前环境，`use` 切换环境。`use` 仅接受环境标识，例如 `ml env use ENV_NAME`，不能使用别名。

打包用的 `config.json` 可设置 `"default_visible_environments": ["dev"]`。填写 `profiles[].name` 中的环境标识，缺省或填空数组时，未取得授权结果的用户看不到任何环境。修改后需重新打包安装。

没有保存登录账号时，`ml env list` 直接显示默认可见环境，状态为“默认可见”。CLI 优先使用当前环境保存的账号，也可以在当前环境没有账号时使用其他环境保存的唯一账号。若保存了多个不同账号，请切换到要查询的账号所在环境。登录缓存过期时仍可用其中的用户名查询。

权限查询最多发送一次批量请求。查询成功后，列表显示默认可见环境和该账号获授权的环境，包括尚未登录的授权环境。已授权环境根据登录及业务选择状态显示“已授权”“登录使用中”或“登录已过期”。默认可见环境即使未获授权也会显示，状态为“未授权”。服务不可用、权限检查关闭或未配置时，仅显示默认可见环境，状态为“授权状态未知”。权限服务需支持完整环境授权状态查询。

JSON 输出为环境数组，字段与表格列一致。无可展示环境时，表格模式输出提示，JSON 模式返回 `[]`。诊断写入标准错误，命令仍可正常退出。列表查询不会切换环境；执行业务命令需要通过实时鉴权。

切换命令使用切换后环境的账号检查有效授权，切换后请核对账号和业务选择。启用自动保活时，若目标环境未登录或本地登录已过期，会提示“当前环境未登录，请执行ml login登录该环境”。在多会话隔离模式下，`ml env use` 仅更新当前会话的环境选择，不影响全局默认环境与其他并行会话。

在 DeepSeek Harness 中切换环境后，插件检测到会话变化后会刷新环境和标题。核对环境、登录和业务选择后，可用 `ml auth ping status` 查看插件状态。若切换因“本地状态正在使用”失败，用 `ml context -o json` 核对当前环境后再试。

### 5.4 示例

仅当 Edge 能访问目标地址但 TCP 直连失败时，可单独运行 `ml env connect ENV_NAME --skip-preflight`。

```bash
ml env list
ml env list -o json
ml env connect ENV_NAME --agent
ml env connect --agent
ml env use ENV_NAME
ml context -o json
ml env show
ml auth status
```

## 6. 业务选择

### 6.1 命令格式

```text
ml business TENANT_ID
ml business list
ml business show
ml business use [OPTIONS] [TENANT]
ml business refresh [--skip-preflight]
```

### 6.2 参数与选项

| 选项 | 用途 |
| --- | --- |
| `refresh --skip-preflight` | 仅本次跳过 TCP 直连检查，直接用 Edge 刷新目录 |
| `TENANT` | 租户 ID 或名称，含空格时加引号，不能与 `--tenant` 同用 |
| `TENANT_ID`、`--tenant ID` | 快捷命令 `ml business TENANT_ID` 和 `ml business use --tenant ID` 严格按完整 ID 切换 |
| `--team ID` | 选择租户内可用的团队，传团队 ID 或标识，须指定租户 |
| `--department ID` | 限定部门，适用于同名或重复 ID，须指定租户 |
| `--search 关键词` | 按部门名称或 ID 筛选交互列表，仅在未指定租户时使用 |
| `--agent` | 输出紧凑 JSON，切换时须指定租户，有歧义时返回候选 |
| `-h`、`--help` | 显示帮助 |

### 6.3 说明

登录当前环境后，直接执行 `ml business use TENANT`。完整 ID 和名称区分大小写，唯一精确匹配时直接切换。默认选择租户级业务，即使当前处于同一租户的团队也会切回租户级。目标已选中时保留现状。

同名、跨部门重复 ID 或一个租户的 ID 与另一个租户的名称冲突时，请根据部门和租户 ID 选择。没有精确匹配时按 ID 或名称查找包含输入内容的候选，忽略大小写。即使只有一个部分匹配，也须输入序号确认。输入 `q` 取消。未匹配或未确认时保留原选择。

非交互调用返回候选后退出。用 `--tenant` 和 `--department` 确认目标，指定团队时保留 `--team`。Agent 成功结果中的 `switched` 表示已切换，`already_selected` 表示已选中。遇到歧义或部分匹配时从 `error.candidates` 读取候选。

单独运行 `business use` 会引导选择部门、租户和团队。输入序号选择，`b` 返回，`q` 取消，核对后输入 `y` 保存。`--search` 筛选部门。取消时保留原选择。使用 `show` 核对选择，`refresh` 通过 Edge 刷新目录。预检或加载登录页失败时，先检查企业 VPN 和登录服务，恢复后再执行 `ml business refresh`。在多会话隔离模式下，业务切换只更新当前会话在当前环境下的选择。

### 6.4 示例

仅当 Edge 能访问目标地址但 TCP 直连失败时，可单独运行 `ml business refresh --skip-preflight`。

```bash
ml business list
ml business TENANT_ID
ml business use
ml business use --search 云平台
ml business use "TENANT_NAME"
ml business use TENANT_ID
ml business use --tenant TENANT_ID --department DEPARTMENT_ID
ml business use --tenant TENANT_ID --team TEAM_ID
ml business show
ml business refresh
```

## 7. 访问授权

### 7.1 命令格式

```text
ml access status [--diagnose]
```

### 7.2 参数与选项

| 选项 | 用途 |
| --- | --- |
| `--diagnose` | 显示证书来源、请求耗时及收到响应时的 HTTP 状态，隐藏权限服务地址 |

### 7.3 说明

管理员可在权限管理系统“环境管理 → 禁止命令”中限制该环境的业务命令或分组，对全部账号生效。填写 `ml jupyter` 会禁止全部 Jupyter 子命令，规则同样覆盖未来新增的子命令。删除本地 `command_policy` 不能解除服务端禁令；直接执行会提示管理员已禁止，并停止业务请求。环境的账号授权不代表所有命令均可使用。

服务端策略快照仅用于命令树展示，成功鉴权或查询环境列表可同步。无快照时，`ml tree` 提示尚未同步。`ml tree --all` 在已知禁用命令描述末尾显示红色 `[当前环境禁用]`。快照可能滞后，执行仍以实时鉴权为准，权限服务不可用时不放行业务操作。

先登录并选择业务。授权失败时按提示处理。使用 `--diagnose` 排查连接时，诊断信息写入标准错误，即使启用 `--agent` 也是如此。“证书来源”表示当前使用的证书信任库。

遇到客户端准入拒绝时，按提示处理。需要核对权限服务地址时，请联系管理员。

权限管理系统的「调用日志 → 完整命令」显示 Go 客户端按顺序上报的全部参数值，包括 `ml jupyter exec` 的子进程参数和内联脚本。Go 客户端按平台规则给参数加引号，保留参数内容、换行和空参数。密码、Token 等参数按明文保存，查看调用日志的管理员可直接复制。超过 16,384 个字符的命令保留前 16,376 个字符并追加 `...[已截断]`。请避免通过命令行传递凭据。本地命令历史仍按原规则脱敏。

权限服务的证书来源由随包配置中的 `access_control` 指定，与代理开关独立，适用于业务授权检查、账号授权查询和批量环境授权查询。

| 配置项 | 默认值 | 用途 |
| --- | --- | --- |
| `ca_source` | 省略时为 `env`；随包配置显式为 `certifi` | `certifi` 使用公共 CA 并忽略 `SSL_CERT_FILE`、`SSL_CERT_DIR`；`env` 沿用环境 CA；`custom` 使用指定 CA 文件 |
| `ca_file` | 不设置 | 仅 `custom` 模式必填，必须为现有 PEM CA 文件的绝对路径 |
| `use_env_proxy` | `false` | 是否使用环境代理，与 CA 来源独立 |

公共证书服务推荐设置 `ca_source` 为 `certifi`，CMD 和 Agent 调用使用相同的公共 CA，不必每次清空证书环境变量。企业私有证书可选择 `env` 或 `custom`；`env` 优先读取非空的 `SSL_CERT_FILE`，其次读取 `SSL_CERT_DIR`，两者均未设置时使用默认公共 CA。目录须符合 OpenSSL CA 目录布局。`custom` 与 `certifi` 模式均不读取环境 CA，也不会合并或回退到其他来源。

证书校验失败时核对 CA 来源及服务端证书链；CA 文件无法加载时修正对应配置。不要关闭 HTTPS 校验或权限检查。旧配置未添加此字段时保留环境 CA 行为。此配置只作用于权限服务请求，不改变平台业务客户端和系统证书。

### 7.4 示例

```bash
ml access status
ml access status --diagnose
```

公共证书权限服务的 `access_control` 配置示例，保留实际服务地址和其他配置：

```json
{
  "url": "https://PERMISSION_HOST",
  "timeout_seconds": 15,
  "use_env_proxy": false,
  "ca_source": "certifi"
}
```

## 8. 当前用户

### 8.1 命令格式

```text
ml user info [--output table|json]
```

### 8.2 参数与选项

| 选项 | 用途 |
| --- | --- |
| `--output` / `-o` | 选择表格或 JSON 输出 |

### 8.3 说明

显示当前登录用户的信息。需要将结果交给其他工具处理时可选 JSON 输出。

### 8.4 示例

```bash
ml user info
ml user info -o json
```

## 9. 训练看板

### 9.1 命令格式

```text
ml mtp swanboard project list [--all-business] [OPTIONS]
ml mtp swanboard project namespace list PROJECT_ID
ml mtp swanboard project experiment list PROJECT_ID NAMESPACE_ID
ml mtp swanboard experiment feature list EXPERIMENT_ID
ml mtp swanboard experiment environment get EXPERIMENT_ID
ml mtp swanboard experiment metrics EXPERIMENT_ID
ml mtp swanboard experiment config list EXPERIMENT_ID
ml mtp swanboard experiment inspect EXPERIMENT_ID
```

### 9.2 参数与选项

| 命令 | 主要选项 |
| --- | --- |
| `project list` | `--page`、`--page-size`（1 至 100，默认 10）、`--team-id`、`--creator` |
| `project namespace list` | `--team-id` |
| `project experiment list` | `--team-id` |
| `experiment feature list` | `--page`、`--page-size`（1 至 100，默认 10） |
| `experiment metrics` | 可重复使用 `--tag` 指定指标；不传时查询 `loss` 和 `accuracy` |
| 以上查询命令 | 均可使用 `--output` / `-o` 选择表格或 JSON |

Go CLI 的项目列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 9.3 说明

训练看板仅支持 WiseRec。项目列表和实验特性列表的表格底部显示页码、每页条数和总条数。总数缺失或与本页数据矛盾时，只显示页码和本页条数。全租户查询返回当前环境中的项目，表格显示所属业务编码。服务端未提供总数时，`-o json` 的 `count` 表示本页条数。

建议按“项目 → 项目空间 → 实验”的顺序取得所需 ID，再查询特性、环境、指标和配置。`inspect` 将实验特性、实验环境、指标信息和实验配置分为四个编号区块，其中特性只展示第一页；需要更多特性时使用 `feature list` 翻页。各类 ID 不可混用。

### 9.4 示例

```bash
ml mtp swanboard project list -A --page 1
ml mtp swanboard project list --page 1
ml mtp swanboard project namespace list PROJECT_ID
ml mtp swanboard project experiment list PROJECT_ID NAMESPACE_ID
ml mtp swanboard experiment metrics EXPERIMENT_ID --tag loss
ml mtp swanboard experiment inspect EXPERIMENT_ID -o json
```

## 10. 模型构建与离线实验

### 10.1 命令格式

```text
ml model-build exp list [--all-business] [OPTIONS]
ml model-build exp trial list [OPTIONS] PROJECT_ID
ml model-build exp trial exec list [OPTIONS] TRIAL_ID
ml model-build exp trial exec detail JOB_ID [--output-dir DIR | --mermaid | --agent]
ml model-build exp trial exec detail latest TRIAL_ID [--output-dir DIR | --mermaid | --agent]
ml model-build exp trial exec logs show JOB_ID NODE_JOB_ID [--page N] [--page-size N] [-o text|json | --agent]
ml model-build exp clone PROJECT_ID --name NAME [OPTIONS]
ml model-build ct list [OPTIONS]
ml model-build ct exec list (EXPERIMENT_ID | --name NAME) [OPTIONS]
ml model-build ct exec detail JOB_ID [--output-dir DIR | --mermaid | --agent]
ml model-build ct exec detail latest (EXPERIMENT_ID | --name NAME) [--output-dir DIR | --mermaid | --agent]
ml model-build ct exec logs show JOB_ID NODE_JOB_ID [--page N] [--page-size N] [-o text|json | --agent]
```

### 10.2 参数与选项

| 命令 | 主要选项 |
| --- | --- |
| `model-build exp list` | `--page`、`--page-size`（1 至 100，默认 10）、`--name`、`--description`、`--create-user`、`--update-user`、`--team-id` |
| `model-build exp trial list` | 必填离线实验 ID `PROJECT_ID`。可选 `--page`（从 1 开始，默认 1）、`--page-size`（1 至 100，默认 10）、`-o` / `--output`（默认 `table`，可选 `json`）或与输出格式互斥的 `--agent` |
| `model-build exp trial exec list` | 必填 `TRIAL_ID`。可重复指定 `--status`，支持 `INIT`、`RUNNING`、`WAIT`、`COMPLETED`、`FAILED`、`CANCELED`，默认查询全部状态。分页和输出选项同 Trial 列表 |
| `model-build exp trial exec list` 排序 | `--sort-field` 支持 `startPeriod`、`endPeriod`、`createTime`、`statusTime`，`--sort-order` 支持 `asc`、`desc`，默认沿用平台排序 |
| `model-build exp trial exec detail` | 指定执行用 `JOB_ID`，子命令 `latest` 用 `TRIAL_ID`。默认保存并打开 HTML 报告。可选 `--output-dir DIR` 指定本地目录、`--mermaid` 输出流程图或 `--agent` 输出结构化详情，三者互斥 |
| `model-build exp trial exec logs show` | 必填同一次执行的 `JOB_ID` 和 `NODE_JOB_ID`。`--page` 从 1 开始，默认最后一页。`--page-size` 每页 1 至 5000 行，默认 5000。`-o` 支持 text（默认）、json，与 `--agent` 互斥 |
| `model-build exp clone` | 必填 `--name`；可选 `--dry-run` 预览、`--yes` / `-y` 跳过普通确认 |
| `model-build ct list` | 可用 `--name`、`--type batch\|streaming`、`--creator`、`--updater` 筛选。`--page` 默认 1，`--page-size` 默认 10，可设为 1 至 100 |
| `model-build ct exec list` | 持续训练 ID 与完整名称二选一。`--status` 可重复指定，支持 `INIT`、`RUNNING`、`WAIT`、`COMPLETED`、`FAILED`、`CANCELED`，默认查询全部状态。`--page` 从 1 开始，默认 1。`--page-size` 默认 10，范围 1 至 100 |
| `model-build ct exec list` 排序 | `--sort-field` 支持 `startPeriod`（开始周期）、`endPeriod`（结束周期）、`createTime`（开始时间）、`statusTime`（结束时间）。`--sort-order` 支持 `asc`（升序）、`desc`（降序）。默认沿用平台排序 |
| `model-build ct exec detail` | 必填执行记录 ID，取自执行列表的 JobId 列。默认保存并打开 HTML 报告。`--output-dir DIR` 指定本地目录，`--mermaid` 输出流程图，`--agent` 输出结构化数据，三项互斥 |
| `model-build ct exec detail latest` | `EXPERIMENT_ID` 与 `--name NAME` 二选一。默认生成 HTML。`--output-dir DIR` 指定报告目录，`--mermaid` 输出 Markdown 流程图，`--agent` 输出结构化链路和模型输出。三项互斥。重名时返回候选 |
| `model-build ct exec logs show` | 必填执行记录 ID 和节点作业 ID。`--page` 从 1 开始，默认最后一页。`--page-size` 默认 5000，范围 1 至 5000 行。`-o` 支持 text（默认）、json，与 `--agent` 互斥 |
| 列表与克隆命令 | `--output` / `-o` 选择表格或 JSON。`--agent` 输出紧凑 JSON，与 `-o` 二选一 |

Go CLI 的离线实验列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 10.3 说明

模型构建仅支持 WiseRec。使用 `ml model-build exp` 管理离线实验，使用 `ml model-build ct` 查询持续训练。离线实验列表和 Trial 列表的表格底部显示页码、每页条数和总条数。总数缺失或与本页数据矛盾时，只显示页码和本页条数。全租户结果按所属业务编码区分，JSON 记录也保留该字段。总数不可用时，`--agent` 省略 `total`，`-o json` 的 `count` 和 `total` 均为 `null`。

`ml model-build exp list` 查询当前业务的离线实验。实验名称后依次显示「是否已转持续训练」「trial数量」和「模型身份」。已转持续训练显示绿色「是」，未转显示「否」，空值显示 `-`。`--agent` 和 `-o json` 中的状态保留接口布尔值。

登录 WiseRec 并选定业务后，从离线实验列表复制 `projectId`，用 `ml model-build exp trial list PROJECT_ID` 查询当前业务的 Trial。表格在 Trial 名称后显示「是否已转持续训练」和「持续训练名称」，随后显示类型、创建者、修改者、创建时间、更新时间、当前周期、状态和描述。时间按北京时间展示，当前周期保留原值。

持续训练名称非空时显示「是」及名称，可用 `ml model-build ct list --name TRAIN_NAME` 查询并核对完整名称。名称为空或缺失时显示「否」和 `-`。`-o json` 和 `--agent` 保留类型码、状态码和布尔字段 `hasContinuousTraining`，关联名称字段为 `associateContinuousTrainName`。

从 Trial 列表首列「Trial ID（experimentId）」复制 ID 查询执行记录，无需转为持续训练。执行列表和最新详情只接受 Trial ID，不支持按名称查询。列表显示 JobId、状态、周期、触发方式、调度策略和北京时间。JobId 列最少占 36 格，按当页最长 ID 扩宽，方便完整复制。`-o json` 返回完整响应，`--agent` 保留状态码和毫秒时间戳。

用 JobId（`experimentJobId`）查看指定执行的链路、耗时和模型输出。`latest` 需要 Trial 执行列表和详情权限，按开始周期降序从执行中、执行完成、执行失败和执行取消的记录中取第一条。查看节点日志还需要训练任务日志权限，按下文的节点日志规则从同一次执行详情中复制节点作业 ID（`nodes[i].jobId`）。

克隆会创建新实验，不复制 trial；默认先预览并询问确认。仅想核对创建内容时使用 `--dry-run`。

持续训练命令仅支持 WiseRec，需先登录并选择业务。

`ml model-build ct list` 查询当前业务的持续训练。首列「持续训练ID（experimentId）」可用于查询执行记录。表格用北京时间展示创建和更新时间，支持颜色的终端以绿色显示调度启动、黄色显示调度停止。流量类型显示为「实验流量」或「主流量」，空值显示 `-`。`--agent` 提供字段映射，保留类型代码和接口返回的布尔值。接口总数与当页记录矛盾时，表格只显示当页条数，Agent 输出省略 `total`。`-o json` 返回完整接口响应。

使用 `--name` 查询持续训练执行列表或最新详情时，CLI 需要通过 `ml model-build ct list` 定位 ID。直接传入持续训练 ID 时无需这一步。

`ml model-build ct exec list` 用持续训练 ID 或完整名称查询执行记录。表格依次显示 JobId、执行状态、开始周期、结束周期、触发方式、周期类型、周期间隔、调度策略、开始时间和结束时间。JobId 列最少占 36 格，按当页最长 ID 扩宽，方便完整复制。周期保留原值，时间按北京时间显示。执行状态用颜色区分。`--agent` 保留枚举原码、毫秒时间戳和持续训练 ID，通过 `fields` 解释枚举。`-o json` 返回完整响应。

`ml model-build ct exec detail JOB_ID` 查看指定执行记录的链路和模型输出。`ml model-build ct exec detail latest` 按开始周期降序，从执行中、执行完成、执行失败和执行取消的记录中取第一条。两种详情查询使用相同的报告格式。

HTML 报告在执行链路上方显示执行状态、流水线创建时间、流水线结束时间、执行开始时间、执行结束时间和执行耗时。时间均为北京时间。执行开始时间取所有任务中最早的有效开始时间，执行结束时间取最晚的有效结束时间。耗时为两者之差。结束早于开始时显示 `-`。无法获取执行时间时，相应字段显示 `-`，仍可查看链路。

执行详情的 `--agent` 输出用 `execution.status` 表示整体状态，用 `nodes[i].taskStatus` 表示节点状态。实际执行时间取 `execution.beginTime`、`execution.endTime`（毫秒时间戳）和 `execution.elapsedTime`（毫秒）。无法获取或计算的值为 `null`。执行中的结束时间和耗时仅反映已有数据。`execution.createTime`、`execution.statusTime` 保留流水线创建过程的原始起止时间，不用于计算任务耗时。

查看节点日志需要执行详情和训练任务日志查询权限。在执行详情中点击目标节点，复制「作业 ID」作为 `NODE_JOB_ID`，与同一次执行的 `JOB_ID` 配对。作业 ID 为空时提示「无日志」。日落任务和训练任务可查询，不支持的类型会显示警告。默认按第一个 Pod 统计，先展示总行数、文件大小、页码和起止行，再显示日志正文。`-o json` 返回分页信息和接口响应，`--agent` 返回紧凑的日志统计及内容。

执行列表和最新执行详情均可用完整名称定位持续训练。用 `--name` 时需有持续训练列表查询权限，按完整名称精确匹配。没有匹配时提示「未找到持续训练信息」。多个同名记录会按持续训练列表格式输出候选，此时请改用 ID。Windows 默认将交互式链路报告保存至 `D:\tmp\cli_continuous_jobs`。该目录不可用或在其他系统上运行时，报告保存到当前目录。用 `--output-dir` 可指定绝对或相对目录，缺失的目录会自动创建，指定目录不可用时会报错。命令打印文件路径并用默认浏览器打开。流程图按固定顺序显示有节点的模块，模块按节点列数取宽，同列数的模块等宽，打开时按窗口宽度显示整排模块，节点内的任务名称完整显示，每行最多 40 个字符。节点右上角显示该节点的执行耗时，例如「耗时 2分27秒」。未匹配到有效的起止时间时不显示耗时。普通节点底部显示最新周期和中文任务状态。执行中为蓝色，等待和排队中为黄色，执行完成为绿色，失败和超时为红色。曲线箭头标注依赖周期类型，标签横排显示，并自动避开节点，节点边上的连接点隐藏。指向输出节点的模型连线用紫色显示，连接节点左侧或右侧。Switch 节点用蓝色虚线框显示，主备连线分别标注「主」和「备」。报告打开时默认选中最左侧模块中最上方的节点，并在画布下方显示详情。可缩放、拖动画布并点击其他节点切换详情。有模型输出时，右侧卡片展示模型名称、版本、MEP 模型名、发布状态、服务名称和服务状态，过长的值会自动换行。虚线箭头从输出节点指向对应卡片。点击右侧卡片可在画布下方查看完整信息，点击「输出」节点可查看它关联的所有卡片详情。没有模型输出时仍展示执行链路，无法确认归属的卡片会显示提示。没有执行记录时提示暂无记录。`--agent` 输出执行标识、执行状态与时间、节点、边、模块和 `outputs` 原始输出记录。

使用 `--mermaid` 时，命令直接输出 Markdown，可将结果贴到支持 Mermaid 的客户端查看。图中包含模块、依赖和模型输出，归属未确认的模型输出会注明。普通节点在任务名下方分三行显示任务类型、最新周期和执行状态，每项用方括号包裹。

### 10.4 示例

```bash
ml model-build exp list -A --name EXPERIMENT_NAME -o json
ml model-build exp list --name 训练 --page 1
ml model-build exp list --name EXPERIMENT_NAME --agent
ml model-build exp trial list PROJECT_ID
ml model-build exp trial list PROJECT_ID --page 2 --page-size 20 -o json
ml model-build exp trial list PROJECT_ID --agent
ml model-build exp trial exec list TRIAL_ID --status FAILED --sort-field createTime --sort-order desc
ml model-build exp trial exec detail JOB_ID
ml model-build exp trial exec detail JOB_ID --mermaid
ml model-build exp trial exec detail latest TRIAL_ID --agent
ml model-build exp trial exec logs show JOB_ID NODE_JOB_ID --page-size 500
ml model-build ct list --name TRAIN_NAME
ml model-build exp clone PROJECT_ID --name 训练副本 --dry-run
ml model-build exp clone PROJECT_ID --name NAME --dry-run --agent
ml model-build exp clone PROJECT_ID --name 训练副本
ml model-build ct list
ml model-build ct list --name NAME --type batch --creator USER --agent
ml model-build ct exec list EXPERIMENT_ID --status FAILED --status CANCELED
ml model-build ct exec list --name NAME --sort-field createTime --sort-order desc --page 1 --page-size 20 --agent
ml model-build ct exec detail JOB_ID
ml model-build ct exec detail JOB_ID --mermaid
ml model-build ct exec detail latest EXPERIMENT_ID
ml model-build ct exec detail latest EXPERIMENT_ID --agent
ml model-build ct exec detail latest --name "持续训练名称"
ml model-build ct exec detail latest --name "持续训练名称" --mermaid
ml model-build ct exec detail latest EXPERIMENT_ID --output-dir "./执行报告"

ml model-build ct exec logs show JOB_ID NODE_JOB_ID
ml model-build ct exec logs show JOB_ID NODE_JOB_ID --page 1 --page-size 1000 --agent
```

## 11. 训练任务

### 11.1 命令格式

```text
ml train list [--all-business] [--name NAME] [--exact] [--status STATUS]... [--task-id TASK_ID] [--job-id JOB_ID] [--sort-field FIELD] [--sort-order ascend|descend] [--page PAGE] [--page-size PAGE_SIZE] [-o table|json]
ml train detail TASK_ID [--output table|json]
ml train dependency up TASK_ID [-o table|json]
ml train dependency down TASK_ID [-o table|json]
ml train instance list TASK_ID [--page PAGE] [--page-size PAGE_SIZE] [-o table|json]
ml train history list TASK_ID [--latest-flag true|all] [--status STATUS]... [--sort-field FIELD] [--sort-order ascend|descend] [--page PAGE] [--page-size PAGE_SIZE] [-o table|json]
ml train history detail TASK_ID JOB_ID [-o table|json]
ml train start TASK_ID
ml train config export TASK_ID [--file PATH]
ml train logs download TASK_ID [JOB_ID] [--type log|plog] [--role-job-id ID | --all] [--retry] [--directory DIR] [--wait | --no-wait] [--poll-interval SECONDS] [--wait-timeout SECONDS] [-o table|json]
ml train history logs show JOB_ID [--page PAGE] [--page-size LINES] [-o text|json | --agent]
ml train history logs download TASK_ID JOB_ID [--type log|plog] [--role-job-id ROLE_JOB_ID] [--directory DIR] [-o table|json]
ml train instance logs download TASK_ID JOB_ID [--select SELECTION] [--directory DIR] [-o table|json]
ml train cancel TASK_ID [--yes]
ml train delete TASK_ID [--yes]
ml train clone TASK_ID --name NAME [OPTIONS]
ml train config update TASK_ID --customize-config VALUE
```

### 11.2 参数与选项

| 命令 | 主要参数与选项 |
| --- | --- |
| `list` | 可按 `--name`、训练任务 ID `--task-id`、执行实例作业 ID `--job-id` 筛选，省略对应选项时不限制。`--page` 默认 1，`--page-size` 默认 10，可设为 1 至 200。可选 `--output` / `-o` |
| `list --status` | 可重复指定 `WAIT_FOR_QUOTA_QUEUE`（等待配额中）、`QUEUE`（排队中）、`INIT`（初始状态）或 `RUNNING`（执行中）。省略时查询全部状态 |
| `list --sort-field`、`--sort-order` | 排序字段可选 `taskName`（任务名称）、`updateUser`（修改者）、`updateTime`（更新时间）、`latestRunTime`（最新执行时间）、`fileSize`（大小）、`createUser`（创建者）。排序方式可选 `ascend`（升序）、`descend`（降序）。省略任一选项时，请求中不发送对应字段，由服务端决定 |
| `detail` | 必填 `TASK_ID`；可选 `--output` / `-o` |
| `dependency up`、`dependency down` | 必填训练任务 ID `TASK_ID`。可选 `--output` / `-o` 或 `--agent`。固定查询第 1 页，每页 1000 条 |
| `instance list`、`history list` | 必填 `TASK_ID`；`--page` 默认 1，`--page-size` 默认 10，可设为 1 至 200；可选 `--output` / `-o` |
| `history list` | `--latest-flag true` 仅查看最新实例（默认），`--latest-flag all` 同时查看历史实例；`--status` 可重复指定 `COMPLETED`（执行完成）、`FAILED`（执行失败）、`TIMEOUT`（超时）、`CANCELED`（取消），不传则查全部状态；`--sort-field` 支持 `fileSize`（大小）、`checkTime`（检查时间）、`statusTime`（结束时间），以及非周期任务的 `createTime`（开始时间，默认）或周期任务的 `periodDate`（周期日期，默认）；`--sort-order` 支持 `ascend` / `descend`（默认 `descend`） |
| `history detail` | 必填 `TASK_ID`、`JOB_ID`；可选 `--output` / `-o` |
| `start` | 必填 `TASK_ID`；执行后显示作业 ID |
| `config export` | 必填 `TASK_ID`；可选 `--file PATH` 指定保存位置 |
| `logs download` | 默认下载普通日志到当前目录。`--type plog` 仅用于历史作业；`--role-job-id` 可重复，与 `--all` 互斥。历史日志只查一轮。执行实例默认每 30 秒复查仍在归档的角色，到第 120 秒做最后一次检查，含首次最多 5 轮。用 `--poll-interval` 和 `--wait-timeout` 调整；`--no-wait` 或等待上限 0 只查一轮。`--retry` 需显式指定原作业 ID，覆盖整个执行实例作业 |
| `history logs show` | 必填执行记录的作业 ID `JOB_ID`。`--page` 从 1 开始，省略时查看最后一页。`--page-size` 每页 1 至 5000 行，默认 5000。`-o` / `--output` 支持 `text`（默认）和 `json`，与 `--agent` 互斥 |
| `history logs download` | 必填 `TASK_ID`、`JOB_ID`；`--type` 默认 `log`，也可选 `plog`；`--role-job-id ROLE_JOB_ID` 仅用于 `jobType=dps-train` 的分布式训练，非交互下载和 JSON 模式必填；可选 `--directory DIR`、`--output` / `-o` |
| `instance logs download` | 必填 `TASK_ID`、`JOB_ID`；可选 `--select SELECTION`、`--directory DIR`、`--output` / `-o` |
| `cancel`、`delete` | 必填 `TASK_ID`；可选 `--yes` / `-y` 跳过普通确认 |
| `clone` | 必填 `TASK_ID`、`--name NAME`；可选 `--customize-config VALUE`、`--yes` / `-y` |
| `config update` | 必填 `TASK_ID`、`--customize-config VALUE`；参数按字符串原样传递 |

Go CLI 的训练任务列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

`ml train list --help` 在各选项的用途下方列出状态和排序的可选值。终端较窄时，可选值会自动换行。

### 11.3 说明

WiseRec 和 MLOps 均可跨租户查询训练任务，表格追加业务编码。

环境的 `platform_type` 支持 `wiserec` 和 `mlops`，未配置时默认 `wiserec`。两种环境均支持本章所有训练命令。先登录并选择业务，再执行训练命令。两种环境均按 `auth.auto_ping` 配置自动保活，也可用 `ml auth ping` 管理。

`dependency up` 查询上游依赖，`dependency down` 查询下游任务。用 `train list` 获取当前业务中的任务 ID。CLI 按该 ID 核对依赖方向，表格显示关系另一端的任务 ID、名称和类型，以及当页匹配条数和接口总数。两个 ID 列单行完整显示，空值显示 `-`。依赖类型按 `0` 至 `3` 依次显示普通依赖、全周期依赖、T-N依赖和 T+N依赖。「是否忽略错误」将 `false` 显示为“不忽略错误”，将 `true` 显示为“忽略错误”。`-o json` 保留完整接口响应。`--agent` 的 `items` 仅包含当页匹配关系，`depTaskId`、`depTaskName`、`depTaskClass` 表示关联任务，`fields` 提供文案映射。

`list` 用 `--name TASK_NAME --exact` 按完整任务名称查询。表格在「业务场景」后显示「状态」，中文和颜色沿用持续训练链路普通节点的显示规则，空值显示 `-`。JSON 保留原始状态码、数值和额外字段，`--agent` 通过 `fields.jobStatus` 提供状态映射。查询成功且总数为 0 时，表格提示“暂无训练任务”，JSON 返回 `count: 0` 和 `items: []`。列表时间按北京时间展示，大小从字节转换为 B、K、M、G。

`detail` 按任务 ID 查询。表格按 1 至 7 编号，依次展示基本信息、数据集、输出引用、组合配置引用、特征集引用、参数和自定义参数。数据集和样本配置引用取自首个样本，输出引用列出输出目录和输出名称。时间按北京时间显示。自定义参数为 JSON 时缩进展示，普通文本按行显示。支持配色的终端以粗体亮青色显示标题，重定向或设置 `NO_COLOR` 时保留纯文本编号。使用 `-o json` 获取完整原始详情。

训练模式显示为单机CPU（`singleNodeCpu`）、单机单卡（`singleNodeSingleGpu`）、单机多卡（`singleNodeMultiGpu`）、多机CPU（`multiNodeMultiCpu`）或多机多卡（`multiNodeMultiGpu`）。未知值原样显示，空值显示 `-`。`--agent` 保留原码，并在 `fields.trainMode` 中提供映射。

用 `ml train list` 获取当前业务的任务 ID。已有完整任务 ID 时，可直接运行 `ml train instance list TASK_ID` 或 `ml train history list TASK_ID`。从执行记录第一列获取作业 ID。执行实例和执行记录按接口返回顺序展示所请求的页，并显示总条数。周期任务默认按 `periodDate` 排序，非周期任务默认按 `createTime` 排序；执行实例默认升序（`ascend`），执行记录默认降序（`descend`）。执行记录支持通过 `--status` 筛选状态，以及通过 `--sort-field` 和 `--sort-order` 调整排序（周期任务用 `periodDate` 替代 `createTime`）。`start` 会立即提交执行并在平台返回作业 ID 时显示该 ID。通过 `history list` 查看执行状态。

`history list` 的状态列将 `FAILED` 显示为红色“执行失败”，`COMPLETED` 显示为绿色“执行完成”，`CANCELED` 显示为黄色“取消”，`TIMEOUT` 显示为黄色“超时”，`LACK_RESOURCE` 显示为黄色“资源不足”。其他状态按原值展示，空值显示 `-`。

WiseRec 和 MLOps 的 `history list` 表格的最后三列依次是“执行时长”“排队时长”和“配额等待时间”。`runningTime` 和 `queueTime` 原值为分钟，例如 `157` 显示为 `2h37min`。`waitTime` 原值为秒，例如 `3631` 显示为 `1h0min31s`。满 24 小时使用 `day`，例如 `1day8h22min` 或 `1day8h22min31s`。前两列的零值显示为 `0min`，配额等待时间的零值显示为 `0s`，缺失值显示 `-`。`-o json` 保留原始字段和值。

`instance list` 表格将 `RUNNING` 显示为黄色“执行中”，将 `QUEUE` 显示为蓝色“排队中”。支持配色的终端显示颜色，重定向或设置 `NO_COLOR` 时输出纯文本。执行实例和执行记录的 `--agent` 均保留状态原码，在 `fields` 提供状态映射。执行记录可返回 `LACK_RESOURCE`，该值不能用作 `--status`。

`instance list` 表格末尾也依次显示“执行时长”“排队时长”和“配额等待时间”。执行时长按开始时间到查询时刻的整分钟数计算，例如 125 分钟显示为 `2h5min`。排队时长和配额等待时间沿用执行记录的换算规则。 Agent 模式保留接口返回的 `runningTime`。运行中的实例缺少该值时，CLI 根据有效的开始时间补算整分钟数。

`cancel` 取消查询到的执行实例；`delete` 软删除任务；`clone` 创建副本；`config update` 更新自定义参数。操作结果不明时先查询状态。

`history detail` 查询指定执行记录，自动翻页查找作业。普通训练展示该记录；分布式训练（`jobType=dps-train`）展示角色列表，依次为角色作业 ID、名称、算法名称、状态、节点数、CPU、GPU、内存、执行节点和开始时间。普通作业和角色的状态均沿用 `history list` 的展示规则。首列角色作业 ID 完整显示，时间按北京时间展示，空值显示 `-`，零值保留。JSON 保留该执行记录及角色的完整原始字段。

优先用 `logs download`。省略作业 ID 时，命令从当前任务跨页选择最新的运行中作业，无执行实例时选择最新历史作业。历史日志只读查询。执行实例首次提交作业归档，成功项直接下载，已下载的角色跳过后续复查。单轮查询仍在归档或服务端尚未返回任何归档记录时，返回 `archiving`。出现归档失败时，由用户确认是否重新下载整个作业，再传 `--retry`；服务端决定是否实际重新归档。保存目录须已存在，同名文件自动编号。结果给出来源、作业 ID 和各文件状态及路径；`succeeded` 表示全部成功，`partial` 表示部分成功，`failed` 表示失败。`not_ready` 表示历史日志暂不可用，`wait_timeout` 表示执行实例等待到期仍在归档，结果中列出对应角色。部分成功、失败及等待到期返回退出码 1。运行中分布式作业的角色表会显示未知归档码的原值；该角色的下载结果仍为 `failed`，并附原因。

`logs download` 查询历史作业时，先展示与 `history list` 相同的作业表，再列出分布式角色。执行实例的角色选择表显示归档状态和原因。交互选择时输入 `q` 正常退出。等待期间显示待下载角色和剩余时间。每次复查开始时打印一行，列出复查次数、已等待秒数和本轮目标。完成后按文件列出大小、路径或失败原因。使用 `--agent` 时表格和进度写入标准错误，标准输出保留单个 JSON 结果。

在 WiseRec 或 MLOps 登录并选择业务后，从 `ml train history list TASK_ID --latest-flag all` 的第一列复制目标作业 ID，用 `ml train history logs show JOB_ID` 在线查看日志。命令只读取一页，不触发归档或下载。若任务详情查询失败，按提示检查错误码和描述。

有多个 Pod 时，以第一个 Pod 的总行数和文件大小计算分页。文本输出先在“日志元数据信息”表格中列出日志总行数、当前日志文件大小、页码（含总页数）、查询起始行和查询结束行，再在“日志内容”下原样显示首条日志正文，保留制表符和换行。例如共 7543 行时，默认显示第 5001 至 7543 行，可用 `--page 1` 查看前 5000 行。总行数为 0 时，页码显示为“0（共 0 页）”，起止行显示为 `-`，正文提示“暂无日志”。`-o json` 返回分页范围、完整统计响应和日志查询响应。`--agent` 返回行数、字节数、页码、总页数、行范围及 `logs` 数组。

`history logs download` 需先登录并选择业务。已有任务 ID 和作业 ID 时可直接下载最新或历史实例的日志。WiseRec 和 MLOps 的普通训练、分布式训练下载普通日志前，均先检查日志是否存在；日志存在时获取下载链接。日志未就绪，或下载链接接口返回需要归档（`failedUploadSwitch=false`）时，按作业提交手动归档。提交成功后立即提示“手动归档中，请稍后再次下载日志！”。稍后重新运行下载命令。批量下载仍处理其他选中角色，同一次命令内每个作业只提交一次归档请求。

分布式训练可从 `history list -o json` 的 `roleJobInfo` 获取角色作业 ID，使用 `--role-job-id` 精确下载。查找历史实例的作业或角色 ID 时，给 `history list` 加 `--latest-flag all`。未指定角色 ID 时，交互终端显示角色选择表，依次为编号、roleJobId、名称、算法名称、状态、节点数、CPU、GPU、内存、执行节点和开始时间。开始时间按北京时间显示为 `YYYY-MM-DD HH:mm:ss`。可输入编号、英文逗号分隔的多个编号、`all` 下载所有可选角色或 `q` 取消。脚本和 JSON 模式必须传 `--role-job-id`。普通训练不接受此参数。角色标识缺失或不属于当前记录时不能下载。分布式记录的 `roleJobInfo` 为 `null` 或空数组时，命令立即退出，提示“该job无分布式角色，无日志可下载”。

普通训练的 JSON 下载摘要包含本地路径、字节数及状态；分布式训练返回逐角色结果和成功、失败数量。批量下载中单个角色失败会继续处理其余角色。状态 `downloaded` 表示下载成功，`not_ready` 表示手动归档中，`failed` 表示失败。批量结果的失败数量包含未就绪条目。全部下载成功返回退出码 0，否则返回非零。表格、选择提示和进度写入标准错误。

历史日志下载按实际执行的步骤连续编号，显示查询记录、选择和校验角色、检查日志、手动归档、获取和校验地址、下载及保存结果。批量下载显示当前条目。出错时显示步骤编号、失败阶段和原因。逐条失败的 JSON 摘要包含 `stage`，可用来区分日志检查（`check_log`）、归档（`archive_log`）、获取地址（`get_download_url`）、校验地址（`validate_download_url`）和下载文件（`download_file`）。阶段与传输提示均写入标准错误。Go 客户端在交互终端更新已接收字节数，服务端提供总字节数时同时显示总量。

使用 `--type plog` 下载 plog。下载前先检查 plog 是否可用。`sysParam` 中的 `plogUploadSuccess` 须为字符串 `"1"`。普通训练检查执行记录自身，分布式训练按角色检查。交互选择时，输入 `all` 会选中所有可用角色，输入不可用角色的编号会提示重新选择。通过 `--role-job-id` 指定的角色或普通训练记录缺少 plog 时，命令报错。plog 直接获取下载地址，进度带步骤编号。两种日志类型均无需提供 `target`。

`instance logs download` 需先登录并选择业务，通过 `instance list` 获取作业 ID。命令先请求归档。若尚无归档记录，稍后重新运行同一命令。归档选择表依次显示编号、任务名称、`jobId`、`roleJobId`、节点名称、状态、失败原因、开始时间、结束时间和是否可以下载。时间按北京时间显示，缺失值显示 `-`。

只有“归档成功”的记录可以下载。“归档中”和“归档失败”的记录均不可下载，可以在表中查看失败原因。未知归档码在表中显示原值，对应记录不可下载。输入编号选择，多份用英文逗号分隔，例如 `1,2,3`。输入 `all` 下载所有归档成功的记录，输入 `q` 取消。传 `--select` 可跳过编号提示，值为本次表格中的编号、英文逗号分隔的多个编号或 `all`。不可下载或无效的编号会报错。选中后获取 OBS 下载地址并保存 ZIP。部分下载失败时继续处理其余选中记录，最终汇总结果并返回失败状态。JSON 输出结果摘要，表格、选择提示和进度写入标准错误。归档文件不保证包含归档时间之后新增的日志。

两种日志下载均使用 `--directory DIR` 指定已存在的目录，不传时保存到当前目录，不再接受 `--file`。普通日志和 plog 均自动以 ZIP 文件名保存。分布式训练的 plog 命名为 `<roleJobId>_plog.zip`，同名文件自动编号。配置导出为 YAML，仍使用 `--file`，父目录须存在。

Go 客户端下载日志 ZIP 时优先使用当前终端的 `HTTPS_PROXY`，其次使用 `ALL_PROXY`，并按 `NO_PROXY` 绕过代理。没有环境代理配置时，Windows 和 macOS 读取系统中手动设置的 HTTPS 代理。仅使用 PAC 自动配置的环境可在当前终端设置 `HTTPS_PROXY` 后重试。若已取到链接但下载失败，按提示检查代理、DNS 或连接超时。

### 11.4 示例

```bash
ml train list -A --name TASK_NAME --exact
ml train list --name TASK_NAME --page 2 --page-size 50
ml train list --task-id TASK_ID
ml train list --job-id JOB_ID
ml train list --status RUNNING --status QUEUE --sort-field updateTime --sort-order descend
ml train detail TASK_ID
ml train detail TASK_ID -o json
ml train instance list TASK_ID --page 2 --page-size 20
ml train dependency up TASK_ID
ml train dependency down TASK_ID --agent
ml train history list TASK_ID --page 2 --page-size 20
ml train history list TASK_ID --latest-flag all -o json
ml train history list TASK_ID --sort-field fileSize --sort-order ascend --status COMPLETED --status FAILED --status TIMEOUT --status CANCELED
ml train history detail TASK_ID JOB_ID
ml train history detail TASK_ID JOB_ID -o json
ml train start TASK_ID
ml train config export TASK_ID --file ./task.yaml
ml train logs download TASK_ID --directory ./logs --agent
ml train logs download TASK_ID JOB_ID --all --no-wait --directory ./logs --agent
# 仅在用户确认重新下载该执行实例作业的全部日志后执行
ml train logs download TASK_ID JOB_ID --retry --directory ./logs --agent
ml train history logs show JOB_ID
ml train history logs show JOB_ID --page 1
ml train history logs show JOB_ID --page 2 --page-size 1000 --agent
ml train history logs download TASK_ID JOB_ID --directory ./logs
ml train history logs download TASK_ID JOB_ID --role-job-id ROLE_JOB_ID --directory ./logs
ml train history logs download TASK_ID JOB_ID --type plog --directory ./logs
ml train history logs download TASK_ID JOB_ID --type plog --role-job-id ROLE_JOB_ID --directory ./logs
ml train instance logs download TASK_ID JOB_ID --directory ./logs
ml train instance logs download TASK_ID JOB_ID --select 1 --directory ./logs
ml train instance logs download TASK_ID JOB_ID --select "1,3" --directory ./logs
ml train instance logs download TASK_ID JOB_ID --select all --directory ./logs
ml train cancel TASK_ID
ml train delete TASK_ID
ml train clone TASK_ID --name 新任务 --customize-config 0096999
ml train config update TASK_ID --customize-config 0096999
```

## 12. 算法仓

### 12.1 命令格式

```text
ml algorithm list [--all-business] [OPTIONS]
ml algorithm download ALGORITHM_ID [--file PATH]
ml algorithm clone SOURCE_ID --name NAME --version VERSION [--yes]
```

### 12.2 参数与选项

| 命令 | 主要参数与选项 |
| --- | --- |
| `list` | `--page`、`--page-size`（1 至 100，默认 10）、`--name`、`--exact`（按名称精确查询，须与 `--name` 一起使用）、`--bucket-name`、`--output` / `-o` |
| `download` | 必填 `ALGORITHM_ID`；可选 `--file PATH` |
| `clone` | 必填 `SOURCE_ID`、`--name NAME`、`--version VERSION`；可选 `--yes` / `-y` |

Go CLI 的算法仓列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 12.3 说明

算法仓查询、下载与克隆仅支持 WiseRec 管理台。先登录并选择业务，再从列表获取算法仓 ID。跨租户查询时表格追加业务编码。

下载保存为 ZIP，同名文件自动编号。`--file` 的父目录须存在。下载地址可能含临时签名，请勿公开分享。

Go 客户端下载算法仓 ZIP 时，代理设置与训练日志下载相同。优先使用 `HTTPS_PROXY`，其次使用 `ALL_PROXY`，并按 `NO_PROXY` 绕过代理。没有环境代理配置时，Windows 和 macOS 读取手动配置的系统 HTTPS 代理。仅用 PAC 的环境可在当前终端设置 `HTTPS_PROXY` 后重试。

克隆默认预览创建内容并询问确认，成功后显示结果及返回的新 ID。`--yes` 仅跳过普通确认，不能跳过环境要求的人工确认。

### 12.4 示例

```bash
ml algorithm list -A --name ALGORITHM_NAME
ml algorithm list --name ALGORITHM_NAME --exact --page 1
ml algorithm download ALGORITHM_ID --file ./mnist.zip
ml algorithm clone SOURCE_ID --name NEW_NAME --version VERSION
```

## 大模型服务列表

### 命令格式

```text
ml lm-service list [OPTIONS]
```

### 参数与选项

| 选项 | 说明 |
| --- | --- |
| `--name NAME`、`--model-name NAME` | 分别指定服务名称和模型名称 |
| `--service-type TYPE` | 服务类型，可选 separate（PD 分离部署）、fusion（融合部署）、individual（多角色部署）、custom（自定义部署）、predict（推荐大模型部署）、predict_separate（推荐大模型分离部署） |
| `--service-version VERSION` | 服务版本 |
| `--infra-type TYPE` | 部署方式，可选 nuwa（云原生）、container（云化） |
| `--inference-type TYPE` | 推理类型，可选 online（在线推理）、offline（离线推理） |
| `--owner OWNER` | 归属者 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，页码从 1 开始，每页 1～200 条 |
| `-o`、`--output` | 默认 table（表格），可选 json（完整记录） |
| `-A`、`--all-business` | 查询当前环境的全部租户，需要超级管理员或超级管理员只读权限 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 显示帮助 |

### 说明

登录目标环境并选择业务后，默认查询当前业务的大模型服务。查询普通服务请用 `ml service list`。可组合筛选，服务类型、部署方式和推理类型也接受对应中文名称。

表格底部的“共 N 条”表示当前查询范围内符合筛选条件的服务总数。`-o json` 和 `--agent` 用 `total` 表示总数，`--agent` 还用 `returnedCount` 表示当页实际返回条数。例如，共 16 条、每页 10 条时，第 2 页的 `total` 为 16，`returnedCount` 为 6。

表格显示服务 ID、业务编码和运行信息。服务和 Pod 状态均显示正常（绿）、异常（红）、未发布（黄）、已卸载（蓝）和不存在（灰）。角色实例数与角色 Pod 数按各自返回顺序以 `/` 分隔，单个角色直接显示数量。创建和修改时间按北京时间显示。

### 示例

```bash
# 查询指定名称和版本的大模型服务
ml lm-service list --name SERVICE_NAME --service-version VERSION

# 按模型、部署方式和推理类型查询
ml lm-service list --model-name MODEL_NAME --infra-type nuwa --inference-type online

# 跨租户查询指定归属者的自定义部署服务
ml lm-service list -A --owner OWNER --service-type custom --agent
```

## 大模型服务概览

### 命令格式

```text
ml lm-service detail [OPTIONS] LMS_ID
```

### 参数与选项

| 参数或选项 | 说明 |
| --- | --- |
| `LMS_ID` | 必填，从 `ml lm-service list` 获取的大模型服务 ID |
| `-o`、`--output` | 默认 table（表格），可选 json（完整详情） |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 显示帮助 |

### 说明

登录目标环境并选择服务所属业务。概览一次展示全部角色配置，每行包含模型名称、模型版本、角色、模型类型、每个 Group 的实例数和每个实例的 Pod 数。同一模型可承担多个角色。实际运行情况请查 Pod 视图。

`--agent` 的 `returnedCount` 表示角色配置条数，`trafficAccessPoint` 表示服务的流量接入角色（如有）。

### 示例

```powershell
# 查看服务关联的模型与角色
ml lm-service detail LMS_ID

# 查看完整服务详情
ml lm-service detail LMS_ID -o json
```

## 大模型服务的模型网关监控

### 命令格式

```text
ml lm-service metrics [OPTIONS] LMS_NAME [LMS_VERSION]
```

### 参数与选项

| 参数与选项 | 说明 |
| --- | --- |
| `LMS_NAME` | 必填，取自 `ml lm-service list` 的服务名称 |
| `LMS_VERSION` | 服务版本，省略时默认 `1.0.0` |
| `--keep-history` | 跳过历史报告清理，仅对 HTML 生效 |
| `-o`、`--output` | 输出格式，可选 `html`（默认）、`table`、`json` |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 查看帮助 |

### 说明

登录并选择服务所属业务后，按服务名称和服务版本查询最近 24 小时的请求总数、成功率、时延等 12 项指标。仅查当前业务。表格和报告按北京时间展示，无数据时只显示提示。JSON 保留原始采样点。

默认保存并打开 HTML 报告。与普通服务共用 `D:\tmp\cli_service_metrics`，目录不可用时改存当前目录并跳过清理。默认目录内 HTML 达到 10 个时，交互终端列出两类历史报告，输入 `y` 和 `DELETE` 两次确认后删除列出的报告。非交互模式会报错，可加 `--keep-history` 保留历史并继续生成。

### 示例

```powershell
# 生成默认服务版本的报告并保留历史
ml lm-service metrics LMS_NAME --keep-history

# 查看指定服务版本的表格或原始数据
ml lm-service metrics LMS_NAME LMS_VERSION -o table
ml lm-service metrics LMS_NAME LMS_VERSION --agent
```

## 大模型服务的 Pod、Group 与部署视图

### 命令格式

```text
ml lm-service pod list [OPTIONS] LMS_ID
ml lm-service group list [OPTIONS] LMS_ID
ml lm-service deployment list [OPTIONS] LMS_ID
```

### 参数与选项

| 参数或选项 | 说明 |
| --- | --- |
| `LMS_ID` | 必填，从 `ml lm-service list` 获取的大模型服务 ID |
| `--show-id` | 仅部署和 Group 视图，在表格首列显示大模型集群 ID 或分组 ID |
| `--lms-cluster-id LMS_CLUSTER_ID` | 仅 Pod 视图，查询指定部署下的 Pod，与 `--lms-group-id` 互斥 |
| `--lms-group-id LMS_GROUP_ID` | 仅 Pod 视图，查询指定分组下的 Pod，与 `--lms-cluster-id` 互斥 |
| `--all-pages` | 仅 Pod 视图，按每页 200 条查询并合并全部结果，不能与 `--page` 或 `--page-size` 同用 |
| `--status STATUS` | 仅 Pod 视图，支持 0（正常）、1（异常）、2（未发布）、3（已卸载）、4（不存在）或对应中文名称，默认全部 |
| `--cluster-name NAME`、`--instance-name NAME`、`--pod-ip IP` | 仅 Pod 视图，分别指定集群名称、实例名称和 Pod IP，IP 可带端口 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，按部署或分组 ID 查 Pod 时默认每页 200 条。页码从 1 开始，每页 1～200 条 |
| `-o`、`--output` | 默认 table（表格），可选 json（完整记录，部署视图含 YAML） |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 显示帮助 |

### 说明

登录目标环境并选择服务所属业务。三个视图只查询当前业务。跨租户查到服务后，先切换到对应业务。页脚和 `total` 表示符合条件的全部 Pod 数、分组数或部署记录数，`--agent` 的 `returnedCount` 为本次实际返回条数。

部署或 Group 列表非空时，分页信息下方会提示查看关联 Pod 的命令。先用 `--show-id` 复制对应 ID，再用该 ID 限定 Pod 查询范围。部署使用大模型集群 ID，请勿填入底层集群 ID。可叠加状态、集群名称、实例名称或 Pod IP 筛选。仅统计数量时用 `--page-size 1 --agent` 读取 `total`。

`--all-pages` 可用于整个服务、指定部署或指定分组。合并结果按原顺序展示，JSON 和 Agent 输出省略页码与每页条数。若查询过程中总数变化、出现重复记录或分页不完整，命令报错且不输出部分结果，请稍后重试。

Group 视图仅适用于非融合部署。表格展示分组名称、大模型集群名称、集群名称、状态及北京时间的创建和更新时间。`Updating` 显示橙色“更新中”，`Ready` 显示绿色“正常”，`Terminating` 显示蓝色“停止中”，`Unknown` 显示灰色“未知”。空值、缺失或未识别的状态也显示灰色“未知”。空列表表示当前页暂无分组记录。用 `-o json` 查看完整记录，`--agent` 保留分组和集群 ID，省略嵌套的 Pod 列表。

Pod 视图显示 Pod 与主机 IP、所属实例、Group、角色、规格、状态和集群。部署视图显示集群、站点、区域、镜像和推理框架。Group 数按正常、现有、预期的顺序显示，实例数配比按返回的角色顺序显示，均用 `/` 分隔。创建与修改时间按北京时间显示。部署列表在创建时间前显示“部署 YAML”列。有配置时显示“可查看”，彩色终端用加粗绿色标出。无配置时显示 `-`。当页有配置时，表格下方会提示一次查看命令。用 `ml lm-service deployment yaml LMS_ID` 查看完整配置。`--agent` 保留 `hasYaml` 布尔值，不返回配置正文。

### 示例

```powershell
# 查询指定集群的异常 Pod
ml lm-service pod list LMS_ID --cluster-name CLUSTER_NAME --status 异常

# 查询指定实例的 Pod
ml lm-service pod list LMS_ID --instance-name INSTANCE_NAME --pod-ip POD_IP

# 复制大模型集群 ID，查看该部署下全部异常 Pod
ml lm-service deployment list LMS_ID --show-id
ml lm-service pod list LMS_ID --lms-cluster-id LMS_CLUSTER_ID --status 异常 --all-pages

# 复制分组 ID，查看该分组下全部 Pod
ml lm-service group list LMS_ID --show-id
ml lm-service pod list LMS_ID --lms-group-id LMS_GROUP_ID --all-pages

# 查询分组总数，读取 total
ml lm-service group list LMS_ID --page-size 1 --agent

# 查看部署记录及大模型集群 ID
ml lm-service deployment list LMS_ID --agent
```

## 大模型服务 Pod 业务日志检索

### 命令格式

```text
ml lm-service pod log-search [OPTIONS] LMS_ID
```

### 参数与选项

| 参数或选项 | 说明 |
| --- | --- |
| `LMS_ID` | 必填，当前业务的大模型服务 ID |
| `--pod POD_NAME`、`--cluster-name CLUSTER_NAME` | 完整 Pod 名称和集群名称，须同时提供或同时省略 |
| `--type TYPE` | 日志类别，支持 run（运行日志，默认）、interface（接口日志）、metrics（指标日志）、engine（引擎日志）、ascend（Ascend 日志）、mslite（MSLite 日志）、alarm（告警日志） |
| `--list` | 仅列出文件，不能同时指定文件名、关键词、行数、检索顺序或上下文选项 |
| `--file LOG_FILE` | 远端日志文件完整名称，省略时从候选中选择 |
| `-k`、`--keyword WORD` | 检索关键词，可重复指定。含空格的关键词用引号包围 |
| `-n`、`--lines N` | 返回日志行数，最小 1，默认 200 |
| `--search-order ORDER` | tail 从末尾向前（默认），head 从开头向后 |
| `--grep-scope SCOPE` | 上下文方向，A 为匹配行后，B 为匹配行前，C 为匹配行前后（默认） |
| `--grep-line N` | 上下文行数，最小 0，默认 0 |
| `--no-input` | 禁止交互，无法唯一确定 Pod 或文件时直接报错 |
| `--agent` | 输出紧凑 JSON，自动禁止交互 |
| `-h`、`--help` | 显示帮助 |

### 说明

登录并选择服务所属业务。用 `ml lm-service pod list LMS_ID` 查看 Pod 名称和所在集群。省略目标时，唯一候选会自动选中，多个候选可输入编号选择。选择 Pod 时用 `n`、`p` 翻页，`q` 退出。

`--list` 显示编号、文件名称、大小和北京时间的修改时间。检索正文时，终端保留日志原始时间戳、换行及缩进，Agent 从 `content` 读取正文。需要查看容器标准输出时使用 `ml lm-service pod log-stdout`。

### 示例

```powershell
# 交互选择 Pod 和日志文件
ml lm-service pod log-search LMS_ID

# 列出指定 Pod 的引擎日志文件
ml lm-service pod log-search LMS_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type engine --list --no-input

# 在该类别的文件中检索两个关键词，附带前后各 5 行
ml lm-service pod log-search LMS_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type engine --file LOG_FILE -k ERROR -k Timeout -n 500 --grep-line 5 --no-input
```

## 大模型服务 Pod 标准输出日志

### 命令格式

```text
ml lm-service pod log-stdout [OPTIONS] LMS_ID
```

### 参数与选项

| 参数或选项 | 说明 |
| --- | --- |
| `LMS_ID` | 必填，当前业务的大模型服务 ID |
| `--pod POD_NAME` | Pod 名称，省略时从该服务的 Pod 列表选择 |
| `-c`、`--container CONTAINER_NAME` | 容器名称，区分大小写，默认 `appcontainer` |
| `--list-containers` | 仅列出可用容器和默认容器标记，与 `-c` 互斥 |
| `--no-input` | 禁止交互选择，无法唯一确定目标时直接报错 |
| `-o`、`--output` | 默认 text（纯文本），可选 json（完整查询结果） |
| `--agent` | 输出紧凑 JSON，禁止交互，与 `-o` 互斥 |
| `-h`、`--help` | 显示帮助 |

### 说明

登录目标环境并选择服务所属业务。用 `ml lm-service pod list LMS_ID` 查看 Pod 名称。省略 `--pod` 时，只有一个 Pod 会自动选中，多个 Pod 可输入编号选择，用 `n`、`p` 翻页，`q` 退出。

省略 `-c` 时优先查询 `appcontainer`。若该容器不存在，只有一个容器时自动选中，多个容器时提示选择。非交互调用遇到多个候选时，用 `--pod` 或 `-c` 指定目标。

文本输出先显示各容器的重启次数和状态，再显示目标容器的日志正文。日志可能含敏感信息，分享前请脱敏。

### 示例

```powershell
# 查询指定 Pod 的标准输出
ml lm-service pod log-stdout LMS_ID --pod POD_NAME

# 查看该 Pod 的可用容器
ml lm-service pod log-stdout LMS_ID --pod POD_NAME --list-containers

# 非交互查询指定容器
ml lm-service pod log-stdout LMS_ID --pod POD_NAME -c CONTAINER_NAME --no-input
```

## 查看与保存大模型服务的部署 YAML

### 命令格式

```text
ml lm-service deployment yaml [OPTIONS] LMS_ID
```

### 参数与选项

| 参数或选项 | 说明 |
| --- | --- |
| `LMS_ID` | 必填，当前业务的大模型服务 ID |
| `--lms-cluster-id ID`、`--lms-cluster-name NAME` | 按大模型集群 ID 或完整名称定位部署，两者互斥 |
| `--file PATH` | 保存到本地 UTF-8 文件，父目录须已存在，已有文件不覆盖 |
| `--no-input` | 禁止交互选择，须能唯一确定部署 |
| `-o`、`--output` | 默认 text（纯文本），可选 json（JSON） |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 显示帮助 |

### 说明

在服务所属业务下运行。单条匹配时直接输出完整 YAML，多条时可在终端选择序号。非交互、JSON 或 Agent 模式下若出现重名，用部署列表 `--agent` 返回的 `lmsClusterId` 指定目标。

使用 `--file` 后只报告保存结果。配置可能包含敏感信息，请妥善保管。

### 示例

```powershell
# 查看部署配置
ml lm-service deployment yaml LMS_ID

# 按完整名称定位
ml lm-service deployment yaml LMS_ID --lms-cluster-name LMS_CLUSTER_NAME

# 保存到本地
ml lm-service deployment yaml LMS_ID --lms-cluster-id LMS_CLUSTER_ID --file FILE_PATH
```

## 13. 服务管理

### 13.1 命令格式

```text
ml service list [--all-business] [OPTIONS]
ml service metrics MODEL_NAME [MODEL_VERSION] [-o html|table|json] [--keep-history]
ml service mock SERVICE_ID [--request-sample-file PATH] [--transmission-tag 0|1] [-o table|json]
ml service host list SERVICE_ID [--status STATUS] [--cluster-name CLUSTER_NAME] [--pod-ip IP] [--page N] [--page-size N] [-o table|json]
ml service host mock SERVICE_ID --pod-ip POD_IP [--request-sample-file PATH] [--transmission-tag 0|1] [-o table|json]
ml service host pod-event [SERVICE_ID] [--pod POD_NAME] [--cluster-name CLUSTER_NAME] [--no-input] [-o table|json]
ml service host log-stdout [SERVICE_ID] [--pod POD_NAME] [-c|--container CONTAINER_NAME] [--no-input] [-o text|json]
ml service host log-search SERVICE_ID [--pod POD_NAME --cluster-name CLUSTER_NAME] [--type TYPE] [--file FILE_NAME] [-k TEXT] [-n N] [--list] [--no-input]
ml service logs SERVICE_ID [--pod POD_NAME --cluster-name CLUSTER_NAME] [--type TYPE] [--file FILE_NAME] [-k TEXT] [-n N] [--list] [--no-input]
ml service deployment list SERVICE_ID [--page N] [--page-size N] [-o table|json]
ml service deployment block SERVICE_ID --infra-type TYPE [--block-id BLOCK_ID | --cluster-name CLUSTER_NAME] [--page N] [--page-size N] [-o table|json]
ml service deployment yaml SERVICE_ID --infra-type TYPE [--block-id BLOCK_ID | --cluster-name CLUSTER_NAME] [--deploy-id DEPLOY_ID | --workload-name NAME] [--file FILE_PATH] [-o text|json]
ml service deployment env SERVICE_ID [--block-id BLOCK_ID | --cluster-name CLUSTER_NAME] [-o text|json]
ml service deployment hosts SERVICE_ID [--block-id BLOCK_ID | --cluster-name CLUSTER_NAME] [-o text|json]
```

### 13.2 参数与选项

| 命令 | 主要参数与选项 |
| --- | --- |
| `list` | `--page`、`--page-size`（1 至 200，默认 10）。可用 `--name`、`--exact`（按名称精确查询，须与 `--name` 一起使用）、`--model-name`、`--model-version`、`--infra-type` 筛选。可选 `--output` / `-o` |
| `list --infra-type` | 部署方式，支持 `container`（云化）、`algo-container`（算子云化）、`composite-container`（组合服务云化）、`nuwa`（云原生）及对应中文名称。表格按中文展示 |
| `metrics` | 必填模型名称 `MODEL_NAME`，可选模型版本 `MODEL_VERSION`，默认 `1.0.0`。`--output` / `-o` 支持 `html`（默认）、`table`、`json`。`--agent` 以紧凑 JSON 输出完整接口响应。`--keep-history` 仅用于 HTML 输出，达到 10 份时保留历史并继续生成 |
| `mock` | 必填 `SERVICE_ID`；`--transmission-tag` 默认 `0`，表示不调用透传接口，设为 `1` 表示调用透传接口，仅支持这两个整数；`--output` / `-o` 支持 `table`、`json`，默认沿用当前环境输出配置 |
| `mock`、`host mock` | 可选 `--request-sample-file PATH` 读取本地 UTF-8 JSON 文件，兼容 BOM；不传则使用服务文档中的请求样例 |
| `host log-search` / `logs` | 必填 `SERVICE_ID`；可选成对的 `--pod` 与 `--cluster-name`，以及 `--type`、`--file`；`--keyword` / `-k` 可重复，`--lines` / `-n` 默认 200；`--list` 只列文件，`--no-input` 禁止交互；高级选项 `--search-order` 默认 tail、`--grep-scope` 默认 C、`--grep-line` 默认 0。Go 客户端使用 `host log-search`，Python 客户端使用 `logs` |
| `host pod-event` | 仅 Go 客户端；可选 `SERVICE_ID`、`--pod POD_NAME`、`--cluster-name CLUSTER_NAME`、`--no-input`；可选 `--output` / `-o`（`table` 或 `json`） |
| `host log-stdout` | 仅 Go 客户端；可选 `SERVICE_ID`、`--pod POD_NAME`、`-c` / `--container CONTAINER_NAME`（默认 `appcontainer`）、`--no-input`；可选 `--output` / `-o`（`text` 或 `json`，默认 `text`） |
| `host mock` | 必填 `SERVICE_ID` 和 `--pod-ip POD_IP`，按所传值查询主机视图；`--transmission-tag` 默认 `0`，仅支持 `0`、`1`，含义同 `mock`；可选 `--output` / `-o` |
| `host list` | 必填 `SERVICE_ID`。Go CLI 支持 `--page`（从 1 开始，默认 1）和 `--page-size`（1 到 200，默认 10）。`--status` 接受 `0`（正常）、`1`（异常）、`2`（未发布）、`3`（已卸载）、`4`（不存在）或对应中文名称，默认全部。`--cluster-name` 按用户输入的集群名称筛选，默认全部集群。`--pod-ip IP` 按 Pod IP 筛选，传入时必须非空。可选 `--output` / `-o` |
| `deployment list` | 必填 `SERVICE_ID`。表格首列为区域，不展示 Block ID。`--page` 从 1 开始，默认 1。`--page-size` 为 1～200，默认 10。`-o` / `--output` 支持 table、json |
| `deployment block`、`deployment yaml` | 必填 `SERVICE_ID` 和 `--infra-type`，支持 `container`（云化）、`composite-container`（组合服务云化）、`algo-container`（算子云化）、`nuwa`（云原生）及对应中文名称。可选 `--block-id` 或 `--cluster-name` 精确定位，两者互斥。 |
| `deployment block` | `--page` 从 1 开始，默认 1。每页条数 `--page-size` 为 1～200，默认 10。`-o` 支持 table、json |
| `deployment yaml` | 可选 `--deploy-id` 或 `--workload-name` 精确指定部署记录 ID 或工作负载、PredictLite 资源的完整名称，两者互斥。`-o` 支持 text（默认）、json。`--file` 指定本地保存路径 |
| `deployment env`、`deployment hosts` | 必填 `SERVICE_ID`。可按 `--block-id` 或 `--cluster-name` 精确定位，两者互斥。`-o` / `--output` 支持 text（默认）、json |
| `deployment` 下各命令 | `--agent` 返回紧凑 JSON，与 `-o` 互斥。`-h` / `--help` 查看帮助 |

Go CLI 的服务列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 13.3 说明

用 `ml service --help` 在 `Commands` 面板查看子命令，再给具体命令加 `--help` 核对位置参数和选项。也可用 `ml service metrics -h` 查看监控命令帮助。下方示例中的服务 ID 要换成当前业务中实际查询到的 ID。

WiseRec 和 MLOps 均可按名称跨租户查服务。若多个租户存在同名服务，按表格中的业务编码区分。使用 `-A` 时，服务列表末尾增加业务编码列。`--agent` 保留状态原码，例如 `status` 为 `0` 时，`display.status` 为“正常”。

WiseRec 和 MLOps 环境均支持本章全部命令，参数及操作方式相同；连接地址和业务上下文取自当前环境。

`metrics` 需要登录、选定业务，并拥有服务列表和服务监控命令的权限。它按模型名称和版本精确定位服务。匹配多个监控环境时提示错误，监控接口成功返回空数据时提示暂无数据。

优先在 Windows 的 `D:\tmp\cli_service_metrics` 保存单页 HTML，首次运行会尝试创建目录。缺少 D 盘、没有创建权限，或路径被文件、符号链接或目录联接占用时，报告改存到执行命令的当前目录，跳过历史清理。文件名包含模型名、模型版本和北京时间，重名时追加序号。CLI 显示完整路径，并在系统默认浏览器打开报告。报告可离线查看最近 24 小时的全部采样点，12 张图按两列六行排列。悬停查看单点，拖动选择时间范围可同步缩放，时间按北京时间显示。

报告页头显示服务名称、服务版本和查询起止时间，工具栏标注统计粒度。成功率的纵轴可显示小数，其他数值图使用整数刻度。整万数缩写为「万」，例如 240,000 显示为 24 万。每张数值图显示当前可见时间范围内的最大值和最小值，悬停显示单个采样点的原始数值。

默认目录中 HTML 文件达到 10 个时，交互终端会列出本工具生成的普通服务和模型网关历史报告，经 `y` 和输入 `DELETE` 两次确认后全部删除（不会删除非本工具生成的普通 `.html` 文件）；非交互模式直接报错。若想保留全部历史并跳过清理，可加 `--keep-history` 直接生成新报告。

可使用 `-o table` 查看逐点数据。`-o json` 和 `--agent` 均输出完整接口响应，采样点位于 `result.data`，保留原始字段、顺序、时间和数值。空值也按接口原样输出。这三种方式都在终端输出，适用于无需生成本地报告的查询。

云原生服务暂不支持主机视图和部署视图，查询可能返回空记录。无筛选的主机首页为空且总数为 0，或部署首页为空时，表格会提示这项限制。空结果不能证明服务采用云原生部署，也不能证明没有运行实例。可用 `ml service list` 核对部署方式。JSON 和 Agent 输出不附加提示。

先登录并选择业务，从 `list` 获取服务 ID。服务列表默认每页 10 条。`host list` 查询指定页，表格显示页码、每页条数和匹配总数。`-o json` 提供 `pageIndex`、`pageSize`、`total` 和当页 `items`，需要部署 ID 时可查看主机记录中的 `deployId`。表格中的 `podIP` 优先以单行显示完整的 `IP:端口`，便于复制。时间按北京时间显示。

部署视图只查询当前业务。表格展示部署位置、镜像、规格、推理框架、YAML 模板、Block 名称、环境变量和主机映射条数、描述、实例数和北京时间。框架和模板按名称与版本组合显示。实例数按配置数/可用数显示。分页信息显示页码、每页条数和本页返回条数，不提供总数。彩色终端用加粗绿色标出大于零的环境变量和主机映射项数。列表非空时提示查看 Block 详情的命令，使用前将 `TYPE` 替换为实际部署方式。当页存在环境变量或主机映射时才提示相应的查看命令。原始 `-o json` 保留完整部署记录，可能包含敏感配置，请妥善保管。

使用 `deployment block` 展开当前业务的部署详情。部署方式取自服务列表。云化和组合服务云化显示工作负载、组件包、Kubernetes 实例数和实例数。算子云化显示 PredictLite 资源名称和实例数。仅算子云化按所有分片整体计算一个实例。例如，模型有 3 个分片，实例数为 1。两类表格均显示 YAML 是否可查看及北京时间，仅提供本页条数。有配置时，彩色终端用加粗绿色标出“可查看”，分页信息后给出查看命令。橙色 `[提示]` 下方的命令独占一行，方便复制。原始 JSON 可能含完整配置。

使用 `deployment yaml` 查看完整配置。多个 Block 或工作负载匹配时，交互终端可按序号选择，非交互、JSON 和 Agent 模式按候选指定对应 ID。保存时父目录须已存在，已有文件不覆盖。配置可能含凭据，请妥善保管。

使用 `deployment env` 查看环境变量，使用 `deployment hosts` 查看容器内的主机映射。只有一个匹配部署时直接显示，多条时在交互终端输入序号。非交互、JSON 或 Agent 模式下可从候选中选定 Block ID，再加 `--block-id` 查询。文本每行显示一个 `变量名=值` 或 `IP=主机名`，JSON 仅包含目标部署标识、条数和所选配置。分享前请遮蔽凭据。

主机状态、集群名称和 Pod IP 筛选可一起使用。`--status` 传 `全部` 或空字符串时查询所有状态。查询结果最多显示所设置的每页条数。超出末页时列表为空。主机测试命令 `host mock` 也使用所传 `--pod-ip` 查询主机视图。

主机表格的状态列显示正常（绿）、异常（红）、未发布（黄）、已卸载（蓝）和不存在（红）。空值或缺失显示 `-`，未知状态显示原值，两者使用默认颜色。设置 `NO_COLOR=1` 或重定向输出时显示纯文本。`-o json` 保留 `health_status` 原值。`--agent` 保留非空状态代码并省略空值，`fields.health_status` 给出代码对应的中文名称。

`ml service mock SERVICE_ID` 自动查询服务名称、服务版本、所属租户，默认查询服务文档并使用其中的 JSON 请求样例执行一次测试。指定 `--request-sample-file PATH` 时使用自定义报文，不查询服务文档；因此只有使用默认样例时，服务才须已有有效请求样例。表格按主机展示主机名称、机器规格、站点、结果码、结果报文和耗时(ms)，结果报文解析为带缩进的 JSON，长内容完整换行显示。耗时使用平台返回值。

Go 客户端的 `mock` 和 `host mock` 支持文档样例中的 JSON 文本、对象和数组。JSON 文本可带 UTF-8 BOM。两种客户端在文档输入报文为空时均提示「[错误] 服务文档输入报文为空，请在该服务中补充相关信息后再次调用！」。

两个测试命令都可使用 `--request-sample-file PATH` 读取本地 UTF-8 JSON 文件，兼容 BOM，保留中文、空白和换行，不修改源文件。非法 JSON 在平台请求前提示“样例报文不是标准的JSON格式，请检查！”，文件不存在、不可读或编码错误时同样停止。文件路径含空格时加引号，报文正文直接写入文件，无需在命令行中转义 JSON。

`mock -o json` 保留接口其他字段，将 `result.nodeList` 中各节点的 `mockResponse` 转为 JSON 值，并以 `mockResponseRaw` 保留原始字符串。无效报文保留原文并提示错误，其他节点继续展示。节点结果码（`retCode`）为非零整数时，仍展示结果并在标准错误输出“[警告] 主机名称：服务响应码异常”。仅有此警告时退出码为 0，请查看报文确认业务结果。未返回节点、结果码缺失或不是整数、报文无效时退出码为 1。接口失败或必要信息缺失时停止；认证失败、超时或断连不自动重发测试，执行结果可能未知。结果写入标准输出，诊断写入标准错误。

`ml service host mock` 先按 `--pod-ip` 查询主机视图，再使用默认文档样例或 `--request-sample-file` 指定的报文测试查到的主机。请求中的 `hostId` 取自该记录的 `nodeId`，`hostAddress` 原样取自 `nodeHost`，不手填主机ID，也不拼接端口。查无主机时提示“目前主机不存在，请检查！”，停止后续调用；匹配多台、查询失败或必要字段缺失时同样停止。表格按每个返回节点分别使用“字段 / 值”两列展示，行顺序为主机名称、机器规格、站点、结果码、结果报文、耗时(ms)。JSON 输出结构、警告和退出码规则同 `ml service mock`。

推荐使用 `ml service host log-search SERVICE_ID`（Go 客户端；Python 客户端为 `ml service logs SERVICE_ID`）。主机以表格展示编号、集群、Pod 名称、Pod IP、主机 IP、状态、创建时间和更新时间，状态颜色与 `host list` 一致，时间按北京时间显示；每页 10 条，先显示第一页，输入 n/p 按需翻页，输入 q 退出；选中后立即继续，不扫描剩余页。整个服务仅一台主机或仅一个文件时自动选择；类别无默认值，交互时以“编号、日志类别”表格展示，在“请选择日志类别”提示后输入编号，也可通过 `--type` 指定。文件选择与 `--list` 使用相同的表头，展示编号、文件名称、大小和修改时间。交互时文件表格只显示一次，输入编号后继续。Go CLI 的 `--type` 按主机类型选择，文件列表和正文使用相同类别。

| 主机类型 | 支持的 `--type` |
| --- | --- |
| `algo` | `run`、`interface`、`interface_manager`、`gc`、`metrics` |
| `infer-python` | `run`、`interface`、`metrics`、`engine`、`ascend`、`mslite`、`alarm` |
| `rtc` | `rtc`、`run`、`interface`、`dcs`、`metrics`、`gc`、`interface_manager`、`interface_extend`、`engine`、`monitor`、`catalina`、`dmq` |

指定 `--pod` 时必须同时提供 `--cluster-name`。Go CLI 分页查找当前服务下 Pod 名称和集群均匹配的实例，根据该实例的类型查询日志。

非交互环境或指定 `--no-input` 时，选择不唯一会报错并提示补充参数；不默认选择第一台主机。未知主机类型、无匹配主机或文件会报错，文件列表为空时提示暂无日志文件。`--list` 不可与 `--file`、关键词、行数及正文检索选项混用，显式传入默认值也视为冲突；冲突时在请求平台前报错。默认读取末尾 200 行，不持续刷新；日志正文写入标准输出，选择提示和上下文写入标准错误，可将正文重定向保存。

Go 客户端新增 `ml service host pod-event` 与 `ml service host log-stdout`，支持双模式主机寻址：仅传 `SERVICE_ID` 时自动选择唯一主机或在终端交互分页选择；已从 `ml service host list SERVICE_ID` 获取 Pod 信息时，可直接传 `--pod`（`pod-event` 同时传 `--cluster-name`）免 `SERVICE_ID` 查询；`pod-event` 也可传 `SERVICE_ID --pod POD_NAME` 自动补全集群名称。

`ml service host pod-event` 以表格展示 `类型`、`事件原因`、`消息`、`最后更新时间`（北京时间 `YYYY-MM-DD HH:mm:ss`）与 `次数`，事件列表为空时提示 `暂无 Pod 事件`，传 `-o json` 输出完整接口结果。

`ml service host log-stdout` 默认查询 `appcontainer`，容器集合以接口返回的 `result.containerStates` 为准，不限制固定个数。若 `-c` / `--container` 指定的容器类型不在该 Pod 实际容器列表中，则提示“该容器没有<容器类型>类型日志，请确认容器类型是否正确！”并终止。文本模式先逐行展示全部容器状态（`容器名称：<name>，重启次数：<restartCount>，状态：<state>`），容器状态区块编号为 `1. 容器状态`，日志正文在 `2. 详细日志` 下按换行展开；传 `-o json` 输出完整接口结果。


### 13.4 示例

```bash
ml service --help
ml service host mock --help
ml service list --agent
ml service list --infra-type nuwa
ml service list -A --name SERVICE_NAME
ml service list --name demo --model-name model --model-version MODEL_VERSION
ml service list --page 2 --page-size 20 -o json
ml service metrics MODEL_NAME
ml service metrics MODEL_NAME MODEL_VERSION --keep-history
ml service metrics MODEL_NAME MODEL_VERSION -o table
ml service metrics MODEL_NAME MODEL_VERSION -o json
ml service metrics MODEL_NAME MODEL_VERSION --agent
ml service mock SERVICE_ID
ml service mock SERVICE_ID --transmission-tag 1
ml service mock SERVICE_ID --request-sample-file './sample.json'
ml service mock SERVICE_ID -o json > service-mock-result.json
ml service host list SERVICE_ID
ml service host list SERVICE_ID --page 2 --page-size 50
ml service host list SERVICE_ID --status 正常 --cluster-name CLUSTER_NAME --page 2
ml service host list SERVICE_ID --pod-ip POD_IP -o json
ml service host mock SERVICE_ID --pod-ip POD_IP
ml service host mock SERVICE_ID --pod-ip POD_IP --request-sample-file './sample.json'
ml service host mock SERVICE_ID --pod-ip POD_IP --transmission-tag 1 -o json
ml service host mock SERVICE_ID --pod-ip "IPv6"
ml service host pod-event SERVICE_ID
ml service host pod-event --pod POD_NAME --cluster-name CLUSTER_NAME
ml service host pod-event SERVICE_ID --pod POD_NAME -o json
ml service host log-stdout SERVICE_ID
ml service host log-stdout --pod POD_NAME
ml service host log-stdout --pod POD_NAME -c filebeat -o json
ml service host log-search SERVICE_ID
ml service host log-search SERVICE_ID -k error -n 500
ml service host log-search SERVICE_ID --list
ml service host log-search SERVICE_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type interface --file FILE_NAME --no-input
ml service host log-search SERVICE_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type interface_manager --list --no-input
# 查看首页或指定页的部署信息
ml service deployment list SERVICE_ID
ml service deployment list SERVICE_ID --page 2 --page-size 20

# 按集群展开 Block 详情
ml service deployment block SERVICE_ID --infra-type container --cluster-name CLUSTER_NAME

# 查看算子云化的 PredictLite 资源
ml service deployment block SERVICE_ID --infra-type algo-container --block-id BLOCK_ID

# 查看指定工作负载的部署 YAML
ml service deployment yaml SERVICE_ID --infra-type container --block-id BLOCK_ID --workload-name WORKLOAD_NAME

# 保存指定部署记录的 YAML 到本地
ml service deployment yaml SERVICE_ID --infra-type composite-container --block-id BLOCK_ID --deploy-id DEPLOY_ID --file FILE_PATH

# 查看指定部署的环境变量
ml service deployment env SERVICE_ID --block-id BLOCK_ID

# 查看指定集群的主机映射
ml service deployment hosts SERVICE_ID --cluster-name CLUSTER_NAME
```

## 14. 数据集

### 14.1 命令格式

```text
ml dataset list [--all-business] [OPTIONS]
ml dataset detail DATASET_ID [-o table|json]
ml dataset related task DATASET_ID [--page N] [--page-size N] [-o table|json | --agent]
ml dataset related data-task DATASET_ID [--page N] [--page-size N] [-o table|json | --agent]
ml dataset files list DATASET_ID [--dir REMOTE_DIR] [-o table|json]
ml dataset files upload DATASET_ID LOCAL_FILE [--dir REMOTE_DIR] [--timeout SECONDS] [-o table|json]
```

### 14.2 参数与选项

| 命令 | 主要参数与选项 |
| --- | --- |
| `list` | `--page`、`--page-size`（1 至 200，默认 10）。可用 `--name`、`--exact`（按名称精确查询，须与 `--name` 一起使用）、`--create-user`、`--update-user`、`--bucket-name` 筛选。可选 `--output` / `-o` |
| `detail` | 必填 `DATASET_ID`；可选 `--output` / `-o` |
| `related task`、`related data-task` | 必填 `DATASET_ID`。可选 `--page`（从 1 开始，默认 1）、`--page-size`（1 至 200，默认 10）。`--output` / `-o` 默认 `table`，可选 `json`，与 `--agent` 互斥 |
| `files list` | 必填 `DATASET_ID`；`--dir` 默认 `/`；可选 `--output` / `-o` |
| `files upload` | 必填 `DATASET_ID`、`LOCAL_FILE`；`--dir` 默认 `/`；`--timeout` 默认 1800 秒，限制单次网络操作等待时间；可选 `--output` / `-o` |

Go CLI 的数据集列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 14.3 说明

WiseRec 和 MLOps 均可跨租户查数据集。结果沿用原有租户列。

先登录并选择业务。`list` 默认显示第一页 10 条，`detail` 查看指定数据集。大小自动换算，时间按北京时间显示；JSON 保留平台返回的其他字段。

两条 `related` 命令只查当前业务。跨租户找到数据集后，先切换到所属业务。两个列表都展示任务 ID、任务名称、任务类型、创建者、修改者、任务责任人、描述及分页总数。`related task` 在任务类型后另显示执行状态。`related data-task` 仅转换数据导出、数据导入、SparkJar、PySpark 和 SparkSQL 五种类型。未识别的类型或状态保留原值。

使用 `--agent` 获取紧凑 JSON，`items` 保留原码，`fields` 提供映射，`total` 表示关联记录总数。使用 `-o json` 获取完整接口响应。

`files list` 查看当前目录，在表格上方显示“当前位置：完整路径”。支持颜色的终端中，文件夹整行显示为黄色，文件行保持默认颜色。完整路径列可用于下一次查询，例如 `/event/20240815`。空目录也显示当前位置；提示结果不完整时，不代表已列出所有文件。JSON 输出包含 `currentDir` 和保留原字段的 `response`。

`files upload` 向已有数据集追加单个文件，自动查询数据集名称。仅支持 `.txt`、`.csv`、`.zip`、`.tar`、`.gz`、`.json`，扩展名大小写均可。文件名以英文字母或数字开头，仅可包含英文字母、数字、下划线、连字符和点。本地路径可包含中文，但文件名不可包含中文。当前保守限制为 2,000,000,000 字节。终端显示发送进度；发送完成不等于服务端处理完成。超时或断连后先查询目录核实，不自动重传。同名文件与压缩包处理规则由平台决定，当前不提供覆盖、解压或断点续传选项。普通 JSON 输出保留平台响应。Agent 模式返回 `status: accepted`、数据集 ID 和名称、目标目录及文件名。请求受理后可查询目录确认处理结果。

### 14.4 示例

```bash
ml dataset list -A --name DATASET_NAME
ml dataset list --name dog_cat --create-user l00123456
ml dataset list --bucket-name sfs-turbo-mep-guian2 --page 2 --page-size 20
ml dataset detail DATASET_ID
ml dataset detail DATASET_ID -o json
ml dataset related task DATASET_ID
ml dataset related task DATASET_ID --page 2 --page-size 20 --agent
ml dataset related data-task DATASET_ID --agent
ml dataset related data-task DATASET_ID -o json
ml dataset files list DATASET_ID
ml dataset files list DATASET_ID --dir /event
ml dataset files list DATASET_ID --dir /event/20240815 -o json
ml dataset files upload DATASET_ID ./sample.csv
ml dataset files upload DATASET_ID ./sample.csv --dir /logs --timeout 1800
```

## 15. 特征集

### 15.1 命令格式

```text
ml featureset wide export SET_ID [--lang zh_cn|en_us] [--file PATH] [--output text|json]
ml featureset model export SET_ID [--lang zh_cn|en_us] [--file PATH] [--output text|json]
ml featureset wide list [OPTIONS]
ml featureset model list [OPTIONS]
ml featureset wide config SET_ID
ml featureset model config SET_ID
```

### 15.2 参数与选项

| 命令 | 主要参数与选项 |
| --- | --- |
| `wide list`、`model list` | `--name`、`--page`、`--page-size`（1 至 200，默认 10）、`--output` / `-o` |
| `wide config`、`model config` | 必填 `SET_ID`；直接输出 JSON |
| `wide export`、`model export` | 必填 `SET_ID`；`--lang` 默认 `zh_cn`，可选 `en_us`；`--file PATH` 指定文件路径；`--output` / `-o` 默认 `text`，可选 `json` |

### 15.3 说明

`wide` 查询宽表特征集，`model` 查询模型特征集。列表展示 ID、名称、类型、场景和创建、修改信息；时间按北京时间显示。先从列表取得 `SET_ID`，再查看配置。配置查询固定输出 JSON，使用 `--agent` 时完整配置位于 `data`，不提供 `--output` 选项。

导出前须登录并选择当前环境的业务。`wide export` 与 `model export` 分别用于导出宽表和模型特征集，原样保存服务端 CSV，保留编码、列及字段值。默认保存到当前目录，优先使用响应文件名，缺失时使用 `featuresInSet.csv`。重名时依次尝试 `featuresInSet (1).csv`、`featuresInSet (2).csv`，指定文件名同样自动编号，不覆盖已有文件；目标父目录须已存在。失败时清理临时文件。默认摘要显示最终绝对路径及自动换算的 B、KB、MB、GB 等大小单位，按 1024 换算，最多保留两位小数；JSON 摘要包含 `setId`、`lang`、`file` 和整数 `bytes`。`--lang` 控制服务端导出语言，`--output` 仅控制摘要格式。

普通和 gzip 压缩的 CSV 均可导出，保存时保留 CSV 的 BOM 和换行。接口返回 JSON 错误、登录页或空响应时会提示相应错误。

### 15.4 示例

```bash
ml featureset wide export SET_ID
ml featureset model export SET_ID --lang en_us
ml featureset wide export SET_ID --file ./exports/features.csv -o json
ml featureset wide list --name demo
ml featureset model list --page 2 -o json
ml featureset wide config SET_ID
ml featureset model config SET_ID
```

## 16. Jupyter Notebook 与远程终端

### 16.1 命令格式

```text
ml jupyter doctor [--studio-id ENV_ID]
ml jupyter notebook run SOURCE [OPTIONS]
ml jupyter terminal list [--studio-id ENV_ID]
ml jupyter terminal open [--studio-id ENV_ID]
ml jupyter terminal attach NAME [--studio-id ENV_ID]
ml jupyter terminal close NAME [--studio-id ENV_ID]
```

### 16.2 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `SOURCE` | 要执行的本地 `.ipynb` Notebook 文件 |
| `NAME` | `terminal attach` 与 `terminal close` 使用的终端名称，可从 `ml jupyter terminal list` 获取 |
| `--download DIR` | Notebook 结果保存位置，默认 `results` |
| `--kernel NAME` | 默认使用当前环境的 `jupyter.kernel`，未配置时用 `python3` |
| `--cwd DIR` | 指定远程工作目录 |
| `--timeout SECONDS` | 代码执行时限，默认 600 秒 |
| `--startup-timeout SECONDS` | Kernel 启动等待时限，默认 60 秒 |
| `--output` / `-o` | Notebook 摘要使用 `text` 或 `json` |
| `--studio-id ENV_ID` | 在 Web Studio 模式下临时指定实例，省略时使用当前已选实例 |

### 16.3 说明

WiseRec 和 MLOps 环境均支持本章命令，使用当前环境的 Web Studio 连接与业务选择。

使用前需由管理员开通 Jupyter 能力。`doctor` 检查连接；`notebook run` 在前台执行并保存结果，执行失败时也会尽可能保存已有输出。远程终端需服务端启用，`open` 创建终端，`attach` 连接现有终端，`close` 关闭终端。按 `Ctrl+]` 可断开当前连接而保留远程终端。

### 16.4 示例

```bash
ml jupyter doctor
ml jupyter notebook run analysis.ipynb --download results
ml jupyter terminal list
ml jupyter terminal open
ml jupyter terminal attach NAME
ml jupyter terminal close NAME
```

## 17. Web Studio

### 17.1 命令格式

```text
ml webstudio list [--all-business] [OPTIONS]
ml webstudio login ENV_ID [--refresh]
ml webstudio show
ml webstudio start ENV_ID
ml webstudio stop ENV_ID
```

### 17.2 参数与选项

| 命令 | 主要参数与选项 |
| --- | --- |
| `list` | `--page`、`--page-size`（1 至 100，默认 10）。`--name` 按实例名称模糊查询，`--status`、`--relator`、`--env-id` 分别按状态、关联方和实例 ID 筛选。`--business-id` 须与当前业务一致。`--output` / `-o` 选择 `table` 或 `json`，默认 `table` |
| `login` | 必填实例 ID `ENV_ID`；`--refresh` 显式强制重新建立连接，普通登录同样获取新凭据 |
| `start`、`stop` | 必填实例 ID `ENV_ID` |
| `show` | 无参数 |

Go CLI 的实例列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 17.3 说明

WiseRec 和 MLOps 均支持跨租户查询实例，`-A` 与 `--business-id` 互斥。Go CLI 的 `ml webstudio list -o json` 输出未经脱敏的接口响应，普通查询和全租户查询均适用。响应若包含凭据或访问链接，会原样出现在输出中。

WiseRec 和 MLOps 环境均支持本章命令，实例及连接缓存按环境隔离。

先登录平台并选择业务，再使用 `list` 找到实例。`login` 选择默认实例并建立 Jupyter 连接；`show` 查看当前默认实例。`start` 和 `stop` 改变远程实例状态，并清除当前环境的连接缓存，不会改变默认选择。启动超时或中断时，先用 `list --env-id ENV_ID` 核对状态，再决定是否重试。

执行 Jupyter 命令时，标准错误输出显示目标提示：`目标Web Studio名称：STUDIO_NAME，envId：ENV_ID`，方便核对实例；`--output json` 的标准输出仍为 JSON 结果。

在 Jupyter 命令中使用 `--studio-id ENV_ID` 可临时操作其他实例，并复用该实例的有效连接缓存。连接按配置、环境、账号、业务和实例隔离；平台登录凭据变化后自动重新获取连接。

当前环境的 `jupyter.connection_cache_ttl_seconds` 默认 `3600` 秒（1 小时），可设为 `0` 禁用，最大 `3600` 秒。缓存保存临时 Token 和会话 Cookie，请勿分享用户配置目录中的 `webstudio-connections` 文件。到期后自动重新连接，`ml logout` 清除当前环境缓存，`ml logout --all` 清除全部缓存。每条命令仍按配置执行在线权限检查。

只读请求明确返回 HTTP 401 时最多刷新重试一次；HTTP 403 不自动重试。写操作、已提交的执行以及结果不明确的请求不自动重放。实例重启或连接失效后，可运行 `ml webstudio login ENV_ID --refresh`。

### 17.4 示例

```bash
ml webstudio list -A --status online
ml webstudio list --status online
ml webstudio start ENV_ID
ml webstudio login ENV_ID
ml webstudio show
ml jupyter doctor --studio-id ENV_ID
ml webstudio login ENV_ID --refresh
ml webstudio stop ENV_ID
```

## 18. Jupyter 文件操作

### 18.1 命令格式

```text
ml jupyter files list [PATH] [OPTIONS]
ml jupyter files stat PATH [OPTIONS]
ml jupyter files read PATH [OPTIONS]
ml jupyter files write PATH (--from-file LOCAL | --stdin) [OPTIONS]
ml jupyter files mkdir PATH [OPTIONS]
ml jupyter files upload LOCAL REMOTE [OPTIONS]
ml jupyter files download REMOTE LOCAL [OPTIONS]
ml jupyter files move SOURCE TARGET [OPTIONS]
ml jupyter files copy SOURCE TARGET_DIR [OPTIONS]
ml jupyter files delete PATH [OPTIONS]
```

### 18.2 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `PATH`、`REMOTE`、`SOURCE`、`TARGET` | 远端路径，相对 Jupyter 根目录；`list` 省略 PATH 时查看根目录 |
| `LOCAL` | 本地文件路径；下载目标须含文件名且父目录存在 |
| `TARGET_DIR` | 已有远端目录；复制后的文件名以输出的 path 为准 |
| `--from-file LOCAL` / `--stdin` | 写入 UTF-8 文本，二选一；stdin 从标准输入读取至 EOF |
| `--overwrite` | write、upload、download 允许覆盖已有文件，默认不覆盖 |
| `--start-line N` / `--end-line N` | `read` 的行范围，包含首尾两行。起始行默认 1，省略结束行时读到文件末尾 |
| `--output text\|json` / `-o` | 默认 text；Agent 使用 json |
| `--studio-id ENV_ID` | 临时指定 Web Studio 实例，默认使用已选实例 |

### 18.3 说明

Jupyter 文件操作可被当前 profile 的 `command_policy.deny` 禁用，使用 `ml tree --all` 查看。禁止 `ml jupyter files` 会覆盖全部文件操作，禁止 `ml jupyter` 会覆盖全部 Jupyter 功能；仅填写某个叶命令时，只禁止该命令。

WiseRec 和 MLOps 环境均支持本章全部命令，参数及操作方式相同；连接地址和业务上下文取自当前环境。

先选择环境、登录并选择业务。Web Studio 模式下执行 `ml webstudio login ENV_ID`；直连模式使用管理员提供的 Jupyter 配置。文件操作无需先打开远程终端。

远端路径从 Jupyter 文件浏览器最顶层开始，不是本机目录或服务器 `/`。先用 `files list` 查看根目录，再使用返回的 path；`projects` 仅为示例，不一定存在。路径不得以 `/` 开头或包含 `..`，终端中的 `cd` 不影响文件命令。

`list/stat/read` 分别查看目录、信息和正文。mkdir 的父目录须存在；move 不覆盖目标；delete 立即删除文件或空目录，不再确认。上传、下载、复制与删除不递归处理目录。避免与浏览器同时修改同一文件；行范围读取仍会下载完整文件，不宜用于超大文件。

`write` 仅用于写入获准的源码文本。禁止通过 Base64 等编码方式传输二进制文件或其他未经批准的内容，写入操作纳入审计。发送写入请求前，CLI 会在标准错误流显示合规提示，标准输出仍返回命令结果。

JSON 结果位于 `result`，外层标明服务器、实例和业务。read 的正文在 `result.content`，时间按北京时间显示。成功退出 0，操作失败退出 1，参数错误退出 2。

### 18.4 示例

```bash
ml webstudio list --status online
ml webstudio login ENV_ID
ml jupyter files list --output json
ml jupyter files list projects --output json
ml jupyter files mkdir projects/demo
ml jupyter files write projects/demo/main.py --from-file ./main.py --output json
ml jupyter files stat projects/demo/main.py --output json
ml jupyter files read projects/demo/main.py --start-line 1 --end-line 80
ml jupyter files write projects/demo/main.py --from-file ./main.py --overwrite
ml jupyter files upload ./data.csv projects/demo/data.csv
ml jupyter files download projects/demo/data.csv ./downloaded.csv
ml jupyter files copy projects/demo/main.py projects
ml jupyter files move projects/demo/data.csv projects/demo/input.csv
ml jupyter files delete projects/demo/input.csv
```

## 19. Jupyter 非交互执行

### 19.1 命令格式

```text
ml jupyter exec [OPTIONS] -- PROGRAM [ARGS...]
```

### 19.2 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `PROGRAM [ARGS...]` | 远端程序及参数；放在 `--` 后，不隐式解释 Shell |
| `--cwd PATH` | 已有远端目录，相对 Jupyter 根目录；默认根目录 |
| `--timeout SECONDS` | 程序运行时限，默认 60 秒，最小 0.1 秒 |
| `--startup-timeout SECONDS` | Kernel 就绪等待时限，默认 60 秒，最小 0.1 秒 |
| `--kernel NAME` | Python Kernel 名称，默认使用当前环境的 `jupyter.kernel`，未配置时用 `python3` |
| `--max-output BYTES` | stdout/stderr 各自保留的字节上限，默认 1048576，最大 10485760 |
| `--output text\|json` / `-o` | 默认 text 为缩进 JSON；json 为单行结构化结果 |
| `--studio-id ENV_ID` | 临时指定 Web Studio 实例，默认使用已选实例 |

### 19.3 说明

Agent 模式保留子进程的退出码。通过结果中的 `status` 区分子进程失败（`FAILED`）、超时（`TIMED_OUT`，退出码 124）和中断（`INTERRUPTED`，退出码 130）。

WiseRec 和 MLOps 环境均支持本章全部命令，参数及操作方式相同；连接地址和业务上下文取自当前环境。

连接准备同文件操作。远端须为 Linux/macOS 等 POSIX 系统并提供 Python Kernel，本机可使用 Windows。每次执行使用独立 Kernel，不继承已有 Notebook 变量；程序通过远端 PATH 查找，也可指定程序绝对路径。

不支持交互输入；管道和重定向须显式使用 `sh -c`。执行完成后返回 stdout、stderr 和退出码，超过输出上限会标记 `truncated`。不用于启动后台常驻服务，完成或超时时会清理同组子进程，主动脱离进程组的进程不保证清理。

普通 JSON 在 `result` 中提供执行 ID、状态、原始退出码和输出，Agent 模式直接在顶层提供这些字段。断线或 Ctrl+C 后先检查远端状态，不自动重跑；`cleanup_errors` 非空时按 kernel_id 检查遗留资源。

| 状态 | CLI 退出码 | 含义 |
| --- | --- | --- |
| `SUCCEEDED` | 0 | 执行成功 |
| `FAILED` | Agent 模式透传 1–255，普通模式透传 1–123。其余为 1 | 执行或启动失败 |
| `TIMED_OUT` | 124 | 远端确认超时并终止进程组 |
| `LOST` | 2 | 连接中断或结果不完整，远端状态未知 |
| `INTERRUPTED` | 130 | 本地中断，远端不一定已停止 |

### 19.4 示例

```bash
ml jupyter exec --cwd projects/demo --output json -- python main.py
ml jupyter exec --cwd projects/demo --timeout 120 --output json -- python -m pytest -q
ml jupyter exec --cwd projects/demo --output json -- sh -c 'pwd && ls -la'
```


## 模型发布列表

### 命令格式

```bash
ml model-publish list [--name NAME]... [--exact] [--updater USER] [--page PAGE] [--page-size SIZE] [-o table|json] [-A] [--agent]
```

### 参数与选项

| 参数 | 说明 |
|---|---|
| `--name NAME` | 输出名称，单个默认模糊匹配，重复指定多个名称自动精确查询。单项不能为空或含英文逗号、换行 |
| `--exact` | 按完整输出名称精确查询，须与 `--name` 一起使用 |
| `--updater USER` | 修改者 |
| `--page PAGE`、`--page-size SIZE` | 页码从 1 开始，默认第 1 页，每页默认 10 条，范围 1 至 200 |
| `--output` / `-o` | 默认 table 表格，json 返回完整响应 |
| `--all-business` / `-A` | 查询当前环境全部租户，需超级管理员或超级管理员只读权限 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |

### 说明

在 WiseRec 或 MLOps 登录并选择业务后，查询训练导出的模型文件。表格显示输出 ID、输出名称、业务场景、创建者、修改者、北京时间的更新时间、大小和描述。跨租户查询追加业务编码。使用输出 ID 查询输出版本。模型发布后可在 `ml model list` 中查询。

### 示例

```bash
ml model-publish list --name OUTPUT_NAME
ml model-publish list --name OUTPUT_NAME --exact
ml model-publish list --name OUTPUT_NAME_1 --name OUTPUT_NAME_2
ml model-publish list --updater USER -A
```

## 输出版本列表

### 命令格式

```bash
ml model-publish version list OUTPUT_ID [--page PAGE] [--page-size SIZE] [-o table|json] [--agent]
```

### 参数与选项

| 参数 | 说明 |
|---|---|
| `OUTPUT_ID` | 必填，从 `ml model-publish list` 获取的输出 ID |
| `--page PAGE`、`--page-size SIZE` | 页码从 1 开始，默认第 1 页，每页默认 10 条，范围 1 至 200 |
| `--output` / `-o` | 默认 table 表格，json 返回完整响应 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |

### 说明

在 WiseRec 或 MLOps 登录并选择输出所属业务后，分页查看全部状态的输出版本。表格显示输出名称、模型版本、创建时间（北京时间）、导出方式、上传状态、状态、训练模式、大小、来源和存储桶。判断是否发布请查看“状态”列，上传完成仍可能未发布。

- 上传状态包括完成（绿色）、上传中（蓝色）、上传失败（红色）、待处理（橙色）、取消（灰色）。
- 状态包括未发布（黄色）、已发布（绿色）、训练失败（红色）。两列无法识别的状态均显示灰色“未知”。
- 训练模式根据依赖版本判断。无依赖版本时显示全量，有依赖版本时显示增量，缺少该字段时显示 `-`。

### 示例

```bash
ml model-publish version list OUTPUT_ID
ml model-publish version list OUTPUT_ID --page-size 50 -o json
ml model-publish version list OUTPUT_ID --agent
```

## 20. 模型查询

### 20.1 命令格式

```text
ml model list [--all-business] [--page PAGE] [--page-size SIZE] [--name NAME] [--exact] [--type TYPE] [--owner OWNER] [--team-id TEAM_ID] [--output table|json]
ml model detail MODEL_ID [--output table|json]
ml model source MODEL_ID [--train-task] [--output table|json]
ml model trace MODEL_NAME [MODEL_VERSION] [-o table|json]
```

### 20.2 参数与选项

| 命令 | 参数或选项 | 用途 |
| --- | --- | --- |
| `list` | `--page PAGE` | 页码，默认 1，最小 1 |
| `list` | `--page-size SIZE` | 每页条数，范围 1 至 200，默认 10 |
| `list` | `--name NAME` | 模型名称条件，默认空字符串（配合 `--exact` 精确查询） |
| `list` | `--exact` | 按名称精确查询，需配合 `--name` 使用 |
| `list` | `--type TYPE` | 模型类型条件，未指定时不限制 |
| `list` | `--owner OWNER` | 归属者条件，未指定时不限制 |
| `list` | `--team-id TEAM_ID` | 团队条件，默认空字符串 |
| `detail`、`source` | `MODEL_ID` | 必填模型 ID，可从模型列表复制 |
| `source` | `--train-task` | 仅输出关联训练任务信息 |
| `trace` | `MODEL_NAME [MODEL_VERSION]` | 必填模型名称。版本省略或为空时使用 `1.0.0` |
| 模型查询命令 | `--output table\|json` / `-o` | 默认沿用当前环境输出配置。`trace` 的 JSON 输出汇总结果 |

Go CLI 的模型列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 20.3 说明

WiseRec 和 MLOps 均可跨租户查模型。结果沿用原有业务编码列。`--agent` 的 `columns` 也只包含一列业务编码，创建时间和更新时间可直接按北京时间展示。

先选择环境、登录并选择业务。查询使用当前环境的业务编码；四个列表条件可以组合使用，匹配规则由平台决定。每次查询指定的一页，不自动获取全部模型；列表固定查询云侧模型，其他查询条件暂不开放修改。

列表展示模型 ID、名称、模型版本、业务编码、类型、创建时间、更新时间、归属者和团队，并显示分页信息。首列 ID 完整展示；长字段换行，缺失或空值显示 `-`，空列表显示“暂无模型”。带时区的时间转换为北京时间；不含时区的已格式化时间保持原值。

详情按“字段：值”展示算法类型、标签、大小、存储、来源等信息。模型大小取自模型包大小（`pkgSize`），按 1024 进制转换为 B、KB、MB、GB 等单位；KB 及以上保留两位小数，0 显示 `0 B`。JSON 输出保留接口中的原始字节数、时间及扩展字段，便于程序处理。

`source` 按模型 ID 查询输出版本及关联训练任务。表格包括输出名称、模型版本、敏感、业务编码、状态、创建时间、描述、来源和存储桶。敏感值为 1 显示“是”，否则“否”；状态值为 1 显示“已发布”，否则“未发布”。创建时间按北京时间展示。来源标识缺失时停止查询。`-o json` 保留来源接口的完整原始响应。

默认表格先展示「输出版本基本信息」，有训练执行标识时，输出版本和任务基本信息分别编号为 1 和 2。任务信息先显示任务id和任务名称，再显示业务场景、镜像、资源规格、工作节点数、北京时间的执行时间和超时设置。无训练执行标识时只展示输出版本。

指定 `--train-task` 时，根据溯源信息中的训练执行标识查询并单独展示训练任务，依次展示 jobId、任务Id、任务名称、业务编码、任务类型、镜像、资源规格和历史记录数目。训练执行标识缺失或任一步查询失败时停止并报错。此模式的 JSON 输出为训练任务接口完整原始响应，不混入模型详情或溯源结果。

`trace` 按模型名称和版本汇总来源、训练详情及任务上下游依赖。若想看完整训练链路，对模型进行溯源，用此命令。它在当前业务精确定位唯一模型，上下游依赖各查询首页，并按关联训练任务 ID 核对依赖方向。命令需要模型列表、模型来源、训练详情和上下游依赖查询权限。无匹配、多匹配、来源为空或缺少关联任务标识时停止并报错。上下游为空时表格显示“暂无上游依赖”或“暂无下游任务”，JSON 对应的 `items` 为 `[]`。`--agent` 提供精简的汇总结果。

`trace` 的表格按 1 至 4 编号，依次展示模型溯源、训练任务详情、上游依赖和下游任务。训练模式与 `ml train detail` 的显示规则相同，`--agent` 在 `task.fields.trainMode` 中提供映射。二级标题使用 `1.1`、`2.1` 等编号。支持配色的终端以粗体亮青色显示一级标题，以普通亮青色显示二级标题。重定向或设置 `NO_COLOR` 时保留纯文本编号。

### 20.4 示例

```bash
ml model list --agent
ml model list -A --name MODEL_NAME
ml model list
ml model list --page 2 --page-size 20
ml model list --name MODEL_NAME --type MODEL_TYPE
ml model list --owner OWNER --team-id TEAM_ID
ml model list -o json
ml model detail MODEL_ID
ml model detail MODEL_ID -o json
ml model source MODEL_ID
ml model source MODEL_ID -o json
ml model source MODEL_ID --train-task
ml model source MODEL_ID --train-task -o json
ml model trace MODEL_NAME
ml model trace MODEL_NAME MODEL_VERSION -o json
```

## 21. 本地命令历史

### 21.1 命令格式

```text
ml history
ml history list [--limit COUNT] [--search TEXT] [--env ENV_NAME] [--status STATUS] [-o table|json]
ml history clear [--env ENV_NAME] [--before "YYYY-MM-DD HH:mm:ss"] [--yes]
```

### 21.2 参数与选项

| 参数或选项 | 说明 |
| --- | --- |
| `ml history` | 无需参数，交互终端中每页 20 条，非交互时显示最近 20 条 |
| `--limit` | 最多显示条数，范围 1 至 1000；交互浏览默认包含全部匹配记录，非交互或 JSON 默认 20 条 |
| `--search` | 按命令内容包含关键字筛选，不区分大小写 |
| `--env` | 按执行前的环境筛选；清理时仅删除该环境记录，省略时不限环境 |
| `--status` | `success`、`failed` 或 `interrupted` |
| `--before` | 删除严格早于指定北京时间的记录，与环境筛选取交集，省略时不限时间 |
| `--yes` | 跳过清理确认；非交互执行清理时必须提供 |
| `--output` / `-o` | list 支持 table 或 json，默认 table |

### 21.3 说明

`ml history` 和表格模式的 `ml history list` 在输入、输出均连接交互终端时启用翻页，每页 20 条，列表不显示序号。输入 `n` 后按回车查看下一页，`p` 返回上一页，`q` 或 Ctrl+C 退出。首尾页不循环，无效输入可重新输入。浏览使用进入时的固定记录快照，重新执行命令才能看到新记录。空列表直接返回；管道、重定向及 JSON 输出不等待输入。指定 `--limit` 时仅浏览该数量的匹配记录。

历史自动保存到本次配置文件同级的 UTF-8 文本文件 `history.jsonl`，每行一条记录，最多保留最近 1000 条，超过后清理开始时间最早的记录。同目录的 `history.lock` 用于协调多个终端。

命令结束后记录开始时间、耗时、成功或失败状态、退出码、执行前后环境及经过脱敏的命令。正常 Ctrl+C 记录为中断；强制终止进程或断电可能不留记录，不显示执行中命令。时间按北京时间展示，不额外打印时区提示。环境切换记录中的环境列表示执行前环境，详情可查看切换后环境。

查看和清理历史无需登录、联网或有效的平台配置内容。帮助、版本、命令树、历史管理自身及内部后台活动不记录。设置 `ML_HISTORY=0` 关闭自动记录，仍可查询已有记录；环境变量的设置方式依使用的终端而定。

历史中的命令保留普通选项和值，例如 `ml train list --page 2 --page-size 20`。记录写入前隐藏敏感参数和带凭据的链接，不读取文件或标准输入内容，不保存输出及平台响应。Jupyter exec 的任意子进程参数整体隐藏，Go 客户端也隐藏 `--customize-config` 的内容。已保存的 `[REDACTED]` 无法补回原参数，含脱敏或截断标记的命令不可直接完整复用。请勿在普通参数中嵌入敏感内容。本功能不会接管终端方向键，也不自动重新执行历史命令。

clear 先匹配记录再确认，确认期间新完成的记录保留。没有匹配项时显示清理 0 条。末尾损坏或无效的记录会被跳过并提示，下次更新时移除损坏行。目录不可写或文件忙时，自动保存只告警，不改变原命令结果；主动查询或清理失败则报错。

### 21.4 示例

```bash
ml history
ml history list --limit 50
ml history list --search "dataset files" --env ENV_NAME
ml history list --status failed -o json
ml history clear --before "2026-10-01 00:00:00"
ml history clear --env ENV_NAME --yes
ml history clear --yes
ML_HISTORY=0 ml dataset list
```


## 模型网关列表

### 命令格式

```text
ml msg list [OPTIONS]
```

### 参数与选项

| 选项 | 用途 |
| --- | --- |
| `--name GATEWAY_NAME` | 网关名称 |
| `--status STATUS` | 网关状态，支持正常（`0`）和异常（`1`），可传名称或编码 |
| `--business-id BUSINESS_ID` | 指定目标租户的业务编码，不切换登录业务 |
| `-A` / `--all-business` | 显式查询全部租户，与 `--business-id` 互斥 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，页码从 1 开始，每页可选 1 至 200 条 |
| `-o` / `--output`、`--agent` | 表格（`table`）或完整响应（`json`）。`--agent` 输出紧凑 JSON，与 `-o` 互斥 |

### 说明

登录 WiseRec 或 WiseMLOps 后，仅超级管理员和超级管理员（只读）可查询。默认查询当前环境选中的租户。使用 `-A` 查询全部租户，或用 `--business-id` 指定其他租户。

表格按网关列出环境、状态、服务实例数、业务编码、runtime 集群、部署方式及资源使用情况。环境按当前环境配置显示名称。部署方式与普通服务一致，显示为云化、算子云化、组合服务云化或云原生。环境和部署方式未匹配时保留原值。部署和更新时间按北京时间显示。页尾总数为匹配的网关数。

彩色终端中，正常显示绿色，异常显示红色。CPU 和内存使用率以两位小数的百分比显示，低于 60% 为绿色，60% 至 90% 为橙色，高于 90% 为红色。

### 示例

```bash
ml msg list
ml msg list -A --status 异常
ml msg list --business-id BUSINESS_ID --name GATEWAY_NAME
ml msg list --page 2 --page-size 50 --agent
```

## 模型网关主机视图

### 命令格式

```text
ml msg host list [OPTIONS] GATEWAY_ID
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `GATEWAY_ID` | 必填，使用 `ml msg list` 返回的网关 ID |
| `--status STATUS` | 主机状态，支持正常（0）、异常（1）、未发布（2）、已卸载（3）、不存在（4），可传名称或编码 |
| `--cluster-name CLUSTER_NAME` | 集群名称 |
| `--host HOST` | 主机地址，查询多个地址时重复指定 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，页码从 1 开始，每页可选 1 至 200 条 |
| `-o` / `--output` | 表格（`table`）或完整主机响应（`json`） |
| `-A` / `--all-business` | 显式跨租户查询指定网关，与默认范围相同 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |

### 说明

在 WiseRec 或 WiseMLOps 登录并选定业务后，仅超级管理员和超级管理员（只读）可查询。命令只查询指定网关，不切换登录业务。只查某个租户时，先用 `ml msg list --business-id BUSINESS_ID` 确认网关归属。

表格显示集群、Pod 名称、IP 地址、规格、状态、CPU、内存、创建时间和更新时间。地址保留端口，时间按北京时间显示，页尾总数为匹配的主机数。CPU 和内存使用率保留两位小数。彩色终端中，低于 60% 为绿色，60% 至 90% 为橙色，高于 90% 为红色。

### 示例

```bash
ml msg host list GATEWAY_ID
ml msg host list GATEWAY_ID --cluster-name CLUSTER_NAME --status 异常
ml msg host list GATEWAY_ID -A --host HOST_A --host HOST_B --page 2 --page-size 50 --agent
```

## 模型网关主机日志检索

### 命令格式

```text
ml msg host log-search [OPTIONS] GATEWAY_ID
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `GATEWAY_ID` | 必填，使用 `ml msg list` 返回的网关 ID |
| `--pod POD_NAME`、`--cluster-name CLUSTER_NAME` | 同时指定完整 Pod 名称和集群名称，或同时省略以选择主机 |
| `--type TYPE` | 日志类别。支持 `run`（运行）、`interface`（接口）、`gc`（JVM 垃圾回收）、`router`（路由）、`service`（服务）、`switch`（切换）、`stat`（统计）、`access`（访问）。省略时交互选择 |
| `--file FILE_NAME` | 远端日志文件名，省略时从文件清单选择 |
| `-k` / `--keyword TEXT` | 检索关键词，可重复指定 |
| `-n` / `--lines N` | 返回日志行数，默认 200，最小 1 |
| `--search-order ORDER` | `tail` 从末尾向前（默认），`head` 从开头向后 |
| `--grep-scope SCOPE` | 关键词上下文方向，`A` 为后，`B` 为前，`C` 为前后（默认） |
| `--grep-line N` | 上下文行数，默认 0，最小 0 |
| `--list` | 仅列出文件，与文件名、关键词、行数、检索顺序和上下文选项互斥 |
| `--no-input` | 禁止交互，目标不明确时停止 |
| `-A` / `--all-business` | 显式跨租户查询指定网关，与默认范围相同，不切换业务 |
| `--agent` | 输出紧凑 JSON，禁止交互 |
| `-h` / `--help` | 查看帮助 |

### 说明

登录 WiseRec 或 WiseMLOps 并选定业务后，仅超级管理员和超级管理员（只读）可查。可先用 `ml msg host list GATEWAY_ID` 确认 Pod 和集群。交互时依次选择主机、类别和文件。主机每页 10 条，输入编号选择，`n` 下一页，`p` 上一页，`q` 退出。只有一台主机或一个文件时自动选中。

文件清单和日志正文均按主机列表返回的网关所属业务查询。跨租户检索无需切换当前业务。若列表缺少业务编码或各页编码不一致，检索停止。

非交互和 Agent 模式必须传 `--type`。多台主机须同时指定 `--pod` 和 `--cluster-name`。先用 `--list` 查看文件编号、名称、大小和北京时间的修改时间，再用 `--file` 指定完整文件名。文件名只用于选择远端文件。日志正文按原始换行输出，可能含敏感信息，分享前请脱敏。

### 示例

```bash
ml msg host log-search GATEWAY_ID
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type run --list --no-input
ml msg host log-search GATEWAY_ID --pod POD_NAME --cluster-name CLUSTER_NAME --type router --file FILE_NAME -k TRACE_ID --grep-line 3 --agent
```

## 模型网关部署视图与配置

### 命令格式

```text
ml msg deployment list [OPTIONS] GATEWAY_ID
ml msg deployment yaml [OPTIONS] GATEWAY_ID
ml msg deployment env [OPTIONS] GATEWAY_ID
ml msg deployment hosts [OPTIONS] GATEWAY_ID
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `GATEWAY_ID` | 必填，从 `ml msg list` 获取网关 ID |
| `--block-id BLOCK_ID`、`--cluster-name CLUSTER_NAME` | 仅用于配置详情。按完整 Block ID 或完整集群名称匹配，两者互斥 |
| `--file FILE_PATH` | 仅用于 `yaml`。保存到本地新文件，父目录须存在，已有文件不覆盖。省略时显示正文 |
| `-o` / `--output` | 列表支持 `table`（默认）和 `json`，详情支持 `text`（默认）和 `json` |
| `-A` / `--all-business` | 显式跨租户查询指定网关，与默认范围相同，不切换业务 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥。列表仅返回配置摘要 |

### 说明

在 WiseRec 或 WiseMLOps 登录并选定业务后，仅超级管理员和超级管理员（只读）可查询。本节四条按网关 ID 查询的命令都只覆盖第 1 页的前 10 条部署，不支持翻页。首页未找到目标时，无法据此判断其他部署中是否存在该目标。

`list` 首列为 Block ID。区域按当前环境配置显示，镜像由名称和版本组成，规格如 `12C48G`，MSG 框架以 `@` 连接名称与版本。创建和更新时间按北京时间显示。YAML 模板有正文时显示“可查看”，环境变量和主机映射显示项数，缺失值显示 `-`。

`yaml` 显示保留缩进和换行的 YAML，保存后仅报告保存结果。`env` 每行显示一个 `键=值`，`hosts` 每行显示一个 `IP=主机名`。查询实际运行的 Pod 请用 `ml msg host list`。

详情在首页唯一匹配时直接显示，多条匹配时可在交互终端选择。非交互、JSON 和 Agent 模式须唯一定位，建议复制列表首列并传入 `--block-id`。列表的完整 JSON、配置详情和保存的文件可能包含敏感信息，请妥善保管。

### 示例

```bash
ml msg deployment list GATEWAY_ID
ml msg deployment yaml GATEWAY_ID --block-id BLOCK_ID
ml msg deployment yaml GATEWAY_ID --block-id BLOCK_ID --file FILE_PATH
ml msg deployment env GATEWAY_ID --cluster-name CLUSTER_NAME
ml msg deployment hosts GATEWAY_ID --block-id BLOCK_ID
```

## 模型网关 Block 工作负载与部署 YAML

### 命令格式

```text
ml msg deployment block list [OPTIONS] BLOCK_ID
ml msg deployment block yaml [OPTIONS] BLOCK_ID --deploy-id DEPLOY_ID
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `BLOCK_ID` | 必填，从 `ml msg deployment list GATEWAY_ID` 首列复制 Block ID |
| `--page N`、`--page-size N` | 仅用于 `list`。页码从 1 开始，默认第 1 页，每页默认 10 条，可选 1 至 200 条 |
| `--deploy-id DEPLOY_ID` | `yaml` 必填，使用工作负载列表首列的部署 ID |
| `--file FILE_PATH` | 仅用于 `yaml`。保存到本地新文件，父目录须存在，不覆盖已有文件。省略时输出正文 |
| `-o` / `--output` | 列表支持 `table`（默认）和 `json`，YAML 支持 `text`（默认）和 `json` |
| `-A` / `--all-business` | 显式跨租户查询指定 Block，与默认范围相同，不切换业务 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |

### 说明

在 WiseRec 或 WiseMLOps 登录并选定业务后，仅超级管理员和超级管理员（只读）可查。已知 Block ID 时可直接分页查询工作负载。表格按部署列出工作负载名称、实例数、部署 YAML 是否可查看、是否关联过 SLB 及北京时间。总数不可用时只显示页码和本页条数。

`block yaml` 在指定 Block 中逐页查找部署 ID，显示该工作负载的部署 YAML，保留原有换行和缩进。查看 Block 层的 YAML 模板请用 `ml msg deployment yaml GATEWAY_ID --block-id BLOCK_ID`。表格和列表的 Agent 摘要不含正文。完整列表 JSON、YAML 详情及保存的文件可能包含敏感信息，保存成功后只报告结果。

### 示例

```bash
ml msg deployment block list BLOCK_ID --page 2 --page-size 20
ml msg deployment block yaml BLOCK_ID --deploy-id DEPLOY_ID
ml msg deployment block yaml BLOCK_ID --deploy-id DEPLOY_ID --file FILE_PATH
```

## 模型网关部署节点列表

### 命令格式

```text
ml msg deployment node list [OPTIONS] DEPLOY_ID
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `DEPLOY_ID` | 必填，从 `ml msg deployment block list BLOCK_ID` 首列复制部署 ID |
| `--status STATUS` | 节点状态，支持正常（0）、异常（1）、未发布（2）、已卸载（3）、不存在（4），可传名称或编码 |
| `--host HOST` | 主机地址，每个地址单独指定一次 |
| `--page N`、`--page-size N` | 页码从 1 开始，默认第 1 页，每页默认 10 条，可选 1 至 200 条 |
| `-o` / `--output` | 表格（`table`，默认）或完整响应（`json`） |
| `-A` / `--all-business` | 显式跨租户查询指定部署，与默认范围相同，不切换业务 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |

### 说明

在 WiseRec 或 WiseMLOps 登录并选定业务后，仅超级管理员和超级管理员（只读）可查。只返回指定部署的节点。查询整个网关的主机请用 `ml msg host list GATEWAY_ID`，查询静态主机映射请用 `ml msg deployment hosts GATEWAY_ID`。

表格列出 Pod 名称、保留端口的 IP 地址、规格、状态、CPU、内存及北京时间的创建和更新时间。使用率保留两位小数，低于 60% 显示绿色，60% 至 90% 显示橙色，高于 90% 显示红色。页尾总数指匹配的节点数。

### 示例

```bash
ml msg deployment node list DEPLOY_ID
ml msg deployment node list DEPLOY_ID --status 异常 --host HOST_A --host HOST_B
ml msg deployment node list DEPLOY_ID --status 2 --page 2 --page-size 20 --agent
```

## 模型网关部署节点日志检索

### 命令格式

```text
ml msg deployment node log-search [OPTIONS] DEPLOY_ID
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `DEPLOY_ID` | 必填，使用 `ml msg deployment block list BLOCK_ID` 返回的部署 ID |
| `--pod POD_NAME` | 指定部署节点列表中的完整 Pod 名称，省略时可交互选择 |
| `--block-id BLOCK_ID` | 用所属 Block 核对部署并获取集群名称 |
| `--cluster-name CLUSTER_NAME` | 指定部署所属集群，默认从节点或工作负载获取 |
| `--type TYPE` | 日志类别。支持 `run`（运行）、`interface`（接口）、`gc`（JVM 垃圾回收）、`router`（路由）、`service`（服务）、`switch`（切换）、`stat`（统计）、`access`（访问）。省略时交互选择 |
| `--file FILE_NAME` | 远端日志文件名，省略时从文件清单选择 |
| `-k` / `--keyword TEXT` | 检索关键词，可重复指定 |
| `-n` / `--lines N` | 返回日志行数，默认 200，最小 1 |
| `--search-order ORDER` | `tail` 从末尾向前（默认），`head` 从开头向后 |
| `--grep-scope SCOPE` | 关键词上下文方向，`A` 为后，`B` 为前，`C` 为前后（默认） |
| `--grep-line N` | 上下文行数，默认 0，最小 0 |
| `--list` | 仅列出文件，与文件名、关键词、行数、检索顺序和上下文选项互斥 |
| `--no-input` | 禁止交互，目标不明确时停止 |
| `-A` / `--all-business` | 显式跨租户查询指定部署，与默认范围相同，不切换业务 |
| `--agent` | 输出紧凑 JSON，禁止交互 |
| `-h` / `--help` | 查看帮助 |

### 说明

登录 WiseRec 或 WiseMLOps 并选定业务后，仅超级管理员和超级管理员（只读）可查。先用 `ml msg deployment node list DEPLOY_ID` 确认 Pod。节点缺少集群时，命令会尝试用返回的 Block ID 查询工作负载。仍无法确定时，请提供 `--block-id` 或已核实的 `--cluster-name`。归属信息冲突时停止检索。

文件清单和日志正文均按部署节点列表返回的网关所属业务查询。跨租户检索无需切换当前业务。若列表缺少业务编码或各页编码不一致，检索停止。

交互时依次选择节点、类别和文件。每页 10 个节点，输入编号选择，`n` 下一页，`p` 上一页，`q` 退出。只有一个节点或文件时自动选择。非交互和 Agent 模式须指定 `--type`，有多个节点时须指定 `--pod`。

用 `--list` 查看文件编号、名称、大小和北京时间的修改时间，再用 `--file` 指定远端文件名。正文保留原始换行，分享前请脱敏。

### 示例

```bash
ml msg deployment node log-search DEPLOY_ID --block-id BLOCK_ID
ml msg deployment node log-search DEPLOY_ID --block-id BLOCK_ID --pod POD_NAME --type run --list --no-input
ml msg deployment node log-search DEPLOY_ID --block-id BLOCK_ID --pod POD_NAME --type run --file FILE_NAME -k TRACE_ID --grep-line 3 --agent
```

## YAML 模板列表

### 命令格式

```text
ml yaml list [OPTIONS]
```

### 参数与选项

| 选项 | 用途 |
| --- | --- |
| `--run-type TYPE` | 运行环境，支持 `java`、`python` |
| `--region REGION` | 区域名称或编码，用 `ml yaml list --help` 查看当前环境可选值 |
| `--name YAML_NAME`、`--version VERSION` | 分别指定模板名称和模板版本，不支持 `--exact` |
| `--status STATUS` | 可选（1）、优选（2）、禁选（0），可传名称或数字 |
| `--risk-item VALUE` | 是否存在风险项，支持是（1）、否（0） |
| `--business-id BUSINESS_ID` | 指定租户编码，不切换登录业务 |
| `-A` / `--all-business` | 显式查询全部租户，与 `--business-id` 互斥 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，每页可选 1 至 200 条 |
| `-o` / `--output`、`--agent` | 表格（`table`）或完整响应（`json`）。`--agent` 输出紧凑 JSON，与 `-o` 互斥 |

### 说明

仅 WiseMLOps 超级管理员和超级管理员（只读）可用。先登录并选定业务。省略租户条件时查询全部租户。区域未配置时请省略 `--region`。

表格展示模板名称、版本、业务编码、运行环境、区域、状态、描述、两类服务的引用数量、风险项数量及北京时间的创建和更新时间。可选为蓝色，优选为绿色，禁选为红色。黄色表示有风险项，红色“解析异常”表示无法可靠计数，短横线表示未知。分页信息包含总数。

完整响应可能含敏感配置。`--agent` 仅返回摘要、字段映射和分页信息，按需用 `detail` 或 `risk` 查看具体内容。

### 示例

```bash
ml yaml list -A --run-type python --status 优选
ml yaml list --business-id BUSINESS_ID --region REGION --risk-item 是
ml yaml list --name YAML_NAME --version VERSION --agent
```

## YAML 模板正文

### 命令格式

```text
ml yaml detail YAML_NAME [OPTIONS]
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `YAML_NAME`、`--version VERSION` | 必填完整模板名称，模板版本单独指定，可省略 |
| `--business-id BUSINESS_ID`、`-A` / `--all-business` | 指定租户或查询全部租户，二者互斥，默认全部租户 |
| `--region REGION`、`--run-type TYPE` | 区域名称或编码、运行环境（`java` 或 `python`） |
| `--no-input` | 禁止交互选择 |
| `--file FILE_PATH` | 将完整正文保存到本地新文件，父目录须存在，不覆盖已有文件 |
| `-o` / `--output`、`--agent` | 默认 `text`，可选 `json`。`--agent` 输出紧凑 JSON，与 `-o` 互斥 |

### 说明

仅 WiseMLOps 超级管理员和超级管理员（只读）可用。先登录并选定业务。服务部署视图中若名称和版本用 @ 连接，请拆开输入。匹配多条时交互选择。非交互或 JSON 输出时请根据候选补充条件，唯一定位模板。

正文按原缩进和换行显示。保存后仅报告保存结果。模板定义可能与服务实际部署配置不同，后者请用 `ml service deployment yaml` 或 `ml lm-service deployment yaml` 查看。

### 示例

```bash
ml yaml detail YAML_NAME --version VERSION
ml yaml detail YAML_NAME --version VERSION --business-id BUSINESS_ID --file FILE_PATH
```

## YAML 模板风险项

### 命令格式

```text
ml yaml risk YAML_NAME [OPTIONS]
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `YAML_NAME`、`--version VERSION` | 必填完整模板名称，可单独指定模板版本 |
| `--business-id BUSINESS_ID`、`-A` / `--all-business` | 指定租户或查询全部租户，二者互斥，默认全部租户 |
| `--region REGION`、`--run-type TYPE` | 区域名称或编码、运行环境（`java` 或 `python`） |
| `--no-input` | 禁止交互选择 |
| `-o` / `--output`、`--agent` | 默认 `text`，可选 `json`。`--agent` 输出紧凑 JSON，与 `-o` 互斥 |

### 说明

仅 WiseMLOps 超级管理员和超级管理员（只读）可用。先登录并选定业务。匹配多条时交互选择，非交互或 JSON 输出时须补充条件唯一定位。

逐项展示格式化 JSON。空列表表示暂无风险项。数据缺失或解析异常时无法确认风险情况，无法解析的条目保留原文。

### 示例

```bash
ml yaml risk YAML_NAME --version VERSION
ml yaml risk YAML_NAME --business-id BUSINESS_ID --region REGION --agent
```

## 推理资源集群查询

### 命令格式

```text
ml mep-cluster list [OPTIONS]
```

### 参数与选项

| 选项 | 用途 |
| --- | --- |
| `--name NAME` | 集群名称 |
| `--region REGION`、`--env ENV` | 区域、集群环境，接受当前登录环境配置的名称或编码 |
| `--host HOST` | 每次指定一个主机地址，多台主机重复指定 `--host`，按顺序去重，不接受逗号列表 |
| `--provider-type TYPE` | 自有算力（0）或三方算力（1），可传名称或编码 |
| `--page N`、`--page-size N` | 从第 1 页开始，默认每页 10 条，每页可设为 1 至 200 条 |
| `-o`、`--output` | table 表格或 json 完整响应，默认沿用当前环境输出设置 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 查看当前登录环境的可选区域和集群环境 |

### 说明

登录并选定业务后查询。WiseRec 和 MLOps 均提供命令入口，需管理台开放该接口并授予查询权限。仅查询当前业务。`--env` 不切换登录环境。没有配置区域或集群环境时可省略相应筛选项，表格保留原始编码。

表格展示集群名称、环境、类型、四种资源占比、区域、站点、启用状态、算力类型、描述和北京时间，末尾显示分页总数。终端达到 200 列时显示完整的 14 列表格。140 至 199 列时，站点、描述和时间显示在集群名称下方，其余属性集中在一列。少于 140 列时，每个集群单独显示为卡片。长字段自动换行。建议使用等宽字体，并将终端的模糊宽度字符设为单格，确保进度条与表格边框对齐。

CPU、GPU、NPU 和内存均显示已占用量/总量、进度条和百分比。超过 90% 显示红色，超过 80% 至 90% 显示橙色，大于 0 至 80% 显示绿色，0 显示灰色。0/0 表示没有容量，N/A 表示无法计算。

`--agent` 保留集群 ID、资源数值与枚举映射，四项占用率为数值百分比，无有效容量时为 null。

### 示例

```sh
ml mep-cluster list --help
ml mep-cluster list --name CLUSTER_NAME --region REGION --env ENV --provider-type 自有算力
ml mep-cluster list --host HOST_A --host HOST_B --page-size 200 --agent
```

## 集群主机节点查询

### 命令格式

```text
ml mep-cluster node list [OPTIONS] CLUSTER_NAME
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `CLUSTER_NAME` | 必填，取自 `ml mep-cluster list` 的集群名称 |
| `--schedule STATUS` | 可以调度（0、启用）或禁止调度（1、禁止） |
| `--service-name NAME`、`--service-version VERSION` | 普通服务名称和版本，指定版本时须提供名称 |
| `--lm-service-name NAME`、`--lm-service-version VERSION` | 大模型服务名称和版本，指定版本时须提供名称 |
| `--host HOST` | 每次指定一个主机地址，多台主机重复指定 `--host`，按顺序去重，无需手动拼接地址 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，允许 1 至 200 条 |
| `-o`、`--output` | table 表格或 json 完整响应，默认沿用当前环境配置 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 查看帮助 |

### 说明

登录并选定业务后，查询指定集群的节点。普通服务名称与大模型服务名称互斥。表格显示主机地址、CPU、GPU、NPU、内存及 Pod 的已用量/总量和使用率、调度状态及北京时间。启用表示可以调度，禁止表示禁止调度。资源空值按 0 处理，0/0 表示没有容量。Agent 输出保留节点标识，总量为零时使用率为 null。

180 列起显示完整表格，140 至 179 列合并主机信息，更窄时按主机展示卡片。

### 示例

```sh
ml mep-cluster node list CLUSTER_NAME --schedule 可以调度 --host HOST_A --host HOST_B
ml mep-cluster node list CLUSTER_NAME --service-name SERVICE_NAME --service-version SERVICE_VERSION
ml mep-cluster node list CLUSTER_NAME --lm-service-name LMS_NAME --lm-service-version LMS_VERSION --agent
```

## 集群资源分配查询

### 命令格式

```text
ml mep-cluster assign list [OPTIONS] CLUSTER_NAME
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `CLUSTER_NAME` | 必填，取自 `ml mep-cluster list` 的集群名称 |
| `--business-id BUSINESS_ID` | 目标租户编码，省略时查询权限范围内的分配记录 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，允许 1 至 200 条 |
| `-o`、`--output` | table 表格或 json 完整响应，默认沿用当前环境配置 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 查看帮助 |

### 说明

登录并选定业务后查询。`--business-id` 只筛选记录，不切换当前业务。每条记录包含业务编码、普通和弹性配额、msg 与 role 的注册地址、注册 group、注册用户及创建时间。

CPU、GPU、NPU 和内存按实际使用量/已占用量/已分配总额展示。已占用量包含团队获配额度和未分配团队的实际用量。进度条按实际使用量除以已分配总额计算，不能据此推断可继续分配的额度。Agent 分别提供两类配额的使用率，总额为零时为 null。

320 列起显示完整表格，140 至 319 列按业务分区对比配额及注册信息，更窄时按业务展示卡片。

### 示例

```sh
ml mep-cluster assign list CLUSTER_NAME
ml mep-cluster assign list CLUSTER_NAME --business-id BUSINESS_ID --agent
```

## 团队资源配额查询

### 命令格式

```text
ml mep-cluster assign team list [OPTIONS] CLUSTER_NAME BUSINESS_ID
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `CLUSTER_NAME` | 必填，取自 `ml mep-cluster list` 的集群名称 |
| `BUSINESS_ID` | 必填，取自该集群 `ml mep-cluster assign list` 的业务编码 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，每页可设为 1 至 200 条 |
| `-o`、`--output` | table 表格或 json 完整响应，默认沿用当前环境配置 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 查看帮助 |

### 说明

登录并选定业务后查询。目标租户必须在权限范围内，查询不会切换当前业务。

每行显示团队 ID、普通和弹性 CPU、GPU、NPU、内存配额、是否允许使用公共资源，以及北京时间的创建和更新时间。每项显示已用量/配额及使用率。0/0 表示没有额度，Agent 使用率为 null。公共资源标志只说明使用权限。

280 列起显示完整表格，140 至 279 列按团队分区比较普通和弹性配额，更窄时按团队显示卡片。

### 示例

```sh
ml mep-cluster assign team list CLUSTER_NAME BUSINESS_ID
ml mep-cluster assign team list CLUSTER_NAME BUSINESS_ID --page-size 200 --agent
```

## 租户服务资源占用查询

### 命令格式

```text
ml mep-cluster assign service list [OPTIONS] CLUSTER_NAME BUSINESS_ID
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `CLUSTER_NAME` | 必填，取自 `ml mep-cluster list` 的集群名称 |
| `BUSINESS_ID` | 必填，取自该集群 `ml mep-cluster assign list` 的业务编码 |
| `--team-id TEAM_ID` | 团队 ID，取自 `ml mep-cluster assign team list`，省略时查询该租户下的可见服务 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，每页可设为 1 至 200 条 |
| `-o`、`--output` | table 表格或 json 完整响应，默认沿用当前环境配置 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 查看帮助 |

### 说明

登录并选定业务后查询。目标租户必须在权限范围内，查询不会切换当前业务。

查看服务名称、版本、环境、实例数、部署方式、CPU、GPU、NPU、内存占用量及各项最近 24 小时最大使用率。使用率保留两位小数，短横线表示无监控数据。Agent 保留服务 ID、原始比例和数值百分比，无数据时百分比为 null。

200 列起显示完整表格，120 至 199 列合并服务信息，每项资源上方是占用量，下方是峰值使用率。更窄时按服务显示卡片。

### 示例

```sh
ml mep-cluster assign service list CLUSTER_NAME BUSINESS_ID
ml mep-cluster assign service list CLUSTER_NAME BUSINESS_ID --team-id TEAM_ID --agent
```

## 租户大模型服务资源占用查询

### 命令格式

```text
ml mep-cluster assign lm-service list [OPTIONS] CLUSTER_NAME BUSINESS_ID
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `CLUSTER_NAME` | 必填，取自 `ml mep-cluster list` 的集群名称 |
| `BUSINESS_ID` | 必填，取自该集群 `ml mep-cluster assign list` 的业务编码 |
| `--team-id TEAM_ID` | 团队 ID，取自 `ml mep-cluster assign team list`，省略时查询该租户下的可见服务 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，每页可设为 1 至 200 条 |
| `-o`、`--output` | table 表格或 json 完整响应，默认沿用当前环境配置 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 查看帮助 |

### 说明

登录并选定业务后查询。目标租户必须在权限范围内，查询不会切换当前业务。

列表显示服务名称、版本、实例数、部署方式以及 CPU、GPU、NPU 和内存占用量。占用量不能用于推断硬件使用率。Agent 额外保留大模型服务 ID。终端不足 120 列时按服务显示卡片。

### 示例

```sh
ml mep-cluster assign lm-service list CLUSTER_NAME BUSINESS_ID
ml mep-cluster assign lm-service list CLUSTER_NAME BUSINESS_ID --team-id TEAM_ID --agent
```

## 集群持久卷查询

### 命令格式

```text
ml mep-cluster pv list [OPTIONS] CLUSTER_NAME
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `CLUSTER_NAME` | 必填，取自 `ml mep-cluster list` 的集群名称 |
| `--page N`、`--page-size N` | 默认第 1 页，每页 10 条，允许 1 至 200 条 |
| `-o`、`--output` | table 表格或 json 完整响应，默认沿用当前环境配置 |
| `--agent` | 输出紧凑 JSON，与 `-o` 互斥 |
| `-h`、`--help` | 查看帮助 |

### 说明

登录并选定业务后查询持久卷（PV）。列表显示名称、容量、访问模式、回收策略、状态、PVC、存储类和 SFS 标识。保留容量单位和原始状态，Bound 表示已绑定。终端不足 120 列时按卷展示卡片。

### 示例

```sh
ml mep-cluster pv list CLUSTER_NAME
ml mep-cluster pv list CLUSTER_NAME --page 2 --page-size 50 --agent
```

## 22. 资源模板查询

### 22.1 命令格式

```text
ml resource template list [--all-business] [OPTIONS]
ml resource template detail RESOURCE_TEMPLATE_ID [--output table|json]
```

### 22.2 参数与选项

| 命令 | 参数或选项 | 用途 |
| --- | --- | --- |
| `list` | `--page`、`--page-size` | 默认第 1 页、每页 10 条，每页可设为 1 至 200 条 |
| `list` | `--name` | 模板名称条件，默认空字符串 |
| `list` | `--env` | 模板所属环境条件，默认不筛选，不切换 CLI 连接环境 |
| `list` | `--framework-name` | 推理框架包名称条件，默认空字符串 |
| `list` | `--framework-type` | 框架类型条件，默认不筛选 |
| `list` | `--resource-type`、`--template-type` | 资源类型和模板类型条件，均默认 `docker` |
| `detail` | `RESOURCE_TEMPLATE_ID` | 必填资源模板 ID，从列表第一列获取 |
| 两个命令 | `--output table\|json` / `-o` | 默认沿用当前环境输出配置 |

Go CLI 的资源模板列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 22.3 说明

WiseRec 和 MLOps 均可跨租户查资源模板。结果沿用原有业务编码列。

先选择环境、登录并选择业务。列表条件可组合，匹配规则由平台决定；每次仅查询指定页。其他筛选条件暂不开放。

列表展示资源模板 ID、模板名称、环境、YAML 模板名、镜像名称、镜像标签、业务编码、集群名称、创建时间、更新时间和状态，并显示分页信息。首列 ID 完整展示，长字段换行；状态为 0 显示“在用”，其他有效值显示“停用”，缺失值显示 `-`。时间按北京时间展示；不带时区的时间已是北京时间，不重复转换。

详情按“1. 基本信息”“2. 推理框架”“3. 扩展信息”展示，下级配置组及扩展信息类别使用层级编号。资源类型为 docker 显示“容器”，其他有效值显示“虚拟机”；框架类型 rtc、gateway、algo 分别显示“推理框架”“网关框架”“算子框架”，其他值保留原文，缺失值显示 `-`。镜像名称与标签使用空格分隔；配额类型为 guaranteed 显示“核心配额”，其他有效值显示“弹性配额”。默认资源规格由 CPU、以 G 为单位的内存及 NPU 组合，例如 `1C2G`、`4C8G1NPU`，NPU 为零时省略。环境变量、Hosts 映射、主机调度和启动参数分别展示，启动参数保持原顺序，自定义启动命令仅显示。

框架名称由关联框架包的名称与标识通过 `@` 连接，参数配置逐组展示，密码和 Secret 等值原样显示。未关联框架时显示提示；关联框架查询失败时保留资源模板详情并报错。参数配置解析失败时仍显示其他详情，命令返回失败。

列表 JSON 输出为完整接口响应；详情 JSON 输出包含 `resourceTemplate` 和 `frameworkPackage` 两个接口响应，未关联框架或框架查询失败时后者为 null，查询失败仍返回非零退出码。JSON 保留额外字段、原始时间、状态和框架配置字符串，敏感值不脱敏。

### 22.4 示例

```bash
ml resource template list -A --name TEMPLATE_NAME
ml resource template list
ml resource template list --name TEMPLATE_NAME --env TEMPLATE_ENV
ml resource template list --framework-name FRAMEWORK_NAME --framework-type FRAMEWORK_TYPE
ml resource template list --resource-type RESOURCE_TYPE --template-type TEMPLATE_TYPE
ml resource template list --page 2 --page-size 20 -o json
ml resource template detail RESOURCE_TEMPLATE_ID
ml resource template detail RESOURCE_TEMPLATE_ID -o json
```


## 23. 部署模板查询

### 23.1 命令格式

```text
ml deployment template list [--all-business] [OPTIONS]
ml deployment template detail DEPLOY_TEMPLATE_ID [--output table|json]
```

### 23.2 参数与选项

| 命令 | 参数或选项 | 用途 |
| --- | --- | --- |
| `list` | `--page`、`--page-size` | 默认第 1 页、每页 10 条，每页可设为 1 至 200 条 |
| `list` | `--name` | 部署模板名称条件，未指定时不筛选 |
| `list` | `--framework-name` | 推理框架包名称条件，默认空字符串 |
| `list` | `--env` | 模板所属环境条件，默认不筛选，不切换 CLI 连接环境 |
| `list` | `--framework-type` | 框架类型条件，默认不筛选 |
| `detail` | `DEPLOY_TEMPLATE_ID` | 必填部署模板 ID，从列表第一列获取 |
| 两个命令 | `--output table\|json` / `-o` | 默认沿用当前环境输出配置 |

Go CLI 的部署模板列表支持 `--all-business` / `-A`，默认查询当前业务。跨租户查询需先登录、选定业务，并具有超级管理员或超级管理员只读权限。

### 23.3 说明

WiseRec 和 MLOps 均可跨租户查部署模板。结果沿用原有业务编码列。

先选择环境、登录并选择业务。列表开放部署模板名称、框架包名称、模板环境和框架类型四个筛选条件，可组合使用，匹配规则由平台决定。每次只查询指定页，其他条件保持平台默认值。

列表展示部署模板 ID、模板名称、环境、业务编码、组件包、模板类型、资源模板、推理类型、是否默认模板、创建时间、更新时间和是否系统模板。首列 ID 完整展示，长字段换行；多个组件以 `名称@标识` 形式用英文逗号连接，多个资源模板名称也用英文逗号连接。默认模板和系统模板标志为数字 0 或字符串 "0" 时显示“否”，其他有效值显示“是”，缺失值显示 `-`。时间按北京时间展示，毫秒时间戳正确转换。

详情按“1. 基本信息”“2. 健康检查参数”“3. 容器资源模板”三个区块展示。基本信息中的资源模板类型为 docker 时显示“容器”，其他有效值显示“虚拟机”，缺失值显示 `-`。基本信息区分自定义组件与平台公共组件，推理类型 online 显示“在线推理”、offline 显示“离线推理”，其他值保留原文；最大并发数与调用方超时分别展示，超时单位为毫秒。健康检查类型为 httpGet 时显示“http”，为 tcpSocket 时显示“tcp”，其他类型保留原值。健康检查时间参数按字段标注秒，不健康阈值展示原值。

详情自动展开全部关联容器资源模板，使用部署模板的模板类型、业务编码和每个关联名称查询，不分页，再按名称完全相等筛选。关联资源表展示模板名称、YAML 模板名、镜像名称、镜像标签、集群名称、实例数、创建时间、更新时间和状态，不展示容器类别。资源状态为 0 显示“在用”，其他有效值显示“停用”。没有关联项时正常显示提示；关联项查询失败、没有精确匹配或存在多个同名项时，保留其他结果并返回非零退出码，同名项全部展示。

列表 JSON 为完整接口响应。详情 JSON 包含 `deploymentTemplate` 和 `resourceTemplates`，后者逐项包含查询名称 `requestedName`、完整关联查询响应 `response`、精确匹配数据 `exactMatches` 及错误 `error`；正常项的 error 为 null。保留原始时间、标志及额外字段，敏感值不脱敏。

### 23.4 示例

```bash
ml deployment template list -A --name TEMPLATE_NAME
ml deployment template list
ml deployment template list --name TEMPLATE_NAME --env TEMPLATE_ENV
ml deployment template list --framework-name FRAMEWORK_NAME --framework-type FRAMEWORK_TYPE
ml deployment template list --page 2 --page-size 20 -o json
ml deployment template detail DEPLOY_TEMPLATE_ID
ml deployment template detail DEPLOY_TEMPLATE_ID -o json
```


## 24. 模型部署

### 24.1 命令格式

```text
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID [OPTIONS]
```

### 24.2 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `MODEL_ID` | 必填模型 ID，从 `ml model list` 获取 |
| `--template DEPLOY_TEMPLATE_ID` | 必填部署模板 ID，从 `ml deployment template list` 获取 |
| `--service-timeout MILLISECONDS` | 调用方最大容忍超时时间，单位毫秒，必须为正整数；显式参数优先，否则读取模板，两处均缺失时必须补充 |
| `--execute-limit COUNT` | 单实例最大并发数，必须为非负整数；显式参数优先，否则读取模板，两处均缺失时必须补充 |
| `--qps COUNT` | 单实例最大 QPS，必须为正整数；未指定时不提交该字段 |
| `--update-mode rolling\|in-place` | 滚动更新或原地更新，默认 rolling |
| `--health-check-mode default\|response-code\|response-code-and-data` | 默认检查、响应码匹配、响应码及数据匹配，默认 default；无需额外匹配参数 |
| `--health-port PORT` | 健康检查端口，默认 18090，范围 1 至 65535 |
| `--description TEXT` | 服务文档描述，默认空字符串 |
| `--request-file FILE`、`--response-file FILE` | UTF-8 输入和输出报文文件，路径相对于当前工作目录，文本原样读取；未指定时为空字符串 |
| `--dry-run` | 查询、校验并预览，不提交部署 |
| `--yes` | 跳过普通提交提示，不能跳过环境要求的人工确认 |
| `--output table\|json` / `-o` | 默认沿用当前环境输出配置 |

### 24.3 说明

先选择环境、登录并选择业务，准备模型及部署模板 ID。部署模板必须关联至少一个有效容器资源模板，关联几个资源模板就部署几个区域，不支持区域选择或配置覆盖文件。每个关联名称必须精确匹配唯一资源模板，缺失、同名歧义或查询失败时不提交部署。模板及资源必须提供必填配置，框架配置必须为有效的非空 JSON 对象。

服务名称及服务版本分别沿用所选模型的名称及版本，不另行指定。最大并发数和调用超时优先使用命令参数，未传时读取部署模板；模板和命令均未提供时，一次列出缺少的参数并给出带占位符的重试命令，不提交部署。组件包包括自定义和公共组件。各区域沿用资源模板的镜像、资源规格、框架参数、环境变量、Hosts、主机标签、启动参数及自定义启动命令。实际提交实例数固定为 1，不继承资源模板实例数，不配置弹性伸缩。GPU、NPU 数量缺失、为 null 或空字符串时按 0 提交，已有值原样保留；CPU 和内存仍须配置。资源模板中的主机标签、Hosts 映射、环境变量和启动参数未配置或为 null 时按空列表提交，无需为了部署专门配置；非空配置须为列表。自定义启动命令和 SFS 路径缺失或为 null 时按空字符串提交；模型来源环境、团队缺失时使用空字符串，标签、历史副本及组件包列表缺失或为 null 时使用空列表。已有值保留，非字符串命令或路径、非列表集合仍报错。

健康检查优先使用部署模板值，仅在缺失、null 或空字符串时采用默认值：检查类型 httpGet、检查方法 health、检查超时 5 秒、拉起超时 120 秒、延迟检查 120 秒、检查间隔 10 秒、不健康阈值 3、优雅下线时间 10 秒。告警上报领域取当前业务所属真实租户的首个服务组，不提供选择参数。

提交前按基本信息、部署区域、扩展参数、服务文档四部分展示。基本信息仅展示模型名称、模型版本、部署方式、更新模式、环境、推理类型、单实例最大 QPS、最大并发数、调用超时及自定义和公共组件包，未指定 QPS 显示 `-`。区域标题使用集群名称。每个区域单独展示基本信息、推理框架及完整分组参数、弹性开关和扩展信息，框架名使用名称与标识通过 `@` 连接；实例数展示实际提交值 1，区域名称和描述为空时显示“未填写”。服务文档显示描述及完整输入、输出报文，保留多行文本格式。四个区块的一级标题依次编号，支持配色的终端以粗体亮青色显示。交互环境确认后提交；拒绝确认则取消。JSON 模式的摘要及确认写入标准错误，标准输出仅包含发布接口响应；`--dry-run -o json` 输出完整待提交请求，包括原样框架参数及敏感值。

接口结果码为 0 时显示部署成功和服务 ID；非零时显示失败原因并返回非零退出码，不解析描述文本判断结果。响应缺少有效结果码、请求超时或连接异常时，提交结果未确认，应先用 `ml service list` 查询，再决定是否重试。发布请求不自动重放。预览后账号、环境或业务变化时停止提交，需要重新执行命令。

### 24.4 示例

```bash
ml model list
ml deployment template list
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --dry-run
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --dry-run -o json
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --service-timeout 3000 --execute-limit 100
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --qps 100 --update-mode in-place
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --health-check-mode response-code --health-port 18090
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --description SERVICE_DESCRIPTION --request-file REQUEST_FILE --response-file RESPONSE_FILE
ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --yes -o json
```

## 运行上下文

### 命令格式

```text
ml context [-o table|json]
```

### 参数与选项

| 参数 | 说明 |
| --- | --- |
| `--output` / `-o` | 结果输出格式，可选 `table`（表格）或 `json`（JSON），默认 `table` |

### 说明

无需登录。显示当前环境及名称、管理台、会话 ID、当前业务、CLI 路径和配置路径。登录状态根据本地凭据显示为“有效”“已过期”或“未登录”。登录到期时间按北京时间显示。

登录有效且已选租户时，“当前租户”显示租户名称，“当前团队”显示所选团队名称。只选租户时，团队显示“未选择（租户级）”。无法确认租户名称时，租户字段为空。

在 DeepSeek Harness 中排查自动标题或遥测归属时，请在目标会话内运行 `ml context -o json`，核对上下文模式为“会话隔离 (dsh)”，并检查会话 ID、环境和业务。普通终端显示的全局选择可能与该会话不同。

### 示例

```bash
ml context
ml context -o json
```


## 特征任务列表

### 命令格式

```text
ml feature-task list [--name TEXT] [--category TYPE] [--create-user USER] [--page INTEGER] [--page-size INTEGER] [--output table|json]
```

### 参数与选项

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--name TEXT` | 空 | 按任务名称查询（配合 `--exact` 精确查询） |
| `--exact` | 否 | 按名称精确查询，需配合 `--name` 使用 |
| `--category TYPE` | `dpp-all` | 按任务类型查询，使用下表中的原始值 |
| `--create-user USER` | 空 | 按创建者查询 |
| `--page INTEGER` | `1` | 查询页码，必须为正整数 |
| `--page-size INTEGER` | `10` | 每页条数，范围 1 至 200 |
| `--output`、`-o` | 当前环境配置 | `table` 或 `json` |

### 说明

WiseRec 和 MLOps 环境均可查询特征任务。先选择环境、登录并使用 `ml business use` 选择业务，列表只查询当前业务。三个筛选条件可组合使用，一次查询指定的一页。

表格依次展示任务 ID、任务名称、任务类型、业务场景、状态、创建者、修改者、更新时间、大小、描述。任务 ID 完整展示，其他长文本可换行。更新时间按北京时间显示为 `YYYY-MM-DD HH:mm:ss`；大小按 1024 进制换算，零显示 `0B`，非零且不足 1 GiB 显示两位小数的 `M`，其余显示两位小数的 `G`。缺失值显示 `-`，未知任务类型保留原值。列表下方显示页码、每页条数和总条数。

JSON 输出包含 `items`、`count`、`pageIndex`、`pageSize`；记录保留原始字段、任务类型、毫秒时间戳和字节数，适用于脚本处理。使用 `--agent` 时，`fields.taskType` 说明本页已知类型，空页只显示字段标题。

| 任务类型原始值 | 展示名称 |
| --- | --- |
| `dpp-all` | 全部 |
| `feature_preprocess_realtime` | 特征预处理(实时) |
| `train_fi` | FI直连任务 |
| `data_sync` | 数据同步任务 |
| `data-preproc` | 数据预处理任务 |
| `feature_generate` | 特征生成任务 |
| `feature_evaluation` | 特征评估任务 |
| `feature_improve` | 特征加工任务 |
| `work_flow` | 特征工作流任务 |
| `feature-push` | 特征同步任务 |
| `train_spark` | Spark训练任务 |
| `train_fi_sync_hdfs` | FI直连同步HDFS任务 |
| `train_fi_data_monitor` | FI直连数据监控任务 |
| `generate_samples` | 样本生成任务 |
| `sample-monitor` | 样本监控任务 |
| `online_storage` | 在线存储任务 |
| `streaming_feature` | 流特征任务 |

### 示例

```bash
ml feature-task list
ml feature-task list --name TASK_NAME --category train_fi
ml feature-task list --create-user USER --page 2 --page-size 20
ml feature-task list --category feature_generate -o json
```


## 特征任务详情

### 命令格式

```text
ml feature-task detail TASK_ID [--output table|json]
```

### 参数与选项

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `TASK_ID` | 必填 | 特征任务 ID，可从管理台或当前环境的 `ml feature-task list` 获取 |
| `--output`、`-o` | 当前环境配置 | `table` 或 `json` |

### 说明

适用于 WiseRec 和 WiseMLOps 管理台。先选择环境、登录并使用 `ml business use` 选择业务。查询始终使用当前环境已选业务。

表格依次展示基本信息、数据集、特征集引用、参数和自定义参数。任务类型沿用 `feature-task list` 的中文名称，未知类型显示原值。创建时间按北京时间显示为 `YYYY-MM-DD HH:mm:ss`。同一目录下的多个数据集名称用英文逗号分隔，同名同值的参数仅展示一次。自定义参数支持 JSON 缩进和普通文本换行。缺失值显示 `-`。

JSON 输出保留接口 `result` 的原始字段、时间戳和参数记录。

### 示例

```bash
ml feature-task detail TASK_ID
ml feature-task detail TASK_ID -o json
```


## 特征任务执行记录

### 命令格式

```text
ml feature-task execution list TASK_ID [--page INTEGER] [--page-size INTEGER] [--include-history] [--output table|json]
```

### 参数与选项

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `TASK_ID` | 必填 | 特征任务 ID |
| `--page` | `1` | 正整数页码 |
| `--page-size` | `10` | 每页条数，范围 1 至 200 |
| `--include-history` | 不开启 | 包含历史执行实例 |
| `--output`、`-o` | 当前环境配置 | `table` 或 `json` |

### 说明

WiseRec 和 MLOps 环境均可查询执行记录。先登录并选择业务。一次查询指定页，保留服务端排序，默认只查最新执行实例。

表格展示 job ID、算法名称、CPU、GPU、内存、状态、集群、节点数、大小、执行时长、最新实例、检查时间、开始时间、结束时间。首列 ID 完整展示，其余长内容可换行。时间按北京时间显示；大小按 1024 进制转换为 B、K、M、G；执行时长按分钟换算为小时和分钟；最新实例显示“是”或“否”，缺失字段显示 `-`。已知状态显示中文，未知状态显示原码。使用 `--agent` 时，`fields.status` 提供状态对照，记录中的状态码保留原值。JSON 输出包含 `items`、`count`、`pageIndex`、`pageSize`，保留完整记录及原始值。

### 示例

```bash
ml feature-task execution list TASK_ID
ml feature-task execution list TASK_ID --page 2 --page-size 20 --include-history
ml feature-task execution list TASK_ID -o json
```

## 特征任务执行日志

### 命令格式

```text
ml feature-task execution logs search JOB_ID [--start-line INTEGER] [--end-line INTEGER] [--keyword TEXT] [--scope A|B|C] [--scope-lines INTEGER] [--output text|json]
```

### 参数与选项

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `JOB_ID` | 必填 | 执行记录 job ID |
| `--start-line` | `1` | 起始行，正整数 |
| `--end-line` | `2000` | 结束行，正整数，不得小于起始行 |
| `--keyword` | 不指定 | 关键词，可重复传入，不允许空白字符串 |
| `--scope` | 省略时不发送字段 | A 为关键词后，B 为关键词前，C 为关键词前后 |
| `--scope-lines` | 省略时不发送字段 | 关键词上下文行数，正整数 |
| `--output`、`-o` | `text` | `text` 原样展示日志正文，`json` 输出完整响应 |

### 说明

WiseRec 和 MLOps 环境均可搜索执行日志。先登录并选择业务，再从执行记录获取作业 ID。省略关键词或范围时，使用服务端默认行为。多个关键词的匹配关系由服务端决定。默认原样显示首条日志正文，保留空格、制表符和换行。无日志时标准输出为空。`-o json` 保留完整接口响应，包括所有日志条目及总行数。认证提示和错误写入标准错误。

### 示例

```bash
ml feature-task execution logs search JOB_ID
ml feature-task execution logs search JOB_ID --start-line 2001 --end-line 4000
ml feature-task execution logs search JOB_ID --keyword ERROR --keyword Exception --scope C --scope-lines 20
```


## 样本任务列表

### 命令格式

```bash
ml sample-task list [--source legacy|new] [--page PAGE] [--page-size SIZE] [--name TASK_NAME] [--creator USER] [--updater USER] [--type TYPE] [--status all|stopped|started] [--sort desc] [--output table|json]
```

### 参数与选项

| 参数 | 说明 |
| --- | --- |
| `--source` | 默认 `legacy`，查询“任务管理”；`new` 查询“任务管理（新）” |
| `--page` | 正整数，默认第 1 页 |
| `--page-size` | 范围 1 至 50，默认每页 10 条 |
| `--name` | 可选任务名称 |
| `--creator` / `--updater` | 可选创建者、修改者 |
| `--type` | 可重复指定类型，使用下表或 `--help` 中对应来源的枚举值 |
| `--status` | 仅旧版支持：`all` 全部、`stopped` 已停止、`started` 已启动；默认全部 |
| `--sort` | 仅新版支持，目前仅支持 `desc`，新版默认使用该值 |
| `--output` / `-o` | `table` 或 `json`，未指定时使用当前环境配置 |

### 说明

先通过 `ml env use ENV_NAME` 选择环境、`ml login` 登录，再通过 `ml business use` 选择租户或团队。请求使用当前环境所选业务，不支持通过参数覆盖业务 ID。

不加参数默认查询旧任务管理。旧版默认查询特征预处理实时、特征预处理离线、特征装配和标签装配四种类型；指定 `--type` 后替换此默认范围。新版默认不限类型。两套列表分别查询，每次只取指定的一页，不自动合并或拉取全部任务。来源不支持的筛选项会报错。使用 `--agent` 时，旧版 `fields.category` 列出全部已知类型，新版 `fields.taskSubCategory` 只列本页命中的已知类型。新版优先使用记录中的 `taskSubCategoryCn` 和 `taskStateCn`。旧版返回的 `START`、`STOP` 分别对应筛选值 `started`、`stopped`。

| 旧版类型 | 中文名称 |
| --- | --- |
| `feature_preprocess_realtime` | 特征预处理(实时) |
| `feature_preprocess_offline` | 特征预处理(离线) |
| `feature_assemble` | 特征装配 |
| `label_assemble` | 标签装配 |
| `feature_monitor` | 样本监控 |
| `new_feature_assemble` | 新特征装配 |
| `spark_jar` | spark_jar |

| 新版类型 | 中文名称 |
| --- | --- |
| `FEATURE_ASSEMBLE` | 特征装配任务 |
| `LABEL_ASSEMBLE` | 标签装配任务 |
| `FEATURE_SYNC` | 特征同步任务 |
| `FEATURE_IMPORT_OFFLINE` | 离线特征导入任务 |
| `FEATURE_IMPORT_REALTIME` | 实时特征导入任务 |
| `OFFLINE_FEATURE_SYNC` | 离线特征回流同步任务 |
| `FEATURE_PREPROCESS_OFFLINE` | 预处理任务 |
| `FEATURE_QUALITY_MONITOR` | 监控任务 |
| `OFFLINE_FEEDBACK` | 离线回流任务 |
| `REAL_TIME_FEEDBACK` | 实时回流任务 |
| `REALTIME_LABEL_CALC` | 实时标签计算任务 |
| `SAMPLE_GENERATION_OFFLINE` | 样本生成离线任务 |
| `SAMPLE_GENERATION_REALTIME` | 样本生成实时任务 |

表格展示任务 ID、名称、中文类型、创建者、修改者、最近修改时间和描述；新版还展示创建时间、开始执行时间和任务状态。开始执行时间使用平台返回的最近执行时间。空值显示为 `-`，任务 ID 完整显示。时间戳和带时区的时间按北京时间展示，无时区时间按服务端原值展示。表格显示来源与分页信息。

JSON 输出包含 `source`、`page`、`pageSize`、`total`、`items`，其中任务记录保留服务端原字段、原始时间和空值。空列表为正常结果；请求失败则返回非零退出码并输出错误信息。

### 示例

```bash
ml sample-task list
ml sample-task list --source legacy --status stopped --type feature_preprocess_offline
ml sample-task list --source new
ml sample-task list --source new --type FEATURE_ASSEMBLE --type FEATURE_SYNC
ml sample-task list --name TASK_NAME --creator USER --updater USER
ml sample-task list --source new --page 2 --page-size 20 -o json
```


## 样本任务执行周期

### 命令格式

```bash
ml sample-task period list TASK_ID [--page PAGE] [--page-size SIZE] [--start-time TIME] [--end-time TIME] [--state STATE] [--output table|json]
```

### 参数与选项

| 参数 | 说明 |
| --- | --- |
| `TASK_ID` | 必填，样本任务 ID |
| `--page` | 正整数，默认 1 |
| `--page-size` | 范围 1 至 100，默认 20 |
| `--start-time` / `--end-time` | 可选周期日期边界，按北京时间输入 `YYYY-MM-DD HH:mm:ss`；可只指定一端 |
| `--state` | 可重复指定运行状态，默认不限状态，可用值见下表或 `--help` |
| `--output` / `-o` | `table` 或 `json`，默认使用当前环境配置 |

### 说明

先选择环境、登录并通过 `ml business use` 选择租户或团队。新旧样本任务共用此命令，直接传任务 ID。可通过 `ml sample-task list` 查询旧任务，或加 `--source new` 查询新任务。开始日期不得晚于结束日期。使用 `--agent` 时，`items[].state` 保留状态码，`fields.state` 说明本页命中的已知状态。

| 状态值 | 中文名称 |
| --- | --- |
| `INIT` | 初始化 |
| `CANCELED` | 已取消 |
| `QUEUE` | 排队中 |
| `APPLY_FOR_RESOURCE` | 申请资源 |
| `WAIT_FOR_QUOTA_QUEUE` | 等待中 |
| `RUNNING` | 运行中 |
| `COMPLETED` | 运行成功 |
| `FAILED` | 执行失败 |
| `LACK_RESOURCE` | 资源不足 |
| `TIMEOUT` | 超时 |
| `QUEUE_TIMEOUT` | 排队超时 |
| `QUOTA_WAIT_TIMEOUT` | 配额等待失败 |
| `FORCE_STOP` | 强制停止 |

Go 和 Python 客户端的表格均为无表头的四列网格，每格展示页内编号、周期和中文状态，按返回顺序从左往右填充，每页编号从 1 开始。例如 7 条显示两行，最后一格为空。默认 20 条最多五行，指定更大的每页条数时相应增加行数。窄终端允许格内换行。空列表显示「暂无执行周期」。

每次只查询指定页，显示任务 ID 和分页总数。JSON 包含 `taskId`、`page`、`pageSize`、`total`、`items`，记录保留原始字段，不增加网格编号、不转换状态。错误返回非零退出码。

### 示例

```bash
ml sample-task period list TASK_ID
ml sample-task period list TASK_ID --state COMPLETED --state FAILED
ml sample-task period list TASK_ID --start-time "2026-10-01 00:00:00" --end-time "2026-10-21 23:59:59"
ml sample-task period list TASK_ID --page 2 --page-size 20 -o json
```

## 样本任务执行记录

### 命令格式

```bash
ml sample-task execution list TASK_ID [--page PAGE] [--page-size SIZE] [--include-history] [--output table|json]
```

### 参数与选项

| 参数 | 说明 |
| --- | --- |
| `TASK_ID` | 必填，样本任务 ID |
| `--page` | 正整数，默认 1 |
| `--page-size` | 范围 1 至 200，默认 10 |
| `--include-history` | 包含历史实例，默认关闭 |
| `--output` / `-o` | `table` 或 `json`，默认使用当前环境配置 |

### 说明

先选择环境、登录并选择租户或团队。新旧样本任务共用此命令，直接传任务 ID。默认不包含历史实例，每次只查询指定页。

表格展示 JOB ID、算法名称、状态、文件大小、周期时间、执行时长、最新实例、检查时间、开始时间和结束时间。JOB ID 完整显示；周期时间保留原值，时间戳及带时区时间转换为北京时间。文件大小按 1024 进制显示，执行时长按分钟转换，例如 232 分钟显示为 `3h52min`，最新实例显示为“是”或“否”，空值显示为 `-`。

状态 `COMPLETED` 显示为“执行完成”、`FAILED` 为“执行失败”、`CANCELED` 为“取消”，未知状态保留原值。使用 `--agent` 时，`fields.status` 提供状态码与中文名称对照。JSON 包含 `taskId`、`page`、`pageSize`、`total`、`items`，保留原始记录及所有额外字段，不进行展示转换。空列表正常返回，接口错误返回非零退出码。

### 示例

```bash
ml sample-task execution list TASK_ID
ml sample-task execution list TASK_ID --include-history
ml sample-task execution list TASK_ID --page 2 --page-size 20
ml sample-task execution list TASK_ID -o json
```


## 质量监控特征列表

### 命令格式

```bash
ml quality feature list [--name TEXT] [--table-name TEXT] [--feature-value-type TYPE] [--indicator-type TYPE] [--page PAGE] [--page-size SIZE] [--output table|json]
```

### 参数与选项

| 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `--name TEXT` | 空字符串 | 特征名称 |
| `--table-name TEXT` | 空字符串 | 特征表名 |
| `--feature-value-type TYPE` | 不限 | 特征值类型，未指定时不发送此筛选字段 |
| `--indicator-type TYPE` | 不限 | 指标类型，未指定时不发送此筛选字段 |
| `--page PAGE` | `1` | 页码，必须为正整数 |
| `--page-size SIZE` | `10` | 每页条数，范围 1～100 |
| `--output` / `-o` | 当前环境配置 | `table` 或 `json` |

### 说明

先选择环境、登录并通过 `ml business use` 选择业务。对应 Web 管理台“质量监控报告 → 特征列表”，查询当前环境已选业务，每次仅查询指定的一页。名称与表名默认为空字符串；两个类型条件独立生效，可组合使用，接受中文或英文枚举，英文忽略大小写，首尾空白会去除。使用 `--agent` 时，`fields` 提供两项类型的完整映射，小时分区值保留原始值及 JSON 类型。

| 中文名称 | 英文枚举 |
| --- | --- |
| 连续 | `CONTINUOUS` |
| 离散 | `DISCRETE` |
| 有序 | `ORDINAL` |
| 分类 | `CATEGORICAL` |
| 序列 | `SEQUENCE` |
| 长序列 | `LONG_SEQUENCE` |
| 向量 | `VECTOR` |

表格依次展示特征id、特征名、特征表名、特征类型、特征值类型、指标类型、创建人、特征产出时间、时效性、空值率。首列固定宽度 36，完整展示 ID；其他长字段换行。两个类型字段显示中文，未知类型保留原值。特征产出时间保留原周期标识，如 `2026102800`；时效性仅显示原始数值，不拼接单位。空值率乘以 100 并加百分号，如 `0.125` 显示为 `12.5%`，`0` 显示为 `0%`。缺失、null 和空字符串显示为 `-`，数值 0 保留。

分页摘要优先使用服务端返回的页码和每页条数，缺失时使用请求值。空列表显示“暂无特征质量记录”。仅查询数量时可用 `--page-size 1 --agent`，读取顶层 `total` 获取符合筛选条件的记录总数。`-o json` 包含 `items`、`count`、`pageIndex`、`pageSize`，保留记录中的全部原始字段和值，不转换类型名称、百分比或空值。非法参数、业务未选择及接口失败返回非零退出码。

### 示例

```bash
ml quality feature list
ml quality feature list --name FEATURE_NAME --table-name TABLE_NAME
ml quality feature list --feature-value-type 离散 --indicator-type 向量
ml quality feature list --feature-value-type DISCRETE --indicator-type VECTOR
ml quality feature list --page 2 --page-size 100 -o json
ml quality feature list --page-size 1 --agent
```

## 质量监控宽表特征集

### 命令格式

```bash
ml quality wide-featureset list [--name TEXT] [--page PAGE] [--page-size SIZE] [--output table|json]
```

### 参数与选项

| 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `--name TEXT` | 空字符串 | 特征集名称 |
| `--page PAGE` | `1` | 页码，必须为正整数 |
| `--page-size SIZE` | `10` | 每页条数，范围 1～100 |
| `--output` / `-o` | 当前环境配置 | `table` 或 `json` |

### 说明

先选择环境、登录并通过 `ml business use` 选择业务。对应 Web 管理台“质量监控报告 → 宽表特征集”，每次只查询当前环境已选业务的指定页。与 `ml featureset wide list` 的查询入口和输出内容不同。

表格依次展示特征集id、特征集名称、版本、特征装配输出表名、场景、创建时间、更新时间、创建人、更新人。首列固定宽度 36，完整展示 ID；其他长字段换行。字段按原值展示，缺失、null 和空字符串显示为 `-`。带时区的创建和更新时间转换为北京时间 `YYYY-MM-DD HH:mm:ss`；不带时区且已格式化的时间保持原值。

分页摘要优先使用服务端返回的页码和每页条数，缺失时使用请求值。空列表显示“暂无宽表特征集质量记录”。JSON 包含 `items`、`count`、`pageIndex`、`pageSize`，保留记录中的全部原始字段和值，时间不进行展示转换。非法参数、业务未选择及接口失败返回非零退出码。

### 示例

```bash
ml quality wide-featureset list
ml quality wide-featureset list --name SET_NAME
ml quality wide-featureset list --page 2 --page-size 20
ml quality wide-featureset list --name SET_NAME -o json
```


## 质量监控装配样本定义

### 命令格式

```bash
ml quality wide-featureset feature-assemble list --set-id SET_ID [--output table|json]
ml quality wide-featureset label-assemble list --set-id SET_ID [--output table|json]
```

### 参数与选项

| 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `--set-id SET_ID` | 必填 | 宽表特征集 ID，不可为空白 |
| `--output` / `-o` | 当前环境配置 | `table` 或 `json` |

### 说明

先选择环境、登录并选择业务，再通过 `ml quality wide-featureset list` 定位特征集。两个入口分别查询该特征集的特征装配、标签装配样本定义；本命令不分页，不接受装配类型参数。

表格依次展示样本定义ID、样本定义名称、装配输出表名、装配最新周期、正负样本比例。首列固定宽度 36，完整展示 ID，其他长字段换行。周期原样展示；比例乘以 100 后四舍五入到整数并加百分号，如 `0.1538` 显示为 `15%`，`0.125` 显示为 `13%`。缺失、null 和空字符串显示为 `-`，数值 0 显示为 `0%`。

JSON 包含 `items`、`count`，保留记录全部原始字段和值；`count` 为本次返回条数。接口返回 `featureSetId` 时一并保留；若与请求 ID 不同，表格模式提示差异。后续特征查询严格使用显式传入的 `--set-id`，请核对返回 ID 后指定，不会自动替换。空列表显示“暂无特征装配样本定义”或“暂无标签装配样本定义”。非法参数、未选择业务或接口失败返回非零退出码。

### 示例

```bash
ml quality wide-featureset feature-assemble list --set-id SET_ID
ml quality wide-featureset label-assemble list --set-id SET_ID -o json
```

## 质量监控装配特征列表

### 命令格式

```bash
ml quality wide-featureset feature-assemble feature list --set-id SET_ID --definition-id DEFINITION_ID [--page PAGE] [--page-size SIZE] [--output table|json]
ml quality wide-featureset label-assemble feature list --set-id SET_ID --definition-id DEFINITION_ID [--page PAGE] [--page-size SIZE] [--output table|json]
```

### 参数与选项

| 选项 | 默认值 | 说明 |
| --- | --- | --- |
| `--set-id SET_ID` | 必填 | 宽表特征集 ID，不可为空白 |
| `--definition-id DEFINITION_ID` | 必填 | 对应装配列表中的样本定义 ID，不可为空白 |
| `--page PAGE` | `1` | 页码，必须为正整数 |
| `--page-size SIZE` | `10` | 每页条数，范围 1～100 |
| `--output` / `-o` | 当前环境配置 | `table` 或 `json` |

### 说明

先选择环境、登录并选择业务，再从对应装配列表取得样本定义 ID。特征集 ID、样本定义 ID 与装配分组必须对应，每次只查询指定页，不自动遍历所有记录。

表格依次展示特征ID、特征名、特征类型、特征值类型、特征装配最新周期或标签装配最新周期、空值率。首列固定宽度 36，完整展示 ID，其他长字段换行。类型与周期原样显示；空值率乘以 100 后四舍五入到整数并加百分号，如 `0.0170` 显示为 `2%`。缺失、null 和空字符串显示为 `-`，数值 0 保留，空值率为 0 时显示为 `0%`。

分页摘要优先使用服务端返回的页码和每页条数，缺失时使用请求值；总数取服务端返回的记录总数。JSON 包含 `items`、`count`、`pageIndex`、`pageSize`，保留记录全部原始字段和值，不转换百分比或空值。空列表显示“暂无特征记录”。非法参数、未选择业务或接口失败返回非零退出码。

### 示例

```bash
ml quality wide-featureset feature-assemble feature list --set-id SET_ID --definition-id DEFINITION_ID
ml quality wide-featureset label-assemble feature list --set-id SET_ID --definition-id DEFINITION_ID --page 2 --page-size 100 -o json
```

## CLI 更新

### 命令格式

```text
ml upgrade [--check | --diagnose | --force] [--agent]
```

### 参数与选项

| 选项 | 说明 |
| --- | --- |
| `--check` | 仅检查更新，不下载或安装 |
| `--diagnose` | 下载推荐的 MSI 到临时目录，检查响应和文件头后清理，不启动安装 |
| `--force` | 重新下载并允许同版本重装，不允许降级 |
| `--agent` | 返回紧凑 JSON，启动安装后包含任务 ID 和状态文件路径 |

### 说明

先登录并选择业务。`--check`、`--diagnose` 和 `--force` 互斥。默认按当前环境和业务检查更新，有更新时下载并打开安装窗口，无需更新时跳过。自动安装仅适用于当前用户通过 MSI 安装的 Windows x64 客户端。

下载失败时可单独运行 `ml upgrade --diagnose`。即使当前已是推荐版本，也会发起一次实际下载，最多 256 MiB。诊断不暂停保活，不启动安装。文件头匹配仅说明响应具有预期的复合文件头，产品、架构和版本仍需在安装前校验。

诊断显示下载协议、代理来源、重定向次数、HTTP 状态码、内容类型与编码、声明长度、已读字节数及文件头检查结果。声明长度未知时以实际读取情况为准。若返回网页、压缩包或 OBS 错误响应，请核对下载对象、代理和临时链接有效期。排障时请勿分享签名链接。使用 `--agent` 时查看 `download` 中的诊断字段，失败时查看 `error`，命令返回非零退出码。

请先结束其他 CLI 任务，将个人文件移出 `wiserec-platform` 目录。安装会暂停保活，替换该目录并更新 `/ml` 快捷命令，保留登录信息和业务选择。请在窗口中阅读并同意使用规范，重装时按提示确认。等待安装结果，任务启动不代表安装成功。

### 示例

```bash
ml upgrade --check
ml upgrade --diagnose
ml upgrade
ml upgrade --force
```

## 通信工具联系人和消息

### 命令格式

```text
ml message status
ml message install [--upgrade | --reinstall] [--yes]
ml message login
ml message search person KEYWORD [--select]
ml message search group KEYWORD [--select]
ml message pick [KEYWORD] [--type person|group] (--text-stdin | --image LOCAL_PATH | --file LOCAL_PATH)
ml message send user ACCOUNT (--text TEXT | --text-stdin | --image LOCAL_PATH | --file LOCAL_PATH) [--confirm] [--sender-uid UID]
ml message send group GROUP_ID (--text TEXT | --text-stdin | --image LOCAL_PATH | --file LOCAL_PATH) [--at ACCOUNT | --at-all] [--sender-uid UID]
```

### 参数与选项

| 参数或选项 | 用途 |
|---|---|
| `KEYWORD` | 姓名或群名关键词。选择器省略时从空搜索框开始 |
| `--type`、`--select` | 选择器默认从联系人 person 开始，可指定群组 group。搜索时加 --select 仅在指定类型中单选 |
| `ACCOUNT`、`GROUP_ID` | 用户账号、群号，保留前导零。不要用姓名、群名或群主账号替代 |
| `--text`、`--text-stdin` | 直接指定正文，或从标准输入读取完整 UTF-8 文本。`pick` 只支持从标准输入读取正文 |
| `--image`、`--file` | 分别按图片或普通附件发送，填写本地文件路径。与两个正文选项互斥，每次只能选一种内容 |
| `--sender-uid`、`--confirm` | 填写选择时返回的发送人 UID，身份变化时停止。个人消息加任一选项都要求确认 |
| `--at`、`--at-all` | 仅群组文本可以提醒一位指定成员或所有人，不能同时使用 |
| `--yes`、`--upgrade`、`--reinstall` | 确认全局安装。按需更新或重装，二者互斥 |
| `-o`、`--output`、`--agent` | 全部命令默认输出表格，可选 table、json。紧凑 JSON 使用 --agent，不能同时指定输出格式 |

### 说明

使用本机通信工具账号，无需登录平台或选择业务。请先确认管理员已配置通信工具。用 `ml message status` 查看工具名、安装和登录状态。搜索输出包含姓名、账号和部门，或群号、群名和群主。Windows 自动安装需要 Node.js、npm 和企业启用的安装源，核对仓库和证书设置后再加 `--yes`。已安装时默认不重复安装。登录时在独立 CMD 窗口完成认证，默认最长等待 300 秒。通信工具提示可自动刷新时，由查询或发送命令触发刷新。发送前仍核对身份，身份不一致时停止。

在 Windows DSH 会话内用 `pick` 切换联系人和群组，输入关键词按回车或点击搜索，核对账号和部门或群号和群主后单选。长正文可以展开、收起和复制。选择只返回接收对象，不发送消息。独立交互终端可按编号选择。缺少选择通道时请核对查询结果，缺少确认通道时请检查插件或在交互终端操作。

在 DSH 中可直接说“给研发群发送消息，下午三点开会”。会话卡片优先匹配常用对象，联系人和群组各保留 100 条，默认显示最近使用的 10 条，输入关键词可搜索全部记录。切换登录账号后，在线核验前可能显示旧列表，请在线搜索并核对接收对象。搜索失败可原地重试，群内提醒可选择一位成员或所有人。点击「确认发送」后才会发送。

独立终端中，直接指定账号的个人消息默认立即发送。群消息、根据选择结果发送或需要预览的个人消息应由本人在卡片确认，普通终端按提示输入小写 `yes`。每次向一个对象发送一条文本、一张图片或一个文件。附件必须是本地可读的普通文件，卡片只显示文件名，不展示内容、大小及目录。附件变化后请重新核对。原生工具使用命令行参数传递正文或附件路径，请勿发送敏感信息。成功回执不代表已读。若结果未知，请先在通信工具核对，避免重复发送。

### 示例

以下重定向示例在 Windows CMD 中执行，`message.txt` 为本地 UTF-8 正文文件。将账号、群号和发送人 UID 替换为核对后的实际值。

```text
ml message status
ml message install --yes
ml message login
ml message search person "张三" --select
ml message search group "项目组"
ml message pick "项目组" --type group --text-stdin < message.txt
ml message send user ACCOUNT --text "请确认会议时间" --confirm
ml message send group GROUP_ID --sender-uid UID --at ACCOUNT --text-stdin < message.txt
ml message pick --type group --file "LOCAL_FILE_PATH"
ml message send user ACCOUNT --image "LOCAL_IMAGE_PATH" --confirm
ml message send user ACCOUNT --file "LOCAL_FILE_PATH" --confirm
ml message send group GROUP_ID --image "LOCAL_IMAGE_PATH"
ml message send group GROUP_ID --file "LOCAL_FILE_PATH"
```

## 内网 Wiki 文档

### 命令格式

```text
ml wiki status [-o table|json | --agent]
ml wiki login [-o table|json | --agent]
ml wiki logout [-o table|json | --agent]
ml wiki install [--reinstall] [--yes] [-o table|json | --agent]
ml wiki get URL [-o text|json | --agent]
```

### 参数与选项

`status`、`login` 和 `logout` 无需位置参数，默认显示状态表格。`install` 默认显示结果表格，`--reinstall` 允许重新执行同版安装，`--yes` 跳过安装确认。使用 JSON 或 Agent 模式实际安装前须先确认并加 `--yes`。`get` 的 `URL` 为必填的内网 Wiki 文档 HTTPS 地址，默认输出标题、来源和正文。用引号包住完整链接。`-o` 或 `--output` 选择输出格式，不能与紧凑 JSON 选项 `--agent` 同用。

### 说明

五条命令均无需登录平台或绑定业务。直接运行 `get` 即可自动检查 wiki-cli 安装和登录状态，当前 Wiki 账号须有文档访问权限。仅需排查工具时运行 `status`。若找不到工具，请检查 PATH 或按提示的安装指南操作。未认证时执行 `ml wiki login`。独立的 Windows CMD 窗口会先显示 `wiki auth login` 并自动执行，无需按回车。请等到窗口提示后再输入工号和密码。已认证时直接返回。无法打开窗口时可在本机手动执行 `wiki auth login` 或 `wiki auth token`。

登录期间每 3 秒检查一次认证状态，默认最多等待 300 秒。关闭窗口后会立即复查。成功后可继续读取文档。若用户取消或超时，可用 `ml wiki status` 核实。仅查询状态或读取文档不会自行弹窗。

`ml wiki logout` 清除本机 wiki-cli 保存的登录凭据，不影响 WiseRec 平台登录。退出成功时显示“已清除”，JSON 中的 `status` 为 `logged_out`。下次读取内网 Wiki 需重新认证。若未确认清除，请用 `ml wiki status` 检查登录状态。

在 Windows 上安装前请确保 Node.js、npm 和 npx 可用。确认后，独立窗口会全局安装市场插件，设置 npm 的 `@aimarket` 源，安装 wiki-cli 并验证结果。升级遇到包名变更时会先卸载旧包。已满足要求时跳过安装，不自动降级。重装会重新执行安装命令，不会强制卸载当前包。

安装默认最多等待 600 秒。任一步骤失败即停止，已完成的更改会保留。请按提示打开手动安装指南，未提供链接时联系管理员。手动安装后运行 `ml wiki status` 复查。安装与登录分开进行。

不支持的地址不会调用 wiki-cli。读取成功时 JSON 中的 `content` 是原文，来源地址省略查询串和锚点。状态未就绪或读取失败时命令返回非零退出码，可查看 JSON 的 `status` 了解原因。

### 示例

```powershell
ml wiki status
ml wiki install
ml wiki install --reinstall
ml wiki login
ml wiki get "URL"
ml wiki get "URL" -o json
ml wiki logout
```

## 共享 Wiki 知识库

### 命令格式

```text
ml kb list [-o table|json | --agent]
ml kb page list [--kb NAME_OR_ID] [--page N] [--page-size N] [-o table|json]
ml kb search QUERY... [--kb NAME_OR_ID | --all-kb] [--limit N] [--include-content N] [-o table|json | --agent]
ml kb page show SLUG [--kb NAME_OR_ID] [-o text|json]
ml kb file list [--kb NAME_OR_ID] [--page N | --all] [--page-size N] [-o table|json]
ml kb file download KNOWLEDGE_ID --kb NAME_OR_ID [--file LOCAL_PATH]
```

### 参数与选项

`--kb` 接受可见库的名称或 ID。省略时使用默认库，仅有一个可见库时可自动选择。页码从 1 开始，每页默认 20 条、最多 50 条。搜索的 `--limit` 按库计算，每库默认 5 条，范围 1～20。通过 `-o json` 获取结构化结果。

`search` 接受 1～3 个独立关键词，每个最多 512 个字符，匹配任意一个即可。含空格的词加引号。加 `--all-kb` 搜索所有可见的正式库和灰度库，忽略默认库，不能与 `--kb` 同用。

`--include-content` 指定每库附带正文预览的条数，默认 0（仅摘要），范围 0～3，不能超过 `--limit`。`page show` 的 `SLUG` 可从页面列表或搜索结果获取。

`file list` 默认从第 1 页开始，每页最多扫描 50 个知识条目，默认 20 个。加 `--all` 可自动翻页，不能同时指定 `--page`；保留同名文件的独立条目。`file download` 必须指定 `--kb` 和列表中的知识条目 ID，可用 `--file` 指定保存路径，父目录须已存在。

### 说明

打包启用知识库后，在当前终端或 DSH 会话中绑定受支持环境、登录并选中业务即可申请查询。账号授权、环境禁令和准入规则仍然生效。普通员工读取正式库；灰度名单中的账号还可以读取灰度库。同一网关下，已通过准入的同名账号跨环境共享知识库和文件授权。两者均仅能查看已发布页。目录表格显示页码、每页条数和总条数，目录与搜索表格保留完整 slug 供复制。查询记录进入审计。候选窗口已满时可细化关键词。页面正文最多预览 64 KiB，截断时显示提示与来源。

全库搜索需要列库权限，附带正文需要页面查看权限。多关键词、全库或附带正文时按库展示结果，JSON 的 `results` 包含各库候选和来源，`coverage_complete` 表示是否已查完目标库。窗口已满可单独补搜精确词。预览省略或来源不完整时，用对应库的 ID 和 slug 查看详情。

`ml kb list` 在名称后显示类型。支持彩色的终端用绿色标出正式库，用橙色标出灰度库。类型缺失或无法识别时显示 `-`。列表中有灰度库时，表格下方会提示一次如何向全员开放内容。使用 `-o json` 或 `--agent` 可读取 `kb_type`（`public` 为正式，`preview` 为灰度），两种输出均不附加提示，且不能同时使用。

文件列表和下载分别需要按账号和知识库授予的权限。列表仅显示有原文件的条目，包含完整的知识条目 ID、文件名、目录、字节数和北京时间更新时间。分页时，某一页可能没有文件，表格提示或 JSON 的 `has_more` 为真时可继续翻页；全量 JSON 返回文件数组 `items`。下载默认以原文件名保存到当前目录，同名自动加序号，成功后显示实际路径和字节数。网关可限制单个文件的大小。

### 示例

```shell
ml kb list
ml kb list -o json
ml kb page list --kb KB_ID --page 1
ml kb search "训练超时" --kb KB_ID -o json
ml kb search "显存不足" "OOM" --all-kb --include-content 2 --agent
ml kb page show concept/rag --kb KB_ID
ml kb file list --kb KB_ID --all -o json
ml kb file download KNOWLEDGE_ID --kb KB_ID --file REPORT.xlsx
```


## 组件包管理

### 命令格式

```text
ml component-pkg list [--name NAME] [--version COMPONENT_VERSION] [--type java|python|mix] [--page N] [--page-size N] [-A]
ml component-pkg clodeye-pkg list [--wise-eye-service-id ID] [--module-name NAME] [--domain DOMAIN] [--source ""|aiexplore|aiexploreForPipeline] [--version FILE_VERSION] [--page N] [--page-size N] [--no-input]
ml component-pkg import
ml component-pkg import --name NAME --version COMPONENT_VERSION --type java|python|mix --service-id ID --module-name NAME --domain DOMAIN --file-version FILE_VERSION --sha256 SHA256 [--source ""|aiexplore|aiexploreForPipeline] [--enabled=true|false] [--description TEXT] [--dry-run] [--yes]
```

### 参数与选项

- 两个列表的 `--page` 默认 1，`--page-size` 默认 10，最多 200 条。
- `component-pkg list` 默认查当前租户的 Java 组件包。超级管理员或超级管理员只读账号可用 `-A`（`--all-business`）查当前环境的全部租户。
- 云眼列表根据服务、模块、云眼领域、来源和软件包版本筛选。来源值与接口 `envType` 一致，可用 `""`（生产，默认）、`aiexplore`（探索门户 Portal）和 `aiexploreForPipeline`（探索云龙流水线）。省略版本时查询所有版本。
- 导入时 `--version` 是组件包版本，`--file-version` 和 `--sha256` 取云眼列表中同一条记录。名称以英文字母开头，其余字符可用英文字母、数字、下划线、连字符和点；版本可用英文字母、数字、点和连字符。Java 可用 `--enabled=true` 启用，默认不启用；Python 和 Mix 省略此项。描述选填。

### 说明

WiseRec 和 MLOps 的组件包列表查询均按当前环境的权限策略执行。具备查询权限且未命中限制时直接查询，命中禁止规则时停止。需要人工确认时，须具备对应渠道的授权。在 DSH 中通过 Windows WiseRec 插件核对环境、租户和命令，使用 `-A` 时注意「全部租户」提示，在 60 秒内选择「仅允许本次」。在普通终端中手动输入小写 `yes`。翻页和使用 `--agent` 时同样适用。

先登录并选择业务。在终端无参数运行云眼列表时，可以按编号选择服务、模块、领域和来源，回车采用默认来源生产。带参数查询时，省略 `--source` 直接使用生产，缺少 `--domain` 时按候选选择领域。使用 `--no-input`、`--agent` 或以 JSON 查询时，缺少筛选条件会返回相应候选，以便继续填写。在 WiseRec 和 MLOps 中，补齐服务、模块和领域后，`--agent` 的 `total` 表示符合筛选条件的软件包总数。列表的时间按北京时间展示；组件包列表原样显示类型，例如 `java`、`python`、`mix`。状态显示废弃、启用、未启用或已导入，大小沿用平台返回值。

在终端直接运行 `ml component-pkg import`，输入名称和版本后立即查重。若同名同版本已存在，按提示重新填写两项。查重通过后选择组件包类型，再从云眼列表按编号选取软件包。可用 `n` 和 `p` 翻页，`b` 返回修改筛选。CLI 自动填写选中记录的版本和 SHA256。

脚本和 Agent 可显式传入全部必填项。导入的 `--service-id` 对应云眼列表的 `--wise-eye-service-id`。`--dry-run` 只预览，实际导入可传 `--yes` 跳过普通提示，环境要求的人工确认仍须完成，成功后返回组件包 ID。需要结构化输出时，选用 `--agent` 或 `-o json`。

参数错误、接口错误和需要重新输入的提示均以 `[错误]` 开头，写入标准错误。支持颜色的终端会显示红色，重定向或设置 `NO_COLOR` 时显示纯文本。

### 示例

```bash
ml component-pkg import
ml component-pkg clodeye-pkg list
ml component-pkg clodeye-pkg list --wise-eye-service-id SERVICE_ID --module-name MODULE_NAME
ml component-pkg clodeye-pkg list --wise-eye-service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --source aiexplore --agent
ml component-pkg import --name NAME --version COMPONENT_VERSION --type java --service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --source aiexplore --file-version FILE_VERSION --sha256 SHA256 --dry-run --agent
# 在 DSH 中核对当前业务并确认查询
ml component-pkg list --name NAME --version COMPONENT_VERSION --type java --agent
```

## 数据任务列表

### 命令格式

```text
ml data-task list [--name NAME] [--exact] [--category CATEGORY] [--create-user USER] [--update-user USER] [--sort-field FIELD] [--sort-order ORDER] [--page N] [--page-size N] [-A] [-o table|json]
ml data-task list [OPTIONS] --agent
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `--name NAME` / `--exact` | 按任务名称筛选，配合 `--exact` 精确查询 |
| `--category CATEGORY` | 指定一个任务类型代码，可选 `data_export`、`data_import`、`spark_jar`、`py_spark`、`spark_sql`，默认查询全部五种 |
| `--create-user USER` / `--update-user USER` | 按创建者或修改者账号筛选，默认不限 |
| `--sort-field FIELD` | 可选 `taskName`、`updateUser`、`updateTime`、`latestRunTime`、`createUser`、`createTime`。省略时传 `null`，由服务端决定排序字段 |
| `--sort-order ORDER` | `ascend` 升序或 `descend` 降序。省略时传 `null`，由服务端决定排序方向 |
| `--page N` / `--page-size N` | 默认第 1 页、每页 10 条。页码从 1 开始，每页可设为 1 至 200 条 |
| `--all-business` / `-A` | 查询当前环境的全部租户，需超级管理员或超级管理员只读权限 |
| `--output` / `-o`、`--agent` | 使用表格、完整响应 JSON 或 Agent 分页 JSON，`--agent` 单独使用 |

### 说明

先选择环境、登录并选择业务。默认查询当前租户。表格完整显示任务 ID，根据任务类型和调度状态代码显示中文或对应名称，时间按北京时间 `YYYY-MM-DD HH:mm:ss` 显示。支持颜色的终端中，调度启动显示为绿色，调度停止显示为黄色。重定向输出或设置 `NO_COLOR=1` 时显示纯文本。空值显示 `-`。`--agent` 的 `items` 保留类型和状态原码，`fields` 提供映射，`total` 为全部匹配条数。跨租户结果按 `businessId` 区分。

### 示例

```bash
ml data-task list
ml data-task list --name TASK_NAME --exact --category spark_jar
ml data-task list --create-user USER --sort-field updateTime --sort-order descend
ml data-task list -A --page 2 --page-size 50 --agent
```

## 数据任务详情

### 命令格式

```text
ml data-task detail TASK_ID [-o table|json]
ml data-task detail TASK_ID --agent
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `TASK_ID` | 必填，数据任务 ID，可从 `ml data-task list` 获取 |
| `--output` / `-o` | `table` 显示详情表格，`json` 返回完整接口响应 |
| `--agent` | 返回紧凑 JSON，包含基本信息 `taskInfo`、上游 `up`、下游 `down` 和字段说明 `fields`。单独使用 |

### 说明

先登录并选定任务所属业务。若从跨租户列表找到任务，先切换到该任务所属业务再查询。

详情展示租户、团队、任务名称和直接上下游依赖。依赖表沿用训练任务依赖表的列，任务类型代码 `3` 显示为「数据任务」。普通依赖的周期步长显示 `-`，DataOps 子数据域仅在关联任务类型为 DataOps 任务时显示。无依赖时提示暂无对应依赖。Agent 输出保留字段原值，没有上游或下游时对应数组为 `[]`。

### 示例

```bash
ml data-task detail TASK_ID
ml data-task detail TASK_ID --agent
ml data-task detail TASK_ID -o json
```

## 数据任务依赖查询

### 命令格式

```text
ml data-task dependency up TASK_ID [-o table|json]
ml data-task dependency down TASK_ID [-o table|json]
```

### 参数与选项

| 参数或选项 | 用途 |
| --- | --- |
| `TASK_ID` | 必填，数据任务 ID，可从 `ml data-task list` 获取 |
| `--output` / `-o` | `table` 显示单张依赖表，`json` 将所查方向的记录放在 `items` |
| `--agent` | 返回紧凑 JSON，`items` 为所查方向的记录，`fields` 提供字段和枚举说明。单独使用 |

### 说明

登录并选定任务所属业务。用 `up` 查看当前任务直接依赖的任务，用 `down` 查看直接依赖当前任务的任务。单表沿用数据任务详情中的依赖列和文案；没有依赖时提示暂无对应依赖，JSON 的 `items` 返回空数组。需要同时查看基本信息和两个方向时，用 `ml data-task detail TASK_ID`。

### 示例

```bash
ml data-task dependency up TASK_ID
ml data-task dependency down TASK_ID --agent
ml data-task dependency up TASK_ID -o json
```
