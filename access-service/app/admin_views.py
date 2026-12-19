"""管理台查询、状态与审计展示。"""
import json
from datetime import timedelta
from sqlalchemy import select, func, or_, and_
from .models import User, Environment, Grant, now


def grant_active(at):
    return and_(Grant.enabled.is_(True), User.enabled.is_(True), Environment.enabled.is_(True),
                or_(Grant.expires_at.is_(None), Grant.expires_at > at))


def overview(db):
    at = now()
    count = lambda model: db.scalar(select(func.count()).select_from(model))
    active = select(func.count()).select_from(Grant).join(User).join(Environment).where(grant_active(at))
    return {'users': count(User), 'environments': count(Environment),
            'active': db.scalar(active),
            'expiring': db.scalar(active.where(Grant.expires_at <= at + timedelta(days=7)))}


def filter_status(query, tab, status):
    if not status or tab == 'audit':
        return query
    if tab != 'grants':
        model = User if tab == 'users' else Environment
        return query.where(model.enabled.is_(status == 'enabled'))
    at = now()
    if status == 'active':
        return query.where(grant_active(at))
    if status == 'expired':
        return query.where(Grant.expires_at <= at)
    if status == 'expiring':
        return query.where(grant_active(at), Grant.expires_at <= at + timedelta(days=7))
    return query.where(or_(Grant.enabled.is_(False), User.enabled.is_(False), Environment.enabled.is_(False)))


def grant_state(item, user, environment):
    if not user.enabled:
        return ('neutral', '人员已停用')
    if not environment.enabled:
        return ('neutral', '环境已停用')
    if not item.enabled:
        return ('neutral', '已撤销')
    if item.expires_at and item.expires_at <= now():
        return ('danger', '已过期')
    if item.expires_at and item.expires_at <= now() + timedelta(days=7):
        return ('warning', '即将到期')
    return ('positive', '生效中')


ACTIONS = {
    'notifications.token.reset': '生成助手凭据', 'notifications.token.revoke': '撤销助手凭据',
    'notifications.enabled': '调整通知开关', 'notifications.backfill': '补建历史通知',
    'notifications.retry': '请求重试失败项', 'notifications.bind': '绑定通知助手',
    'notifications.resolve': '人工处理通知结果',
'grants.selection_save': '配置环境授权', 'users.delete': '删除人员', 'environments.delete': '删除环境', 'version_policy.update': '编辑版本策略', 'version_policy.delete': '删除版本策略', 'administrators.delete': '删除管理员', 'administrators.reset_password': '重置管理员密码', 'administrators.create': '创建管理员', 'administrators.update_name': '更新管理员姓名', 'administrators.enable': '启用管理员', 'administrators.disable': '停用管理员', 'login': '登录管理台', 'logout': '退出登录', 'login_failed': '登录失败',
           'users.save': '更新人员', 'environments.save': '更新环境',
           'grants.delete': '删除受控命令授权', 'grants.save': '更新授权', 'grants.batch_save': '批量配置授权', 'grants.bulk_save': '多人批量编辑授权'}
FIELDS = {'confirmation_commands': '需人工确认的命令', 'allow_controlled_dsh': '受控命令 · DSH',
          'allow_controlled_terminal': '受控命令 · 普通终端', 'forbidden_commands': '禁止命令', 'command_policy_revision': '命令策略修订号', 'role': '管理角色', 'username': '账号', 'display_name': '名称', 'enabled': '启用状态',
          'environment': '适用环境', 'business_id': '业务 ID', 'mode': '执行模式',
          'minimum_version': '最低版本', 'recommended_version': '推荐版本',
          'blocked_versions': '禁用版本', 'upgrade_url': '升级说明地址', 'effective_at': '生效时间',
          'name': '环境标识', 'platform_origin': '平台地址', 'expires_at': '到期时间',
          'note': '备注', 'user_id': '人员编号', 'environment_id': '环境编号'}


def audit_detail(item):
    try:
        data = json.loads(item.detail)
    except (ValueError, TypeError):
        return {'label': ACTIONS.get(item.action, item.action), 'summary': item.detail, 'changes': []}
    if item.action == 'notifications.enabled' and isinstance(data, bool):
        return {'label': ACTIONS[item.action], 'summary': '开启新通知' if data else '关闭新通知', 'changes': []}
    if item.action == 'applications.approve' and isinstance(data, dict):
        original, corrected = data['original'], data['corrected']
        return {'label': '通过权限申请', 'summary': f"申请 #{data['application_id']} · {corrected['username']}",
                'changes': [
                    {'field': '平台账号', 'before': original['username'], 'after': corrected['username']},
                    {'field': '姓名', 'before': original['name'], 'after': corrected['name']},
                    {'field': '授权环境', 'before': '—', 'after': '、'.join(
                        env['environment'] for env in data['after']['environments'])}]}
    if item.action == 'applications.reject' and isinstance(data, dict):
        return {'label': '拒绝权限申请', 'summary': f"申请 #{data['application_id']} · {data['username']}",
                'changes': [{'field': '拒绝原因', 'before': '—', 'after': data['reason']}]}
    if not isinstance(data, dict) or not isinstance(data.get('after'), dict):
        return {'label': ACTIONS.get(item.action, item.action), 'summary': item.detail, 'changes': []}
    after, before = data['after'], data.get('before') or {}
    if item.action == 'version_policy.delete':
        return {'label': ACTIONS[item.action],
            'summary': '删除 · ' + str(before.get('name')),
            'changes': [
                {'field': '策略名称', 'before': before.get('name'), 'after': '已删除'},
                {'field': '撤销的临时例外', 'before': str(len(data.get('revoked_exception_ids', []))) + ' 项', 'after': '已撤销'}]}
    if item.action == 'administrators.delete':
        return {'label': ACTIONS[item.action], 'summary': '删除 · ' + str(before.get('username')),
            'changes': [
                {'field': '管理员账号', 'before': before.get('username'), 'after': '已删除'},
                {'field': '姓名', 'before': before.get('display_name') or '—', 'after': '已删除'}]}
    if item.action in ('users.delete', 'environments.delete'):
        return {'label': ACTIONS[item.action], 'summary': '删除 · ' + str(before.get('username') or before.get('name')) + ' · 清理 ' + str(data.get('removed_grants', 0)) + ' 条授权', 'changes': [{'field': '记录', 'before': before.get('username') or before.get('name'), 'after': '已物理删除'}]}

    def display(key, value):
        if key == 'environment' and isinstance(value, list):
            return '、'.join(value) or '全部环境'
        if value in (None, 'None', ''):
            return '—'
        if key in ('forbidden_commands', 'confirmation_commands'):
            return '、'.join(value) if value else '无'
        if key == 'role':
            return {'admin': '管理员', 'super_admin': '超级管理员'}.get(value, value)
        if key in ('enabled', 'allow_controlled_dsh', 'allow_controlled_terminal'):
            return '启用' if value in ('True', True) else '停用'
        if key in ('expires_at', 'effective_at'):
            from datetime import datetime
            from .security import display_time
            try:
                return display_time(datetime.fromisoformat(value))
            except (ValueError, TypeError):
                pass
        return value
    changes = [{'field': '姓名' if key == 'display_name' and item.action.startswith('administrators.') else label,
                'before': display(key, before.get(key)), 'after': display(key, after.get(key))}
               for key, label in FIELDS.items() if key in after and before.get(key) != after[key]]
    if item.action == 'grants.delete':
        return {'label': ACTIONS[item.action],
                'summary': f"人员 #{before['user_id']} · 环境 #{before['environment_id']}",
                'changes': [{'field': FIELDS[key], 'before': display(key, before[key]), 'after': '已删除'}
                            for key in ('allow_controlled_dsh', 'allow_controlled_terminal')]}
    if item.action == 'grants.bulk_save':
        changes.insert(0, {'field': '批次', 'before': '—', 'after': data['batch_id']})
        return {'label': ACTIONS[item.action],
                'summary': f"{after['username']} · {after['name']} · 批次 {data['batch_id']}", 'changes': changes}
    return {'label': ACTIONS.get(item.action, item.action),
            'summary': ('新增' if not before else '修改') + ' · ' + str(after.get('username') or after.get('name') or '环境授权'),
            'changes': changes}
