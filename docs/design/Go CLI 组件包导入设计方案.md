# Go CLI 组件包导入设计方案

## 1. 目标与范围

用户先在当前租户查询云眼软件包，再选择一条记录导入为组件包。导入支持 Java、Python 和 Mix，并在提交前检查组件包名称与版本是否重复。`ml component-pkg list` 可按名称、类型和版本查询组件包，也可用于核对导入结果。三个命令均支持终端和 Agent 的使用方式。

```text
ml component-pkg                    组件包管理
├── clodeye-pkg                     云眼软件包
│   └── list                        查询可导入的云眼软件包
├── import                          导入组件包
└── list                            分页查询组件包
```

## 2. 云眼软件包查询

```text
ml component-pkg clodeye-pkg list
  [--wise-eye-service-id SERVICE_ID] [--module-name MODULE_NAME] [--domain DOMAIN]
  [--source ""|aiexplore|aiexploreForPipeline] [--version FILE_VERSION]
  [--page N] [--page-size N] [--no-input] [-o json | --agent]
```

| CLI 参数 | 请求字段 | 规则 |
| --- | --- | --- |
| `--wise-eye-service-id` | `serviceId` | 查询软件包时必填，值来自当前租户的服务候选 |
| `--module-name` | `moduleName` | 查询软件包时必填，值来自所选服务的模块候选 |
| `--domain` | `scopeName` | 查询软件包时必填，值来自所选服务的云眼领域候选 |
| `--source` | `envType` | 默认空字符串 `""`（生产），请求体始终包含 `envType` |
| `--version` | `versionNum` | 软件包版本，省略时发送空字符串 |
| `--page` | `pageIndex` | 正整数，默认 `1` |
| `--page-size` | `pageSize` | `1` 至 `200`，默认 `10` |
| `--no-input` | 无 | 禁止交互选择。查询条件不足时返回对应候选 |

| 来源参数 | 页面名称 | `envType` |
| --- | --- | --- |
| `""`（默认） | 生产 | 空字符串 `""` |
| `aiexplore` | 探索（门户Portal） | `aiexplore` |
| `aiexploreForPipeline` | 探索（云龙流水线） | `aiexploreForPipeline` |

来源的合法入参、页面名称和请求码由同一组 `FilterParamOption` 驱动参数校验、请求转换和帮助。需要显示枚举值时，使用 `EnumSpec` 统一表格文案和 Agent 字段说明。

### 2.1 候选查询与校验

| 候选 | 接口 | 输入 | 响应取值 |
| --- | --- | --- | --- |
| 服务 ID | `GET /ai/user/queryTenantDetail` | 查询参数 `businessId=当前租户` | `result.data.tenantServiceEntityList[*].serviceGroup` |
| 模块名称 | `POST /ai/backend/mep/queryModuleNameList` | 请求体 `{"serviceId":"SERVICE_ID"}` | `result.moduleNameInfos[*].moduleName` |
| 云眼领域 | `POST /ai/backend/mep/queryScopeList` | 请求体 `{"serviceId":"SERVICE_ID"}` | `result.orgNameInfos[*].orgName` |

三组候选分别按字段值去重。先校验或选择当前租户的服务 ID，再查询该服务的模块名称和云眼领域。显式填写的服务、模块和领域须与对应候选精确匹配。无效值按参数错误处理并显示对应候选。候选接口报错或响应结构异常时，结束当前操作。

### 2.2 交互选择

终端中直接运行命令，可以按编号依次选择尚未指定的服务、模块和云眼领域。候选只有一项时自动采用并显示所用值，候选较多时可以按关键字筛选。选择过程允许返回上一步或取消，切换服务后重新获取对应的模块和领域候选。

在终端无参数运行云眼列表命令时，选择服务、模块和领域后显示来源选项，输入编号或按回车采用默认项。带参数查询且省略 `--source` 时，直接使用生产；缺少 `--domain` 时，仍按领域候选补齐。显式传入 `--source` 时使用指定来源。省略 `--version` 时直接查询所有软件包版本。

```text
请选择来源
  1. 生产（默认）
  2. 探索（门户Portal）
  3. 探索（云龙流水线）
请输入序号，按回车选择生产
```

启用 `--agent`、`--no-input`、`-o json` 或在非交互环境运行时，缺少服务 ID 则返回服务候选，已指定服务 ID 时返回尚未填写的模块和领域候选。非交互调用若提供模块或领域却缺少服务 ID，提示先指定服务 ID。非交互查询未传 `--source` 时使用生产。

### 2.3 请求与输出

三个必填筛选值校验通过后调用 `POST /ai/backend/mep/queryCloudEyePackages`。以下为默认来源、默认分页且未填写版本时的请求示例。

```json
{
  "envType": "",
  "moduleName": "MODULE_NAME",
  "serviceId": "SERVICE_ID",
  "scopeName": "DOMAIN",
  "versionNum": "",
  "businessId": "BUSINESS_ID",
  "pageIndex": 1,
  "pageSize": 10
}
```

业务成功条件为 `result.code == 0`。表格按以下顺序显示 `result.wiseEyeSoftwarePackageInfoList` 中的记录。

| 列名 | 响应字段 |
| --- | --- |
| 软件包名称 | `fileName` |
| PBI 版本 | `pbiVersionNum` |
| 所属领域 | `orgName` |
| 模块名称 | `moduleName` |
| SHA256 | `sha256` |
| 版本 | `versionNum` |
| 创建时间 | `createTime` |

`createTime` 是毫秒时间戳，表格及 Agent 输出按北京时间（UTC+8）显示为 `YYYY-MM-DD HH:mm:ss`。SHA256 完整保留，表格列宽不足时可换行。空结果显示表头和无匹配记录提示。`-o json` 输出软件包查询接口的完整响应并保留扩展字段。

## 3. 组件包导入

以下为交互导入的扩展设计。终端用户可直接运行 `ml component-pkg import`，跟随提示完成导入。已有的非交互命令签名、参数和输出契约继续适用。

```text
ml component-pkg import

ml component-pkg import
  --name NAME --version COMPONENT_VERSION --type java|python|mix
  --service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN
  --file-version FILE_VERSION --sha256 SHA256
  [--source ""|aiexplore|aiexploreForPipeline] [--enabled=true|false]
  [--description TEXT] [--dry-run] [--yes] [-o json | --agent]
```

| 参数 | 非交互必填项与交互预填规则 |
| --- | --- |
| `--name` | 必填，以英文字母开头，后续可用英文字母、数字、下划线、连字符和点 |
| `--version` | 必填，新组件包版本，允许英文字母、数字、点和连字符 |
| `--type` | 必填，接受 `java`、`python`、`mix` |
| `--service-id`、`--module-name`、`--domain` | 必填，沿用查询软件包时的三个筛选值。查询命令的 `--wise-eye-service-id` 对应此处的 `--service-id` |
| `--file-version`、`--sha256` | 非交互必填，分别取所选记录的「版本」和「SHA256」。交互中从所选记录自动获取 |
| `--source` | 沿用查询的 `envType` 原值，默认空字符串 `""`（生产） |
| `--enabled` | 仅 Java 可传，默认 `false`。Python 或 Mix 显式传入时返回参数错误 |
| `--description` | 设计上暂按三种类型均可选，省略时发送 `null`。实现前核对页面适用范围 |
| `--dry-run` | 执行查重和软件包核对，返回导入预览 |
| `--yes` | 跳过交互确认，非交互实际提交时必填 |

| `runType` | `inUse` |
| --- | --- |
| `java` | `0` 不启用，`1` 启用 |
| `python` | 固定 `2` |
| `mix` | 固定 `0` |

普通交互终端可通过参数预填字段，缺少的值由命令提示补齐。参数齐全时沿用直接校验所指定软件包的流程。Agent 和脚本继续显式提供所有必填项。

### 3.1 交互导入

1. **输入名称和版本。** 先提示填写组件包名称和组件包版本。本地校验通过后，立即按这两个值调用查重接口，之后才进入类型填写和软件包查询。
2. **重复时重新输入。** 若同一租户存在同名同版本组件包，提示 `[错误] 存在同名同版本组件包！请重新输入组件包名称和版本。`，立即回到名称提示，再输入版本并重新查重。两项均可改写，也可以只修改其中一项后再次确认。通过参数预填的名称和版本也可在这一步修正。每次重新提交这两个值都重新查重，直至通过或用户取消。接口失败或响应异常时结束并提示查重失败。
3. **填写组件包信息。** 选择 `java`、`python` 或 `mix`。选择 Java 时确认是否启用，回车默认不启用。适用的描述可选填。
4. **查询并选择云眼软件包。** 在同一条导入命令内复用 `ml component-pkg clodeye-pkg list` 的候选查询、去重、校验、来源选择及分页逻辑。用户按编号选择服务、模块、云眼领域和来源，可选填软件包版本用于筛选。列表保留第 2.3 节的字段，在界面上加本页选择编号，支持翻页、返回修改筛选及取消。选择某条记录后，CLI 自动带入该记录的版本、SHA256、模块和领域，以及查询上下文中的服务 ID 和来源。
5. **预览与确认。** 显示当前环境与租户、新组件包名称、版本、类型、描述、所选云眼软件包名称、版本、来源和 SHA256。Java 额外显示最终启用状态。用户确认后提交，取消则结束。有 `--dry-run` 时在预览后结束。

### 3.2 查重规则与非交互导入

调用 `POST /ai/backend/mep/componentPkg/queryCheckRepeat`，发送 `{"name":"NAME","version":"COMPONENT_VERSION"}`。接口成功且 `result.data.isRepeat` 为字符串 `"true"` 表示同名同版本已存在，字符串 `"false"` 表示可以继续导入。接口失败、字段缺失或取值异常均报告查重失败。

非交互流程在本地参数校验通过后先查重。重复时提示 `[错误] 存在同名同版本组件包！`，返回非零退出码。两种模式的重名提示均写入标准错误，终端支持颜色时整行显示红色。查重通过后复用候选校验与分页查询，以 `--file-version` 作为查询的 `versionNum`，按记录中的 `versionNum` 和 `sha256` 精确匹配，跨页核对唯一性。找不到记录或命中多条记录时结束，并提示核对查询条件。非交互调用若既未指定 `--dry-run` 也未指定 `--yes`，在请求前报错。

### 3.3 提交与结果

调用 `POST /ai/backend/mep/componentPkg/uploadFromCloudEye`，按以下规则组装请求。

| 请求字段 | 取值 |
| --- | --- |
| 外层 `version`、`meta.uuid` | 协议版本固定为 `"1.0.0"`，`meta.uuid` 为本次请求生成的 UUID |
| `data.name`、`data.version`、`data.runType` | 取最终确认的组件包名称、版本和类型，可来自交互输入或命令参数 |
| `data.businessId`、`data.inUse` | 当前租户及按类型规则计算的启用值 |
| `data.wiseEyeModuleName`、`data.wiseEyeVersionNum`、`data.wiseEyeScopeName`、`data.sha256` | 取所选记录的 `moduleName`、`versionNum`、`orgName`、`sha256` |
| `data.wiseEyeServiceId`、`data.wiseEyeEnvType` | 取所选记录所属查询的 `serviceId` 和 `envType` |
| `data.description`、`data.url`、`data.teamId` | 描述取填写值或 `null`，`url` 固定为 `null`，`teamId` 固定为空字符串 |

`result.code` 为 `0` 且返回有效的 `result.comptPkgId` 时，显示导入成功及组件包 ID。`-o json` 保留提交接口完整响应。提交超时或成功响应缺少组件包 ID 时，提示结果未确认，先查重以核对当前状态，再决定是否重试。

## 4. 组件包列表

```text
ml component-pkg list
  [--name NAME] [--type java|python|mix] [--version COMPONENT_VERSION]
  [--page N] [--page-size N] [-A | --all-business] [-o json | --agent]
```

### 4.1 参数与请求

| CLI 参数 | 请求字段 | 规则 |
| --- | --- | --- |
| `--name` | `name` | 按组件包名称筛选，默认发送 `null` |
| `--type` | `runType` | 按组件包类型筛选，默认 `java`，接受 `java`、`python`、`mix` |
| `--version` | `version` | 按组件包版本筛选，默认发送 `null` |
| `--page` | `pageIndex` | 正整数，默认 `1` |
| `--page-size` | `pageSize` | `1` 至 `200`，默认 `10` |
| `-A`、`--all-business` | `businessId` | 默认查询当前租户。沿用服务列表的权限校验，超级管理员或超级管理员只读账号可查当前环境的全部租户，此时请求体显式发送 `null` |

调用 `POST /ai/backend/mep/componentPkg/queryList`。类型的入参校验、请求转换和帮助使用同一组 `FilterParamOption`。名称和版本的匹配方式由接口决定，显式传入的空白筛选值按参数错误处理。

```json
{
  "pageIndex": 1,
  "pageSize": 10,
  "name": null,
  "businessId": "BUSINESS_ID",
  "status": null,
  "version": null,
  "comPkgName": null,
  "runType": "java",
  "teamId": "",
  "riskItem": "",
  "shared": null
}
```

默认请求体中的 `businessId` 取当前租户。`-A` 通过权限校验后，仅将该请求字段设为 `null`，`businessid` 请求头继续使用当前环境所选租户。权限校验未通过时结束查询。`status`、`comPkgName`、`teamId`、`riskItem`、`shared` 使用上述请求默认值。

### 4.2 表格与 JSON

`result.code` 为 `0` 时读取 `result.componentPkgs`，分页总数取 `result.count`。业务编码列在当前租户查询和全租户查询中都显示，按各行的实际业务编码取值。

| 列名 | 响应字段 |
| --- | --- |
| 组件包名称 | `name` |
| 组件包版本 | `version` |
| 组件包文件名称 | `comptPkgFileName` |
| 业务编码 | `businessId` |
| 类型 | 原样显示 `runType`，例如 `java`、`python`、`mix` |
| 创建时间 | `createTime` |
| 更新时间 | `updateTime` |
| 状态 | `status` |
| 大小 | `pkgSizeStr` |
| 归属者 | `owner` |
| 团队 | `teamId` |

`createTime` 和 `updateTime` 按毫秒时间戳转换为北京时间（UTC+8），显示为 `YYYY-MM-DD HH:mm:ss`。大小直接显示 `pkgSizeStr`，例如 `8.80M`。终端启用颜色时，状态列复用现有表格调色板中的 `red`、`green` 和 `yellow`。表格和 Agent 的状态字段说明共用同一个 `EnumSpec`。

| `status` | 显示 | 颜色 |
| --- | --- | --- |
| `0` | 废弃 | 红色 |
| `1` | 启用 | 绿色 |
| `2` | 未启用 | 黄色 |
| `3` | 已导入 | 绿色 |

未知状态显示原值，缺失值显示 `-`。空列表显示表头、分页信息及 `暂无组件包记录`。显式指定 `-o json` 时保留完整响应，包括接口返回的扩展字段。

字段清单中的 `shared` 暂通过完整 JSON 获取。默认表格按已给出的 11 个列名设计，团队列取 `teamId`。是否需要另加共享状态列及其文案，在实现前确认。

```bash
ml component-pkg list
ml component-pkg list --name NAME --type python --version COMPONENT_VERSION
ml component-pkg list -A --type mix --page 2 --page-size 50 --agent
```

## 5. Agent 输出

三个命令沿用全局 `--agent` 和 `ML_AGENT=1` 约定。显式启用 `--agent` 时与 `-o`、`--output`、`--json` 互斥。成功时 stdout 输出单个紧凑 JSON 值，确认提示、诊断及错误写入 stderr。非法参数返回退出码 2，查重发现重复和接口失败返回非零退出码。

`ml component-pkg` 下的参数错误、接口错误和导致重新输入的交互错误统一以 `[错误]` 开头。终端启用颜色时，整行错误为红色；重定向或设置 `NO_COLOR` 时输出纯文本。用法提示、正常取消和空列表提示沿用普通文本。

| 调用 | stdout |
| --- | --- |
| 列出服务候选 | `{"serviceIds":[...]}` |
| 列出模块或领域候选 | 返回所需的 `moduleNames`、`domains`，候选为空时使用空数组 |
| 查询软件包 | 返回 `items`、`fields`、`pagination:"paged"`、`pageIndex`、`pageSize`、`returnedCount` 和 `query`。服务端明确提供总数时返回 `total` |
| 预览导入 | `{"dryRun":true,"request":{...}}`，包括最终的 `inUse` 和 `wiseEyeEnvType` |
| 确认导入成功 | 返回 `comptPkgId`、`name`、`version`、`runType` |
| 交互中取消导入 | `{"status":"cancelled"}` |
| 查询组件包 | 返回 `items`、`fields`、`pagination:"paged"`、`pageIndex`、`pageSize`、`returnedCount` 和 `total`。记录包含表格字段及完整的 `comptPkgId`，总数取 `result.count` |

两个分页列表的 `fields` 将条目字段映射到中文说明，空列表仍返回 `items:[]` 和字段字典。组件包记录中的 `status` 保留原始状态码，`fields.status` 显示 `状态（0=废弃, 1=启用, 2=未启用, 3=已导入）`，两个时间字段均使用北京时间。全租户的组件包结果按行保留 `businessId`。

云眼软件包列表的 `query` 提供 `wiseEyeServiceId`、`moduleName`、`domain` 和来源 `source`（与接口 `envType` 相同，生产为空字符串）。Agent 使用该上下文和所选条目的 `versionNum`、`sha256` 预览导入，获得用户授权后才使用 `--yes` 提交。[Go CLI Agent 精简输出模式设计方案](Go%20CLI%20Agent精简输出模式设计方案.md)

```bash
ml component-pkg clodeye-pkg list --agent
ml component-pkg clodeye-pkg list --wise-eye-service-id SERVICE_ID --agent
ml component-pkg clodeye-pkg list --wise-eye-service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --source aiexplore --agent
ml component-pkg import --name NAME --version COMPONENT_VERSION --type java --service-id SERVICE_ID --module-name MODULE_NAME --domain DOMAIN --source aiexplore --file-version FILE_VERSION --sha256 SHA256 --dry-run --agent
```

## 6. 命令帮助

分组和叶子命令使用 Go CLI 现有的帮助样式，根据实际注册的命令和参数生成子命令及选项列表。参数说明与对应校验规则同步，示例集中展示在各叶子命令的帮助正文。查看帮助无需登录，也不会调用业务或候选接口。使用 `--agent` 查看帮助时仍显示帮助文本。

| 帮助入口 | 展示内容 |
| --- | --- |
| `ml component-pkg --help` | 列出 `clodeye-pkg`、`import`、`list`，说明可先查询云眼软件包、再导入、最后查询组件包核对结果 |
| `ml component-pkg clodeye-pkg --help` | 列出 `list`，说明该分组查询可导入的云眼软件包 |
| `ml component-pkg clodeye-pkg list --help` | 说明终端可直接运行并按编号选择，三个依赖接口的筛选项可通过参数预填。列出来源的三个 CLI 值及页面名称，标明回车选生产、版本不限、默认每页 10 条及上限 200 条。说明 `--no-input` 和 `--agent` 的候选返回方式，给出直接运行与指定筛选条件的示例 |
| `ml component-pkg import --help` | 展示直接启动交互导入及非交互预览两个示例。说明如何重填重复的名称与版本、如何在导入流程内选择云眼软件包，以及非交互必填参数。明确 `--version` 是新组件包版本，`--file-version` 是来源软件包版本。列出 `--type` 可选值、`--enabled` 的 Java 限制、`--dry-run` 和 `--yes` |
| `ml component-pkg list --help` | 说明名称、类型和版本筛选，标明默认类型为 Java、默认当前租户、默认每页 10 条及上限 200 条。列出 `-A`／`--all-business` 的角色要求，并给出当前租户和跨租户查询示例 |

三条叶子命令的帮助都说明 `--agent` 输出紧凑 JSON，并标明与显式输出格式参数互斥。云眼来源选项和组件类型筛选的合法值直接引用 `FilterParamOption` 定义。

## 7. WiseRec Platform Skill

三条命令随 Go CLI 实现一并加入 Skill。入口、速查和操作指引使用同一套参数，支持的管理台以最终验证结果为准。

| 位置 | 同步内容 |
| --- | --- |
| [Skill 入口](../../skill/wiserec-platform/SKILL.md) | 增加组件包查询与导入的能力说明，以及对应操作指引的入口 |
| [命令速查模板](../../scripts/skill_index/commands.md.in) | 增加三条命令的参数签名、平台适用范围和副作用。两个列表为只读，导入需要确认并创建组件包。标明只有组件包列表支持 `-A` |
| [部署操作指引](../../skill/wiserec-platform/references/deployment.md) | 添加从获取候选、查询软件包、预览到授权提交和结果核对的操作示例 |

Agent 默认使用 `--agent`。缺少筛选值时，根据 `serviceIds`、`moduleNames` 和 `domains` 获取候选；匹配多个目标时，请用户选定。选中软件包后，使用查询上下文及条目里的 `versionNum`、`sha256` 组装导入参数。示例明确查询的 `--wise-eye-service-id` 对应导入的 `--service-id`，以及软件包版本对应 `--file-version`。

导入前核对当前环境、租户及登录状态，先用 `--dry-run --agent` 预览。用户授权具体目标后，保留预览参数并使用 `--yes --agent` 提交。收到 `comptPkgId` 后，用 `ml component-pkg list --name NAME --version COMPONENT_VERSION --type TYPE --agent` 在当前租户核对同一 ID。提交超时或结果不明确时，先查询当前状态再决定下一步。跨租户查询遵循 Skill 现有的 `-A` 权限核对规则。

修改模板后运行 `python scripts/sync_skill_index.py`，再运行 `python scripts/sync_skill_index.py --check`，检查生成的 [命令速查](../../skill/wiserec-platform/references/commands.md) 与 CLI 契约一致。

## 8. 实现与验收

业务接口使用当前环境配置的 `api_endpoint`，请求头均携带 `businessid`，值取 `business.json` 对应环境的 `selected.businessId`。租户详情查询参数和列表、导入请求体内的 `businessId` 默认使用同一租户值。跨租户组件包列表的请求体发送 `businessId: null`。实现前核对接口在各管理台的可用范围、云眼软件包接口的 `result.count` 是否为匹配总数、版本筛选的匹配方式，以及描述的适用范围。

- 验证三个候选接口分别去重，切换服务后使用该服务的候选。遗漏筛选项时只查询候选，非法值不得触发软件包查询。
- 验证无参数运行时可选择三种来源，回车默认生产。验证带参数查询即使缺少领域也跳过来源提示，省略来源时默认生产，显式指定来源时使用给定值。验证三种请求值、生产来源显式的空字符串、分页默认值及最大页大小，检查七列表格、北京时间和 Agent 分页输出。
- 验证交互输入名称和版本后立即查重。覆盖同名同版本时返回名称提示、修改后再次查重、反复重复后取消，以及查重成功前不请求云眼候选或提交导入。
- 验证导入内的软件包选择复用云眼列表，支持翻页、修改筛选及取消，所选记录与最终预览一致。验证非交互查重重复时原样提示并以非零退出，跨页精确匹配零条或多条时停止，以及 Java、Python、Mix 的 `inUse` 映射。
- 验证预览和取消时未调用导入接口，已确认时提交一次。检查 Agent 输出可用于组装导入参数、成功返回组件包 ID、失败使用非零退出码。
- 验证组件包列表的名称、类型和版本请求字段，默认类型及分页上限，普通租户和 `-A` 的请求体与请求头，权限不足时结束查询。检查状态标签及配色、北京时间、原样大小、全租户的实际业务编码及 Agent 状态映射。
- 验证两个分组和三条叶子命令的实际 `--help` 输出，核对选项拼写、合法值、默认值、示例和交互说明，并确认查看帮助不会发起请求。
- 开发时同步检查实际 `ml tree` 说明结尾、使用手册及第 7 节的 Skill 更新。本次变更按用户要求保持 Go CLI 版本。
