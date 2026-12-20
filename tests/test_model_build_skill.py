"""Check the published instructions and CLI examples, without calling a model or platform."""

from pathlib import Path
import re
import runpy

import pytest


ROOT = Path(__file__).resolve().parents[1]
SKILL = ROOT / "skill" / "wiserec-platform"
ENTRY = (SKILL / "SKILL.md").read_text(encoding="utf-8")
OBJECTS = (SKILL / "references/model-build.md").read_text(encoding="utf-8")
EXECUTION = (SKILL / "references/model-build-execution.md").read_text(encoding="utf-8")
DIAGNOSIS = (SKILL / "references/model-build-diagnosis.md").read_text(encoding="utf-8")


@pytest.mark.parametrize("intent,actions", [
    ("查看执行详情", ("HTML", "--agent=false")),
    ("分析执行链路", ("--agent", "状态", "依赖")),
    ("查看某任务日志", ("taskName", "#节点定位与日志查询")),
    ("分析节点日志", ("目标节点", "上游")),
    ("分析链路日志", ("异常分支", "上下游")),
    ("为什么失败了", ("根因",)),
    ("为什么卡住", ("排队", "资源", "进展")),
    ("查看所有节点日志", ("逐节点", "覆盖范围")),
])
def test_intent_has_distinct_guidance(intent, actions):
    assert "references/model-build-execution.md#按意图选择查询方式" in ENTRY
    guidance = EXECUTION.split("## 按意图选择查询方式")[1].split("\n## ")[0]
    rows = [line.split("|") for line in guidance.splitlines() if line.startswith("| ")]
    matches = [row[2] for row in rows if intent in row[1]]
    assert len(matches) == 1
    assert all(action in matches[0] for action in actions)


def test_node_selection_and_partial_results():
    rules = EXECUTION.split("## 节点定位与日志查询")[1].split("\n## ")[0]
    assert rules.index("nodes[].taskName") < rules.index("精确匹配") < rules.index("包含匹配")
    assert "多个匹配" in rules and "等用户选择" in rules
    assert "无匹配" in rules and "可用任务名" in rules
    assert "不要调用 `ml train list`" in rules
    assert "无日志" in rules and "跳过该节点" in rules
    assert "supported=false" in rules and "继续其他节点" in rules
    assert "experimentJobId" in rules and "nodes[i].jobId" in rules


TRIAL = ("model-build", "exp", "trial", "exec")
CT = ("model-build", "ct", "exec")


def test_model_build_examples_match_cli():
    script = runpy.run_path(str(ROOT / "scripts/sync_skill_index.py"))
    tree = script["go_cli_tree"]()
    for text in (ENTRY, OBJECTS, EXECUTION, DIAGNOSIS):
        examples = re.findall(r"^[ ]*(ml model-build .+)$", text, re.M)
        assert examples
        for example in examples:
            command = re.sub(r" --agent(?:=false)?$", "", example)
            path, _, _ = script["resolve_example"](tree, command, ())
            if path[:3] == TRIAL[:3]:
                assert "--name" not in example
            if path in (TRIAL + ("list",), TRIAL + ("detail", "latest")):
                assert " TRIAL_ID" in command
            if path[-2:] == ("logs", "show"):
                assert "logs show JOB_ID NODE_JOB_ID" in command
            if "--agent" in example:
                assert not {"-o", "--output"} & set(example.split())


def test_diagnosis_examples_are_read_only_and_use_one_execution():
    pages = {TRIAL: [], CT: []}
    for example in re.findall(r"^ml .+$", DIAGNOSIS, re.M):
        assert example.endswith(" --agent")
        tokens = example.split()[1:]
        scope = next(s for s in pages if tuple(tokens[:len(s)]) == s)
        args = tokens[len(scope):-1]
        if args[:2] == ["logs", "show"]:
            assert args[2:4] == ["JOB_ID", "NODE_JOB_ID"]
            assert args[args.index("--page-size") + 1] == "500"
            pages[scope].append(int(args[args.index("--page") + 1]) if "--page" in args else None)
        else:
            target = "TRIAL_ID" if scope == TRIAL else "EXPERIMENT_ID"
            assert args in (["detail", "JOB_ID"], ["detail", "latest", target])
    # The documented 7543-line example starts on the final partial page.
    for scope in pages:
        assert pages[scope] == [None, (7543 - 1) // 500]
        assert " ".join(scope) + " detail JOB_ID --agent" in DIAGNOSIS
    assert "pageIndex > 1" in DIAGNOSIS and "3 页" in DIAGNOSIS


@pytest.mark.parametrize("kb_enabled", [True, False])
def test_model_build_is_available_in_staged_skill(tmp_path, kb_enabled):
    stage = runpy.run_path(str(ROOT / "scripts/stage_skill_resources.py"))["stage_skill_resources"]
    manifest = stage(ROOT, tmp_path, "test", kb_enabled=kb_enabled)
    package = tmp_path / "skills/wiserec-platform"
    entry = (package / "SKILL.md").read_text(encoding="utf-8")
    for name, text in (("model-build", OBJECTS), ("model-build-execution", EXECUTION),
                       ("model-build-diagnosis", DIAGNOSIS)):
        relative = f"references/{name}.md"
        assert "skills/wiserec-platform/" + relative in manifest
        assert relative in entry
        assert (package / relative).read_text(encoding="utf-8") == text
    index = (package / "references/commands.md").read_text(encoding="utf-8")
    for scope in (TRIAL, CT):
        row = next(line for line in index.splitlines() if " ".join(scope) + " logs show" in line)
        assert row.index("experimentJobId") < row.index("nodes[i].jobId")


def test_execution_time_guidance_separates_creation_from_runtime():
    rules = EXECUTION.split("## 执行时间口径")[1].split("\n##")[0]
    assert "跑了多久" in ENTRY and "禁止用流水线创建或结束时间替代实际执行时间" in ENTRY
    assert "最早的有效 `task[].beginTime`" in rules
    assert "最晚的有效 `task[].statusTime`" in rules
    for key in ("status", "createTime", "statusTime", "beginTime", "endTime", "elapsedTime"):
        assert f"execution.{key}" in rules
    assert "execution.status" in DIAGNOSIS and "nodes[i].taskStatus" in DIAGNOSIS
    assert "执行时间查询不可用时，对应字段为 null" in rules
    assert "当前结果未提供实际执行时间" in rules
    assert "禁止用流水线创建时间推断任务已运行或已阻塞多久" in DIAGNOSIS


@pytest.mark.parametrize("document,question,expected", [
    (OBJECTS, "包括已转换的 Trial", ("exp trial exec", "Trial ID", "不支持")),
    (OBJECTS, "转换后的持续训练", ("关联查询", "完整名称", "ct exec")),
    (OBJECTS, "是否已转", ("关联字段",)),
    (OBJECTS, "仅有 Trial 名称", ("所属实验", "实验名称或 ID")),
    (OBJECTS, "打开第二个的最新链路", ("第二个 Trial", "experimentJobId")),
    (OBJECTS, "再看上游日志", ("同一个", "experimentJobId", "作业 ID")),
    (OBJECTS, "它转成的持续训练也失败了吗", ("关联名称", "不沿用 Trial")),
    (EXECUTION, "最近一次失败", ("--status FAILED", "--sort-field createTime", "--sort-order desc")),
    (EXECUTION, "当前等待", ("--status WAIT", "--status INIT", "不在 latest")),
    (EXECUTION, "指定历史周期", ("分页", "startPeriod", "endPeriod", "消歧")),
])
def test_scenario_guidance(document, question, expected):
    rows = [line.split("|") for line in document.splitlines() if line.startswith("| ")]
    actions = [row[2] for row in rows if question in row[1]]
    assert len(actions) == 1
    assert all(token in actions[0] for token in expected)


def test_trial_lookup_and_conversion_are_separate():
    routing = ENTRY.split("## Trial 与持续训练")[1].split("\n## ")[0]
    assert "ml model-build exp trial exec" in routing and "ml model-build ct exec" in routing
    assert "associateContinuousTrainName" in routing and "experimentId" in routing
    lookup, association = OBJECTS.split("## Trial 与持续训练的关联")
    assert lookup.index("exp list --name") < lookup.index("exp trial list PROJECT_ID")
    assert "精确匹配" in lookup and "多个候选" in lookup and "--page" in lookup
    assert "ml model-build ct list" not in lookup
    assert "所有持续训练都来源于 Trial" in association
    assert association.index("associateContinuousTrainName") < association.index('ct list --name "TRAIN_NAME"')
    assert "items[].experimentName" in association and "完全一致" in association
    assert "跳过关联查询" in association and "不能据此判定未转换" in association


@pytest.mark.parametrize("scope,target", [(TRIAL, "TRIAL_ID"), (CT, "EXPERIMENT_ID")])
def test_display_and_investigation_use_the_correct_object(scope, target):
    prefix = "ml " + " ".join(scope)
    for selector in ("JOB_ID", f"latest {target}"):
        detail = f"{prefix} detail {selector}"
        assert detail + " --agent=false" in EXECUTION
        assert detail + " --agent\n" in DIAGNOSIS
    assert f"{prefix} list {target} --status FAILED" in EXECUTION
    assert f"{prefix} list {target} --status WAIT" in EXECUTION
    assert f"{prefix} logs show JOB_ID NODE_JOB_ID --agent" in EXECUTION
