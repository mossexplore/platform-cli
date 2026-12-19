"""Bind a controlled check to one grant, channel, command and invocation."""
from datetime import timedelta
import secrets
from typing import Literal

from fastapi import Header, HTTPException, Request
from pydantic import BaseModel, ConfigDict, Field
from sqlalchemy import select, update

from .models import Confirmation, Environment, Grant, User, now
from .version_policy import metadata


def expire_pending(sessions):
    with sessions() as db:
        db.execute(update(Confirmation).where(
            Confirmation.decision == 'pending', Confirmation.expires_at <= now()
        ).values(decision='expired'))
        db.commit()


def identity(request):
    if len(request.headers.getlist('businessid')) != 1 or not request.headers['businessid'].strip():
        return None
    fields = {}
    for name, header in (('installation_id', 'x-cli-installation-id'),
                         ('invocation_id', 'x-cli-invocation-id'), ('request_id', 'x-request-id')):
        values = request.headers.getlist(header)
        if len(values) != 1 or not values[0].strip() or len(values[0]) > 64:
            return None
        fields[name] = values[0]
    return fields


def confirmation_check(db, body, request, business_id, policy, grant, protocol2, source):
    def deny(reason, message):
        return dict(allowed=False, require_confirm=False, reason=reason, message=message)

    if not (grant.allow_controlled_dsh or grant.allow_controlled_terminal):
        return deny('CONTROLLED_COMMAND_DENIED', '未获得当前环境的受控命令执行权限')
    if source != 'client':
        return deny('EXECUTION_CHANNEL_DENIED', '网关无法代替人员进行确认')
    if not protocol2:
        return {**deny('CONFIRM_UPGRADE_REQUIRED', '请升级至支持渠道确认的 CLI'),
                'code': 'CLI_PROTOCOL_UNSUPPORTED'}
    channels = {'dsh': grant.allow_controlled_dsh, 'terminal': grant.allow_controlled_terminal}
    if not channels.get(body.execution_channel):
        return deny('EXECUTION_CHANNEL_DENIED', '执行渠道未知或未授权，请联系管理员')
    ids = identity(request)
    if not ids:
        return deny('CONFIRM_ID_REQUIRED', '缺少有效的安装、调用或请求标识')
    scope = dict(username=body.username, environment=body.environment, command=body.command,
                 platform_origin=policy['platform_origin'], business_id=business_id,
                 channel=body.execution_channel, grant_id=grant.id, grant_revision=grant.grant_revision,
                 policy_revision=policy['revision'])
    changed = deny('CONFIRM_SCOPE_CHANGED', '授权、渠道或操作范围已变化，请重新核对')
    if body.confirmation_id is not None:
        item = db.get(Confirmation, body.confirmation_id)
        if not item or body.policy_revision != policy['revision'] or body.grant_revision != grant.grant_revision:
            return changed
        scope.update(installation_id=ids['installation_id'], invocation_id=ids['invocation_id'],
                     confirmation_id=body.confirmation_id)
    else:
        if body.policy_revision is not None or body.grant_revision is not None:
            return changed
        scope.update(ids)
        item = db.scalar(select(Confirmation).filter_by(**ids))
        if item is None:
            issued = now().replace(microsecond=0)
            item = Confirmation(confirmation_id=secrets.token_hex(16), created_at=issued,
                                expires_at=issued + timedelta(minutes=10), decision='pending', **scope)
            db.add(item)
    if any(getattr(item, key) != value for key, value in scope.items()):
        return changed
    if now() >= item.expires_at:
        return deny('USER_CONFIRMATION_EXPIRED', '确认已过期，请重新执行命令')
    if item.execution_status not in (None, 'executing'):
        return deny('CONFIRM_NOT_APPROVED', '本次执行已结束')
    if item.decision != ('approved' if body.confirmation_id else 'pending'):
        return deny('CONFIRM_NOT_APPROVED', '本次确认未获批准或已结束')
    return dict(allowed=True, require_confirm=True, confirmation_id=item.confirmation_id,
                reason='CONFIRM_APPROVED' if body.confirmation_id else 'CONFIRM_REQUIRED',
                expires_at=item.expires_at.isoformat() + 'Z', business_id=business_id,
                command=body.command, execution_channel=item.channel, grant_revision=item.grant_revision)


class ReportScope(BaseModel):
    model_config = ConfigDict(extra='forbid', strict=True)
    confirmation_id: str = Field(min_length=1, max_length=40)
    invocation_id: str = Field(min_length=1, max_length=64)
    username: str = Field(min_length=1, max_length=128)
    environment: str = Field(min_length=1, max_length=64)
    command: str = Field(min_length=1, max_length=128)
    policy_revision: int = Field(ge=0)
    grant_revision: int = Field(ge=0)
    channel: Literal['dsh', 'terminal']


class DecisionReport(ReportScope):
    event: Literal['decision']
    decision: Literal['approved', 'rejected', 'timeout', 'host_unavailable', 'cancelled',
                      'dry_run_exempt', 'preparation_failed', 'no_target']


class ExecutionReport(ReportScope):
    event: Literal['execution']
    execution_status: Literal['executing', 'not_executed', 'succeeded', 'failed', 'partial', 'unknown']
    succeeded: int = Field(ge=0, le=2147483647)
    failed: int = Field(ge=0, le=2147483647)
    skipped: int = Field(ge=0, le=2147483647)
    not_executed: int = Field(ge=0, le=2147483647)


def record_execution(db, item, body, timestamp):
    status = body.execution_status
    counts = body.model_dump(include={'succeeded', 'failed', 'skipped', 'not_executed'})
    if item.decision != 'approved':
        raise HTTPException(409, '未获批准')
    if status == 'executing' and timestamp >= item.expires_at:
        raise HTTPException(410, '确认已过期')
    if item.execution_status == status and item.result_counts == counts:
        return
    previous = None if status in ('executing', 'not_executed') else 'executing'
    if item.execution_status != previous:
        raise HTTPException(409, '执行状态冲突')
    if status == 'executing':
        grant = db.get(Grant, item.grant_id)
        env = db.get(Environment, grant.environment_id) if grant else None
        user = db.get(User, grant.user_id) if grant else None
        if (not user or not user.enabled or user.username != item.username
                or not env or not env.enabled or env.name != item.environment
                or env.platform_origin != item.platform_origin or env.command_policy_revision != item.policy_revision
                or not grant.enabled or grant.grant_revision != item.grant_revision
                or (grant.expires_at and grant.expires_at <= timestamp)
                or not (grant.allow_controlled_dsh if item.channel == 'dsh' else grant.allow_controlled_terminal)):
            raise HTTPException(403, '授权或命令策略已变化')
    result = db.execute(update(Confirmation).where(
        Confirmation.confirmation_id == item.confirmation_id, Confirmation.execution_status == previous
    ).values(execution_status=status, result_counts=counts, ended_at=None if status == 'executing' else timestamp))
    if not result.rowcount:
        db.refresh(item, with_for_update=True)
        if item.execution_status != status or item.result_counts != counts:
            raise HTTPException(409, '执行状态冲突')


def report_confirmation(body: DecisionReport | ExecutionReport, request: Request,
                        businessid: str = Header(min_length=1, max_length=256)):
    ids = identity(request)
    if not ids or metadata(request)['protocol'] != '2' or body.invocation_id != ids['invocation_id']:
        raise HTTPException(400, '无效的确认请求')
    scope = body.model_dump(include=set(ReportScope.model_fields))
    scope.update(business_id=businessid, installation_id=ids['installation_id'])
    with request.app.state.sessions() as db:
        item = db.get(Confirmation, body.confirmation_id, with_for_update=True)
        if not item or any(getattr(item, key) != value for key, value in scope.items()):
            raise HTTPException(403, '确认记录不匹配')
        timestamp = now()
        if isinstance(body, ExecutionReport):
            record_execution(db, item, body, timestamp)
        else:
            if body.decision == 'timeout' and body.channel != 'dsh':
                raise HTTPException(400, '普通终端无独立倒计时')
            if timestamp >= item.expires_at:
                raise HTTPException(410, '确认已过期')
            result = db.execute(update(Confirmation).where(
                Confirmation.confirmation_id == item.confirmation_id, Confirmation.decision == 'pending',
                Confirmation.expires_at > timestamp).values(decision=body.decision, decided_at=timestamp))
            if not result.rowcount:
                db.refresh(item, with_for_update=True)
                if item.decision != body.decision:
                    raise HTTPException(409, '确认已结束')
        db.commit()
    return {'recorded': True}


DECISIONS = {'pending': '待确认', 'approved': '已批准', 'rejected': '已拒绝', 'timeout': 'DSH 超时',
             'host_unavailable': '宿主不可用', 'cancelled': '已取消', 'dry_run_exempt': '预览',
             'preparation_failed': '准备失败', 'no_target': '无目标', 'expired': '已过期'}
EXECUTIONS = {'executing': '已开始，结果待核实', 'not_executed': '未执行', 'succeeded': '执行成功',
              'failed': '执行失败', 'partial': '部分完成', 'unknown': '结果待核实'}
