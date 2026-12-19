from datetime import datetime, timezone
from sqlalchemy import JSON, Boolean, DateTime, ForeignKey, Integer, String, Text, UniqueConstraint, create_engine
from sqlalchemy.dialects.mysql import LONGTEXT
from sqlalchemy.orm import DeclarativeBase, Mapped, mapped_column, sessionmaker, relationship


def now():
    return datetime.now(timezone.utc).replace(tzinfo=None)


class Base(DeclarativeBase):
    pass


class Admin(Base):
    __tablename__ = 'admins'
    id: Mapped[int] = mapped_column(primary_key=True)
    username: Mapped[str] = mapped_column(String(128), unique=True)
    display_name: Mapped[str] = mapped_column(String(128), default='')
    password_hash: Mapped[str] = mapped_column(String(256))
    role: Mapped[str] = mapped_column(String(32), default="admin")
    enabled: Mapped[bool] = mapped_column(Boolean, default=True)

    created_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True, default=now)
    updated_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True, default=now)


class User(Base):
    __tablename__ = 'users'
    id: Mapped[int] = mapped_column(primary_key=True)
    username: Mapped[str] = mapped_column(String(128), unique=True)
    display_name: Mapped[str] = mapped_column(String(128), default='')
    enabled: Mapped[bool] = mapped_column(Boolean, default=True)

    created_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True, default=now)
    updated_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True, default=now)
    updated_by: Mapped[str | None] = mapped_column(String(128), nullable=True)


class Environment(Base):
    __tablename__ = 'environments'
    id: Mapped[int] = mapped_column(primary_key=True)
    name: Mapped[str] = mapped_column(String(64), unique=True)
    display_name: Mapped[str] = mapped_column(String(128))
    platform_origin: Mapped[str] = mapped_column(String(512))
    enabled: Mapped[bool] = mapped_column(Boolean, default=True)
    command_policy_revision: Mapped[int] = mapped_column(Integer, default=0, server_default="0")
    __mapper_args__ = {'version_id_col': command_policy_revision, 'version_id_generator': False}
    forbidden_commands: Mapped[list["EnvironmentCommandDeny"]] = relationship(
        cascade="all, delete-orphan", lazy="selectin")

    confirmation_commands: Mapped[list["EnvironmentCommandConfirm"]] = relationship(
        cascade="all, delete-orphan", lazy="selectin", order_by="EnvironmentCommandConfirm.command")
    risk_level: Mapped[str] = mapped_column(String(16), default='unknown', server_default='unknown')
    default_grant: Mapped[bool] = mapped_column(Boolean, default=False, server_default="0")

    created_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True, default=now)
    updated_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True, default=now)
    updated_by: Mapped[str | None] = mapped_column(String(128), nullable=True)


class Grant(Base):
    __tablename__ = 'user_grants'
    __table_args__ = (UniqueConstraint('user_id', 'environment_id'),)
    id: Mapped[int] = mapped_column(primary_key=True)
    user_id: Mapped[int] = mapped_column(ForeignKey('users.id'))
    environment_id: Mapped[int] = mapped_column(ForeignKey('environments.id'))
    enabled: Mapped[bool] = mapped_column(Boolean, default=True)
    expires_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    allow_controlled_dsh: Mapped[bool] = mapped_column(Boolean, default=False, server_default="0")
    allow_controlled_terminal: Mapped[bool] = mapped_column(Boolean, default=False, server_default="0")
    grant_revision: Mapped[int] = mapped_column(Integer, default=0, server_default="0")
    __mapper_args__ = {"version_id_col": grant_revision,
                       "version_id_generator": lambda old: 0 if old is None else old + 1}

    note: Mapped[str] = mapped_column(String(1000), default='')

    def clear_channels(self):
        self.allow_controlled_dsh = self.allow_controlled_terminal = False


class Audit(Base):
    __tablename__ = 'audit_logs'
    id: Mapped[int] = mapped_column(primary_key=True)
    actor: Mapped[str] = mapped_column(String(128))
    action: Mapped[str] = mapped_column(String(64))
    detail: Mapped[str] = mapped_column(Text().with_variant(LONGTEXT(charset="utf8mb4"), "mysql", "mariadb"))
    created_at: Mapped[datetime] = mapped_column(DateTime, default=now)


class Session(Base):
    __tablename__ = 'admin_sessions'
    token_hash: Mapped[str] = mapped_column(String(64), primary_key=True)
    admin_id: Mapped[int] = mapped_column(ForeignKey('admins.id'))
    csrf: Mapped[str] = mapped_column(String(64))
    expires_at: Mapped[datetime] = mapped_column(DateTime)


class LoginAttempt(Base):
    __tablename__ = 'login_attempts'
    id: Mapped[int] = mapped_column(primary_key=True)
    source: Mapped[str] = mapped_column(String(64), index=True)
    created_at: Mapped[datetime] = mapped_column(DateTime, default=now, index=True)


class SchemaVersion(Base):
    __tablename__ = 'schema_versions'
    version: Mapped[int] = mapped_column(primary_key=True)


class AccessApplication(Base):
    __tablename__ = 'access_applications'
    id: Mapped[int] = mapped_column(primary_key=True)
    username: Mapped[str] = mapped_column(String(128), index=True)
    display_name: Mapped[str] = mapped_column(String(128))
    # NULL after a decision; a unique key prevents simultaneous pending requests.
    pending_username: Mapped[str | None] = mapped_column(String(128), unique=True, nullable=True)
    token_hash: Mapped[str] = mapped_column(String(64), unique=True)
    status: Mapped[str] = mapped_column(String(16), default='pending', index=True)
    created_at: Mapped[datetime] = mapped_column(DateTime, default=now)
    reviewed_at: Mapped[datetime | None] = mapped_column(DateTime, nullable=True)
    reviewed_by: Mapped[str | None] = mapped_column(String(128), nullable=True)
    approved_username: Mapped[str | None] = mapped_column(String(128), nullable=True)
    approved_name: Mapped[str | None] = mapped_column(String(128), nullable=True)
    reason: Mapped[str] = mapped_column(String(1000), default='')
    result: Mapped[str] = mapped_column(Text, default='{}')
    # Historical reference survives personnel deletion, like existing audits.
    user_id: Mapped[int | None] = mapped_column(Integer, nullable=True)


class ApplicationAttempt(Base):
    __tablename__ = 'application_attempts'
    id: Mapped[int] = mapped_column(primary_key=True)
    source: Mapped[str] = mapped_column(String(64), index=True)
    created_at: Mapped[datetime] = mapped_column(DateTime, default=now, index=True)


def database(url):
    engine = create_engine(url, pool_pre_ping=True, hide_parameters=True)
    return engine, sessionmaker(engine, expire_on_commit=False)


class CallLog(Base):
    __tablename__ = 'cli_call_logs'
    id: Mapped[int] = mapped_column(primary_key=True)
    actor: Mapped[str] = mapped_column(String(128), index=True)
    command: Mapped[str] = mapped_column(String(128), index=True)
    full_command: Mapped[str | None] = mapped_column(
        Text().with_variant(LONGTEXT(charset='utf8mb4'), 'mysql', 'mariadb'), nullable=True)
    environment: Mapped[str] = mapped_column(String(64), index=True)
    business_id: Mapped[str] = mapped_column(String(256))
    source_ip: Mapped[str] = mapped_column(String(64))
    allowed: Mapped[bool] = mapped_column(Boolean, index=True)
    reason: Mapped[str] = mapped_column(String(64))
    created_at: Mapped[datetime] = mapped_column(DateTime, default=now, index=True)

    cli_version: Mapped[str] = mapped_column(String(64), default='1.0.0')
    version_source: Mapped[str] = mapped_column(String(32), default='legacy_default')
    protocol_version: Mapped[str] = mapped_column(String(32), default='1')
    installation_id: Mapped[str] = mapped_column(String(64), default='')
    invocation_id: Mapped[str] = mapped_column(String(64), default='')
    request_id: Mapped[str] = mapped_column(String(64), default='')
    confirmation_id: Mapped[str | None] = mapped_column(String(40), index=True)
    execution_channel: Mapped[str | None] = mapped_column(String(16))
    grant_revision: Mapped[int | None] = mapped_column(Integer)
    check_source: Mapped[str] = mapped_column(String(16), default='client')
    version_decision: Mapped[str] = mapped_column(Text, default='{}')


class EnvironmentCommandDeny(Base):
    __tablename__ = 'environment_command_denies'
    __table_args__ = (UniqueConstraint('environment_id', 'command'),)
    id: Mapped[int] = mapped_column(primary_key=True)
    environment_id: Mapped[int] = mapped_column(ForeignKey('environments.id'))
    command: Mapped[str] = mapped_column(String(128))
    created_at: Mapped[datetime] = mapped_column(DateTime, default=now)
    created_by: Mapped[str] = mapped_column(String(128))


class EnvironmentCommandConfirm(Base):
    __tablename__ = 'environment_command_confirms'
    __table_args__ = (UniqueConstraint('environment_id', 'command'),)
    id: Mapped[int] = mapped_column(primary_key=True)
    environment_id: Mapped[int] = mapped_column(ForeignKey('environments.id'))
    command: Mapped[str] = mapped_column(String(128))
    created_at: Mapped[datetime] = mapped_column(DateTime, default=now)
    created_by: Mapped[str] = mapped_column(String(128))


class Confirmation(Base):
    __tablename__ = 'cli_confirmations'
    __table_args__ = (UniqueConstraint('installation_id', 'invocation_id', 'request_id'),)
    confirmation_id: Mapped[str] = mapped_column(String(40), primary_key=True)
    installation_id: Mapped[str] = mapped_column(String(64))
    invocation_id: Mapped[str] = mapped_column(String(64), index=True)
    request_id: Mapped[str] = mapped_column(String(64))
    username: Mapped[str] = mapped_column(String(128))
    environment: Mapped[str] = mapped_column(String(64))
    platform_origin: Mapped[str] = mapped_column(String(512))
    business_id: Mapped[str] = mapped_column(String(256))
    command: Mapped[str] = mapped_column(String(128))
    channel: Mapped[str] = mapped_column(String(16))
    grant_id: Mapped[int] = mapped_column(Integer)
    grant_revision: Mapped[int] = mapped_column(Integer)
    policy_revision: Mapped[int] = mapped_column(Integer)
    created_at: Mapped[datetime] = mapped_column(DateTime, default=now)
    expires_at: Mapped[datetime] = mapped_column(DateTime, index=True)
    execution_status: Mapped[str | None] = mapped_column(String(24), index=True)
    result_counts: Mapped[dict | None] = mapped_column(JSON)
    ended_at: Mapped[datetime | None] = mapped_column(DateTime)
    decision: Mapped[str] = mapped_column(String(32), default='pending', index=True)
    decided_at: Mapped[datetime | None] = mapped_column(DateTime)
