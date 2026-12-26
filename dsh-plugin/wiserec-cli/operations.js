import { runUpgrade } from './upgrade.js'

const specs = {
  wiserec_context: ['只读查看当前 DSH 会话的登录、业务、自动保活状态和 CLI 版本。', [], []],
  wiserec_environment: ['仅切换环境，不登录。传用户原话中的标识或名称，省略或模糊时弹窗选择。', [], ['environment']],
  wiserec_business: ['明确切换租户用 tenant，切换团队用 team（默认当前租户），刷新业务目录用 refresh，登录有效但业务未绑定时用 guide 引导选择并自动绑定唯一租户。只传用户给出的名称或 ID，模糊时等待弹窗选择。', ['tenant', 'team', 'refresh', 'guide'], ['department', 'tenant', 'team']],
  wiserec_upgrade: ['检查 CLI 更新用 check，明确升级用 upgrade，仅用户明确强制升级或重装才用 force。同版本强制重装仍需执行 force。查询或恢复已有安装任务用 status，不重新安装。需用户确认安装。', ['check', 'upgrade', 'force', 'status'], []],
}
const valid = value => typeof value === 'string' && value.trim() && value.length <= 256 && !/^\s*-|[\p{Cc}\p{Cf}]/u.test(value)

export function sessionTools(invoke) {
  return Object.entries(specs).map(([name, [description, actions, fields]]) => {
    const properties = Object.fromEntries(fields.map(key => [key, { type: 'string', maxLength: 256 }]))
    if (actions.length) properties.action = { type: 'string', enum: actions }
    return {
      name, description, host: 'independent', timeoutMs: 900000,
      parameters: { type: 'object', additionalProperties: false, properties, required: actions.length ? ['action'] : [] },
      output: { schema: { type: 'string' }, render: (_, text) => [{ type: 'text', text }] },
      async execute(args, exec) {
        if (!args || typeof args !== 'object' || Array.isArray(args) ||
            (actions.length && !actions.includes(args.action)) ||
            Object.entries(args).some(([key, value]) => !Object.hasOwn(properties, key) || !valid(value)) ||
            (['refresh', 'guide'].includes(args.action) && Object.keys(args).length !== 1) ||
            (args.action === 'tenant' && args.team)) return '参数无效，请检查操作和目标。'
        return invoke(name, Object.fromEntries(Object.entries(args).map(([k, v]) => [k, v.trim()])), exec)
      },
    }
  })
}

function matches(rows, hint, keys, search = hint) {
  if (!hint) return { rows }
  const exact = rows.filter(row => keys.some(key => row[key] === hint))
  if (exact.length) return { rows: exact, unique: exact.length === 1 }
  const needle = search.toLowerCase()
  const partial = rows.filter(row => keys.some(key => row[key]?.toLowerCase().includes(needle)))
  return { rows: partial.length ? partial : rows, missed: !partial.length }
}

export function matchEnvironments(rows, hint) {
  return matches(rows, hint, ['id', 'name'], hint?.replace(/环境$/u, '').trim() || hint)
}

function failure(error) {
  const code = error?.code
  return '操作未完成' + (/^[A-Z][A-Z0-9_]{0,63}$/.test(code) ? '（' + code + '）' : '') + '，请检查登录状态、权限和 CLI 配置。不要自动重试。'
}

function switched(result, choice) {
  if (!['switched', 'already_selected'].includes(result.status) || !result.tenant_id || !result.businessId ||
      (result.team_id || '') !== (choice?.team || '') ||
      (choice && (result.department_id !== choice.department || result.tenant_id !== choice.tenant)) ||
      result.businessId !== (choice?.businessId || result.tenant_id)) return failure(result.error)
  const { status, department, department_id, tenant, tenant_id, team, team_id, businessId } = result
  return { changed: true, text: JSON.stringify({ status, department, department_id, tenant, tenant_id, team, team_id, businessId }) }
}

// Both login and env use report the selected business. Only inspect the catalog
// when the CLI positively identifies a valid login without a selection.
async function guideTenant(environment, { call, context }) {
  const catalog = await call('catalog')
  if (catalog.error || !Array.isArray(catalog.items)) return { text: failure(catalog.error) }
  const changed = { text: '当前登录或业务已变化，本次操作已停止。' }
  if (catalog.selected?.businessId) return changed
  let first
  for (const dep of catalog.items) {
    for (const tenant of dep.tenants || []) {
      if (!valid(dep.id) || !valid(tenant.id)) continue
      if (first) {
        const exampleName = valid(tenant.name) ? tenant.name : tenant.id
        return {
          text: JSON.stringify({ status: 'choose_tenant', exampleId: first.tenant, exampleName }),
          notice: '当前环境尚未绑定租户，请回复目标租户名称或 ID，例如“' + exampleName + '”或“' + first.tenant + '”。',
        }
      }
      first = { department: dep.id, tenant: tenant.id, name: tenant.name }
    }
  }
  if (!first) {
    const notice = '当前环境没有可选租户，请刷新业务目录。'
    return { text: notice, notice }
  }
  // Never apply a candidate from an earlier environment to a new selection.
  const current = await context()
  if (current.当前环境 !== environment || current.登录状态 !== '有效' || current.当前业务 !== '未绑定') return changed
  const { department, tenant } = first
  const result = await call('select', { department, tenant })
  const checked = switched(result, first)
  if (!checked.changed) return { text: checked }
  const name = result.tenant || first.name
  const prefix = result.status === 'switched' ? '已自动绑定唯一可用租户' : '当前租户为'
  return { ...checked, notice: prefix + ' ' + label(name, tenant) + '。' }
}

export async function environmentResult(prefix, result, io) {
  const { loginStatus, environment, tenant, businessId, ready } = result
  const text = prefix + environment
  if (loginStatus !== '有效') {
    const next = loginStatus === '已过期' ? '请重新登录' : '请登录'
    return { changed: true, text: text + '，登录状态为' + loginStatus + '，' + next + '。' }
  }
  if (businessId && businessId !== '未绑定') {
    return { changed: true, text: text + '，' + (tenant ? '当前租户为 ' + tenant : '当前业务 ID 为 ' + businessId) + '。' }
  }
  const unbound = businessId === '未绑定' || ready === false || businessId === ''
  if (!unbound) {
    return { changed: true, text: tenant ? text + '，当前租户为 ' + tenant + '。' : text }
  }
  let guide
  try {
    guide = await guideTenant(environment, io)
  } catch {
    io.signal.throwIfAborted()
    guide = { text: '请核对当前业务，不要自动重试。' }
  }
  const notice = guide.notice || '租户引导未完成，' + guide.text
  return { changed: true, text: text + '。' + notice, guidance: notice, bound: guide.changed }
}

async function business({ action, department, tenant, team }, { call, pick, context }) {
  if (action === 'refresh') {
    const result = await call('refresh')
    return result.status === 'refreshed' && result.environment
      ? { changed: true, text: '已刷新业务目录，环境 ' + result.environment } : failure(result.error)
  }
  let candidates, expected
  if (action === 'tenant' && tenant && !department) {
    const result = await call('match', { tenant })
    if (!result.error) return switched(result)
    const error = result.error
    expected = error.environment
    if (['TENANT_CONFIRM_REQUIRED', 'TENANT_AMBIGUOUS'].includes(error.code)) {
      candidates = error.candidates.map(row => ({
        department: row.department_id, departmentName: row.department_name,
        tenant: row.tenant_id, tenantName: row.tenant_name,
      }))
    } else if (error.code !== 'TENANT_NOT_FOUND') return failure(error)
  }
  const before = await context()
  if (action === 'guide') {
    if (before.登录状态 !== '有效' || before.当前业务 !== '未绑定') return '登录无效或已绑定业务，本次操作已停止。'
    return guideTenant(before.当前环境, { call, context })
  }
  if (expected && expected !== before.当前环境) return '当前环境已变化，请重新选择。'
  let unique = false
  let missed = false
  if (!candidates) {
    const catalog = await call('catalog')
    if (!Array.isArray(catalog.items)) return failure(catalog.error)
    const departments = matches(catalog.items, department, ['id', 'name'])
    let rows = departments.rows.flatMap(dep => (dep.tenants || []).map(t => ({
      department: dep.id, departmentName: dep.name, tenant: t.id, tenantName: t.name, teams: t.teams,
    })))
    if (action === 'team' && !tenant) {
      const current = catalog.selected
      rows = rows.filter(r => r.department === current?.department_id && r.tenant === current?.tenant_id)
      if (!rows.length) return '未定位到当前租户，请指定租户和团队。'
    }
    const tenants = matches(rows, tenant, ['tenant', 'tenantName'])
    candidates = tenants.rows
    missed = departments.missed || tenants.missed
    unique = (!department || departments.unique) && tenants.unique
    if (action === 'team') {
      const available = candidates.flatMap(r => (r.teams || [])
        .filter(t => t.status === 'available' && t.businessId && valid(t.id))
        .map(t => ({ ...r, team: t.id, teamName: t.name, key: t.key, businessId: t.businessId })))
      const teams = matches(available, team, ['team', 'teamName', 'key'])
      unique = (!tenant && !department || unique) && teams.unique
      missed ||= teams.missed
      candidates = teams.rows
    }
  }
  const rows = candidates.filter(r => valid(r.department) && valid(r.tenant))
  if (!rows.length) return '没有可选的' + (action === 'team' ? '团队' : '租户') + '，请核对业务目录。'
  const choice = unique ? rows[0] : await pick(action, rows.map(r => ({
    value: r, cells: action === 'team'
      ? [r.team, r.teamName || r.key || r.team, label(r.tenantName, r.tenant), label(r.departmentName, r.department)]
      : [r.tenant, r.tenantName || r.tenant, r.departmentName || r.department, r.department],
  })), missed, before)
  return switched(await call('select', choice), choice)
}

function label(name, id) {
  return name && name !== id ? name + ' (' + id + ')' : id
}

export async function operation(name, args, io) {
  if (name === 'wiserec_upgrade') return runUpgrade(args.action, io)
  const { call, context, environments, pick } = io
  if (name === 'wiserec_business') return business(args, io)
  const before = await context()
  if (name === 'wiserec_context') {
    const ping = await call('ping')
    if (ping.error) return failure(ping.error)
    if (ping.环境 !== before.当前环境) return '读取期间当前环境已变化，状态未确认。'
    const keys = ['当前环境', '环境名称', '管理台', '当前业务', '当前租户', '当前团队', '登录状态', '登录到期时间', 'CLI 版本']
    const result = Object.fromEntries(keys.map(k => [k, before[k]]))
    result.自动保活 = ping.状态 || '未知'
    if (io.recent && io.recent.environment === before.当前环境 && io.recent.expires > Date.now() &&
        before.登录状态 === '有效' && before.当前业务 === '未绑定') result.租户引导 = io.recent.guidance
    return JSON.stringify(result)
  }
  if (name === 'wiserec_environment') {
    const { rows, unique, missed } = matchEnvironments(await environments(), args.environment)
    if (!rows.length) return '未查到已授权的环境。'
    const row = unique ? rows[0] : await pick('environment', rows.map(value => ({ value })), missed, before)
    const result = await call('environment', { environment: row.id })
    if (result.environment !== row.id || !result.loginStatus) return failure(result.error)
    return environmentResult('已切换至环境 ', result, io)
  }
}
