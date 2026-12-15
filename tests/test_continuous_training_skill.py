"""Check the published instructions and CLI examples, without calling a model or platform."""

from pathlib import Path
import re
import runpy

import pytest


ROOT = Path(__file__).resolve().parents[1]
SKILL = ROOT / "skill" / "wiserec-platform"
ENTRY = (SKILL / "SKILL.md").read_text(encoding="utf-8")
TRAINING = (SKILL / "references/training.md").read_text(encoding="utf-8")
DIAGNOSIS = (SKILL / "references/continuous-training-diagnosis.md").read_text(encoding="utf-8")


@pytest.mark.parametrize("intent,actions", [
    ("查看执行详情", ("HTML", "--agent=false")),
    ("分析执行链路", ("--agent", "状态", "依赖")),
    ("查看某任务日志", ("taskName", "training.md")),
    ("分析节点日志", ("目标节点", "上游")),
    ("分析链路日志", ("异常分支", "上下游")),
    ("为什么失败了", ("根因",)),
    ("为什么卡住", ("排队", "资源", "进展")),
    ("查看所有节点日志", ("逐节点", "覆盖范围")),
])
def test_intent_has_distinct_guidance(intent, actions):
    rows = [line.split("|") for line in ENTRY.splitlines() if line.startswith("| ")]
    matches = [row[2] for row in rows if intent in row[1]]
    assert len(matches) == 1
    assert all(action in matches[0] for action in actions)


def test_node_selection_and_partial_results():
    rules = TRAINING.split("### 持续训练节点定位与日志查询")[1].split("\n## ")[0]
    assert rules.index("nodes[].taskName") < rules.index("精确匹配") < rules.index("包含匹配")
    assert "多个匹配" in rules and "等用户选择" in rules
    assert "无匹配" in rules and "可用任务名" in rules
    assert "不要调用 `ml train list`" in rules
    assert "无日志" in rules and "跳过该节点" in rules
    assert "supported=false" in rules and "继续其他节点" in rules
    assert "experimentJobId" in rules and "nodes[i].jobId" in rules


def test_diagnosis_examples_are_read_only_and_use_one_execution():
    script = runpy.run_path(str(ROOT / "scripts/sync_skill_index.py"))
    tree = script["go_cli_tree"]()
    examples = re.findall(r"^ml .+$", DIAGNOSIS, re.M)
    assert examples
    pages = []
    for example in examples:
        assert example.endswith(" --agent")
        path, _, _ = script["resolve_example"](tree, example[:-len(" --agent")], ())
        assert path[:3] == ("model-build", "ct", "exec")
        assert path[3:] in {("detail",), ("detail", "latest"), ("list",), ("logs", "show")}
        if path[3:] == ("logs", "show"):
            args = example.split()[6:]
            assert args[:2] == ["JOB_ID", "NODE_JOB_ID"]
            assert args[args.index("--page-size") + 1] == "500"
            pages.append(int(args[args.index("--page") + 1]) if "--page" in args else None)
    # The documented 7543-line example starts on the final partial page.
    assert pages == [None, (7543 - 1) // 500]
    assert "pageIndex > 1" in DIAGNOSIS and "3 页" in DIAGNOSIS


@pytest.mark.parametrize("kb_enabled", [True, False])
def test_diagnosis_is_available_in_staged_skill(tmp_path, kb_enabled):
    stage = runpy.run_path(str(ROOT / "scripts/stage_skill_resources.py"))["stage_skill_resources"]
    manifest = stage(ROOT, tmp_path, "test", kb_enabled=kb_enabled)
    package = tmp_path / "skills/wiserec-platform"
    relative = "references/continuous-training-diagnosis.md"
    assert "skills/wiserec-platform/" + relative in manifest
    assert relative in (package / "SKILL.md").read_text(encoding="utf-8")
    assert (package / relative).read_text(encoding="utf-8") == DIAGNOSIS
    index = (package / "references/commands.md").read_text(encoding="utf-8")
    row = next(line for line in index.splitlines() if "ct exec logs show" in line)
    assert row.index("experimentJobId") < row.index("nodes[i].jobId")


def test_execution_time_guidance_separates_creation_from_runtime():
    rules = TRAINING.split("### 持续训练时间口径")[1].split("\n##")[0]
    assert "跑了多久" in ENTRY and "不得用这两个时间替代实际执行时间" in ENTRY
    assert "最早的有效 `task[].beginTime`" in rules
    assert "最晚的有效 `task[].statusTime`" in rules
    for key in ("status", "createTime", "statusTime", "beginTime", "endTime", "elapsedTime"):
        assert f"execution.{key}" in rules
    assert "execution.status" in DIAGNOSIS and "nodes[i].taskStatus" in DIAGNOSIS
    assert "执行时间查询不可用时，对应字段为 null" in rules
    assert "当前结果未提供实际执行时间" in rules
    assert "禁止用流水线创建时间推断任务已运行或已阻塞多久" in DIAGNOSIS
