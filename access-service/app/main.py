import asyncio
import logging
from contextlib import asynccontextmanager, suppress
from pathlib import Path
from datetime import datetime
from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse, RedirectResponse
from fastapi.staticfiles import StaticFiles
from fastapi.exceptions import RequestValidationError
from starlette.exceptions import HTTPException
from fastapi.templating import Jinja2Templates
from sqlalchemy import select, func
from sqlalchemy.orm.exc import StaleDataError
from sqlalchemy.exc import IntegrityError, SQLAlchemyError
from . import access, admin, admin_auth, call_logs, analytics, administrators, deletions, grant_selection, applications
from . import version_admin, bulk_grants, access_batch
from . import notification_api, notification_admin
from .confirmations import expire_pending
from .models import SchemaVersion, AccessApplication, database
from .migrations import SCHEMA_VERSION
from .pagination import PAGE_SIZE
from .navigation import GROUPS, ROOTS
from .security import display_time
from .settings import Settings
from .build_info import application_version


async def expire_confirmations(sessions):
    while True:
        await asyncio.sleep(60)
        try:
            await asyncio.to_thread(expire_pending, sessions)
        except SQLAlchemyError:
            logging.getLogger(__name__).warning('清理过期确认单失败，将在下一轮重试')


@asynccontextmanager
async def lifespan(app):
    task = asyncio.create_task(expire_confirmations(app.state.sessions))
    try:
        yield
    finally:
        task.cancel()
        with suppress(asyncio.CancelledError):
            await task


def create_app(settings=None):
    app = FastAPI(title='CLI 权限管理', lifespan=lifespan, docs_url=None, redoc_url=None, openapi_url=None)
    app.state.analytics_slots = asyncio.Semaphore(2)
    app.state.settings = settings or Settings.load()
    app.state.engine, app.state.sessions = database(app.state.settings.database_url)
    directory = Path(__file__).parent
    app.state.templates = Jinja2Templates(directory=str(directory / 'templates'))
    app.state.templates.env.filters['beijing'] = display_time
    app.state.templates.env.filters['application_expiry'] = lambda value: display_time(datetime.fromisoformat(value))
    app.state.templates.env.globals.update(page_size=PAGE_SIZE, navigation_groups=GROUPS,
        navigation_roots=ROOTS, app_version=application_version())
    def application_context(request):
        if getattr(request.state, 'analytics_fragment', False):
            return {}
        if request.url.path.startswith('/cli-permission/admin'):
            try:
                with app.state.sessions() as db:
                    return {'pending_application_count': db.scalar(select(func.count()).select_from(
                        AccessApplication).where(AccessApplication.status == 'pending'))}
            except SQLAlchemyError:
                return {}
        return {}
    app.state.templates.context_processors.append(application_context)
    app.mount('/cli-permission/static', StaticFiles(directory=directory / 'static'), name='static')
    app.include_router(admin_auth.router, prefix="/cli-permission")
    app.include_router(admin.router, prefix="/cli-permission")
    app.include_router(version_admin.router, prefix="/cli-permission")
    app.include_router(access.router, prefix="/cli-permission")
    app.include_router(access_batch.router, prefix="/cli-permission")
    app.include_router(call_logs.router, prefix="/cli-permission")
    app.include_router(analytics.router, prefix="/cli-permission")
    app.include_router(administrators.router, prefix="/cli-permission")
    app.include_router(deletions.router, prefix="/cli-permission")
    app.include_router(grant_selection.router, prefix="/cli-permission")
    app.include_router(bulk_grants.router, prefix="/cli-permission")
    app.include_router(applications.router, prefix="/cli-permission")
    app.include_router(notification_api.router, prefix="/cli-permission")
    app.include_router(notification_admin.router, prefix="/cli-permission")

    @app.middleware('http')
    async def response_headers(request, call_next):
        response = await call_next(request)
        response.headers['Cache-Control'] = 'no-store'
        response.headers['X-Content-Type-Options'] = 'nosniff'
        response.headers['Content-Security-Policy'] = "default-src 'self'; style-src 'self'; script-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'"
        response.headers['Referrer-Policy'] = 'no-referrer'
        return response

    def error_response(request, message, status):
        if request.url.path.startswith('/cli-permission/api/') or request.url.path == '/cli-permission/healthz':
            return JSONResponse({'detail': message}, status_code=status)
        messages = {
            'NOTIFICATION_OWNER_REQUIRED': '只有配置的通知所有者可以管理个人通知。',
            'OWNER_CONFIGURATION_CHANGED': '通知所有者配置已变化，请联系服务维护人员核对配置。',
            'NOTIFICATION_SCHEMA_NOT_READY': '通知数据尚未初始化，请联系服务维护人员检查数据库迁移。',
            'TASK_NOT_FOUND': '通知记录不存在，请刷新列表后重试。',
        }
        return app.state.templates.TemplateResponse(request=request, name='error.html',
            context={'message': messages.get(message, message)}, status_code=status)

    @app.exception_handler(HTTPException)
    async def http_error(request: Request, exc):
        return error_response(request, str(exc.detail), exc.status_code)

    @app.exception_handler(RequestValidationError)
    async def validation_error(request: Request, exc):
        return error_response(request, '请求字段缺失或格式错误，请检查后重试', 422)

    @app.exception_handler(StaleDataError)
    async def stale_edit(request: Request, exc):
        return error_response(request, '记录已被其他管理员修改，请刷新后重试', 409)

    @app.exception_handler(IntegrityError)
    async def duplicate(request: Request, exc):
        return error_response(request, '账号、环境或授权已存在，请返回页面编辑已有记录', 409)

    @app.exception_handler(SQLAlchemyError)
    async def unavailable(request: Request, exc):
        # 不返回或记录含数据库连接信息、参数的原始异常。
        return error_response(request, '数据库不可用或未初始化，请检查服务配置和数据库迁移', 503)

    @app.get('/cli-permission', include_in_schema=False)
    def prefix_entry():
        return RedirectResponse('/cli-permission/', status_code=308)

    @app.get('/cli-permission/')
    def index():
        return RedirectResponse('/cli-permission/admin', status_code=303)

    @app.get('/cli-permission/healthz')
    def health():
        with app.state.sessions() as db:
            if db.scalar(select(SchemaVersion.version)) != SCHEMA_VERSION:
                return JSONResponse({'status': 'schema_not_ready'}, status_code=503)
        return {'status': 'ok'}

    return app
