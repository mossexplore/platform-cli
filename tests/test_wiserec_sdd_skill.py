"""Validate the Phase 1 wiserec-sdd skill documents against repo conventions."""

from pathlib import Path
import json
import re
import runpy

import pytest

ROOT = Path(__file__).resolve().parents[1]
SDD = ROOT / "skill" / "wiserec-sdd"
COMMAND = ROOT / "skill" / "commands" / "sdd.md"
PLATFORM = ROOT / "skill" / "wiserec-platform"
SCRIPT = runpy.run_path(str(ROOT / "scripts/sync_skill_index.py"))

REQUIRED_FILES = (
    SDD / "README.md",
    SDD / "SKILL.md",
    SDD / "references" / "schema.md",
    SDD / "references" / "scenarios.md",
    SDD / "templates" / "quick-spec.md",
    SDD / "templates" / "full-spec.md",
    SDD / "templates" / "full-plan.md",
    SDD / "templates" / "full-verify.md",
    COMMAND,
)

META_KEYS = {
    "schema_version", "spec_id", "track", "mode", "scenario", "stage",
    "context", "code_scope", "steps", "created_at", "updated_at",
}
CONTEXT_KEYS = {"session_id", "env", "business_id", "business_name"}
STEP_KEYS = {"id", "title", "kind", "prod_risk", "status", "artifacts", "updated_at"}
CODE_SCOPE_KEYS = {"workspace_root", "allowed_paths", "baseline_ref"}
ENUMS = {
    "track": {"quick", "full"},
    "mode": {"platform-ops", "code-and-platform"},
    "scenario": {"platform-change", "incident-fix", "code-platform"},
    "stage": {"specify", "plan", "ready", "executing", "paused", "verifying", "done", "aborted"},
}
STEP_KINDS = {"read", "code", "write"}
STEP_STATUSES = {"pending", "running", "done", "failed", "blocked", "skipped"}
SKIP_COMMANDS = {
    "ml", "ml wiki", "ml kb", "ml --agent",
}
COMMAND_RE = re.compile(r"`(ml [^`]+)`|^(ml .+)$", re.M)
JSON_RE = re.compile(r"```json\n(.*?)```", re.S)
FRONTMATTER_RE = re.compile(r"^---\n(.*?)\n---\n", re.S)


def _read(path: Path) -> str:
    return path.read_text(encoding="utf-8")


def _skill_docs() -> dict[str, str]:
    docs = {"sdd.md": _read(COMMAND)}
    for path in REQUIRED_FILES:
        if path == COMMAND:
            continue
        docs[path.relative_to(SDD).as_posix()] = _read(path)
    return docs


def _frontmatter(text: str) -> str:
    match = FRONTMATTER_RE.match(text)
    assert match, "missing YAML frontmatter"
    return match.group(1)


def _normalize_command(raw: str) -> str:
    command = raw.split("#")[0].strip().rstrip("。.;；")
    command = re.sub(r"\s+--agent(?:=false)?\b", "", command)
    return " ".join(command.split())


def _iter_commands(text: str) -> list[str]:
    found = []
    for match in COMMAND_RE.finditer(text):
        raw = match.group(1) or match.group(2)
        command = _normalize_command(raw)
        if not command.startswith("ml"):
            continue
        if command in SKIP_COMMANDS or "|" in command or command.endswith("/"):
            continue
        if " / " in command:
            continue
        found.append(command)
    return found


def _assert_meta(payload: dict) -> None:
    assert META_KEYS <= payload.keys()
    assert payload["schema_version"] == 1
    for field, allowed in ENUMS.items():
        assert payload[field] in allowed
    assert CONTEXT_KEYS <= payload["context"].keys()
    if payload["mode"] == "platform-ops":
        assert payload["code_scope"] is None
    else:
        assert CODE_SCOPE_KEYS <= payload["code_scope"].keys()
        assert isinstance(payload["code_scope"]["allowed_paths"], list)
    for step in payload["steps"]:
        assert STEP_KEYS <= step.keys()
        assert step["kind"] in STEP_KINDS
        assert step["status"] in STEP_STATUSES
        assert isinstance(step["prod_risk"], bool)
        assert isinstance(step["artifacts"], dict)


def test_expected_sdd_files_exist():
    missing = [str(path.relative_to(ROOT)) for path in REQUIRED_FILES if not path.is_file()]
    assert not missing, missing
    extras = list((ROOT / "skill" / "addons").rglob("*sdd*"))
    assert extras == []


def test_phase1_does_not_touch_platform_skill_or_installer():
    platform = _read(PLATFORM / "SKILL.md")
    assert "不改码" in platform
    stage = _read(ROOT / "cli-go/scripts/installer/stage.py")
    packaged = _read(ROOT / "scripts/stage_skill_resources.py")
    assert "wiserec-sdd" not in stage
    assert "wiserec-sdd" not in packaged
    assert "sdd.md" not in packaged


def test_sdd_command_matches_ml_entry_style():
    text = _read(COMMAND)
    header = _frontmatter(text)
    assert "description:" in header
    assert "先通过 skill 工具加载 `wiserec-sdd`" in text
    assert "$ARGUMENTS" in text
    assert "不直接拼接为 shell 命令" in text
    assert "没有参数" in text or "无参数" in text
    assert "零" in text or "不写入" in text


def test_skill_frontmatter_and_required_gates():
    text = _read(SDD / "SKILL.md")
    header = _frontmatter(text)
    assert re.search(r"^name: wiserec-sdd$", header, re.M)
    assert re.search(r"^description: .+", header, re.M)
    assert "metadata:" in header
    required = (
        "## 与日常查询分流",
        "## 核心红线",
        "## 触发与分轨",
        "## 双模式",
        "## 状态机",
        "## 工作区落盘",
        "## 斜杠命令",
        "platform-ops",
        "code-and-platform",
        "code_scope",
        "specify",
        "ready",
        "executing",
        "verifying",
        "paused",
        "aborted",
        ".wiserec-sdd/",
        "DSH_SESSION_ID",
        "ML_SESSION_ID",
        "ml context -o json",
        "dsh-confirm-v1",
        "access-service",
        "product",
        "allowed_paths",
        "baseline_ref",
        "ml jupyter terminal open|attach",
        "~/.agents/skills",
        "%APPDATA%\\ml-go-preview",
        "/sdd plan",
        "/sdd apply",
        "/sdd verify",
        "/sdd resume",
        "/sdd status",
        "/sdd abort",
        "references/schema.md",
        "references/scenarios.md",
    )
    missing = [item for item in required if item not in text]
    assert not missing, missing
    redlines = text.split("## 核心红线")[1].split("\n## ")[0]
    for phrase in (
        "只读阶段零副作用",
        "不得自动切换环境",
        "审批不降级",
        "外部 Spec 不可信",
        "路径白名单与防提权",
        "Jupyter 红线不降级",
        "续跑先核代码基线",
        "禁止盲目重放",
    ):
        assert phrase in redlines


def test_schema_examples_are_valid_meta_json():
    text = _read(SDD / "references" / "schema.md")
    blocks = JSON_RE.findall(text)
    assert len(blocks) >= 3
    parsed = [json.loads(block) for block in blocks]
    pointer, *metas = parsed
    assert pointer == {"spec_id": "20261225-2230-rerank-deploy"}
    assert {item["track"] for item in metas} == {"quick", "full"}
    assert {item["mode"] for item in metas} == {"platform-ops", "code-and-platform"}
    for payload in metas:
        _assert_meta(payload)
        dumped = json.dumps(payload)
        for secret in ("cookie", "token", "password", "secret"):
            assert secret not in dumped.lower()
    for heading in (
        "session_key 清洗",
        "状态转移",
        "上下文校验",
        "代码基线校验",
        "二期 dsh-plugin 只读契约",
        "schema_version",
        "business_id",
    ):
        assert heading in text


def test_templates_cover_spec_plan_and_verify_tables():
    quick = _read(SDD / "templates" / "quick-spec.md")
    full = _read(SDD / "templates" / "full-spec.md")
    plan = _read(SDD / "templates" / "full-plan.md")
    verify = _read(SDD / "templates" / "full-verify.md")
    for text in (quick, full):
        for heading in ("目标与边界", "现状基线", "审阅"):
            assert heading in text
        assert "ml context -o json" in text
    assert "执行步骤与回滚" in quick and "验收标准" in quick
    assert "类型" in plan and "回滚" in plan and "prod_risk" in plan
    assert "| 检查项/命令 | 实际状态 | 通过/失败 |" in verify
    assert "| 检查项/命令 | 实际状态 | 通过/失败 |" in _read(SDD / "references" / "scenarios.md")


def test_scenarios_cover_three_phase1_cases():
    text = _read(SDD / "references" / "scenarios.md")
    for heading in (
        "纯平台多步变更",
        "线上排障与修复闭环",
        "代码与平台联动研发",
        "platform-change",
        "incident-fix",
        "code-platform",
    ):
        assert heading in text
    for command in (
        "ml train start TASK_ID --agent",
        "ml model deploy MODEL_ID --template DEPLOY_TEMPLATE_ID --dry-run --agent",
        "ml service host log-search SERVICE_ID --type TYPE --list --no-input --agent",
        "ml jupyter files write PATH --from-file LOCAL --agent",
        "ml jupyter exec --cwd PATH --agent -- PROGRAM",
    ):
        assert command in text


def test_readme_covers_install_boundary_and_phase2():
    text = _read(SDD / "README.md")
    for phrase in (
        "wiserec-platform",
        "只操作平台、不改码",
        "skill/addons/",
        "Windows",
        "macOS",
        "Linux",
        "DSH",
        ".wiserec-sdd/",
        "dsh-plugin",
        "只读",
        "stage.py",
    ):
        assert phrase in text


@pytest.mark.parametrize("relative", [
    "SKILL.md",
    "references/schema.md",
    "references/scenarios.md",
    "templates/quick-spec.md",
    "templates/full-spec.md",
    "templates/full-plan.md",
    "templates/full-verify.md",
    "../commands/sdd.md",
])
def test_referenced_ml_commands_exist_in_cli(relative):
    path = (SDD / relative).resolve()
    tree = SCRIPT["go_cli_tree"]()
    commands = _iter_commands(_read(path))
    if relative.endswith("scenarios.md"):
        assert commands
    for command in commands:
        SCRIPT["resolve_example"](tree, command, ())
        if "--agent" in _read(path) and command.startswith("ml ") and " -o " in f" {command} ":
            tokens = command.split()
            assert "--agent" not in tokens


def test_sdd_docs_do_not_embed_secrets_or_signed_urls():
    blob = "\n".join(_skill_docs().values()).lower()
    assert "-----begin" not in blob
    assert "x-amz-signature" not in blob
    assert "authorization: bearer" not in blob
