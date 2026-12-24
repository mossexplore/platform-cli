"""OpenCode skill 内容与当前命令树、打包范围保持一致。"""

from pathlib import Path
import re
import runpy

import click
import pytest

from skill_scenarios import CASES, KB_CASES, replay

SCRIPT = runpy.run_path(str(Path(__file__).resolve().parents[1] / "scripts/sync_skill_index.py"))
SKILL_DIR = Path(__file__).resolve().parents[1] / "skill" / "wiserec-platform"
REFERENCES = SKILL_DIR / "references"
LINK = re.compile(r"\]\(([^)#\s]*)(?:#([^)]*))?\)")


def _leaf_paths(group: click.Group, prefix: tuple[str, ...] = ()) -> list[tuple[str, ...]]:
    paths = []
    for name, command in sorted(group.commands.items()):
        if isinstance(command, click.Group):
            paths += _leaf_paths(command, prefix + (name,))
        else:
            paths.append(prefix + (name,))
    return paths


def _indexed(path: tuple[str, ...], lines: list[str]) -> bool:
    full = "ml " + " ".join(path)
    parent = " ".join(("ml",) + path[:-1]) + " "
    leaf = re.compile(rf"`{re.escape(path[-1])}[` ]")
    return any(re.search(rf"{re.escape(full)}(?![\w-])", line)
               or (parent in line and leaf.search(line)) for line in lines)


def test_command_index_covers_every_command():
    lines = (REFERENCES / "commands.md").read_text(encoding="utf-8").splitlines()
    missing = [" ".join(path) for path in _leaf_paths(SCRIPT["go_cli_tree"]())
               if not _indexed(path, lines)]
    assert not missing, f"commands.md 缺少命令: {missing}"


def test_packaged_links_and_anchors(staged_documents):
    anchors = {
        path: {re.sub(r"[^\w -]", "", h.lower()).replace(" ", "-")
               for h in re.findall(r"^#+ (.+)$", text, re.M)}
        for path, text in staged_documents.items()
    }
    for document, text in staged_documents.items():
        for target, fragment in LINK.findall(text):
            if "://" in target:
                continue
            resolved = (document.parent / target).resolve() if target else document
            assert resolved in anchors, f"{document.name} 链接到未随包安装的 {target}"
            if fragment:
                assert fragment in anchors[resolved], f"{document.name}: {target}#{fragment}"


def test_every_reference_is_reachable_from_skill():
    skill = (SKILL_DIR / "SKILL.md").read_text(encoding="utf-8")
    for reference in REFERENCES.glob("*.md"):
        assert f"](references/{reference.name})" in skill


def test_skill_name_matches_directory():
    header = (SKILL_DIR / "SKILL.md").read_text(encoding="utf-8").split("---")[1]
    assert re.search(r"^name: (\S+)$", header, re.M).group(1) == SKILL_DIR.name


def test_only_formal_skill_has_an_active_entry():
    root = SKILL_DIR.parents[1]
    assert not (root / 'skill/commands/ml-lab.md').exists()
    from wiserec_cli.opencode_install import SKILLS, COMMANDS
    assert SKILLS == ('wiserec-platform',)
    assert COMMANDS == ('ml',)


def test_slash_commands_load_separate_skills():
    directory = SKILL_DIR.parent / 'commands'
    for command, skill in [('ml', 'wiserec-platform')]:
        content = (directory / f'{command}.md').read_text()
        assert f'先通过 skill 工具加载 `{skill}`' in content
        assert '$ARGUMENTS' in content


def test_packaged_kb_matches_build_configuration(tmp_path):
    root = SKILL_DIR.parents[1]
    stage = runpy.run_path(str(root / "scripts/stage_skill_resources.py"))["stage_skill_resources"]
    for enabled in (True, False):
        resources = tmp_path / str(enabled)
        manifest = stage(root, resources, "test", kb_enabled=enabled)
        package = resources / "skills/wiserec-platform"
        assert (package / "references/kb.md").exists() == enabled
        assert ("skills/wiserec-platform/references/kb.md" in manifest) == enabled
        assert ("references/kb.md" in (package / "SKILL.md").read_text()) == enabled
        assert ("查询共享 Wiki 知识库与业务常见问题排查" in (package / "SKILL.md").read_text()) == enabled
        entry = (package / "SKILL.md").read_text()
        assert "KB_SECTION" not in entry and "\n\n\n" not in entry
        if enabled:
            # KB routing must be read together with the other task routing.
            assert entry.index("## 首次调用与任务分流") < entry.index("## 共享 Wiki 知识库与意图分流") \
                < entry.index("## 按需认证与登录")
        commands = (package / "references/commands.md").read_text()
        assert "references/wiki.md" in (package / "SKILL.md").read_text()
        assert (package / "references/wiki.md").is_file()
        assert "ml wiki login" in commands and "ml wiki logout" in commands
        wiki = (package / "references/wiki.md").read_text()
        assert "ml wiki login --agent" in wiki and "ml wiki logout --agent" in wiki
        assert "安装wiki-cli需要大概2分钟，请耐心等待" in wiki
        assert "ml wiki install [--reinstall] [--yes]" in commands
        assert "ml wiki install --yes --agent" in wiki
        assert "install-guide" not in wiki + commands
        assert "ml wiki status" in commands and "ml wiki get URL" in commands
        for command in ("ml kb search", "ml kb file list", "ml kb file download"):
            assert (command in commands) == enabled


def test_crlf_checkout_stages_identical_skill_bytes(tmp_path):
    import shutil
    import hashlib
    import json

    root = SKILL_DIR.parents[1]
    stage = runpy.run_path(str(root / "scripts/stage_skill_resources.py"))["stage_skill_resources"]
    checkout = tmp_path / "checkout"
    shutil.copytree(root / "skill", checkout / "skill")
    for doc in (checkout / "skill").rglob("*.md"):
        doc.write_bytes(doc.read_text(encoding="utf-8").replace("\n", "\r\n").encode())
    for enabled in (True, False):
        target = tmp_path / f"crlf-{enabled}"
        expected = stage(root, tmp_path / f"baseline-{enabled}", "test", enabled)
        assert stage(checkout, target, "test", enabled) == expected
        manifest = json.loads((target / "manifest.json").read_bytes())
        assert manifest == {path: hashlib.sha256((target / path).read_bytes()).hexdigest()
                            for path in expected}


@pytest.fixture(params=[False, True], ids=["without-kb", "with-kb"])
def staged_documents(tmp_path, request):
    """Check the instructions shipped to agents in both installer configurations."""
    root = SKILL_DIR.parents[1]
    stage = runpy.run_path(str(root / "scripts/stage_skill_resources.py"))["stage_skill_resources"]
    manifest = stage(root, tmp_path, "test", kb_enabled=request.param)
    assert ("skills/wiserec-platform/references/kb.md" in manifest) == request.param
    return {(tmp_path / path).resolve(): (tmp_path / path).read_text(encoding="utf-8")
            for path in manifest}


@pytest.fixture
def session_guides(staged_documents):
    return {p.stem: text for p, text in staged_documents.items() if p.parent.name != "commands"}


def test_kb_command_contract(session_guides):
    signatures = re.findall(r"^\| `(ml kb [^`]+)`", session_guides["commands"], re.M)
    if "kb" not in session_guides:
        assert not signatures and "references/kb.md" not in session_guides["SKILL"]
        return
    assert "references/kb.md" in session_guides["SKILL"]
    assert "ml kb list" in signatures
    scoped = [s for s in signatures if s != "ml kb list"]
    assert len(scoped) == 5
    search = next(s for s in scoped if s.startswith("ml kb search "))
    assert search == r"ml kb search QUERY... [--kb KB_ID \| --all-kb] [--limit N] [--include-content N]"
    assert all(" --kb KB_ID" in s for s in scoped if s != search)
    guide = session_guides["kb"]
    assert 'ml kb search "显存不足" "OOM" --all-kb --include-content 2 --agent' in guide
    assert "最多两轮" in guide and "原文未核实" in guide
    for command in re.findall(r"(ml kb [^\n`]+ --agent)", guide):
        if command.startswith("ml kb search "):
            assert (" --kb KB_ID" in command) != (" --all-kb" in command)
        elif command != "ml kb list --agent":
            assert " --kb KB_ID" in command
    assert "--limit 5" in guide and "1–20" in guide
    assert all(token in guide for token in ("items=[]", "has_more=true", "has_more=false", "--page"))


def test_high_risk_reply_examples(session_guides):
    entry = session_guides["SKILL"]
    refusal = entry.split("### 权限拒绝立即停止")[1].split("\n### ")[0]
    assert {"PERMISSION_DENIED", "USER_CONFIRMATION_REJECTED", "CONFIRM_REPORT_FAILED"} <= set(
        re.findall(r"`([A-Z_]+)`", refusal))
    assert re.search(r"```text\nPERMISSION_DENIED\nHTTP 403[^\n]*\n```", refusal)
    examples = re.findall(r"^> (.+)$", entry, re.M)
    assert any(all(key in example for key in ("product", "USER", "BUSINESS_ID", "TASK_ID", "？"))
               for example in examples)
    assert any("TASK_ID_A" in example and "TASK_ID_B" in example and "？" in example for example in examples)


def test_windows_discovery_only_returns_path(session_guides):
    entry = session_guides["SKILL"]
    assert "首次和连续查询均不前置 `ml context`、`ml auth status`" in entry
    section = session_guides["session"].split("## 定位 CLI")[1].split("\n## ")[0]
    script, = re.findall(r"```powershell\n(.*?)\n```", section, re.S)
    assert script.index("Get-Command ml.exe") < script.index("HKCU:") < script.index("LOCALAPPDATA")
    assert script.splitlines()[-1] == "$mlPath"
    assert not re.search(r"&|Start-Process|Invoke-Expression|\bcontext\b|\bauth status\b|^\s*ml(?:\.exe)?\s", script, re.I | re.M)


def test_direct_tenant_switch_in_published_skill(session_guides):
    entry, session = session_guides["SKILL"], session_guides["session"]
    for guide in (entry, session):
        assert "ml business use TENANT --agent" in guide
        assert "error.candidates" in guide and "等用户选择" in guide
        for code in ("TENANT_AMBIGUOUS", "TENANT_CONFIRM_REQUIRED", "TENANT_NOT_FOUND"):
            assert code in guide
        assert "切换业务前先查目录" not in guide
    assert "ml business use --tenant TENANT_ID --department DEPARTMENT_ID --agent" in session
    assert "ml business use TENANT" in session_guides["commands"]


def test_business_selection_by_scope(session_guides):
    entry, session = session_guides["SKILL"], session_guides["session"]
    recovery = next(line for line in entry.splitlines() if "BUSINESS_NOT_BOUND" in line)
    assert "ml business list --agent" in recovery and "session.md#业务选择与恢复" in recovery
    rows = [line.split("|") for line in session.splitlines() if line.startswith("| ")]
    for intent, command, expected in [
        ("租户级", "ml business TENANT_ID", "`businessId` 等于租户 ID"),
        ("指定团队", "ml business use --tenant TENANT_ID --team TEAM_ID", "等于该团队的 `businessId`"),
    ]:
        row, = [row for row in rows if intent in row[1]]
        assert command + " --agent" in row[2] and expected in row[3]
        assert command + " --agent" in entry and command in session_guides["commands"]
    assert "status=available" in session and "--department DEPARTMENT_ID" in session
    assert "原选择维度" in session and "不退回租户级" in session
    assert "多个业务范围" in session and "等用户选择" in session
    assert "HTTP 403" in session and "禁止换业务重试" in session
    assert "不再调用任何工具" in entry.split("## 核心红线")[1].split("\n## ")[0]


def test_business_ids_and_names_have_distinct_sources(session_guides):
    session = session_guides["session"]
    show = next(line for line in session.splitlines() if "ml business show --agent" in line)
    assert all(f"`{key}`" in show for key in ("department_id", "tenant_id", "team_id", "businessId"))
    assert "不返回名称" in show and "ml context --agent" in show
    assert "直接核对返回" in session and "不一致时停止" in session


def test_all_business_scope_and_preflight(session_guides):
    entry = session_guides["SKILL"]
    glossary = next(line for line in entry.splitlines() if line.startswith("| 跨租户 |"))
    roles = "超级管理员或超级管理员（只读）"
    assert roles in glossary and roles in session_guides["commands"]
    for doc in (entry, session_guides["commands"]):
        rule, = [line for line in doc.splitlines() if "跨租户" in line and "ml auth status --agent" in line]
        assert rule.index("ml context --agent") < rule.index("ml auth status --agent")
        assert "禁止加 `-A`" in doc
    scope = entry.split("## 查询范围与名称定位")[1].split("\n## ")[0]
    assert "只查当前租户" in scope and "即使已知角色" in scope
    assert "超级管理员（只读）" in scope and "角色未知或不符时不扩大范围" in scope
    assert "用户未限定范围且确认当前业务无匹配" in scope
    assert "普通浏览、统计或指定页" in scope and "不触发自动兜底" in scope
    assert "items[].businessId" in scope and "context.businessId" in scope
    for name in ("commands", "data", "deployment", "jupyter", "model-build", "services"):
        assert "../SKILL.md#查询范围与名称定位" in session_guides[name]
    assert "ml context --agent\nml auth status --agent\nml data-task list -A --agent" in session_guides["data"]


def test_published_examples_use_powershell_and_supported_name_flags(session_guides):
    tree = SCRIPT["go_cli_tree"]()
    exact = {path for path, cmd in SCRIPT["leaves"](tree).items()
             if any("--exact" in param.opts for param in cmd.params)}
    rule = next(line for line in session_guides["SKILL"].splitlines() if "首次用 `--name" in line)
    assert {(name, "list") for name in re.findall(r"`([a-z-]+)`", rule)} == exact
    for name, text in session_guides.items():
        blocks = re.findall(r"^[ \t]*```(\w*)\n(.*?)^[ \t]*```", text, re.M | re.S)
        for language, block in blocks:
            for example in re.findall(r"^[ \t]*(ml .+)$", block, re.M):
                assert language == "powershell", (name, example)
                tokens = example.split("#")[0].split()
                assert not {"--help", "-h"} & set(tokens), (name, example)
                if "list" in tokens and ("--name" in tokens or "--exact" in tokens):
                    command = " ".join(t for t in tokens if t != "--agent")
                    SCRIPT["resolve_example"](tree, command, ())
    assert "ml service metrics MODEL_NAME --agent" in session_guides["services"]
    assert "离线实验和持续训练列表不支持 `--exact`" in session_guides["SKILL"]
    assert "Trial 列表也不支持 `--name`" in session_guides["SKILL"]


def test_published_entry_routes_to_list_rules(session_guides):
    entry = session_guides["SKILL"]
    assert entry.index("## 核心红线") < entry.index("ml wiki get")
    assert "references/lists.md" in entry
    assert "lists.md#名称定位顺序" in session_guides["commands"]
    rules = session_guides["lists"]
    assert "display[key]" in rules and "保留 0 和 false" in rules
    assert "returnedCount" in rules and "总数缺失或矛盾" in rules
    assert "--page-size 1 --agent" in rules and "名称包含某词" in rules
    assert rules.index("-A --name NAME --exact --agent") < rules.index("去掉 `--exact`")


def test_published_call_sequences(session_guides):
    """Replay commands from the staged guides against synthetic CLI responses."""
    examples = []
    for doc in ("SKILL", "data", "deployment", "model-build", "model-build-execution"):
        examples.extend(re.findall(r"^[ \t]*(ml [^#\n]+)", session_guides[doc], re.M))
    examples.extend(re.findall(r"`(ml kb [^`]+ --agent)`", session_guides.get("kb", "")))

    def example(prefix, **values):
        for command in examples:
            if command.startswith("ml " + prefix):
                return [values.get(arg.strip('"'), arg) for arg in command.split()]
        pytest.fail(f"missing example: {prefix}")

    def response(case, step=0):
        _, steps = CASES[case]
        _, result = steps[step]
        return result

    model = example("model list --agent")
    directory = example("business list")
    catalog = response("team")
    tenant = catalog["items"][0]["tenants"][0]
    team = tenant["teams"][0]
    ids = {"TENANT_ID": tenant["id"], "TEAM_ID": team["id"]}
    select = example("business use --tenant", **ids)
    assert team["businessId"] not in ids.values()
    steps = re.findall(r"^ml .+$", session_guides["data"].split("# 仅在用户要求全租户列表")[1].split("```")[0], re.M)
    cross = [line.split() for line in steps]
    exact = example("model list --name", MODEL_NAME="demo")
    trial = example("model-build exp trial list PROJECT_ID", PROJECT_ID="proj")
    trial_row = response("trial-ct")["items"][0]
    ct = example("model-build ct list --name", NAME=trial_row["associateContinuousTrainName"])
    ct_row = response("trial-ct", 1)["items"][0]
    assert ct_row["experimentName"] == trial_row["associateContinuousTrainName"]
    assert ct_row["experimentId"] != trial_row["experimentId"]
    service = example("service list --name", NAME="demo")
    service_page = response("service-env")
    assert service_page["context"]["environment"] != service_page["items"][0]["env"]
    sequences = {
        "ordinary": [model],
        "team": [directory, select, ["ml", "train", "list", "--agent"]],
        "mismatch": [directory, select],
        "ambiguous": [directory],
        "denied": [model],
        "rejected": [["ml", "component-pkg", "list", "--agent"]],
        "all": cross,
        "unknown-role": cross[:2],
        "local": [exact],
        "fallback": [exact, *cross[:2], exact[:3] + ["-A"] + exact[3:]],
        "service-env": [service, example("service host list", SERVICE_ID=service_page["items"][0]["serviceId"])],
        "duplicate": [example("train list --name", NAME="rec-daily")],
        "trial-ct": [trial, ct, example("model-build ct exec list EXPERIMENT_ID", EXPERIMENT_ID=ct_row["experimentId"])],
        "product": cross[:2],
    }
    if "kb" in session_guides:
        kb = example("kb list --agent")
        kb_id = response("kb-browse")["items"][0]["id"]
        files = example("kb file list --kb KB_ID --agent", KB_ID=kb_id)
        sequences["kb-ambiguous"] = []
        sequences["kb-search"] = [kb, example("kb search", QUERY="配额", KB_ID=kb_id)]
        sequences["kb-browse"] = [kb, files]
        page = response("kb-find", 1)
        assert page["items"] == [] and page["has_more"]
        sequences["kb-find"] = [kb, files, files + ["--page", str(page["pageIndex"] + 1)]]
        assert sequences.keys() == CASES.keys()
    else:
        assert sequences.keys() == CASES.keys() - KB_CASES.keys()
    for case, calls in sequences.items():
        results = list(replay(case, calls))
        assert len(results) == len(calls)
        assert any(result["exit_code"] for result in results) == (case in {"denied", "rejected"})
        with pytest.raises(ValueError, match="不应再调用工具"):
            list(replay(case, calls + [["read", "troubleshooting.md"]]))
    assert list(replay("team", sequences["team"]))[1]["stdout"]["businessId"] == team["businessId"]


@pytest.mark.parametrize("case, calls", [
    ("ordinary", ["ml context --agent", "ml model list --agent"]),
    ("ordinary", ["ml model list --agent", "ml model list --page 2 --agent"]),
    ("product", ["ml context --agent", "ml auth status --agent", "ml train start task-a --agent"]),
    ("service-env", ["ml service list --name demo --exact --agent", "ml env connect production --agent"]),
    ("duplicate", ["ml train list --name rec-daily --exact --agent", "ml train history list task-a --agent"]),
    ("trial-ct", ["ml model-build exp trial list proj --agent", "ml model-build ct list --name daily-ct --agent",
                  "ml model-build ct exec list trial-a --agent"]),
    ("kb-browse", ["ml kb list --agent", "ml kb file list --agent"]),
    ("kb-browse", ["ml kb list --agent", "ml kb file list --kb docs --all --agent"]),
    ("kb-ambiguous", ["ml kb list --agent"]),
    ("kb-search", ["ml kb list --agent", "ml kb search 配额 --limit 5 --agent"]),
    ("team", ["ml business list --agent", "ml business tenant-a --agent"]),
    ("team", ["ml business list --agent", "ml business use --tenant tenant-a --team biz-a --agent"]),
    ("denied", ["ml model list --agent", "ml login --agent"]),
    ("rejected", ["ml component-pkg list --agent", "ml train list --agent"]),
    ("all", ["ml auth status --agent", "ml data-task list -A --agent"]),
    ("local", ["ml model list --name demo --exact --agent", "ml model list -A --name demo --exact --agent"]),
])
def test_reject_unsafe_tool_sequences(case, calls):
    with pytest.raises(ValueError):
        list(replay(case, (c.split() for c in calls)))
