"""环境禁止及人工确认命令：手动输入完整路径，不绑定 CLI 命令目录。"""
import re
from fastapi import HTTPException
from .models import EnvironmentCommandDeny, EnvironmentCommandConfirm

CONTROL_GROUPS = {"login", "logout", "auth", "env", "tree", "history", "context", "access", "business"}
COMMAND_PATTERN = re.compile(r'ml(?: [a-z][a-z0-9_-]*)+')


def is_denied(command, rules):
    return any(command == rule or command.startswith(rule + ' ') for rule in rules)


def known_command(command):
    """仅校验路径格式，不依赖某个 CLI 版本的命令目录。"""
    parts = command.split()
    return bool(COMMAND_PATTERN.fullmatch(command)) or (
        len(parts) >= 2 and parts[0] == "ml" and parts[1] in CONTROL_GROUPS)


def parse_commands(value):
    selected = []
    for line in value.splitlines():
        command = ' '.join(line.split())
        if command and command not in selected:
            selected.append(command)
    return selected


def denied_commands(environment):
    return sorted(rule.command for rule in environment.forbidden_commands)


def confirmation_commands(environment):
    return sorted(rule.command for rule in environment.confirmation_commands)


def policy_snapshot(environment, *, extended=False):
    policy = {'environment': environment.name, 'platform_origin': environment.platform_origin,
              'revision': environment.command_policy_revision or 0, 'deny': denied_commands(environment)}
    if extended:
        policy.update(confirm=confirmation_commands(environment), risk_level=environment.risk_level)
    return policy


def validate_commands(commands):
    if len(commands) > 500:
        raise HTTPException(400, '每份命令列表最多 500 项')
    for command in commands:
        if (len(command) > 128 or not COMMAND_PATTERN.fullmatch(command)
                or command.split()[1] in CONTROL_GROUPS):
            raise HTTPException(400, '每行需填写一条业务命令或分组，如 ml jupyter；不支持参数、通配符或基础管理入口')


def save_policy(environment, denied, confirmed, actor):
    validate_commands(denied)
    validate_commands(confirmed)
    if set(denied).intersection(confirmed):
        raise HTTPException(400, '同一命令不能同时添加到两个列表。')
    changed = False
    for rules, selected, model in (
            (environment.forbidden_commands, set(denied), EnvironmentCommandDeny),
            (environment.confirmation_commands, set(confirmed), EnvironmentCommandConfirm)):
        previous = {rule.command for rule in rules}
        if previous != selected:
            rules[:] = [rule for rule in rules if rule.command in selected]
            rules.extend(model(command=command, created_by=actor) for command in sorted(selected - previous))
            changed = True
    if changed:
        environment.command_policy_revision = (environment.command_policy_revision or 0) + 1
