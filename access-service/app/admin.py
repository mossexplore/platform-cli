"""账号、环境和授权的管理页面。"""
from .pagination import PAGE_SIZE
import json
from fastapi import APIRouter, Form, HTTPException, Query, Request
from fastapi.responses import RedirectResponse
from sqlalchemy import select, func, or_
from .people import people_page
from .admin_auth import admin_session, authorize_form
from .models import Admin, Audit, Environment, Grant, User, now
from .security import expiry, origin
from .admin_views import overview, filter_status, audit_detail

router = APIRouter()


def snapshot(item):
    result = {column.name: str(getattr(item, column.name)) for column in item.__table__.columns}
    if isinstance(item, Environment):
        from .command_policy import denied_commands, confirmation_commands
        result['forbidden_commands'] = denied_commands(item)
        result['confirmation_commands'] = confirmation_commands(item)
    return result


def record(db, admin, action, before, item):
    target = db.get(User, item.user_id) if isinstance(item, Grant) else item
    target.updated_at, target.updated_by = now(), admin.username
    db.flush()
    db.add(Audit(actor=admin.username, action=action,
                 detail=json.dumps({'before': before, 'after': snapshot(item)}, ensure_ascii=False)))
    db.commit()
    return RedirectResponse('/cli-permission/admin?tab=' + ('users' if action.startswith('grants.') else action.split('.')[0]) + '&saved=1', status_code=303)


def existing(db, model, item_id):
    item = db.get(model, item_id)
    if item is None:
        raise HTTPException(404, '记录不存在')
    return item


@router.get('/admin')
def dashboard(request: Request, tab: str = 'users', page: int = Query(1, ge=1),
              q: str = Query('', max_length=128), saved: bool = False, status: str = '', grant_status: str = ''):
    if tab not in ('users', 'environments', 'grants', 'audit'):
        raise HTTPException(400, '无效页面')
    allowed_statuses = ('', 'active', 'expired', 'expiring', 'disabled') if tab == 'grants' else ('', 'enabled', 'disabled')
    if status not in allowed_statuses or (tab == 'audit' and status):
        raise HTTPException(400, '无效状态筛选')
    with request.app.state.sessions() as db:
        try:
            admin, session = admin_session(request, db)
        except HTTPException as exc:
            if exc.status_code == 401:
                return RedirectResponse('/cli-permission/login', status_code=303)
            raise
        if tab in ('users', 'grants'):
            return people_page(request, db, admin, session, page, q,
                status if tab == 'users' else '', grant_status or (status if tab == 'grants' else ''), saved)
        model = Environment if tab == 'environments' else Audit
        query = filter_status(select(model), tab, status)
        if q:
            if tab == 'environments':
                query = query.where(or_(Environment.name.contains(q, autoescape=True), Environment.display_name.contains(q, autoescape=True)))
            else:
                query = query.where(Audit.actor.contains(q, autoescape=True))
        count = db.scalar(select(func.count()).select_from(query.subquery()))
        sort_time = func.coalesce(Environment.updated_at, Environment.created_at) if tab == 'environments' else Audit.created_at
        items = db.scalars(query.order_by(sort_time.desc(), model.id.desc()).offset((page-1)*PAGE_SIZE).limit(PAGE_SIZE)).all()
        actor_names = dict(db.execute(select(Admin.username, Admin.display_name).where(
            Admin.username.in_({item.actor for item in items}))).all()) if tab == 'audit' and items else {}
        return request.app.state.templates.TemplateResponse(request=request, name='dashboard.html', context={
            'admin': admin, 'csrf': session.csrf, 'tab': tab, 'items': items, 'page': page,
            'count': count, 'q': q, 'saved': saved, 'status': status, 'stats': overview(db),
            'users': {}, 'environments': {}, 'available_environments': [],
            'audit_details': {item.id: audit_detail(item) for item in items} if tab == 'audit' else {},
            'actor_names': actor_names})



@router.post('/admin/users')
def save_user(request: Request, csrf: str = Form(max_length=64), item_id: int = Form(0, ge=0),
              username: str = Form(min_length=1, max_length=128),
              display_name: str = Form('', max_length=128), enabled: bool = Form(False),
              environments: list[str] = Form(default=[]),
              expires_at: str = Form('', max_length=32), note: str = Form('', max_length=1000)):
    with request.app.state.sessions() as db:
        admin = authorize_form(request, db, csrf)
        if item_id and environments:
            raise HTTPException(400, '编辑人员时请通过管理授权调整环境')
        names = set(environments)
        if len(names) > 100:
            raise HTTPException(400, '一次最多选择 100 个环境')
        selected = db.scalars(select(Environment).where(Environment.name.in_(names))).all()
        if {env.name for env in selected} != names or any(not env.enabled for env in selected):
            raise HTTPException(400, '所选环境不存在或已停用，请刷新页面')
        expires = expiry(expires_at)
        item = existing(db, User, item_id) if item_id else User(username=username.strip())
        before = snapshot(item) if item_id else None
        if not item.username or (item_id and item.username != username):
            raise HTTPException(400, '账号不可为空，已建账号不可重命名')
        item.display_name, item.enabled = display_name, enabled
        db.add(item)
        db.flush()
        for env in selected:
            grant = Grant(user_id=item.id, environment_id=env.id, enabled=True, expires_at=expires, note=note)
            db.add(grant)
            db.flush()
            db.add(Audit(actor=admin.username, action='grants.save', detail=json.dumps(
                {'before': None, 'after': snapshot(grant)}, ensure_ascii=False)))
        return record(db, admin, 'users.save', before, item)


@router.post('/admin/environments')
def save_environment(request: Request, csrf: str = Form(max_length=64), item_id: int = Form(0, ge=0),
                     name: str = Form(min_length=1, max_length=64),
                     display_name: str = Form(min_length=1, max_length=128),
                     platform_origin: str = Form(max_length=512), enabled: bool = Form(False),
                     default_grant: bool = Form(False), forbidden_commands: str = Form('', max_length=65000),
                     confirmation_commands: str | None = Form(None, max_length=65000),
                     edit_scope: str = Form('all'),
                     policy_revision: int | None = Form(None, ge=0)):
    with request.app.state.sessions() as db:
        admin = authorize_form(request, db, csrf)
        item = existing(db, Environment, item_id) if item_id else Environment(name=name.strip())
        if edit_scope not in ('all', 'policy', 'basic') or (not item_id and edit_scope != 'all'):
            raise HTTPException(400, '环境编辑范围无效')
        if item_id:
            db.refresh(item, with_for_update=True)
            if policy_revision != item.command_policy_revision and (
                    policy_revision is not None or item.command_policy_revision or edit_scope == 'policy'):
                raise HTTPException(409, '环境策略已被其他管理员修改，请刷新后重试')
        before = snapshot(item) if item_id else None
        if not item.name or (item_id and item.name != name):
            raise HTTPException(400, '环境标识不可为空，已建环境不可重命名')
        if edit_scope != 'policy':
            item.display_name, item.platform_origin, item.enabled = display_name, origin(platform_origin), enabled
            item.default_grant = default_grant
        if edit_scope != 'basic':
            from .command_policy import save_policy, parse_commands
            # An old form can update deny rules but has no field for confirmation rules.
            if edit_scope == 'all' and item_id and confirmation_commands is None:
                confirmed = [rule.command for rule in item.confirmation_commands]
            else:
                confirmed = parse_commands(confirmation_commands or '')
            save_policy(item, parse_commands(forbidden_commands), confirmed, admin.username)
        db.add(item)
        return record(db, admin, 'environments.save', before, item)


@router.post('/admin/grants')
def save_grant(request: Request, csrf: str = Form(max_length=64), item_id: int = Form(0, ge=0),
               username: str = Form(min_length=1, max_length=128),
               environment: str = Form(min_length=1, max_length=64),
               expires_at: str = Form('', max_length=32), note: str = Form('', max_length=1000),
               enabled: bool = Form(False), grant_revision: int | None = Form(None, ge=0),
               controlled: bool = Form(False), allow_controlled_dsh: bool = Form(False),
               allow_controlled_terminal: bool = Form(False)):
    with request.app.state.sessions() as db:
        admin = authorize_form(request, db, csrf)
        user = db.scalar(select(User).where(User.username == username))
        env = db.scalar(select(Environment).where(Environment.name == environment))
        if not user or not env:
            raise HTTPException(400, '请先创建对应账号和环境')
        item = existing(db, Grant, item_id) if item_id else Grant(user_id=user.id, environment_id=env.id)
        if item_id:
            db.refresh(item, with_for_update=True)
            if grant_revision is not None and item.grant_revision != grant_revision:
                raise HTTPException(409, '人员授权已被修改，请刷新后重试')
        if grant_revision is None and (controlled or allow_controlled_dsh or allow_controlled_terminal):
            raise HTTPException(400, '请刷新授权页面再设置渠道')
        before = snapshot(item) if item_id else None
        if item.user_id != user.id or item.environment_id != env.id:
            raise HTTPException(400, '已有授权的账号和环境不可更改，请新增授权')
        if grant_revision is not None:
            if not item_id:
                raise HTTPException(400, '请先添加基础授权')
            if controlled and enabled and not (allow_controlled_dsh or allow_controlled_terminal):
                raise HTTPException(400, '至少选择一个执行渠道。')
            item.allow_controlled_dsh = controlled and allow_controlled_dsh
            item.allow_controlled_terminal = controlled and allow_controlled_terminal
        if not enabled:
            item.clear_channels()
        item.enabled, item.expires_at, item.note = enabled, expiry(expires_at), note
        db.add(item)
        return record(db, admin, 'grants.save', before, item)


@router.post('/admin/grants/batch')
def save_grants(request: Request, csrf: str = Form(max_length=64),
                username: str = Form(min_length=1, max_length=128),
                environments: list[str] = Form(min_length=1, max_length=100),
                expires_at: str = Form('', max_length=32), note: str = Form('', max_length=1000),
                enabled: bool = Form(False)):
    """所选环境按同一配置新增或更新；未选择的已有授权不变，整批原子提交。"""
    with request.app.state.sessions() as db:
        admin = authorize_form(request, db, csrf)
        user = db.scalar(select(User).where(User.username == username.strip()))
        if not user:
            raise HTTPException(400, '请先创建对应账号')
        names = set(environments)
        if any(not name or len(name) > 64 for name in names):
            raise HTTPException(400, '环境标识无效')
        selected = db.scalars(select(Environment).where(Environment.name.in_(names))).all()
        if {item.name for item in selected} != names or any(not item.enabled for item in selected):
            raise HTTPException(400, '所选环境不存在或已停用，请刷新页面后重试')
        expires = expiry(expires_at)
        for env in selected:
            item = db.scalar(select(Grant).where(Grant.user_id == user.id, Grant.environment_id == env.id))
            before = snapshot(item) if item else None
            if item is None:
                item = Grant(user_id=user.id, environment_id=env.id)
                db.add(item)
            if not enabled:
                item.clear_channels()
            item.enabled, item.expires_at, item.note = enabled, expires, note
            db.flush()
            db.add(Audit(actor=admin.username, action='grants.batch_save',
                         detail=json.dumps({'before': before, 'after': snapshot(item)}, ensure_ascii=False)))
        user.updated_at, user.updated_by = now(), admin.username
        db.commit()
        return RedirectResponse('/cli-permission/admin?tab=users&saved=1', status_code=303)
