"""Controlled command policy, confirmation scope and reporting through the real HTTP endpoints."""
import json
from dataclasses import replace
from datetime import timedelta
from decimal import Decimal

import pytest
from sqlalchemy import func, inspect, select, text

from app.migrations import migrate
from app.models import Audit, CallLog, Confirmation, Environment, Grant, SchemaVersion, now
from test_command_policy import save
from test_service import system, login, check

API = '/cli-permission/api/v1/access/'
HEADERS = {'businessid': 'selected', 'x-cli-protocol-version': '2', 'x-cli-installation-id': 'device',
           'x-cli-invocation-id': 'call', 'x-request-id': 'initial'}
BODY = {'username': 'alice', 'environment': 'prod', 'platform_origin': 'https://platform.example.com',
        'command': 'ml train cancel', 'execution_channel': 'dsh'}


def authorize(client, headers=HEADERS, **values):
    response = client.post(API + 'check', headers=headers, json={**BODY, **values})
    assert response.status_code == 200, response.text
    return response.json()


def grant(client, csrf, revision=0, **kwargs):
    return client.post('/cli-permission/admin/grants', follow_redirects=False, data={
        'csrf': csrf, 'username': 'alice', 'environment': 'prod', 'enabled': True,
        'controlled': True, 'item_id': 1, 'grant_revision': revision, **kwargs})


def configure(app, client, dsh=True, terminal=True):
    csrf = login(client)
    assert save(app, client, csrf, ['ml train delete'], confirmation_commands=' ml  train\nml train',
                edit_scope='policy').status_code == 303
    if dsh or terminal:
        assert grant(client, csrf, allow_controlled_dsh=dsh, allow_controlled_terminal=terminal).status_code == 303
    return csrf


@pytest.mark.parametrize('dsh,terminal', [(False, False), (False, True), (True, False), (True, True)])
def test_channel_matrix(system, dsh, terminal):
    app, client, _ = system
    configure(app, client, dsh, terminal)
    for channel, permitted in [('dsh', dsh), ('terminal', terminal), ('unknown', False)]:
        result = authorize(client, {**HEADERS, 'x-request-id': channel}, execution_channel=channel)
        assert result['allowed'] is result['require_confirm'] is permitted
        assert ('confirmation_id' in result) is permitted
        assert result['command_policy']['confirm'] == ['ml train']
        assert result['command_policy']['revision'] == 1
        assert result['command_policy']['risk_level'] == 'unknown'
        if not permitted:
            assert result['reason'] == ('EXECUTION_CHANNEL_DENIED' if dsh or terminal else 'CONTROLLED_COMMAND_DENIED')
    assert authorize(client, command='ml train delete')['reason'] == 'COMMAND_DISABLED'
    assert authorize(client, command='unknown')['reason'] == 'COMMAND_REQUIRED'
    normal = authorize(client, command='ml training')
    assert normal['allowed'] and not normal['require_confirm']
    legacy = check(client, command=BODY['command']).json()
    assert not legacy['allowed'] and 'confirm' not in legacy['command_policy']
    assert legacy['reason'] == ('CONFIRM_UPGRADE_REQUIRED' if dsh or terminal else 'CONTROLLED_COMMAND_DENIED')
    with app.state.sessions() as db:
        assert db.scalar(select(func.count()).select_from(Confirmation)) == int(dsh) + int(terminal)


def test_gateway_and_ambiguous_headers_cannot_initiate_confirmation(system):
    app, client, _ = system
    configure(app, client)
    app.state.settings = replace(app.state.settings, gateway_token='a' * 40)
    result = client.post('/cli-permission/api/v1/gateway/check', json=BODY,
                         headers={**HEADERS, 'authorization': 'Bearer ' + 'a' * 40})
    assert result.status_code == 403
    assert authorize(client, list(HEADERS.items()) + [('x-cli-protocol-version', '2')])['allowed'] is False
    assert authorize(client, {**HEADERS, 'x-request-id': ''})['reason'] == 'CONFIRM_ID_REQUIRED'
    assert authorize(client, list(HEADERS.items()) + [('businessid', 'other')])['allowed'] is False
    with app.state.sessions() as db:
        assert db.scalar(select(Confirmation)) is None


def test_policy_is_atomic_and_grant_revisions_survive_batch_updates(system):
    app, client, _ = system
    csrf = configure(app, client)
    assert save(app, client, csrf, ['ml train'], confirmation_commands='ml train').status_code == 400
    assert save(app, client, csrf, [], confirmation_commands='ml login').status_code == 400
    assert save(app, client, csrf, [], policy_revision=0).status_code == 409
    assert save(app, client, csrf, [], edit_scope='basic').status_code == 303
    assert grant(client, csrf, 1).status_code == 400
    assert grant(client, csrf, 0, controlled=False).status_code == 409
    assert grant(client, csrf, 1, allow_controlled_terminal=True, allow_controlled_dsh=True).status_code == 303
    batch = {'csrf': csrf, 'username': 'alice', 'environments': ['prod'], 'enabled': True, 'note': 'test'}
    assert client.post('/cli-permission/admin/grants/batch', data=batch).status_code == 200
    assert authorize(client)['grant_revision'] == 2
    assert grant(client, csrf, 2, enabled=False, controlled=False).status_code == 303
    assert authorize(client)['reason'] == 'NOT_GRANTED'
    assert client.post('/cli-permission/admin/grants/batch', data=batch).status_code == 200
    assert authorize(client)['reason'] == 'CONTROLLED_COMMAND_DENIED'
    with app.state.sessions() as db:
        assert db.scalar(select(Environment)).command_policy_revision == 1
        assert not db.scalar(select(Grant)).allow_controlled_terminal
        audit = db.scalars(select(Audit).where(Audit.action == 'grants.save')).first()
        assert json.loads(audit.detail)['after']['allow_controlled_dsh'] == 'True'


def issue(client, channel='dsh'):
    result = authorize(client, execution_channel=channel, full_command='secret')
    scope = dict(confirmation_id=result['confirmation_id'], invocation_id='call', username='alice',
                 environment='prod', command=BODY['command'], policy_revision=1, grant_revision=1, channel=channel)
    recheck = dict(confirmation_id=result['confirmation_id'], grant_revision=1, policy_revision=1,
                   execution_channel=channel)
    return scope, recheck


def report(client, scope, **values):
    return client.post(API + 'confirm-report', headers={**HEADERS, 'x-request-id': 'report'},
                       json={**scope, **values})


def test_retries_scope_and_revocation(system):
    app, client, _ = system
    csrf = configure(app, client)
    scope, repeat = issue(client, 'terminal')
    assert authorize(client, execution_channel='terminal')['confirmation_id'] == scope['confirmation_id']
    assert authorize(client)['reason'] == 'CONFIRM_SCOPE_CHANGED'
    assert authorize(client, **repeat)['reason'] == 'CONFIRM_NOT_APPROVED'
    assert report(client, scope, event='decision', decision='timeout').status_code == 400
    for change in ({'channel': 'dsh'}, {'username': 'bob'}, {'command': 'ml train start'}, {'grant_revision': 3}):
        assert report(client, scope, event='decision', decision='approved', **change).status_code == 403
    for _ in range(2):
        assert report(client, scope, event='decision', decision='approved').status_code == 200
    assert report(client, scope, event='decision', decision='rejected').status_code == 409
    assert authorize(client, {**HEADERS, 'businessid': 'other'}, **repeat)['reason'] == 'CONFIRM_SCOPE_CHANGED'
    assert authorize(client, {**HEADERS, 'x-request-id': 'second'}, **repeat)['reason'] == 'CONFIRM_APPROVED'
    assert grant(client, csrf, 1, allow_controlled_dsh=True).status_code == 303
    assert authorize(client, **repeat)['reason'] == 'EXECUTION_CHANNEL_DENIED'
    with app.state.sessions() as db:
        assert db.scalar(select(func.count()).select_from(Confirmation)) == 1
        assert db.scalar(select(CallLog).order_by(CallLog.id)).full_command == 'secret'


def test_execution_order_late_result_and_audit(system):
    app, client, _ = system
    configure(app, client)
    scope, repeat = issue(client)
    event = dict(event='execution', execution_status='executing', succeeded=0, failed=0, skipped=0, not_executed=0)
    assert report(client, scope, **event).status_code == 409
    assert report(client, scope, event='decision', decision='approved').status_code == 200
    final = {**event, 'execution_status': 'succeeded', 'succeeded': 1}
    assert report(client, scope, **final).status_code == 409
    assert report(client, scope, **event).status_code == 200
    with app.state.sessions() as db:
        db.scalar(select(Confirmation)).expires_at = now() - timedelta(seconds=1)
        db.commit()
    assert report(client, scope, **event).status_code == 410
    assert report(client, scope, event='decision', decision='approved').status_code == 410
    assert authorize(client, **repeat)['reason'] == 'USER_CONFIRMATION_EXPIRED'
    for _ in range(2):
        assert report(client, scope, **final).status_code == 200
    assert report(client, scope, **{**final, 'succeeded': 2}).status_code == 409
    detail = client.get('/cli-permission/admin/calls').text
    assert '执行成功' in detail and scope['confirmation_id'] in detail


def test_confirmation_chart_counts_once(system, monkeypatch):
    app, client, _ = system
    configure(app, client)
    issue(client)
    authorize(client)
    session = app.state.sessions.class_
    execute = session.execute

    def aggregate(self, statement, *args, **kwargs):
        result = execute(self, statement, *args, **kwargs)
        if 'GROUP BY cli_confirmations.channel' in str(statement):
            rows = result.all()
            assert rows == [('dsh', 'pending', 1)]
            return type('Counts', (), {'all': lambda self: [
                ('dsh', 'pending', Decimal(1)), ('terminal', 'expired', None)]})()
        return result

    monkeypatch.setattr(session, 'execute', aggregate)
    response = client.get('/cli-permission/admin/analytics', headers={'X-Fragment': 'confirmations'})
    rows = response.context['confirmations']
    assert [row['count'] for row in rows] == [1, 0]
    assert all(type(row['count']) is int for row in rows)
    assert '<td>1</td>' in response.text and '<td>0</td>' in response.text


def test_migrate_partial_15_preserves_data(system):
    app, client, _ = system
    assert save(app, client, login(client), ['ml train delete']).status_code == 303
    check(client, command='ml train list')
    with app.state.engine.begin() as conn:
        for sql in ['DROP TABLE environment_command_confirms', 'DROP TABLE cli_confirmations',
                    'DROP INDEX ix_cli_call_logs_confirmation_id', 'ALTER TABLE environments DROP COLUMN risk_level',
                    'ALTER TABLE user_grants DROP COLUMN grant_revision',
                    'ALTER TABLE user_grants DROP COLUMN allow_controlled_terminal',
                    'ALTER TABLE cli_call_logs DROP COLUMN confirmation_id',
                    'ALTER TABLE cli_call_logs DROP COLUMN execution_channel',
                    'ALTER TABLE cli_call_logs DROP COLUMN grant_revision', 'UPDATE schema_versions SET version=15']:
            conn.execute(text(sql))
    for _ in range(2):
        migrate(app.state.engine, app.state.sessions)
    with app.state.sessions() as db:
        assert db.scalar(select(SchemaVersion.version)) == 16
        item = db.scalar(select(Grant))
        assert item.enabled and not item.allow_controlled_dsh and not item.allow_controlled_terminal
        assert item.grant_revision == 0 and db.scalar(select(CallLog)).confirmation_id is None
        assert db.scalar(select(Environment)).forbidden_commands[0].command == 'ml train delete'
        assert any(i['column_names'] == ['confirmation_id'] for i in inspect(db.bind).get_indexes('cli_call_logs'))


def test_legacy_edit_preserves_new_rules_and_policy_changes_cancel_pending(system):
    app, client, _ = system
    csrf = configure(app, client)
    scope, repeat = issue(client)
    assert report(client, scope, event='decision', decision='approved').status_code == 200
    assert save(app, client, csrf, ['ml jupyter']).status_code == 303
    assert authorize(client, **repeat)['reason'] == 'CONFIRM_SCOPE_CHANGED'
    assert authorize(client, {**HEADERS, 'x-request-id': 'fresh'})['require_confirm']
    assert save(app, client, csrf, [], confirmation_commands='', edit_scope='policy').status_code == 303
    assert authorize(client, **repeat)['reason'] == 'CONFIRM_SCOPE_CHANGED'
    assert not authorize(client)['require_confirm']


def test_concurrent_retransmissions_share_confirmation_and_keep_logs(system):
    from concurrent.futures import ThreadPoolExecutor

    app, client, _ = system
    configure(app, client)
    with ThreadPoolExecutor(max_workers=4) as pool:
        results = list(pool.map(lambda _: authorize(client), range(4)))
    assert len({item['confirmation_id'] for item in results}) == 1
    with app.state.sessions() as db:
        assert db.scalar(select(func.count()).select_from(Confirmation)) == 1
        assert db.scalar(select(func.count()).select_from(CallLog)) == 4


def test_expired_cleanup_and_large_policy_audit(system):
    from app.confirmations import expire_pending
    app, client, _ = system
    csrf = configure(app, client)
    scope, _ = issue(client)
    with app.state.sessions() as db:
        db.scalar(select(Confirmation)).expires_at = now() - timedelta(seconds=1)
        db.commit()
    expire_pending(app.state.sessions)
    assert report(client, scope, event='decision', decision='approved').status_code == 410
    deny = ['ml blocked ' + 'x' * 110 + str(n) for n in range(500)]
    confirmed = ['ml controlled ' + 'y' * 110 + str(n) for n in range(500)]
    assert save(app, client, csrf, deny, confirmation_commands='\n'.join(confirmed)).status_code == 303
    assert save(app, client, csrf, deny, confirmation_commands='\n'.join(confirmed + ['ml extra'])).status_code == 400
    with app.state.sessions() as db:
        assert db.scalar(select(Confirmation)).decision == 'expired'
        detail = db.scalar(select(Audit.detail).order_by(Audit.id.desc()))
        assert len(detail) > 65535 and len(json.loads(detail)['after']['confirmation_commands']) == 500
