"""Aggregate authorization checks for the management dashboard."""
from datetime import datetime, timedelta, timezone
from urllib.parse import urlencode

from fastapi import APIRouter, HTTPException, Query, Request
from fastapi.responses import RedirectResponse
from sqlalchemy import case, func, select, text

from .admin_auth import admin_session
from .confirmations import DECISIONS
from .models import CallLog, Confirmation, Environment, User, now
from .security import BEIJING, display_time, expiry

router = APIRouter()
GRAINS = {'hour': '小时', 'day': '天', 'week': '周'}
TOP_OPTIONS = (10, 20, 30, 50)
CHART_VIEWS = ('distribution', 'ranking', 'versions')
CHART_TOP_OPTIONS = {'10': 10, '20': 20, '30': 30, '50': 50, 'all': None}


def confirmation_counts(db, filters):
    # Repeated checks and retries for the same confirmation count once.
    ids = select(CallLog.confirmation_id).where(*filters, CallLog.confirmation_id.is_not(None))
    state = case(((Confirmation.decision == 'pending') & (Confirmation.expires_at <= now()), 'expired'),
                 else_=Confirmation.decision)
    rows = db.execute(select(Confirmation.channel, state, func.count()).where(
        Confirmation.confirmation_id.in_(ids)).group_by(Confirmation.channel, state)).all()
    return [{'channel': channel, 'decision': decision, 'count': count_value(count)}
            for channel, decision, count in rows]


def count_value(value):
    """Normalize database aggregate counts before they reach chart JSON."""
    return int(value) if value is not None else 0


def bounds(begin, end, grain):
    if grain not in GRAINS:
        raise HTTPException(400, '时间粒度无效')
    current = now().replace(microsecond=0)
    if not begin and not end:
        start, finish = current - timedelta(days=7), current
        return start, finish + timedelta(seconds=1)
    if not begin or not end:
        raise HTTPException(400, '请同时填写开始时间和结束时间')
    start, finish = expiry(begin), expiry(end)
    if start and finish and (start.microsecond or finish.microsecond):
        raise HTTPException(400, '时间精度最多到秒')
    if start is None or finish is None or start > finish:
        raise HTTPException(400, '开始时间不能晚于结束时间')
    if finish - start > timedelta(days=90):
        raise HTTPException(400, '时间范围最长为 90 天')
    if grain == 'hour' and finish - start > timedelta(days=14):
        raise HTTPException(400, '按小时分析最长为 14 天，请缩短范围或选择天、周')
    return start, finish + timedelta(seconds=1)


def bucket_expression(db, grain):
    column = CallLog.created_at
    fmt = '%Y-%m-%d %H:00:00' if grain == 'hour' else '%Y-%m-%d'
    if db.bind.dialect.name == 'sqlite':
        local_time = func.datetime(column, '+8 hours')
        return func.strftime(fmt, local_time)
    local_time = func.date_add(column, text('INTERVAL 8 HOUR'))
    return func.date_format(local_time, fmt)


def bucket_key(value, grain):
    if grain != 'week':
        return str(value)
    day = datetime.fromisoformat(str(value))
    return (day - timedelta(days=day.weekday())).date().isoformat()


def trend_rows(db, filters, start, stop, grain):
    step = {'hour': timedelta(hours=1), 'day': timedelta(days=1), 'week': timedelta(weeks=1)}[grain]
    bucket = bucket_expression(db, grain)
    denied = func.sum(case((CallLog.allowed.is_(False), 1), else_=0))
    rows = db.execute(select(bucket, func.count(), denied).where(*filters).group_by(bucket).order_by(bucket)).all()
    counts = {}
    for key, count, rejected in rows:
        group = bucket_key(key, grain)
        previous = counts.get(group, (0, 0))
        counts[group] = (previous[0] + count_value(count), previous[1] + count_value(rejected))
    local = start.replace(tzinfo=timezone.utc).astimezone(BEIJING)
    local = local.replace(minute=0, second=0, microsecond=0) if grain == 'hour' else local.replace(hour=0, minute=0, second=0, microsecond=0)
    if grain == 'week':
        local -= timedelta(days=local.weekday())
    last = stop.replace(tzinfo=timezone.utc).astimezone(BEIJING)
    points = []
    while local < last:
        next_local = local + step
        key = local.strftime('%Y-%m-%d %H:00:00' if grain == 'hour' else '%Y-%m-%d')
        total, rejected = counts.get(key, (0, 0))
        bucket_start = max(start, local.astimezone(timezone.utc).replace(tzinfo=None))
        bucket_end = min(stop, next_local.astimezone(timezone.utc).replace(tzinfo=None))
        points.append({'key': key, 'label': local.strftime('%m-%d %H:00' if grain == 'hour' else '%m-%d' if grain == 'day' else '%m-%d 周'),
                       'total': total, 'denied': rejected, 'start': bucket_start, 'stop': bucket_end})
        local = next_local
    return points


def command_series(db, filters, grain, names):
    if not names:
        return {}
    bucket = bucket_expression(db, grain)
    rows = db.execute(select(bucket, CallLog.command, func.count()).where(
        *filters, CallLog.command.in_(names)).group_by(bucket, CallLog.command)).all()
    result = {}
    for key, command, count in rows:
        grouped = result.setdefault(bucket_key(key, grain), {})
        grouped[command] = grouped.get(command, 0) + count_value(count)
    return result


def top_rows(db, filters, field, limit=10):
    query = select(field, func.count().label('total')).where(*filters).group_by(field).order_by(
        func.count().desc(), field)
    if limit is not None:
        query = query.limit(limit)
    rows = db.execute(query).all()
    return [(name, count_value(count)) for name, count in rows]


def log_link(params, start, stop, **extra):
    query = {'begin': display_time(start).replace(' ', 'T'),
             'end_exclusive': display_time(stop).replace(' ', 'T')}
    for key in ('username', 'environment', 'business_id', 'cli_version'):
        if params.get(key):
            query[key] = params[key]
    query.update(extra)
    return '/cli-permission/admin/calls?' + urlencode(query)


def build_filters(params, start, stop):
    filters = [CallLog.created_at >= start, CallLog.created_at < stop]
    for key in ('environment', 'business_id', 'cli_version'):
        if params[key]:
            filters.append(getattr(CallLog, key) == params[key])
    if params['username']:
        filters.append(CallLog.actor.contains(params['username'], autoescape=True))
    return filters


def build_distribution(db, filters, params, start, stop, limit=10, total=None, rows=None):
    if rows is None:
        rows = top_rows(db, filters, CallLog.command, limit=limit)
    if total is None:
        total = count_value(db.execute(select(func.count()).select_from(CallLog).where(*filters)).one()[0])
    items = [{'label': name or 'unknown', 'value': count,
        'href': log_link(params, start, stop, command_exact=name)} for name, count in rows]
    if limit is not None:
        other = total - sum(item['value'] for item in items)
        if other > 0:
            items.append({'label': '其他命令', 'value': other, 'href': ''})
    return total, items


def build_ranking(db, filters, params, start, stop, limit=10, rows=None):
    if rows is None:
        rows = top_rows(db, filters, CallLog.command, limit=limit)
    return [{'label': name or 'unknown', 'value': count,
        'href': log_link(params, start, stop, command_exact=name)} for name, count in rows]


def build_versions(db, filters, params, start, stop):
    return [{'label': name or '未知版本', 'value': count,
        'href': log_link(params, start, stop, cli_version=name) if name else ''}
        for name, count in top_rows(db, filters, CallLog.cli_version, limit=None)]


def environment_options(db, environment_rows, locked_environment=''):
    configured = db.scalars(select(Environment.name)).all()
    names = {name for name in configured if name} | {name for name, _ in environment_rows if name}
    if locked_environment:
        names.add(locked_environment)
    return sorted(names)


@router.get('/admin/analytics/chart')
def analytics_chart(request: Request, view: str = Query(..., max_length=24),
                    top: str = Query('10', max_length=8),
                    chart_env: str = Query('', max_length=64),
                    grain: str = Query('day', max_length=8),
                    begin: str = Query('', max_length=32), end: str = Query('', max_length=32),
                    username: str = Query('', max_length=128), environment: str = Query('', max_length=64),
                    business_id: str = Query('', max_length=256),
                    cli_version: str = Query('', max_length=64)):
    with request.app.state.sessions() as db:
        admin_session(request, db)
        if view not in CHART_VIEWS:
            raise HTTPException(400, '图表视图无效')
        if top not in CHART_TOP_OPTIONS:
            raise HTTPException(400, 'TOP 数量仅支持 10、20、30、50 或全部')
        start, stop = bounds(begin, end, grain)
        effective_env = environment or chart_env
        params = dict(username=username, environment=effective_env,
                      business_id=business_id, cli_version=cli_version)
        filters = build_filters(params, start, stop)
        limit = CHART_TOP_OPTIONS[top]
        if view == 'distribution':
            total, items = build_distribution(db, filters, params, start, stop, limit=limit)
        elif view == 'ranking':
            items = build_ranking(db, filters, params, start, stop, limit=limit)
            total = sum(item['value'] for item in items)
        else:
            items = build_versions(db, filters, params, start, stop)
            total = sum(item['value'] for item in items)
        return {'view': view, 'top': top, 'chart_env': effective_env, 'total': int(total), 'items': items}


@router.get('/admin/analytics')
def analytics(request: Request, grain: str = Query('day', max_length=8),
              begin: str = Query('', max_length=32), end: str = Query('', max_length=32),
              username: str = Query('', max_length=128), environment: str = Query('', max_length=64),
              business_id: str = Query('', max_length=256),
              cli_version: str = Query('', max_length=64),
              commands_top: int = Query(10), actors_top: int = Query(10)):
    with request.app.state.sessions() as db:
        try:
            admin, session = admin_session(request, db)
        except HTTPException as exc:
            if exc.status_code == 401:
                return RedirectResponse('/cli-permission/login', status_code=303)
            raise
        if commands_top not in TOP_OPTIONS or actors_top not in TOP_OPTIONS:
            raise HTTPException(400, '榜单数量仅支持 10、20、30、50')
        start, stop = bounds(begin, end, grain)
        params = dict(username=username, environment=environment,
                      business_id=business_id, cli_version=cli_version)
        filters = build_filters(params, start, stop)
        fragment = request.headers.get('X-Fragment')
        if fragment in ('ranking-commands', 'ranking-actors'):
            kind = fragment.removeprefix('ranking-')
            total = count_value(db.scalar(select(func.count()).select_from(CallLog).where(*filters)))
            rows = top_rows(db, filters, CallLog.command if kind == 'commands' else CallLog.actor,
                            commands_top if kind == 'commands' else actors_top)
            names = dict(db.execute(select(User.username, User.display_name).where(
                User.username.in_([name for name, _ in rows]))).all()) if kind == 'actors' and rows else {}
            return request.app.state.templates.TemplateResponse(request=request,
                name='analytics_ranking_fragment.html', context={
                    'kind': kind, 'commands': rows if kind == 'commands' else [],
                    'actors': rows if kind == 'actors' else [], 'actor_names': names, 'total': total,
                    'log_link': lambda **extra: log_link(params, start, stop, **extra)})
        denied = func.sum(case((CallLog.allowed.is_(False), 1), else_=0))
        totals = db.execute(select(func.count(), denied, func.count(func.distinct(CallLog.actor))).where(*filters)).one()
        total, rejected, users = (count_value(value) for value in totals)
        points = trend_rows(db, filters, start, stop, grain)
        command_ranking = top_rows(db, filters, CallLog.command, max(10, commands_top))
        commands = command_ranking[:commands_top]
        confirmations = confirmation_counts(db, filters)
        chart_commands = [name for name, _ in commands[:5]]
        series = command_series(db, filters, grain, chart_commands)
        chart_points = []
        for point in points:
            values = series.get(point['key'], {})
            chart_points.append({'label': point['label'], 'total': point['total'],
                'allowed': point['total'] - point['denied'], 'denied': point['denied'],
                'commands': [values.get(name, 0) for name in chart_commands],
                'other': point['total'] - sum(values.values()),
                'href': log_link(params, point['start'], point['stop'])})
        _, chart_distribution = build_distribution(db, filters, params, start, stop,
                                                   limit=10, total=total, rows=command_ranking[:10])
        chart_ranking = build_ranking(db, filters, params, start, stop, limit=10, rows=command_ranking[:10])
        chart_versions = build_versions(db, filters, params, start, stop)
        environment_rows = top_rows(db, filters, CallLog.environment, limit=None)
        chart_environments = [{'label': name or '未知环境', 'value': count,
            'href': log_link(params, start, stop, environment=name) if name else ''}
            for name, count in environment_rows]
        env_options = environment_options(db, environment_rows, params['environment'])
        begin_value = display_time(start).replace(' ', 'T')
        end_value = display_time(stop - timedelta(seconds=1)).replace(' ', 'T')
        chart_query = {'begin': begin_value, 'end': end_value, 'grain': grain}
        for key in ('username', 'environment', 'business_id', 'cli_version'):
            if params[key]:
                chart_query[key] = params[key]
        actors = top_rows(db, filters, CallLog.actor, actors_top)
        actor_names = dict(db.execute(select(User.username, User.display_name).where(
            User.username.in_([name for name, _ in actors]))).all()) if actors else {}
        return request.app.state.templates.TemplateResponse(request=request, name='analytics.html', context={
            'admin': admin, 'csrf': session.csrf, 'tab': 'analytics', 'grain': grain,
            'advanced_active': any(params.values()),
            'begin': begin_value,
            'end': end_value,
            'start_label': display_time(start),
            'stop_label': display_time(stop - timedelta(seconds=1)), 'params': params,
            'total': total, 'allowed': total - rejected, 'rejected': rejected,
            'rejection_rate': f'{rejected / total * 100:.1f}' if total else '0.0',
            'users': users, 'points': points,
            'decisions': DECISIONS, 'chart': {'confirmations': confirmations, 'points': chart_points, 'commands': [name or 'unknown' for name in chart_commands],
                      'distribution': chart_distribution, 'ranking': chart_ranking,
                      'versions': chart_versions, 'environments': chart_environments,
                      'environment_options': env_options, 'locked_environment': params['environment'],
                      'query_url': '/cli-permission/admin/analytics/chart?' + urlencode(chart_query),
                      'grain': GRAINS[grain]},
            'commands': commands, 'actors': actors, 'actor_names': actor_names,
            'commands_top': commands_top, 'actors_top': actors_top, 'top_options': TOP_OPTIONS,
            'log_link': lambda **extra: log_link(params, start, stop, **extra),
            'point_link': lambda point: log_link(params, point['start'], point['stop'])})
