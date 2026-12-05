# Go CLI 1.1.4 源码变更

新增 `ml model trace MODEL_NAME [MODEL_VERSION]`，按当前业务中的模型名称和版本定位唯一模型，汇总模型来源、训练详情及上下游依赖。支持表格、JSON 和 `--agent`。来源为空时终止流程，上下游在查询成功时可为空。

执行前需登录、选择业务，并获授权查询模型列表、模型来源、训练详情及上下游依赖。命令和输出说明见 [WiseRec CLI 使用手册](../guides/WiseRec%20CLI%20使用手册.md#20-模型查询)。
