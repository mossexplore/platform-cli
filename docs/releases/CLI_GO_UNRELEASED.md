# Go CLI 待发布源码变更

新增 `ml train dependency up TASK_ID` 和 `ml train dependency down TASK_ID`。登录并选定业务后，可查询训练任务的上游依赖或下游任务。每次只查询首页，按每页 1000 条请求。表格完整显示任务 ID 和子数据域 ID，另可使用 `-o json` 或 `--agent`。

依赖查询表格显示依赖类型和错误处理的中文文案。`--agent` 保留原值，并在 `fields` 提供映射。

命令格式、输出说明和示例见 [WiseRec CLI 使用手册](../guides/WiseRec%20CLI%20使用手册.md#11-训练任务)。

新增 `ml model trace MODEL_NAME [MODEL_VERSION]`，按当前业务中的模型名称和版本定位唯一模型，汇总模型来源、训练详情及上下游依赖。支持表格、JSON 和 `--agent`。来源为空时终止流程，上下游在查询成功时可为空。

`ml model trace` 和 `ml train detail` 的表格标题增加编号。支持配色的终端以粗体亮青色显示一级标题，以普通亮青色显示二级标题。

执行前需登录、选择业务，并获授权查询模型列表、模型来源、训练详情及上下游依赖。命令和输出说明见 [WiseRec CLI 使用手册](../guides/WiseRec%20CLI%20使用手册.md#20-模型查询)。
