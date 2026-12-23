from sqlalchemy import select
from datetime import datetime
from app.models import CallLog, Grant, SchemaVersion, User
from app.manage import migrate
from app.migrations import SCHEMA_VERSION
from test_service import system, login, check


def test_beijing_time_range_selects_matching_utc_logs(system):
    app, client, _ = system
    with app.state.sessions() as db:
        for actor, timestamp in [
            ('before-range', '2026-09-09T10:59:59'),
            ('range-start', '2026-09-09T11:00:00'),
            ('range-end', '2026-09-09T12:00:00'),
            ('after-range', '2026-09-09T12:00:01'),
        ]:
            db.add(CallLog(actor=actor, command='ml train list', environment='prod',
                business_id='selected', source_ip='127.0.0.1', allowed=True,
                reason='ALLOWED', created_at=datetime.fromisoformat(timestamp)))
        db.commit()
    login(client)
    response = client.get('/cli-permission/admin/calls', params={
        'begin': '2026-09-09T19:00:00', 'end': '2026-09-09T20:00:00'})
    assert response.status_code == 200
    assert '时间范围（北京时间 UTC+8）' in response.text
    assert 'range-start' in response.text and 'range-end' in response.text
    assert 'before-range' not in response.text and 'after-range' not in response.text


def test_records_reported_account_command_and_denial(system):
    app, client, _ = system
    headers = {'x-platform-cookie': 'DO_NOT_LOG_COOKIE', 'x-platform-csrf': 'DO_NOT_LOG_CSRF', 'businessid': 'selected'}
    body = {'environment': 'prod', 'platform_origin': 'https://platform.example.com',
            'command': 'ml train list', 'username': 'alice', 'password': 'DO_NOT_LOG_PASSWORD'}
    assert client.post('/cli-permission/api/v1/access/check', headers=headers, json=body).json()['allowed']
    with app.state.sessions() as db:
        db.get(Grant, 1).enabled = False
        db.commit()
    assert not client.post('/cli-permission/api/v1/access/check', headers=headers, json=body).json()['allowed']
    with app.state.sessions() as db:
        rows = db.scalars(select(CallLog).order_by(CallLog.id)).all()
        assert len(rows) == 2
        assert rows[0].actor == rows[1].actor == 'alice'
        assert rows[0].command == 'ml train list'
        assert rows[0].business_id == 'selected'
        assert rows[0].allowed and not rows[1].allowed
        assert rows[1].reason == 'NOT_GRANTED'
        values = str([vars(row) for row in rows])
        assert 'DO_NOT_LOG' not in values and 'forged' not in values


def test_unknown_reported_account_recorded(system):
    app, client, _ = system
    assert check(client, username='unknown').json()['reason'] == 'USER_DISABLED'
    with app.state.sessions() as db:
        row = db.scalar(select(CallLog))
        assert row.actor == 'unknown'
        assert row.command == 'unknown'
        assert row.reason == 'USER_DISABLED'


def test_log_list_shows_current_person_name_and_unknown_fallback(system):
    app, client, _ = system
    with app.state.sessions() as db:
        db.get(User, 1).display_name = '张三'
        for actor in ('alice', 'unregistered'):
            db.add(CallLog(actor=actor, command='ml train list', environment='prod',
                business_id='selected', source_ip='127.0.0.1', allowed=True, reason='ALLOWED'))
        db.commit()
    login(client)
    html = client.get('/cli-permission/admin/calls').text
    table = html.split('<tbody>')[1].split('</tbody>')[0]
    assert '<th scope="col">调用时间</th><th scope="col">用户名 / 姓名</th><th scope="col">环境</th>' in html
    alice = next(row for row in table.split('<tr>') if '>alice</strong>' in row)
    assert '<td data-label="用户名 / 姓名"><strong class="call-wrap">alice</strong><small class="call-subline" title="姓名：张三">张三</small></td>' in alice
    assert alice.index('data-label="用户名 / 姓名"') < alice.index('data-label="环境"')
    assert '<td data-label="环境"><span class="call-wrap" title="prod">prod</span></td>' in alice
    unknown = next(row for row in table.split('<tr>') if '>unregistered</strong>' in row)
    assert '<td data-label="用户名 / 姓名"><strong class="call-wrap">unregistered</strong><small class="call-subline" title="姓名：—">—</small></td>' in unknown


def test_log_query_requires_admin_and_filters_with_pagination(system):
    app, client, _ = system
    assert client.get('/cli-permission/admin/calls', follow_redirects=False).status_code == 303
    for _ in range(21):
        check(client)
    login(client)
    page = client.get('/cli-permission/admin/calls?username=alice&environment=prod&result=allowed')
    assert page.status_code == 200 and '21 条' in page.text and '下一页' in page.text
    assert '未验证' not in page.text.split('<tbody>')[1].split('</tbody>')[0]
    assert '暂无匹配记录' in client.get('/cli-permission/admin/calls?result=denied').text
    assert '暂无匹配记录' in client.get('/cli-permission/admin/calls?command=unmatched').text
    assert '暂无匹配记录' in client.get('/cli-permission/admin/calls?begin=2099-01-01T00:00').text
    assert client.get('/cli-permission/admin/calls?begin=2030-01-01&end=2020-01-01').status_code == 400
    assert '上一页' in client.get('/cli-permission/admin/calls?page=2').text


def test_v1_migration_preserves_users_and_creates_logs(system):
    app, client, _ = system
    CallLog.__table__.drop(app.state.engine)
    with app.state.sessions() as db:
        db.get(SchemaVersion, SCHEMA_VERSION).version = 1
        db.commit()
    migrate(app.state.engine, app.state.sessions)
    migrate(app.state.engine, app.state.sessions)
    with app.state.sessions() as db:
        assert db.get(SchemaVersion, SCHEMA_VERSION)
        assert db.get(User, 1).username == 'alice'
        assert db.scalars(select(CallLog)).all() == []
    assert client.get('/cli-permission/healthz').json()['status'] == 'ok'


def test_log_write_failure_does_not_allow_access(system):
    app, client, _ = system
    CallLog.__table__.drop(app.state.engine)
    response = check(client)
    assert response.status_code == 503
    assert 'allowed' not in response.json()


def test_full_command_is_stored_and_escaped(system):
    app, client, _ = system
    script = 'print("任务😀 <script>alert(1)</script>")\n# ' + '日志😀' * 10000
    command = f"ml jupyter exec -- python -c '{script}'"
    assert check(client, command='ml jupyter exec', full_command=command).json()['allowed']
    with app.state.sessions() as db:
        assert db.scalar(select(CallLog)).full_command == command[:16376] + '...[已截断]'
    login(client)
    html = client.get('/cli-permission/admin/calls').text
    assert '<h3>完整命令</h3>' in html and 'data-copy-call=' in html
    assert '&lt;script&gt;' in html and '<script>alert(1)</script>' not in html


def test_protocol2_command_length_and_whitespace(system):
    app, client, _ = system
    prefix = 'ml kb search "token=demo  密码=示例" --kb '
    expected = []
    for size in (16383, 16384, 16385):
        value = prefix + '😀' * (size - len(prefix))
        result = client.post('/cli-permission/api/v1/access/check',
            headers={'businessid': 'selected', 'x-cli-protocol-version': '2'},
            json={'username': 'alice', 'environment': 'prod', 'platform_origin': 'https://platform.example.com',
                  'command': 'ml kb search', 'full_command': value})
        assert result.json()['protocol'] == '2'
        expected.append(value if size <= 16384 else value[:16376] + '...[已截断]')
    assert check(client, command='ml kb search', full_command=expected[-1]).status_code == 200
    with app.state.sessions() as db:
        assert db.scalars(select(CallLog.full_command).order_by(CallLog.id)).all() == expected + [expected[-1]]


def test_schema_13_upgrade_preserves_existing_call_logs(system):
    from sqlalchemy import text
    from sqlalchemy.dialects import mysql

    app, client, _ = system
    historical_command = 'ml jupyter exec "[REDACTED EXEC]"'
    assert check(client, command='ml jupyter exec', full_command=historical_command).json()['allowed']
    with app.state.engine.begin() as connection:
        connection.execute(text('UPDATE schema_versions SET version=13'))
    migrate(app.state.engine, app.state.sessions)
    migrate(app.state.engine, app.state.sessions)
    with app.state.sessions() as db:
        assert db.get(SchemaVersion, SCHEMA_VERSION)
        assert db.scalar(select(CallLog)).full_command == historical_command
    assert CallLog.__table__.c.full_command.type.compile(dialect=mysql.dialect()) == 'LONGTEXT CHARACTER SET utf8mb4'


def test_v3_migration_preserves_old_logs(system):
    from sqlalchemy import text
    app, client, _ = system
    check(client)
    with app.state.engine.begin() as connection:
        connection.execute(text('ALTER TABLE cli_call_logs DROP COLUMN full_command'))
        connection.execute(text('UPDATE schema_versions SET version=3'))
    migrate(app.state.engine, app.state.sessions)
    migrate(app.state.engine, app.state.sessions)
    with app.state.sessions() as db:
        old = db.scalar(select(CallLog))
        assert old.actor == 'alice' and old.full_command is None
        assert db.get(SchemaVersion, SCHEMA_VERSION)
    login(client)
    assert '未上报（旧客户端或历史记录）' in client.get('/cli-permission/admin/calls').text


def test_log_table_hides_source_ip_and_explains_denials(system):
    app, client, _ = system
    cases = [
        ('ENVIRONMENT_DISABLED', '环境不存在或已停用'),
        ('ENVIRONMENT_MISMATCH', '环境与平台地址不匹配'),
        ('USER_DISABLED', '账号不存在或已停用'),
        ('NOT_GRANTED', '未获得当前环境授权或授权已撤销'),
        ('GRANT_EXPIRED', '当前环境授权已过期'),
        ('FUTURE_REASON', '未知原因，请联系管理员'),
    ]
    with app.state.sessions() as db:
        for reason, _ in cases:
            db.add(CallLog(actor='alice', command='ml train list', environment='prod',
                business_id='selected', source_ip='192.0.2.123', allowed=False, reason=reason))
        db.add(CallLog(actor='allowed-user', command='ml train list', environment='prod',
            business_id='selected', source_ip='192.0.2.123', allowed=True, reason='ALLOWED'))
        db.commit()
    login(client)
    html = client.get('/cli-permission/admin/calls').text
    assert '来源 IP' not in html and '192.0.2.123' not in html
    for reason, label in cases:
        assert reason not in html and label in html
    row = html.split('allowed-user')[1].split('</tr>')[0]
    assert '>通过</span>' in row and 'data-open="call-detail-' in row and 'ALLOWED' not in html
    assert 'colspan="7"' in client.get('/cli-permission/admin/calls?username=no-match').text
    with app.state.sessions() as db:
        assert db.scalar(select(CallLog).where(CallLog.reason == 'NOT_GRANTED')).source_ip == '192.0.2.123'


def test_long_call_fields_remain_complete_in_details(system):
    app, client, _ = system
    actor, business, command = 'account-' + 'a' * 120, 'b' * 256, 'ml train start ' + 'x' * 8177
    with app.state.sessions() as db:
        record = CallLog(actor=actor, command='ml train start', environment='prod',
            business_id=business, full_command=command, source_ip='192.0.2.123',
            allowed=False, reason='CLI_VERSION_TOO_OLD', cli_version='1.0.0')
        db.add(record)
        db.commit()
        record_id = record.id
    login(client)
    html = client.get('/cli-permission/admin/calls').text
    assert actor in html and business in html and command in html
    assert f'data-open="call-detail-{record_id}"' in html
    assert f'id="call-detail-{record_id}"' in html
    table = html.split('<tbody>')[1].split('</tbody>')[0]
    assert command not in table and 'CLI 版本低于最低要求' in table
    assert '192.0.2.123' not in html
