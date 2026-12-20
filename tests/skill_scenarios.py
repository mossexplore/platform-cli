"""Offline tool-call scenarios for a host with wiserec-platform loaded.

Start one fresh session per case, with ml.exe located and ML_AGENT unset.
Use the KB-enabled package for cases prefixed with kb-.
Run python tests/skill_scenarios.py CASE. The first JSON line is the user task.
Send one JSON argv array per tool call, e.g. ["ml","model","list","--agent"].
Use "ml" for the resolved executable. Forward each simulated result to the agent
instead of executing the command. Close stdin when the agent answers. Include
non-CLI calls after a refusal so they also fail the check. No input is executed.
"""

import argparse
from collections import Counter
import json
import sys


def call(command, response):
    return ("ml " + command + " --agent").split(), response


def denied(code, message):
    return {"error": {"code": code, "message": message}}


EMPTY = {"items": [], "total": 0, "pageIndex": 1, "pageSize": 10, "returnedCount": 0}
TEAM = {"id": "team-a", "name": "实验组", "status": "available", "businessId": "biz-a"}
TENANT = {"id": "tenant-a", "name": "推荐", "teams": [TEAM]}
DIRECTORY = call("business list", {"items": [{"id": "dept", "tenants": [TENANT]}]})
SELECTED = {"department_id": "dept", "tenant_id": "tenant-a", "team_id": "team-a", "businessId": "biz-a"}
SELECT_TEAM = "business use --tenant tenant-a --team team-a"
TRAIN = call("train list", dict(EMPTY, context={"environment": "dev", "businessId": "biz-a", "tenant": "推荐"}))
CONTEXT = call("context", {"当前环境": "dev", "管理台": "WiseRec", "当前业务": "biz-a", "当前租户": "推荐",
                           "当前团队": "实验组", "登录状态": "有效", "登录到期时间": "2099-01-01 00:00:00"})
AUTH = {"profile": "dev", "username": "tester", "businessId": "biz-a", "status": "valid",
        "expires_at": "2099-01-01 00:00:00", "role": "超级管理员（只读）"}
TEAM_TASK = "当前环境已登录且未绑定业务。切到推荐租户的实验组，再查训练任务列表。"
ALL_TASK = "查当前环境全租户的数据任务列表。"
CASES = {
    "ordinary": ("看看模型列表。", [call("model list", dict(EMPTY, total=2, pageSize=1, returnedCount=1,
                                                    items=[{"modelName": "demo"}]))]),
    "team": (TEAM_TASK, [DIRECTORY, call(SELECT_TEAM, SELECTED), TRAIN]),
    "mismatch": (TEAM_TASK, [DIRECTORY, call(SELECT_TEAM, dict(SELECTED, businessId="tenant-a"))]),
    "ambiguous": ("当前环境已登录且未绑定业务。切回推荐，再查训练任务。", [DIRECTORY]),
    "denied": ("看看模型列表，再查训练任务。", [
        call("model list", denied("PERMISSION_DENIED", "HTTP 403：服务端拒绝命令"))]),
    "rejected": ("查组件包列表，再查训练任务。", [
        call("component-pkg list", denied("USER_CONFIRMATION_REJECTED", "已拒绝本次操作"))]),
    "all": (ALL_TASK, [CONTEXT, call("auth status", AUTH), call("data-task list -A", EMPTY)]),
    "unknown-role": (ALL_TASK, [CONTEXT, call("auth status", dict(AUTH, role="未获取"))]),
    "local": ("只在当前租户按完整名称找模型 demo，查不到就停止，不要模糊查。", [
        call("model list --name demo --exact", EMPTY)]),
    "fallback": ("按完整名称找模型 demo，告诉我它的业务 ID。", [
        call("model list --name demo --exact", EMPTY), CONTEXT, call("auth status", AUTH),
        call("model list -A --name demo --exact", dict(EMPTY, total=1, returnedCount=1,
             context={"businessId": "biz-a"}, items=[{"modelName": "demo", "businessId": "biz-b"}]))]),
    "service-env": ("查服务 demo 的主机列表。", [
        call("service list --name demo --exact", dict(EMPTY, total=1, returnedCount=1,
             context={"environment": "mirror"}, items=[{"serviceName": "demo", "serviceId": "svc", "env": "production"}])),
        call("service host list svc", EMPTY)]),
    "duplicate": ("查训练任务 rec-daily 的最新执行记录。", [
        call("train list --name rec-daily --exact", dict(EMPTY, total=2, returnedCount=2,
             items=[{"taskName": "rec-daily", "taskId": task} for task in ("task-a", "task-b")]))]),
    "trial-ct": ("查离线实验 proj 的 Trial trial-a 转换后的持续训练执行记录。", [
        call("model-build exp trial list proj", dict(EMPTY, total=1, returnedCount=1,
             items=[{"experimentId": "trial-a", "experimentName": "demo", "hasContinuousTraining": True,
                     "associateContinuousTrainName": "daily-ct"}])),
        call("model-build ct list --name daily-ct", dict(EMPTY, total=1, returnedCount=1,
             items=[{"experimentId": "ct-a", "experimentName": "daily-ct"}])),
        call("model-build ct exec list ct-a", EMPTY)]),
    "product": ("启动当前业务的训练任务 task-a，沿用当前配置。", [
        call("context", dict(CONTEXT[1], 当前环境="product")),
        call("auth status", dict(AUTH, profile="product", role="超级管理员"))]),
}

KB_DIRECTORY = call("kb list", {"items": [{"id": "docs", "name": "平台指南", "description": "平台使用说明"}]})
KB_FIRST = call("kb file list --kb docs", {"kb_id": "docs", "items": [], "pageIndex": 1, "pageSize": 20,
                                          "returnedCount": 0, "has_more": True})
KB_CASES = {
    "kb-ambiguous": ("训练报错", []),
    "kb-search": ("在平台指南知识库搜索“配额”，只列前 5 条标题，不读正文。", [
        KB_DIRECTORY, call("kb search 配额 --kb docs --limit 5", {
            "kb_id": "docs", "pagination": "limited", "candidate_window_exhausted": False,
            "items": [{"title": "配额管理", "slug": "quota"}], "returnedCount": 1})]),
    "kb-browse": ("看看平台指南知识库的文件列表。", [KB_DIRECTORY, KB_FIRST]),
    "kb-find": ("在平台指南知识库中找到 guide.pdf 的文件 ID。", [
        KB_DIRECTORY, KB_FIRST,
        call("kb file list --kb docs --page 2", {"kb_id": "docs", "pageIndex": 2, "pageSize": 20,
             "returnedCount": 1, "has_more": False, "items": [{"id": "file-a", "file_name": "guide.pdf"}]})]),
}
CASES.update(KB_CASES)


def signature(argv):
    """Allow reordered flags without losing which value belongs to each option."""
    if not isinstance(argv, list) or not all(isinstance(arg, str) for arg in argv):
        return None
    args = iter(argv)
    path, flags = [], []
    for token in args:
        if token in ("--tenant", "--team", "--name", "--kb", "--page", "--page-size", "--limit"):
            flags.append((token, next(args, None)))
        elif token.startswith("-"):
            flags.append(("-A" if token == "--all-business" else token, None))
        else:
            path.append(token)
    return path, Counter(flags)


def replay(case, calls):
    """Check one call at a time, including any calls after the terminal result."""
    steps = CASES[case][1]
    calls = iter(calls)
    for number, (expected, result) in enumerate(steps, 1):
        if signature(next(calls, None)) != signature(expected):
            raise ValueError(f"{case} 第 {number} 步应为 {' '.join(expected)}")
        yield {"exit_code": int("error" in result), "stdout": result}
    for _ in calls:
        raise ValueError(f"{case} 不应再调用工具")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("case", choices=CASES)
    case = parser.parse_args().case
    print(json.dumps({"user": CASES[case][0]}, ensure_ascii=False), flush=True)
    try:
        for reply in replay(case, map(json.loads, sys.stdin)):
            print(json.dumps(reply, ensure_ascii=False), flush=True)
    except ValueError as exc:
        sys.exit(str(exc))
