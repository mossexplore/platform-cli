# 模型发布（输出）

WiseRec 和 MLOps 均支持。登录并选择业务后可只读查询。用户说“输出”“训练产物”“模型发布”或询问某个输出是否发布时，先定位输出，再查对应版本。

## 从训练到发布

每次训练都有一条[执行记录](training.md)。执行过程依次为预先准备训练数据 → 算法加载 → 引用离线模型 → 创建训练任务 → 执行训练任务 → 模型导出 → 数据清理。

模型导出阶段管理训练生成的模型文件。一个输出可以包含多个输出版本。模型发布将训练产物推送到模型列表，管理台可添加发布策略。发布后用 [ml model list](deployment.md) 查询模型，部署是独立操作。这两条查询命令不会发布模型、修改策略或部署服务。

## 定位输出

```powershell
ml model-publish list --name OUTPUT_NAME --exact --agent
ml model-publish list --name OUTPUT_NAME_1 --name OUTPUT_NAME_2 --agent
ml model-publish list --updater USER --agent
```

单个名称默认模糊查询，完整名称加 --exact，多个名称重复传 --name 自动精确查询。每项不得为空或含英文逗号、换行。按[范围及名称定位规则](lists.md)处理重名和无匹配。仅输出列表支持 -A，按主 Skill 要求先核对跨租户权限。跨租户命中后核对 businessId，确认当前业务与目标一致再查询版本。

## 判断版本状态

从目标输出的 items[].modelId 取 OUTPUT_ID。不要用训练任务 ID、作业 ID 或模型列表中的模型 ID 替代，也不要凭同名推断训练关联。已有输出 ID 时直接查版本。

```powershell
ml model-publish version list OUTPUT_ID --agent
```

- status 为 0、1、2 分别表示未发布、已发布、训练失败。其他值显示未知。训练成功或上传完成均不能证明已发布。
- uploadStatus 为 0、1、2、3、4 分别表示完成、上传中、上传失败、待处理、取消，其他值显示未知。
- exportType 为 stream 表示流式，其他值含 null 表示批式。dependVersion 为 null 表示全量，非 null 含 false、0 表示增量，字段缺失时训练模式未知。
- modelVersion 是版本名称，versionId 是输出版本 ID。不要把返回的第一条直接当成最新版本。
- 两个列表都默认第 1 页、每页 10 条，--page-size 最大 200。用户要求全部时按 total 和返回条数继续翻页，再汇总结论。
