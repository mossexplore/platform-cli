import json
import secrets
from . import kb_ticket
from .confirmations import confirmation_check, report_confirmation
from .command_policy import policy_snapshot, known_command, is_denied, confirmation_commands
from fastapi import APIRouter, Header, Request, HTTPException, Query
from fastapi.responses import JSONResponse
from pydantic import BaseModel, Field
from sqlalchemy import select, or_
from sqlalchemy.exc import IntegrityError
from .models import Environment, User, Grant, CallLog, now
from .security import origin
from .version_policy import metadata, evaluate_version, latest_version

router = APIRouter()
router.post('/api/v1/access/confirm-report')(report_confirmation)


class ClientScope(BaseModel):
    username: str = Field(strict=True, min_length=1, max_length=128, pattern=r'\S')
    environment: str = Field(min_length=1, max_length=64)
    platform_origin: str = Field(min_length=1, max_length=512)


class Check(ClientScope):
    execution_channel: str = Field(default='unknown', strict=True, max_length=16)
    confirmation_id: str | None = Field(default=None, min_length=1, max_length=40)
    grant_revision: int | None = Field(default=None, strict=True, ge=0)
    policy_revision: int | None = Field(default=None, strict=True, ge=0)
    full_command: str = Field(default='', strict=True)
    command: str = Field(default='unknown', min_length=1, max_length=128, pattern=r'^[a-zA-Z0-9 _-]+$')


class UserAccessQuery(BaseModel):
    username: str = Field(strict=True, min_length=1, max_length=128, pattern=r'\S')


@router.post('/api/v1/access/summary')
def user_access_summary(body: UserAccessQuery, request: Request):
    # Identity is client-reported, as with access/check. This is guidance only;
    # it never authorizes a platform call and exposes no grant or environment list.
    with request.app.state.sessions() as db:
        grant = db.execute(select(User.username, Grant.id).join(User, Grant.user_id == User.id)
            .join(Environment, Grant.environment_id == Environment.id)
            .where(User.username == body.username, User.enabled.is_(True),
                   Environment.enabled.is_(True), Grant.enabled.is_(True),
                   or_(Grant.expires_at.is_(None), Grant.expires_at > now()))
            .limit(1)).first()
        return {'username': body.username, 'has_access': grant is not None and grant[0] == body.username}


def denied(reason, message):
    return {'allowed': False, 'reason': reason, 'message': message}


@router.post('/api/v1/access/check')
def check_access(body: Check, request: Request,
                 businessid: str = Header(min_length=1, max_length=256)):
    return recorded_check(body, request, businessid)


@router.post('/api/v1/gateway/check')
def gateway_check(body: Check, request: Request,
                  businessid: str = Header(min_length=1, max_length=256)):
    # Server-to-server only. Gateway must authenticate the platform identity and
    # business membership before constructing the body; never forward client identity fields.
    expected = request.app.state.settings.gateway_token
    if not expected or len(expected) < 32:
        raise HTTPException(503, '网关检查未配置')
    provided = request.headers.get('authorization', '')
    if not secrets.compare_digest(provided.encode(), ('Bearer ' + expected).encode()):
        raise HTTPException(401, '网关认证失败')
    result = recorded_check(body, request, businessid, source='gateway')
    return JSONResponse(result, status_code=200 if result['allowed'] else 403)


def recorded_check(body, request, businessid, source='client'):
    try:
        return check_once(body, request, businessid, source)
    except IntegrityError:
        # A concurrent initial request may have committed the same identity.
        # Retry once in a fresh transaction and check the full scope again.
        if (body.confirmation_id is not None or source != 'client'
                or request.headers.get('x-cli-protocol-version') != '2'):
            raise
        return check_once(body, request, businessid, source)


def audit_command(value: str) -> str:
    limit = 16384
    suffix = '...[已截断]'
    return value if len(value) <= limit else value[:limit - len(suffix)] + suffix


def check_once(body, request, businessid, source):
    body.command = ' '.join(body.command.split())
    info = metadata(request)
    protocol2 = (source == 'client' and request.url.path.endswith('/access/check')
                 and info['protocol'] == '2')
    if protocol2:
        info['protocol_valid'] = True
    with request.app.state.sessions() as db:
        decision = evaluate_version(db, body.environment, businessid, body.username, info)
        result = evaluate_access(db, body, request, businessid, source, decision, protocol2)
        if protocol2:
            result.update(protocol='2')
            result.setdefault('require_confirm', False)
        if result['allowed'] and decision['policy_ids']:
            result['version_policy'] = decision
        # Client-reported identity is not platform-verified. Gateway records are
        # trusted only under the documented gateway authentication contract.
        # MySQL DATETIME has second precision and may round fractional seconds
        # into the next second, outside the dashboard's current time window.
        audit = audit_command(body.full_command)
        if body.command in kb_ticket.ACTIONS:
            if result['allowed'] and source == 'client' and (
                    not result.get('require_confirm') or result.get('reason') == 'CONFIRM_APPROVED'):
                ticket = kb_ticket.issue(request.app.state.settings, body.username, body.environment,
                                         kb_ticket.ACTIONS[body.command])
                if ticket:
                    result['kb_ticket'] = ticket
                    decision = {**decision, 'kb_ticket_id': ticket['ticket_id']}
        db.add(CallLog(actor=body.username, created_at=now().replace(microsecond=0),
            command=body.command, full_command=audit, environment=body.environment, business_id=businessid,
            source_ip=(request.client.host if request.client else '')[:64],
            allowed=result['allowed'], reason=result.get('reason', 'ALLOWED'),
            cli_version=info['version'], version_source=info['source'], protocol_version=info['protocol'],
            installation_id=info['installation_id'], invocation_id=info['invocation_id'],
            confirmation_id=result.get('confirmation_id'), grant_revision=result.get('grant_revision'),
            execution_channel=body.execution_channel if protocol2 else None,
            request_id=info['request_id'], check_source=source,
            version_decision=json.dumps(decision, ensure_ascii=False)))
        db.commit()
    return result


def environment_grant(db, body):
    environment = db.scalar(select(Environment).where(Environment.name == body.environment))
    if not environment or environment.name != body.environment or not environment.enabled:
        return None, None, denied('ENVIRONMENT_DISABLED', '当前环境未启用权限访问')
    expected_origin = environment.platform_origin
    if origin(body.platform_origin) != expected_origin:
        return None, None, denied('ENVIRONMENT_MISMATCH', '环境与平台地址不匹配')
    user = db.scalar(select(User).where(User.username == body.username))
    if not user or user.username != body.username or not user.enabled:
        return None, None, denied('USER_DISABLED', '当前账号未获授权或已停用，请联系管理员')
    grant = db.scalar(select(Grant).where(Grant.user_id == user.id, Grant.environment_id == environment.id))
    if not grant or not grant.enabled:
        return None, None, denied('NOT_GRANTED', '当前账号未获当前环境授权，请联系管理员')
    if grant.expires_at and grant.expires_at <= now():
        return None, None, denied('GRANT_EXPIRED', '当前环境的使用授权已过期，请联系管理员')
    return environment, grant, None


@router.get('/api/cli/version/latest')
def cli_latest(request: Request, body: ClientScope = Query(),
               businessid: str = Header(min_length=1, max_length=256)):
    # Client-reported identity, as in access/check. Never authorize a platform request here.
    info = metadata(request)
    if not info['valid'] or info['source'] != 'reported' or info['protocol'] not in ('1', '2'):
        raise HTTPException(400, '客户端版本或协议无效')
    info['protocol_valid'] = True
    with request.app.state.sessions() as db:
        _, _, error = environment_grant(db, body)
        if error:
            raise HTTPException(403, error['message'])
        try:
            result = latest_version(db, body.environment, businessid, body.username, info)
        except ValueError as exc:
            raise HTTPException(409, str(exc)) from exc
        return JSONResponse(result, headers={'Cache-Control': 'no-store'})


def evaluate_access(db, body, request, businessid, source, decision, protocol2):
    environment, grant, error = environment_grant(db, body)
    if error:
        return error
    policy = policy_snapshot(environment, extended=protocol2)
    confirm = confirmation_commands(environment)
    if (policy['deny'] or confirm) and not known_command(body.command):
        return denied('COMMAND_REQUIRED', '当前环境已配置命令策略，请使用可上报完整命令路径的 CLI')
    result = dict(username=body.username, environment=environment.name, command_policy=policy)
    if is_denied(body.command, policy['deny']):
        return {**result, **denied('COMMAND_DISABLED', '当前环境已由管理员禁止执行该命令'),
                'command': body.command}
    if not decision['allowed']:
        return {**decision, 'code': decision['reason'], 'request_id': metadata(request)['request_id']}
    if is_denied(body.command, confirm):
        return {**result, **confirmation_check(db, body, request, businessid, policy, grant, protocol2, source)}
    if body.confirmation_id is not None:
        return denied('CONFIRM_SCOPE_CHANGED', '确认策略已变化，请重新核对')
    return {**result, 'allowed': True}
