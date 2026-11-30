# Go CLI 展示字段与枚举映射设计方案

> 状态：已实施，验收范围见第 7 节
>
> 适用范围：`cli-go/` 全部查询与展示类命令，以及 `skill/wiserec-platform/` 对 `--agent` 输出的消费约定

---

## 1. 背景与现状分析

在平台接口与 CLI 交互中，后端返回的数据往往面向机器存储与协议传输，与人类阅读习惯存在天然差异。例如：

- **枚举码转业务描述**：`COMPLETED` 展示为 `执行完成`，`FAILED` 展示为 `执行失败`，日志归档状态 `0`/`1`/`2` 展示为 `归档中`/`归档成功`/`归档失败`；
- **数值与单位换算**：`runningTime` 原值为分钟（`157` → `2h37min`），`waitTime` 原值为秒（`3631` → `1h0min31s`），`fileSize` 原值为字节（→ `B/K/M/G`）；
- **时间格式与时区转换**：ISO/UTC/毫秒时间戳统一转换为北京时间 `YYYY-MM-DD HH:mm:ss`；
- **空值与语义补全**：空值或 `null` 在表格中展示为 `-`，零值保留原样。

### 当前 `cli-go` 存在的问题

1. **枚举定义分散、重复维护**

   目前展示映射分散在多个文件的局部 `map[string]string` 与 `switch` 中，例如：
   - `cli-go/internal/command/train_output.go`：`trainStatus` 用于训练历史列表；执行实例表格目前直接显示 `RUNNING`、`QUEUE` 等原始状态码；
   - `cli-go/internal/command/train.go`：`--status` 入参白名单校验与 `--help` 选项说明；
   - `cli-go/internal/command/train_log_display.go`：归档状态 `0`/`1`/`2`、`logResultLabels`；
   - `cli-go/internal/command/sample.go`：`sampleStates`、`sampleLegacyTypes`、`sampleNewTypes`、`START`/`STOP`；
   - `cli-go/internal/command/feature_task.go`：`featureTaskTypes`；
   - `cli-go/internal/command/quality.go`：`qualityTypes`。

   当新增或调整一个枚举时，容易出现“表格改了、参数校验没改、`--help` 没改、Agent 不知道含义”的脱节问题。

2. **`--agent` 模式缺少枚举语义自描述**

   `--agent` 模式在 `items` 中保留了原始机器值（如 `"status": "COMPLETED"`），`agentFields` 已内置了部分时长与大小单位标注（`fileSize`/`pkgSize` 字节、`runningTime`/`queueTime` 分钟、`waitTime` 秒），但对枚举字段的 `fields` 说明仍大多只写了字段名（如 `"status": "状态"`），未附带枚举对照关系。对于不直观的码值（如 `0`/`1`/`2`、`LACK_RESOURCE`、`dps-train`），Agent 要么靠猜测，要么被迫在 Skill 中硬编码背诵。

3. **缺少统一的“原始值 vs 展示值”与“展示层 vs 状态机”边界规范**

   如果不明确规范，后续开发容易误把展示文案写进 JSON 原始字段，破坏现有脚本解析；或者在展示层与业务状态机之间混淆未知码的处理策略。

---

## 2. 设计目标与非目标

### 目标
1. **三层输出契约清晰**：明确 `table`、`-o json`、`--agent` 三种模式对“原始码值”“展示文案”和“已有派生字段”的处理边界。
2. **展示字典单一事实源**：同一领域展示枚举只定义一次，统一驱动表格展示（文案 + 语义色）与 `--agent` 的 `fields` 字典说明；命令行筛选入参按命令与来源显式关联，避免校验与帮助脱节。
3. **展示层前向兼容（Unknown-Safe）**：服务端新增未知枚举值时，展示层不报错、不置空，安全回退透传原值；业务状态机（如下载流程）保持原有严格校验。
4. **低 Token、高自描述的 Agent 体验**：`--agent` 保留原始码值与已有逐行展示字段/派生逻辑，通过顶层 `fields` 按统一策略自描述枚举映射。
5. **渐进式演进**：抽象轻量，支持从训练模块试点，不要求一次性重构全部历史命令。

### 非目标
- 不改变各命令现有的 `-o json` 输出结构、字段类型与原始字段值（保持对现有脚本 100% 向后兼容）；
- 不修改平台后端接口协议；
- 不改变业务状态机对未知状态码的安全保护逻辑（如日志下载遇到未知归档码仍按失败处理）。

---

## 3. 业界通用实践与三层输出契约

参考 `kubectl`、`gh`、`aws`、`gcloud`、`docker` 等主流 CLI 的设计共识，核心原则是**数据层与表现层严格分离**。结合本项目现状，确立以下三层契约：

| 输出模式 | 目标受众 | 输出结构与字段策略 | 枚举/单位/派生处理 | 典型示例（`status`） |
| --- | --- | --- | --- | --- |
| **`table`（默认）** | 人类终端用户 | 人类可读表格（首列 ID 固定 36 列且不截断） | 枚举转中文描述并由渲染层着色；时间转北京时间；数值做单位换算；展示层未知码原样透出 | `执行完成`（绿色） |
| **`-o json`** | 脚本、程序、排障 | **保留各命令现有的 JSON 结构、字段类型和原始字段值**（如训练分页的 `count`/`pageIndex`/`pageSize`/`items`，样本列表的 `source`/`page`/`pageSize`/`total`/`items`） | 不做展示文案替换；命令级回归测试锁定兼容基准 | `"status": "COMPLETED"` |
| **`--agent`** | AI Agent | 紧凑 JSON 列表/对象；保留已有字段裁剪、北京时间转换与派生补算；保留已有后端逐行展示字段（如 `taskStateCn`） | 枚举字段保留原始码值；顶层 `fields` 复用已有单位标注，并按统一策略附带枚举映射 | 见第 5.2 节示例 |

### 为什么 `--agent` 采用“原始码 + 顶层 `fields` 映射”，而非新增每行 `*Label`？

1. **大幅节省 Token**：列表一次返回 20–200 条记录时，枚举对照表在顶层 `fields` 只出现一次，避免每行重复输出 `"statusLabel": "执行完成"`。
2. **保留原始码供逻辑判断**：Agent 可基于稳定码值做过滤、聚合和状态判断（注意：是否可直接作为命令行筛选入参，须遵循第 4.2 节的入参映射规范）。
3. **贴合现有架构**：`cli-go` 的 `output.AgentList` 与 `agentFields` 已具备顶层 `fields` 字典机制，可直接平滑扩展。

---

## 4. 核心架构与数据结构设计

### 4.1 统一展示枚举规范（`EnumSpec`）

建议在 `cli-go/internal/command/` 新增轻量文件（如 `field_spec.go`，控制在 120 行以内），专注声明展示枚举：

```go
type EnumOption struct {
	Code  string // 接口原始码值，如 "COMPLETED"、"0"
	Label string // 人类可读描述，如 "执行完成"、"归档中"
	Color string // 可选：终端语义色，如 "green"、"red"、"yellow"、"blue"
}

type EnumSpec []EnumOption
```

围绕 `EnumSpec` 提供 4 个标准方法：

| 方法 | 作用 | 消费方 |
| --- | --- | --- |
| `Label(code string) string` | 返回对应中文描述；空值返回 `-`，未知值**原样返回 `code`** | `table` 表格渲染、详情页展示 |
| `Color(code string) string` | 返回终端语义色；未知值返回空串（默认色） | `table` 渲染层着色 |
| `FieldDesc(title string) string` | 全量展开生成 `fields` 文本：`"<标题>（CODE1=描述1, CODE2=描述2, ...）"` | 小集合固定枚举的 `--agent` 顶层 `fields` |
| `FieldDescForValues(title string, codes []string) string` | 仅展开本页命中的已知码值映射；无命中已知码时仅返回 `"<标题>"`（不附空括号） | 大集合枚举的 `--agent` 顶层 `fields` |

### 4.2 命令行筛选入参与响应码的显式映射

**重要约束：响应中的原始码值不能一律直接用于命令行传参。** 现有 CLI 存在两类常见差异：
- **响应码集合大于可筛选集合**：例如训练历史列表会返回 `LACK_RESOURCE`，但 `ml train history list --status` 仅接受 `COMPLETED`、`FAILED`、`TIMEOUT`、`CANCELED`。
- **入参枚举与响应码不同名**：例如旧版 `ml sample-task list` 返回 `taskStatus: "START"/"STOP"`，但命令行 `--status` 接受的是 `started`、`stopped`、`all`。

因此，不在 `EnumOption` 上强行塞入单个 `Filterable bool`，而是按**命令 + 来源**显式定义筛选入参规范：

```go
type FilterParamOption struct {
	Input   string   // 帮助中列出的命令行入参值，如 "COMPLETED" 或 "started"
	APICode string   // 请求体提交值，如 "COMPLETED" 或 "START"（为空表示不传过滤）
	Label   string   // 帮助文案说明，如 "执行完成" 或 "启动"
	Aliases []string // 命令已有的其他合法输入，例如质量监控的中文标签
}
```

同一份 `[]FilterParamOption` 同时驱动：
1. 入参合法性校验和现有去重逻辑。在命令现有的校验阶段执行，并按该参数已有的规则规范化后匹配 `Input` 或 `Aliases`；
2. 入参到请求体字段值的转换（`Input -> APICode`）；
3. `--help` 选项说明（确保带空格换行，避免 80 列宽截断）。

训练历史 `--status` 去除首尾空白后按大写码精确匹配，保留重复参数去重及首次出现顺序。质量监控的 `--feature-value-type` 和 `--indicator-type` 沿用去除首尾空白并转大写的处理，继续接受中文标签。例如 `continuous`、` CONTINUOUS ` 和 `连续` 均提交 `CONTINUOUS`。

### 4.3 `--agent` 契约细分：枚举保留原码 vs 已有派生与补算逻辑

`--agent` 模式的数据契约明确拆分为两部分，互不覆盖：

1. **枚举与单位**：
   - 枚举字段在 `items` 中保留原始码值（如 `"status": "COMPLETED"`）；
   - 顶层 `fields` 复用已有单位标注，`fileSize` 和 `pkgSize` 用字节，`runningTime` 和 `queueTime` 用分钟，`waitTime` 用秒。[agent_records.go](../../cli-go/internal/command/agent_records.go#L45-L66)
2. **保留已有字段裁剪、时间转换与派生补算逻辑**：
   - 日期时间沿用现有的北京时间 `YYYY-MM-DD HH:mm:ss` 转换。质量监控的 `latestCycleTime` 若为有效的 `YYYYMMDDHH` 小时分区值，沿用 Agent 输出中的原始值及 JSON 类型；
   - 空值按现有 `hasAgentValue` 规则省略，零值（`0`）与 `false` 保留；
   - 执行实例缺少 `runningTime` 且状态为 `RUNNING` 时，沿用 `fillAgentRunningTime` 从 `createTime` 补算整分钟数（已上报 `0` 保留，排队/非运行实例不补算）；
   - 执行实例缺少 `jobType` 时，沿用 `agentInstance` 以 `taskType` 兜底补齐；
   - 历史记录与分布式角色沿用 `agentHistory` 补算 `plogReady`。

### 4.4 后端展示字段优先（`table` 与 `--agent` 统一口径）

当平台接口本身已返回逐行展示字段（例如新版样本任务的 `taskStateCn`、`taskSubCategoryCn`）时，表格与 `--agent` 必须遵循**同一优先级**，避免同一码值在两端汇报出不同文案：

1. **优先保留并使用后端逐行展示字段**（如 `taskStateCn`、`taskSubCategoryCn`）；
2. **后端展示字段缺失或为空时**，回退使用本地 `EnumSpec`（表格）或顶层 `fields` 映射（Agent）；
3. **本地字典也未命中时**，透传原始码值。

### 4.5 顶层 `fields` 展开策略与嵌套字段规范

为消除文档内部口径歧义，统一规定 `fields` 枚举展开策略如下：

| 枚举类别 | 展开策略 | 空列表（`items: []`）行为 | 未知码行为 | 适用范围示例 |
| --- | --- | --- | --- | --- |
| **小集合固定枚举**（≤ 10 项） | 全量展开（`FieldDesc`） | 仍输出完整枚举说明，保证字典稳定 | 不在 `fields` 编造映射；`items` 透传原码 | 训练历史状态、训练执行实例状态、启停状态、旧版样本任务类型（7 项） |
| **大集合枚举**（> 10 项） | 仅列本页命中已知码（`FieldDescForValues`） | 仅输出纯字段标题（无空括号） | 跳过未知码；若本页全为未知码，仅输出纯字段标题 | 新版样本任务类型（13 项）、特征任务类型 |
| **嵌套数组子字段** | 沿用 `parent.key` 命名风格（如 `roleJobInfo.status`），按子字段枚举规模适用上述两类策略 | 有对应字段定义时按上述规则输出 | 同上 | `roleJobInfo.status` 等 |

### 4.6 终端配色渲染边界与首列 ID 约束

1. **配色时机**。表格渲染层在完成列宽计算和单元格换行后应用 ANSI 颜色。[table.go](../../cli-go/internal/output/table.go)
2. **终端能力与 `NO_COLOR`**。复用现有终端能力检测与 `NO_COLOR` 判断，重定向或非 TTY 输出使用纯文本。[terminal_color.go](../../cli-go/internal/output/terminal_color.go#L13-L17)
3. **首列 ID 宽度约束**：沿用首列 ID 固定 `36` 列宽、不换行、不截断、完整可复制的既有规范。

---

## 5. `--agent` 与 Skill 的协作边界

Agent 理解 `--agent` 输出信息依赖 **“Skill 定义总规则与入参规则 + CLI 响应自带本次数据的 `fields` 说明书”**：

### 5.1 职责划分

| 信息类型 | 归属位置 | 原因 |
| --- | --- | --- |
| **怎么读懂 `fields` 与逐行展示字段**（总规则） | `skill/wiserec-platform/SKILL.md` | 只需一条规则：“回复用户时优先使用记录中的后端中文展示字段（如 `*Cn`），缺失时参考顶层 `fields` 的枚举映射与单位；调用命令传参时必须遵循命令入参规则，不直接把展示文案或不可筛选码值当作参数传入。” |
| **调用命令前必须知道的入参枚举** | `skill/wiserec-platform/references/*.md` + `scripts/skill_index/commands.md.in` | 调用命令前 Agent 看不到响应 `fields`，且部分入参值与响应码不同（如 `started` vs `START`），须在入参文档中明确。 |
| **返回结果中各枚举/单位的展示含义** | CLI `--agent` 响应顶层 `fields` | 按需随命令返回，不调不占上下文 Token；与代码 `EnumSpec` 单一真源绑定，永不脱节。 |

### 5.2 典型运行示例（`ml train history list TASK_ID --agent`）

以下示例节选 `items` 和 `fields` 中与状态、时间和单位相关的字段。

```json
{
  "items": [
    {
      "jobId": "job-001",
      "status": "COMPLETED",
      "createTime": "2026-11-30 10:00:00",
      "runningTime": 157,
      "waitTime": 45
    }
  ],
  "fields": {
    "jobId": "作业ID",
    "status": "状态（COMPLETED=执行完成, FAILED=执行失败, TIMEOUT=超时, CANCELED=取消, LACK_RESOURCE=资源不足）",
    "createTime": "开始时间",
    "runningTime": "执行时长（分钟）",
    "waitTime": "配额等待时间（秒）"
  },
  "pagination": "paged",
  "pageIndex": 1,
  "pageSize": 10,
  "returnedCount": 1,
  "total": 1
}
```

---

## 6. 首批试点与分阶段落地计划

### Phase 1：基础抽象、训练模块试点与文档同步
1. 新增 `cli-go/internal/command/field_spec.go`，实现 `EnumOption`、`EnumSpec`、`FilterParamOption` 及单元测试。
2. 迁移训练模块高频枚举为统一 `EnumSpec`（全量展开策略）：
   - **训练历史状态**（`train_output.go`、`train.go`）：`COMPLETED`、`FAILED`、`TIMEOUT`、`CANCELED`、`LACK_RESOURCE`；同时用 `FilterParamOption` 管理 `train history list --status` 的 4 个可筛选入参；
   - **训练执行实例状态**（`train_output.go`）：为 `train instance list` 表格新增 `RUNNING=执行中`、`QUEUE=排队中`；
   - **训练日志归档状态**（`train_log_display.go`）：运行中分布式作业的角色归档表显示 `0=归档中`、`1=归档成功`、`2=归档失败`，未知码显示原值。`train logs download --agent` 的 `items[].status` 继续表示 CLI 下载结果。下载流程遇到未知归档码时将对应项标记为 `failed`，并返回原因。
3. 在 `train history list --agent` 和 `train instance list --agent` 的 `fields.status` 分别全量展开历史状态和实例状态，复用已有单位标注及 `runningTime`、`jobType`、`plogReady` 派生逻辑。`fields["roleJobInfo.status"]` 在历史列表用历史字典，在实例列表用实例字典。两处都保留角色原码，字典未收录的码按原值解释。历史列表固定声明该字段，实例列表仅在至少一条记录投影出 `roleJobInfo` 数组时声明。
4. 同步文档与 Skill：
   - 更新 `skill/wiserec-platform/SKILL.md` 的“调用铁律”，明确展示优先级与入参传值规则；
   - 核对并同步 `docs/guides/WiseRec CLI 使用手册.md`（严格遵守手册四类小节与无版本信息规范）；
   - 如涉及命令速查变更，修改 `scripts/skill_index/commands.md.in`，运行 `sync_skill_index.py` 重新生成并执行 `--check` 校验。

### Phase 2：样本任务、特征任务与质量监控推广
1. 迁移 `sample.go` 中的 `sampleStates`、启停状态 `START`/`STOP` 及筛选入参 `started`/`stopped`。旧版任务类型全量展开，新版任务类型按本页命中展开；新版继续优先使用 `taskStateCn` 和 `taskSubCategoryCn`。
2. 迁移 `quality.go` 的 `qualityTypes` 与 `feature_task.go` 的 `featureTaskTypes`。质量监控沿用第 4.2 节的筛选输入规则和第 4.3 节的小时分区输出规则。

### Phase 3：开发规范固化
- 后续所有新增命令若涉及枚举码或筛选入参映射，统一通过 `EnumSpec` 与 `FilterParamOption` 声明，禁止在 `render*` 和 `Args` 中分别手写重复的 `map[string]string`。

---

## 7. 测试与验收标准

进入开发实施后，需满足以下验收项：

1. **三模式兼容与契约测试**：
   - **`table` 模式**：输出中文描述与预期配色；在 `NO_COLOR=1` 及非 TTY 重定向下自动无 ANSI 转义码；首列 ID 保持固定 `36` 列宽且不换行、不截断。
   - **`-o json` 模式**：命令级回归测试锁定各命令现有 JSON 结构、字段类型与原始字段值不变（如训练分页的 `count`/`pageIndex`/`pageSize`/`items`）。
   - **`--agent` 模式**：`items` 保留原始码值与已有派生逻辑（覆盖执行中实例缺失 `runningTime` 补算、已上报 `0` 保留、排队实例不补算、缺失 `jobType` 用 `taskType` 兜底）；复用已有时长/字节单位标注。
2. **`fields` 展开策略验收**：
   - 小集合固定枚举在有数据与空列表（`items: []`）下均稳定输出全量映射；
   - 大集合枚举仅输出本页命中已知码映射，空列表或全未知码时退化为纯字段标题；
   - 验证历史和实例的 `roleJobInfo.status` 分别使用对应字典。覆盖带角色数组、不带角色数组及空列表，按第 6 节的规则检查字段是否声明；角色记录中的未知原码保持可见。
3. **展示层 vs 业务状态机的未知码分离验收**：
   - **训练实例列表**。模拟未知状态 `STOPPING`，验证 `table` 和 `--agent` 保留原始值，`fields` 只声明已知码的映射。
   - **训练日志下载**。模拟运行中分布式作业返回数值归档码 `9`，验证角色归档表原样显示 `9`，`train logs download --agent` 的对应项仍返回 `status: "failed"`、`stage: "archive_log"` 和 `无法识别归档状态`。
4. **后端文案优先一致性验收**（Phase 2 样本任务推广时必测）：
   - 当后端返回 `taskStateCn` / `taskSubCategoryCn` 时，`table` 与 `--agent` 均优先呈现该字段；缺失时统一回退本地字典兜底。
5. **入参映射一致性验收**：
   - 验证训练历史 `--status` 的合法值校验、错误提示、`--help` 排版（80 列宽不截断）及请求体映射均源自同一份 `FilterParamOption` 定义。覆盖去除空白、重复值去重、保持首次出现顺序，以及拒绝 `LACK_RESOURCE`。
   - 第二期验证质量监控两个筛选选项的中文别名、大小写和首尾空白输入提交相同的请求码，并验证 Agent 输出保留 `latestCycleTime` 的小时分区值及其 JSON 类型。
6. **回归与规范检查**：
   - `cd cli-go && go test ./...` 全部通过；
   - 如改动命令速查模板，`.venv/bin/python scripts/sync_skill_index.py --check` 通过；
   - `git diff --check` 无格式问题；单文件遵守 `< 500 LoC` 规范。
