# WiseRec SDD skill

本目录提供独立的平台 SDD（Spec-Driven Development）工作流说明，与 `wiserec-platform` 平级。本文件面向安装和分发人员，不随 Skill 安装；Agent 使用的内容在 `SKILL.md`、`references/` 和 `templates/` 中。

## 定位

`wiserec-sdd` 用于在 DSH 或其他支持斜杠命令的宿主中，按「定规格 → 拆步骤 → 分步执行 → 核验归档」推进多步平台作业，以及经用户确认后的代码与平台联动作业。

一期以独立 Skill 加 `/sdd` 斜杠命令落地。日常单条只读查询、常规状态检查仍由 `wiserec-platform` 一步直出，不进入 SDD。

## 与 wiserec-platform 的边界

| 目录 | 职责 |
| --- | --- |
| `skill/wiserec-platform` | 单条查询与常规平台操作。严守「只操作平台、不改码」。本 Skill 不得改动该目录 |
| `skill/commands/ml.md` | `/ml` 入口。普通查询直出 |
| `skill/wiserec-sdd` | SDD 状态机编排、模板渲染、只读基线采集、工作区工件落盘、机检验收 |
| `skill/commands/sdd.md` | `/sdd` 单一斜杠命令入口 |
| `skill/addons/` | 构建脚本会把其中内容并入 `wiserec-platform`。SDD 文件不得放入该目录 |

`platform-ops` 模式下本 Skill 同样不改业务代码。仅当用户显式确认进入 `code-and-platform` 后，才允许修改 `code_scope.allowed_paths` 内的工作区文件。严禁修改 CLI 安装包、Skill、DSH 插件或权限配置。

## 一期范围

一期零改动 `cli-go`、`access-service`、`dsh-plugin` 与 MSI `stage.py`。Windows MSI 仍只安装 `wiserec-platform` 与 `/ml`。使用 SDD 前须按下方路径手动安装。

一期覆盖三类场景：

1. 纯平台多步变更：训练调优或重跑、模型发布、服务部署或部署 YAML 变更，含回滚。
2. 线上排障与修复闭环：日志、监控、链路只读定位，明确根因与修复步骤，执行恢复并复验。
3. 代码与平台联动研发：本地脚本或 Jupyter 代码、Notebook 改动，再通过 `ml` 提交训练或执行，并按状态、日志、指标验收。

Spec 工件只落在当前工作区 `.wiserec-sdd/`，不写入 Skill 安装目录，也不写入 `%APPDATA%\ml-go-preview\`。

## 手动安装

安装前确认本机已安装 `ml`，且宿主能加载 Skill 与斜杠命令。复制时保持目录结构，不要把本机 `config.json`、`business.json`、Cookie 或 Token 放入 Skill 目录。

### DSH

将 `skill/wiserec-sdd/` 复制到 DSH 当前使用的 Skill 目录，将 `skill/commands/sdd.md` 复制到对应 commands 目录。安装后重新打开会话，输入 `/sdd` 应只读显示用法。具体 Skill 根目录以当前 DSH 发行说明为准；若 DSH 复用 OpenCode 兼容目录，按下表 Windows 路径安装。

### Windows

与现有 `wiserec-platform` 安装位置对齐，便于同一宿主同时加载：

| 资源 | 目标路径 |
| --- | --- |
| Skill | `%USERPROFILE%\.agents\skills\wiserec-sdd` |
| Skill 兼容副本 | `%USERPROFILE%\.cac\skills\wiserec-sdd` |
| `/sdd` | `%USERPROFILE%\.config\opencode\commands\sdd.md` |
| `/sdd` 兼容副本 | `%USERPROFILE%\.cac\commands\sdd.md` |

PowerShell 示例（在仓库根目录执行）：

```powershell
Copy-Item -Recurse -Force .\skill\wiserec-sdd "$env:USERPROFILE\.agents\skills\wiserec-sdd"
Copy-Item -Recurse -Force .\skill\wiserec-sdd "$env:USERPROFILE\.cac\skills\wiserec-sdd"
New-Item -ItemType Directory -Force "$env:USERPROFILE\.config\opencode\commands" | Out-Null
New-Item -ItemType Directory -Force "$env:USERPROFILE\.cac\commands" | Out-Null
Copy-Item -Force .\skill\commands\sdd.md "$env:USERPROFILE\.config\opencode\commands\sdd.md"
Copy-Item -Force .\skill\commands\sdd.md "$env:USERPROFILE\.cac\commands\sdd.md"
```

### macOS 与 Linux

| 资源 | 目标路径 |
| --- | --- |
| Skill | `~/.agents/skills/wiserec-sdd` |
| Skill 兼容副本 | `~/.cac/skills/wiserec-sdd` |
| `/sdd` | `~/.config/opencode/commands/sdd.md` |
| `/sdd` 兼容副本 | `~/.cac/commands/sdd.md` |

```bash
mkdir -p ~/.agents/skills ~/.cac/skills ~/.config/opencode/commands ~/.cac/commands
cp -R skill/wiserec-sdd ~/.agents/skills/wiserec-sdd
cp -R skill/wiserec-sdd ~/.cac/skills/wiserec-sdd
cp skill/commands/sdd.md ~/.config/opencode/commands/sdd.md
cp skill/commands/sdd.md ~/.cac/commands/sdd.md
```

项目内若存在同名旧副本，需自行移除，以免宿主加载过期说明。安装后完全退出并重新打开宿主。

## 二期衔接

二期可在 `dsh-plugin/wiserec-cli` 做只读展示：读取 `<workspace>/.wiserec-sdd/active/<session_key>.json` 与对应 `meta.json`，在会话标题和状态指示中透传 `spec_id` 与当前阶段。遥测仅附带 `spec_id` 作为关联标识，不作为授权凭证。一期 Schema 已兼容该只读契约，无需迁移。一期不修改插件代码。

## 分发边界

本 Skill 只是作业说明，不包含 CLI、凭据、平台配置或 Jupyter Server。不要把真实业务 Spec、工作区 `.wiserec-sdd/` 作业目录或签名链接打进分发包。
