# Go CLI 模型发布命令设计方案

## 业务范围

WiseRec 和 MLOps 均支持。登录并选择业务后，在「模型与服务」下使用 `ml model-publish` 查询模型发布（输出）。每次训练都有执行记录，依次经过预先准备训练数据、算法加载、引用离线模型、创建训练任务、执行训练任务、模型导出、数据清理。模型导出阶段管理训练生成的模型文件，一个输出可以有多个版本。模型发布负责将训练产物推送到模型列表，也可在管理台配置发布策略。发布后通过 `ml model list` 查询模型，部署是后续独立操作。

本期只读，不执行发布、修改策略或部署。Skill 应区分执行记录、输出、输出版本和模型列表中的模型，不混用各自 ID，不根据训练成功或上传完成推断已发布。

## 公共约定

两个 POST 均基于当前环境 api_endpoint，请求头 businessid 使用该环境 business.json 的 selected.businessId。请求体 businessId 默认同值。--page 从 1 开始，--page-size 默认 10，范围 1～200，分别映射 pageIndex、pageSize。检查 result.code，列表取 result.models，总数取 result.count。

默认表格时间按 UTC+8 展示为 YYYY-MM-DD HH:mm:ss，大小按 1024 进制转换，4096 展示为 4.00K。-o json 保留完整原始响应。--agent 与 -o 互斥，时间按北京时间展示，保留原始枚举值、字节数、分页、枚举说明和业务标识。

## 模型发布列表

```bash
ml model-publish list --name OUTPUT_NAME --exact
ml model-publish list --name OUTPUT_NAME_1 --name OUTPUT_NAME_2
ml model-publish list --updater USER -A
```

POST /ai/backend/mtp/offlinemodel/queryList。无名称时 inputName 和 modelName 均为空串。单个 --name 默认模糊匹配，两个字段均为原名。--exact 必须带名称，单名复制为两项。多名自动精确匹配，inputName 用换行拼接，modelName 用英文逗号拼接。拒绝空名称及包含换行或英文逗号的单项。--updater 映射 updater，默认空串。-A/--all-business 仅供超级管理员或超级管理员只读权限使用，请求体 businessId 为 null，头不变，表尾追加业务编码。

其余固定请求字段如下。

```json
{
  "teamId": "", "scene": "", "subScene": "", "owner": "",
  "tags": null, "tagsList": [], "noticeTime": [], "updateNoticeTime": [],
  "private": false, "thresholdFlag": "ALL", "bucketName": "",
  "updateStatus": "", "lessUpdateTime": "", "sharing": false
}
```

| 输出ID | 输出名称 | 业务场景 | 创建者 | 修改者 | 更新时间 | 大小 | 描述 |
|---|---|---|---|---|---|---|---|
| modelId | modelName | scene | owner | updater | updateTime | fileSize | description |

首列固定 36，完整显示。Agent 始终保留 businessId。空表提示「暂无模型发布记录」。

## 输出版本列表

```bash
ml model-publish version list OUTPUT_ID --page-size 50
ml model-publish version list OUTPUT_ID --agent
```

POST /ai/backend/mtp/offlinemodel/version/queryList。使用输出列表的 modelId 作为必填 OUTPUT_ID，传入 modelId，另传 businessId、allStatus=true 和分页字段。仅在当前业务查询。

| 输出名称 | 模型版本 | 创建时间 | 导出方式 | 上传状态 | 状态 | 训练模式 | 大小 | 来源 | 存储桶 |
|---|---|---|---|---|---|---|---|---|---|
| modelName | modelVersion | createTime | exportType | uploadStatus | status | dependVersion | fileSize | source | bucketName |

- exportType 为 stream 显示流式，其余含 null 显示批式。
- uploadStatus 为 0、1、2、3、4 分别显示完成（绿色）、上传中（蓝色）、上传失败（红色）、待处理（橙色）、取消（灰色），其他值显示未知（灰色）。
- status 为 0、1、2 分别显示未发布（黄色）、已发布（绿色）、训练失败（红色），其他值显示未知（灰色）。Agent 和 JSON 保留原始状态码。
- dependVersion 为 null 显示全量，非 null 含 false 和 0 显示增量，缺失显示横线。
- Agent 另保留 versionId、modelId、businessId。空表提示「暂无输出版本」。

## 验收

覆盖两种管理台、请求头与请求体、名称组合、跨租户、分页边界、空列表、枚举兜底、时间大小及三种输出。检查命令树、80 列和宽终端帮助，核对手册及 Skill 索引。实际业务联调与模拟接口测试分开记录。
