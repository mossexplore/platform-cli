# 模型构建对象定位

仅限 WiseRec。普通查询沿用当前登录环境和业务。一个离线实验可以有多个 Trial。普通训练任务见[训练参考](training.md)。定位对象后，按[执行记录和节点日志](model-build-execution.md)选择执行记录和输出方式。

模型构建仅用 `ml model-build exp` 和 `ml model-build ct`。持续训练执行列表和最新详情传 `--name` 时由 CLI 关联查询 `ct list`，已知 ID 时直接传 ID。受控关联查询随本次命令一并确认，权限拒绝立即停止，原样展示错误。

## 根据已有信息选择入口

| 已有信息 | 下一步 |
| --- | --- |
| 离线实验名称 | 查询实验列表，核对 `items[].projectName`，取 `projectId` |
| 离线实验 ID | 直接用 `PROJECT_ID` 查询 Trial 列表 |
| 仅有 Trial 名称 | 先从上下文确定所属实验，缺少时只询问实验名称或 ID |
| Trial ID | 查执行情况时直接用 `TRIAL_ID`，无需反查实验或持续训练 |
| 持续训练名称或 ID | 查当前业务的持续训练，执行列表和最新详情支持完整名称 |
| 已知执行记录 ID 和对象类型 | 直接按 `JOB_ID` 查指定详情，不重新查最新记录 |

## 按名称查找离线实验和 Trial

`exp list` 和 `ct list` 仅支持用 `--name` 筛选名称，不支持 `--exact`。分别核对完整的 `projectName` 和 `experimentName`。`exp trial list` 不支持这两个选项，在所属实验的 Trial 列表中核对 `experimentName`。

例如“看一下实验 A 中 Trial B 的执行情况”。先用 A 作为 `PROJECT_NAME`，定位后再传返回的 `projectId`。以下命令分步执行，替换占位符后再运行。

```powershell
ml model-build exp list --name "PROJECT_NAME" --agent
ml model-build exp trial list PROJECT_ID --agent
```

1. 实验名称筛选是模糊匹配，先核对完整的 `projectName`。实验列表使用 `-A` 前按[查询范围与名称定位](../SKILL.md#查询范围与名称定位)核对范围和权限。Trial 仅查当前业务，继续前核对业务归属。
2. Trial 列表不支持 `--name`。在 `items[].experimentName` 中匹配 B，取该行的 `experimentId` 作为 `TRIAL_ID`。类型和状态码按 `fields` 解释。
3. 两种列表默认第 1 页、每页 10 条，最多 100 条。普通浏览只展示默认页。只问实验或 Trial 数量时用 `--page-size 1 --agent`，取顶层 `total`。单个实验的 `experimentCount` 表示该实验的 Trial 数量。按名称定位特定实验或 Trial 时，按需递增 `--page`，核对所有候选后再判定唯一或不存在。总数缺失或矛盾时查至不足一页或空页。遇到重复页或查询失败时说明未查范围。表格页脚的本页条数不能代表总数。
4. 先精确匹配，无精确结果再尝试包含匹配。唯一包含匹配时告知完整名称。多个候选列出序号、名称、ID、创建者、创建时间及可用状态，等用户选择，不默认取第一条或最新创建的记录。

## 克隆离线实验

克隆只创建实验副本，不复制 Trial。先预览，用户授权具体目标后才能提交。查询请求不执行克隆。

```powershell
ml model-build exp clone PROJECT_ID --name NEW_NAME --dry-run --agent
# 跳过普通提示，环境强制确认仍由用户完成。预览与实际提交分别鉴权
ml model-build exp clone PROJECT_ID --name NEW_NAME --yes --agent
```

## Trial 与持续训练的关联

| 用户要查的对象 | 操作 |
| --- | --- |
| Trial 自身，包括已转换的 Trial | 用 `ml model-build exp trial exec`。执行列表与最新详情用 Trial ID，不支持 `--name` |
| 是否已转、转成了哪个持续训练 | 根据 Trial 列表的关联字段回答 |
| 转换后的持续训练 | 按[关联查询步骤](#trial-与持续训练的关联)核对完整名称，取得持续训练 ID 后使用 `ml model-build ct exec` |
| 直接指定的持续训练 | 使用 `ml model-build ct exec`，执行列表和最新详情可按 ID 或完整名称查询 |

离线实验中的每个 Trial 都可以转为持续训练。所有持续训练都来源于 Trial，转换后可在当前业务的持续训练列表中查到。查询 Trial 列表本身不会触发转换。

| Trial 列表字段 | 含义及查询方式 |
| --- | --- |
| `experimentName` | Trial 自身的名称，不能用它推断持续训练名称 |
| `associateContinuousTrainName` | 转换后的持续训练名称，对应持续训练列表的 `items[].experimentName` |
| `hasContinuousTraining` | 关联名称非空时为 true。名称为 null、空字符串或缺失时为 false，表示未转持续训练，跳过关联查询 |

用户只问是否已转或关联名称时，直接根据 Trial 列表回答。只有 Trial ID 且缺少关联字段时，先从上下文确定所属离线实验，必要时询问实验名称或 ID，再按 Trial ID 匹配列表记录。用户要查看转换后的持续训练时，按以下步骤查询。

1. 从目标 Trial 取 `associateContinuousTrainName` 的完整值作为 `TRAIN_NAME`，在同一环境和业务中查询。

   ```powershell
   ml model-build ct list --name "TRAIN_NAME" --agent
   ```

2. 按需翻页，禁止用部分名称或同名 Trial 反推关联。核对返回的 `items[].experimentName` 与关联名称完全一致。若有重名，列出候选 ID 供用户选择。若未匹配，说明已有名称但当前查询未找到对应记录，不能据此判定未转换。
3. 查询持续训练的执行记录、链路或日志时，使用匹配记录的 `experimentId` 作为 `EXPERIMENT_ID`。查询原 Trial 的执行情况时，仍使用 Trial 自身的 `experimentId` 作为 `TRIAL_ID`。

例如，“这个 Trial 为什么失败”查原 Trial 的执行详情。“这个 Trial 转为持续训练后为什么失败”先按关联名称找到持续训练，再查该持续训练的执行详情。

## 直接查询持续训练

```powershell
ml model-build ct list --name "TRAIN_NAME" --agent
ml model-build ct list --name "TRAIN_NAME" --type streaming --creator USER --updater USER --agent
```

仅在 WiseRec 查询当前业务。支持 `--creator`、`--updater` 和名称筛选，类型只接受 `batch`、`streaming`。默认第 1 页、每页 10 条，最多 100 条。结果在 `items`，类型代码和调度布尔值可按 `fields` 解释。流量类型 `EXPERIMENT` 为实验流量，`MAIN` 为主流量，空值表示接口未提供。`returnedCount` 是当页实际条数，接口总数和记录矛盾时省略 `total`。需要完整接口响应时用 `-o json`。

用首列「持续训练ID（experimentId）」作为 `EXPERIMENT_ID`。仅在查询持续训练的执行列表或最新详情时，可用完整名称代替 ID。按名称查询需要持续训练列表权限，重名时核对候选并改用 ID。仅有持续训练名称时不能推断原 Trial 的名称或 ID。

## 多轮对话

保留环境、业务、对象类型、所属实验、已选对象 ID、候选顺序及已确定的执行记录。缺少必要信息时只询问缺少的部分。

| 用户连续提问 | 处理 |
| --- | --- |
| “列出实验 A 的 Trial” | 记住所属实验和实际展示的候选顺序 |
| “打开第二个的最新链路” | 取第二个 Trial 的 ID。需要后续跟踪时，先用结构化最新详情取得 `experimentJobId`，再按该 ID 打开指定详情 |
| “为什么失败？再看上游日志” | 保持 Trial 和同一个 `experimentJobId`，重新核对每个节点的作业 ID |
| “它转成的持续训练也失败了吗？” | 依据原 Trial 的关联名称切换到持续训练，独立定位其执行记录，不沿用 Trial 的执行或节点 ID |

环境、业务或目标改变时，重新定位受影响的对象。若指代不清或缺少上次的候选顺序，先确认目标。
