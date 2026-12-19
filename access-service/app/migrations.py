"""显式数据库结构迁移；启动前执行，可重复运行。"""
from sqlalchemy import UniqueConstraint, inspect, select, text
from sqlalchemy.dialects.mysql import LONGTEXT
from .models import Base, CallLog, SchemaVersion, AccessApplication, ApplicationAttempt

from .version_models import VersionPolicy, VersionException
from .notification_models import NotificationClient, NotificationTask

SCHEMA_VERSION = 16


def migrate_channel_policy(engine):
    from .models import Confirmation, EnvironmentCommandConfirm
    # Two 500-entry rule sets before and after an edit can exceed MySQL TEXT.
    if engine.dialect.name in ('mysql', 'mariadb'):
        columns = {c['name']: c['type'] for c in inspect(engine).get_columns('audit_logs')}
        if not isinstance(columns['detail'], LONGTEXT):
            with engine.begin() as connection:
                connection.execute(text(
                    'ALTER TABLE audit_logs MODIFY COLUMN detail LONGTEXT CHARACTER SET utf8mb4 NOT NULL'))
    additions = {
        'environments': {'risk_level': "VARCHAR(16) NOT NULL DEFAULT 'unknown'"},
        'user_grants': {'allow_controlled_dsh': 'BOOLEAN NOT NULL DEFAULT 0',
                        'allow_controlled_terminal': 'BOOLEAN NOT NULL DEFAULT 0',
                        'grant_revision': 'INTEGER NOT NULL DEFAULT 0'},
        'cli_call_logs': {'confirmation_id': 'VARCHAR(40) NULL',
                          'execution_channel': 'VARCHAR(16) NULL', 'grant_revision': 'INTEGER NULL'},
    }
    for table, columns in additions.items():
        existing = {c['name'] for c in inspect(engine).get_columns(table)}
        for name, definition in columns.items():
            if name not in existing:
                with engine.begin() as connection:
                    connection.execute(text(f'ALTER TABLE {table} ADD COLUMN {name} {definition}'))
    with engine.begin() as connection:
        for model in (EnvironmentCommandConfirm, Confirmation):
            table = model.__table__
            table.create(connection, checkfirst=True)
            schema = inspect(connection)
            if set(table.columns.keys()) - {c['name'] for c in schema.get_columns(table.name)}:
                raise RuntimeError(f'{table.name} 结构不完整')
            if schema.get_pk_constraint(table.name)['constrained_columns'] != list(table.primary_key.columns.keys()):
                raise RuntimeError(f'{table.name} 主键不匹配')
            unique_keys = {tuple(u['column_names']) for u in schema.get_unique_constraints(table.name)}
            for constraint in table.constraints:
                if isinstance(constraint, UniqueConstraint) and tuple(constraint.columns.keys()) not in unique_keys:
                    raise RuntimeError(f'{table.name} 缺少唯一约束')
        for index in Confirmation.__table__.indexes | CallLog.__table__.indexes:
            if index.table is Confirmation.__table__ or 'confirmation_id' in index.columns:
                index.create(connection, checkfirst=True)


def migrate(engine, sessions):
    SchemaVersion.__table__.create(engine, checkfirst=True)
    with sessions() as db:
        versions = db.scalars(select(SchemaVersion.version)).all()
        if versions not in ([], *([i] for i in range(1, SCHEMA_VERSION + 1))):
            raise RuntimeError('数据库版本不兼容，不能自动迁移')
        if not versions:
            Base.metadata.create_all(engine)
            db.add(SchemaVersion(version=SCHEMA_VERSION))
            db.add(NotificationClient(id=1))
            db.commit()
            return
        version = versions[0]
    if version == 1:
        CallLog.__table__.create(engine, checkfirst=True)
    if version < 3:
        # MySQL DDL 自动提交；列检查允许 ALTER 完成后中断的迁移重跑。
        # 旧账号原本拥有全部管理权限，新增列时原子保留为超级管理员。
        columns = {column['name'] for column in inspect(engine).get_columns('admins')}
        if 'role' not in columns:
            with engine.begin() as connection:
                connection.execute(text("ALTER TABLE admins ADD COLUMN role VARCHAR(32) NOT NULL DEFAULT 'super_admin'"))
    if version < 4:
        columns = {column['name'] for column in inspect(engine).get_columns('cli_call_logs')}
        if 'full_command' not in columns:
            with engine.begin() as connection:
                connection.execute(text("ALTER TABLE cli_call_logs ADD COLUMN full_command TEXT NULL"))
    if version < 5:
        for table in ('users', 'environments'):
            columns = {column['name'] for column in inspect(engine).get_columns(table)}
            for name, kind in (('created_at', 'DATETIME'), ('updated_at', 'DATETIME'), ('updated_by', 'VARCHAR(128)')):
                if name not in columns:
                    with engine.begin() as connection:
                        connection.execute(text(f'ALTER TABLE {table} ADD COLUMN {name} {kind} NULL'))
    if version < 6:
        columns = {column['name'] for column in inspect(engine).get_columns('admins')}
        for name in ('created_at', 'updated_at'):
            if name not in columns:
                with engine.begin() as connection:
                    connection.execute(text(f'ALTER TABLE admins ADD COLUMN {name} DATETIME NULL'))
    if version < 7:
        AccessApplication.__table__.create(engine, checkfirst=True)
        ApplicationAttempt.__table__.create(engine, checkfirst=True)
    if version < 8:
        VersionPolicy.__table__.create(engine, checkfirst=True)
        VersionException.__table__.create(engine, checkfirst=True)
        columns = {column['name'] for column in inspect(engine).get_columns('cli_call_logs')}
        additions = {'cli_version': "VARCHAR(64) NOT NULL DEFAULT '1.0.0'",
            'version_source': "VARCHAR(32) NOT NULL DEFAULT 'historical_default'",
            'protocol_version': "VARCHAR(32) NOT NULL DEFAULT '1'",
            'installation_id': "VARCHAR(64) NOT NULL DEFAULT ''",
            'invocation_id': "VARCHAR(64) NOT NULL DEFAULT ''",
            'request_id': "VARCHAR(64) NOT NULL DEFAULT ''",
            'check_source': "VARCHAR(16) NOT NULL DEFAULT 'client'",
            'version_decision': 'TEXT NULL'}
        for name, definition in additions.items():
            if name not in columns:
                with engine.begin() as connection:
                    connection.execute(text(f'ALTER TABLE cli_call_logs ADD COLUMN {name} {definition}'))
    if version < 9:
        columns = {column['name'] for column in inspect(engine).get_columns('admins')}
        if 'display_name' not in columns:
            with engine.begin() as connection:
                connection.execute(text("ALTER TABLE admins ADD COLUMN display_name VARCHAR(128) NOT NULL DEFAULT ''"))
    if version < 10:
        columns = {column['name'] for column in inspect(engine).get_columns('cli_version_policies')}
        if 'deleted_at' not in columns:
            with engine.begin() as connection:
                connection.execute(text('ALTER TABLE cli_version_policies ADD COLUMN deleted_at DATETIME NULL'))
    if version < 11:
        columns = {column['name'] for column in inspect(engine).get_columns('environments')}
        if 'default_grant' not in columns:
            with engine.begin() as connection:
                connection.execute(text('ALTER TABLE environments ADD COLUMN default_grant BOOLEAN NOT NULL DEFAULT 0'))
    if version < 12:
        NotificationClient.__table__.create(engine, checkfirst=True)
        NotificationTask.__table__.create(engine, checkfirst=True)
    if version < 13:
        from .models import EnvironmentCommandDeny
        columns = {column['name'] for column in inspect(engine).get_columns('environments')}
        if 'command_policy_revision' not in columns:
            with engine.begin() as connection:
                connection.execute(text('ALTER TABLE environments ADD COLUMN command_policy_revision INTEGER NOT NULL DEFAULT 0'))
        EnvironmentCommandDeny.__table__.create(engine, checkfirst=True)
    if version < 14 and engine.dialect.name in ('mysql', 'mariadb'):
        columns = {column['name']: column['type'] for column in inspect(engine).get_columns('cli_call_logs')}
        if not isinstance(columns['full_command'], LONGTEXT):
            with engine.begin() as connection:
                connection.execute(text(
                    'ALTER TABLE cli_call_logs MODIFY COLUMN full_command LONGTEXT CHARACTER SET utf8mb4 NULL'))
    if version < 15:
        columns = {column['name'] for column in inspect(engine).get_columns('cli_version_policies')}
        if 'additional_environments' not in columns:
            with engine.begin() as connection:
                connection.execute(text('ALTER TABLE cli_version_policies ADD COLUMN additional_environments JSON NULL'))
    if version < 16:
        migrate_channel_policy(engine)
    with sessions() as db:
        if db.get(NotificationClient, 1) is None:
            db.add(NotificationClient(id=1))
        db.get(SchemaVersion, version).version = SCHEMA_VERSION
        db.commit()
