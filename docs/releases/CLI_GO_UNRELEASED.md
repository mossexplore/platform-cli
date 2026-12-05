# Go CLI 待发布源码变更

新增 `ml train dependency up TASK_ID` 和 `ml train dependency down TASK_ID`。登录并选定业务后，可查询训练任务的上游依赖或下游任务。每次只查询首页，按每页 1000 条请求。表格完整显示任务 ID 和子数据域 ID，另可使用 `-o json` 或 `--agent`。

依赖查询表格显示依赖类型和错误处理的中文文案。`--agent` 保留原值，并在 `fields` 提供映射。

命令格式、输出说明和示例见 [WiseRec CLI 使用手册](../guides/WiseRec%20CLI%20使用手册.md#11-训练任务)。
