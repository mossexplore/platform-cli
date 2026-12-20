const statusPath = '/api/wiserec-cli/keepalive-status'
const uncertain = new Set([
  'retrying', 'in_flight', 'legacy_worker', 'local_error', 'invalid_request', 'cli_timeout', 'cli_failed',
])

function sessionState(result) {
  if (result.contextChanged) return 'unchecked'
  if (result.state === 'expired' || result.state === 'login_expired') return 'expired'
  if (uncertain.has(result.state) || result.retryPending) return 'uncertain'
  if (result.state === 'confirmed' || result.state === 'not_due') return 'healthy'
  if (['paused', 'disabled', 'stopped'].includes(result.state)) return 'paused'
  if (result.state === 'login_unavailable') return 'login-required'
  if (result.state === 'waiting_business') return 'business-required'
  return 'unchecked'
}

function label(value) {
  return typeof value === 'string' && value.length <= 256 && !/[\p{Cc}\p{Cf}]/u.test(value) && value.trim() || undefined
}

function beijingTime(value) {
  if (typeof value !== 'string' || !/^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$/.test(value)) return
  const ms = Date.parse(value.replace(' ', 'T') + '+08:00')
  if (Number.isFinite(ms)) return ms
}

// The CLI reports eligibility, not a scheduled request. Round up to a poll slot.
function estimate(nextCheck, nextAttempt, interval) {
  const allowed = beijingTime(nextAttempt)
  if (!Number.isFinite(nextCheck) || allowed === undefined) return
  return nextCheck + Math.max(0, Math.ceil((allowed - nextCheck) / interval)) * interval
}

export function createSessionStatus(pollMs, clock = Date.now, colors = {}) {
  const entries = new Map()
  const details = new Map()
  function snapshot(id, entry, now) {
    const local = details.get(id)
    const info = local?.env === entry.env ? local : undefined
    const value = { ...entry, ...info }
    if (Object.hasOwn(colors, entry.env)) value.tone = colors[entry.env]
    if (entry.state !== 'paused' && entry.checkedAt < now - 3 * pollMs) {
      return { state: 'unchecked', env: value.env, alias: value.alias, platform: value.platform,
        tone: value.tone, checkedAt: entry.checkedAt }
    }
    if (value.expiresAt <= now && value.state !== 'login-required') value.state = 'expired'
    if (['expired', 'login-required', 'business-required'].includes(value.state)) {
      delete value.tenant
      delete value.team
      delete value.nextAt
    }
    if (value.nextAt >= value.expiresAt || value.nextAt < now - 30_000) delete value.nextAt
    return value
  }
  return {
    paused: id => entries.get(id)?.reason === 'paused',
    context(id, context) {
      const env = label(context['当前环境'])
      const login = context['登录状态']
      const previous = entries.get(id)
      if (!env || env === '未绑定') {
        details.delete(id)
        entries.set(id, { state: 'unchecked', reason: 'unbound' })
        return
      }
      let state = 'signed-in'
      if (login === '已过期') state = 'expired'
      else if (login !== '有效') state = 'login-required'
      else if (!context['当前业务'] || context['当前业务'] === '未绑定') state = 'business-required'
      // Allowlist display fields only. A CLI context also contains paths and IDs.
      const expiresAt = beijingTime(context['登录到期时间'])
      const prior = details.get(id)
      details.set(id, {
        env, alias: label(context['环境名称']), platform: label(context['管理台']), expiresAt,
        tenant: state === 'signed-in' ? label(context['当前租户']) : undefined,
        team: state === 'signed-in' ? label(context['当前团队']) : undefined,
        login: login === '有效' ? 'valid' : login === '已过期' ? 'expired' : 'missing',
      })
      // Never let a local read extend a tick's freshness or undo a platform rejection.
      if (previous?.env === env && state === 'signed-in' &&
          (['healthy', 'uncertain', 'paused'].includes(previous.state) ||
           (previous.reason === 'expired' && (!prior || prior.expiresAt === expiresAt)))) return
      entries.set(id, { state, env, checkedAt: clock() })
    },
    update(id, result, nextCheck) {
      if (!result) {
        entries.delete(id)
        details.delete(id)
        return
      }
      const previous = entries.get(id)
      if (result.state === 'paused') {
        entries.set(id, { ...previous, state: 'paused', reason: 'paused', nextAt: undefined, retry: undefined })
        return
      }
      const checkedAt = result.state === 'unchecked' ? undefined : clock()
      const state = sessionState(result)
      const env = result.contextChanged ? undefined : label(result.env) ?? (state === 'uncertain' ? previous?.env : undefined)
      if (!env || details.get(id)?.env !== env) details.delete(id)
      const lastConfirmed = env && beijingTime(result.lastConfirmed) !== undefined ? result.lastConfirmed : undefined
      const retry = result.retryPending || result.state === 'retrying'
      const nextAt = env && (state === 'healthy' || retry) ? estimate(nextCheck, result.nextAttempt, pollMs) : undefined
      const reason = !result.contextChanged && ['paused', 'stopped', 'disabled', 'expired', 'unbound', 'in_flight'].includes(result.state)
        ? result.state : undefined
      entries.set(id, { state, env, checkedAt, lastConfirmed, nextAt, retry: retry || undefined, reason })
    },
    register(ctx) {
      return ctx.connection.fetch.register({
        path: statusPath,
        methods: ['GET'],
        requestBody: 'buffered',
        fetch() {
          const now = clock()
          const data = Object.fromEntries(Array.from(entries, ([id, value]) => [id, snapshot(id, value, now)]))
          return Response.json(data, { headers: { 'Cache-Control': 'no-store' } })
        },
      })
    },
  }
}
