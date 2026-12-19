import { randomBytes, timingSafeEqual } from 'node:crypto'
import { createServer } from 'node:net'

const base = '/api/wiserec-cli/confirmations'
const reply = (body, status = 200) => Response.json(body, { status, headers: { 'Cache-Control': 'no-store' } })
const validId = id => typeof id === 'string' && /^[A-Za-z0-9_-]{16,64}$/.test(id)

// Only reconstruct this query from validated fields. Never evaluate the display string.
function commandParts(query, explicit, output) {
  const parts = ['ml component-pkg list']
  for (const [flag, value, fallback] of [
    ['name', query.name, ''], ['version', query.version, ''], ['type', query.type, 'java'],
    ['page', query.page, 1], ['page-size', query.size, 10],
  ]) {
    if (value === fallback && !explicit.includes(flag)) continue
    const text = String(value)
    const quoted = /^[a-zA-Z0-9_./:-]+$/.test(text) ? text : "'" + text.replaceAll("'", "''") + "'"
    parts.push('--' + flag + (text.startsWith('-') ? '=' : ' ') + quoted)
  }
  if (query.allBusiness) parts.push('-A')
  if (output) parts.push(output === 'agent' ? '--agent' : '-o ' + output)
  return parts
}

const clean = value => typeof value === 'string' && !/[\p{Cc}\p{Cf}\p{Cs}\p{Zl}\p{Zp}]/u.test(value)
const required = value => clean(value) && value.trim().length > 0
const dynamicKeys = new Set([
  'protocol', 'session_id', 'invocation_id', 'confirmation_id', 'environment', 'risk_level',
  'platform_type', 'tenant', 'business_id', 'username', 'command', 'summary', 'target',
  'impact', 'items', 'display_command', 'timeout_ms',
])

function dynamicRequest(request) {
  const { session_id: sessionId, invocation_id: invocationId, confirmation_id: confirmationId,
    environment, risk_level: risk, platform_type: platform, tenant, business_id: businessId,
    username, command, summary, target, impact, items, display_command: display, timeout_ms: budget } = request
  if (Object.keys(request).some(key => !dynamicKeys.has(key)) ||
      !validId(invocationId) || !validId(confirmationId) ||
      ![sessionId, environment, username, businessId, summary, command, display].every(required) ||
      ![tenant, target, impact].every(clean) || !Array.isArray(items) || !items.every(required) ||
      !['wiserec', 'mlops'].includes(platform) || !['unknown', 'production', 'non_production'].includes(risk) ||
      !/^ml(?: [a-z][a-z0-9_-]*)+$/.test(command) || !display.startsWith('ml ') ||
      !Number.isSafeInteger(budget) || budget < 1 || budget > 60000) return null
  // The display may describe the parent invocation of a related command.
  // Never parse it for execution or rebuild it from the canonical path.
  return { sessionId, confirmationId, invocationId, budget,
    query: { environment, tenant, businessId, risk, summary, target, impact, items,
      command: display.split(/ (?=--?[a-zA-Z])/u) } }
}

function legacyRequest(request) {
  const { sessionId, confirmationId, protocol, environment, platform, username, tenant,
    businessId, allBusiness, name, version, type, page, size, explicit = [], output = '' } = request
  if (protocol !== 'dsh-confirm-v1' || !validId(confirmationId) ||
      ![sessionId, environment, username, businessId].every(v => clean(v) && v.length > 0) ||
      ![tenant, name, version].every(clean) || !['wiserec', 'mlops'].includes(platform) ||
      !['java', 'python', 'mix'].includes(type) || typeof allBusiness !== 'boolean' ||
      !Array.isArray(explicit) || !explicit.every(flag => ['type', 'page', 'page-size'].includes(flag)) ||
      typeof output !== 'string' || !['', 'agent', 'table', 'json'].includes(output.toLowerCase()) ||
      !Number.isSafeInteger(page) || page < 1 || !Number.isSafeInteger(size) || size < 1 || size > 200) {
    return null
  }
  const query = { environment, platform, username, tenant, businessId, allBusiness, name, version, type, page, size }
  query.command = commandParts(query, explicit, output.toLowerCase())
  return { sessionId, confirmationId, query, budget: 60000 }
}

export function startConfirmation(ctx, path, timeout = 60000, environmentColors = {}) {
  const pending = new Map()
  const sockets = new Set()
  const running = id => Array.from(ctx.agents.list()).find(a => a.session?.header?.id === id && a.status === 'running')
  function accept(socket, request) {
    if (!request || request.protocol !== 'dsh-confirm-v1') return socket.destroy()
    // Reject mixed envelopes rather than accepting them as fixed queries.
    const dynamic = Object.keys(request).some(key => key.includes('_'))
    const parsed = dynamic ? dynamicRequest(request) : legacyRequest(request)
    if (!parsed) return socket.destroy()
    const { sessionId, confirmationId, invocationId, budget, query } = parsed
    const { protocol, environment } = request
    query.tone = Object.hasOwn(environmentColors, environment) ? environmentColors[environment] : 'neutral'
    const answer = decision => {
      const frame = dynamic
        ? { protocol, invocation_id: invocationId, confirmation_id: confirmationId, decision,
            reason: ['approved', 'rejected'].includes(decision) ? 'user_' + decision : decision }
        : { protocol, sessionId, confirmationId, decision }
      socket.end(JSON.stringify(frame) + '\n')
    }
    const agent = running(sessionId)
    if (!agent) return answer('session_not_running')
    if (pending.has(sessionId) || pending.size >= 16 ||
        Array.from(pending.values()).some(item => item.confirmationId === confirmationId)) return answer('busy')
    const lifetime = Math.min(timeout, budget)
    const expiresAt = Date.now() + lifetime
    const nonce = randomBytes(32).toString('hex')
    function finish(decision) {
      if (pending.get(sessionId)?.finish !== finish) return
      clearTimeout(timer)
      pending.delete(sessionId)
      if (decision && !socket.destroyed) answer(decision)
    }
    const timer = setTimeout(() => finish('timeout'), lifetime)
    const caution = query.risk === 'production' || /^(?:prod|product|production)(?:$|[-_.])/i.test(environment)
      || ['danger', 'warning'].includes(query.tone)
    pending.set(sessionId, { agent, confirmationId, query, expiresAt, nonce, finish, socket, caution })
    socket.once('end', () => finish())
    socket.once('close', () => finish())
  }

  const server = createServer(socket => {
    sockets.add(socket)
    socket.once('close', () => sockets.delete(socket))
    socket.on('error', () => socket.destroy())
    const deadline = setTimeout(() => socket.destroy(), 2500)
    socket.once('close', () => clearTimeout(deadline))
    let data = Buffer.alloc(0)
    let complete = false
    socket.on('data', chunk => {
      if (complete || data.length + chunk.length > 16384) return socket.destroy()
      data = Buffer.concat([data, chunk])
      if (!data.includes(10)) return
      if (data.indexOf(10) !== data.length - 1) return socket.destroy()
      complete = true
      clearTimeout(deadline)
      try { accept(socket, JSON.parse(new TextDecoder('utf8', { fatal: true }).decode(data))) }
      catch { socket.destroy() }
    })
  })
  server.maxConnections = 32
  server.on('error', err => {
    if (typeof ctx.logger === 'function') ctx.logger('wiserec-cli').warn('Confirmation unavailable: ' + err.code)
    for (const item of pending.values()) item.finish('unavailable')
  })

  function active(sessionId, item) {
    if (Date.now() >= item.expiresAt) item.finish('timeout')
    else if (item.socket.destroyed || item.socket.readableEnded || running(sessionId) !== item.agent) item.finish('cancelled')
    else return true
    return false
  }

  // Exact DSH owner routes only. No separate HTTP listener.
  function route(suffix, method, fetch) {
    return ctx.connection.fetch.register({ path: base + suffix, methods: [method], requestBody: 'buffered', fetch })
  }
  const disposers = [
    route('', 'GET', async () => {
      const sessions = []
      for (const [sessionId, item] of pending) {
        if (active(sessionId, item)) sessions.push({ sessionId, count: 1, risk: item.query.risk ?? 'unknown' })
      }
      return reply(sessions)
    }),
    route('/detail', 'GET', async req => {
      const sessionId = new URL(req.url).searchParams.get('sessionId')
      const item = pending.get(sessionId)
      if (!item) return reply(null)
      if (!active(sessionId, item)) return reply(null)
      item.readyAt ??= Date.now() + (item.caution ? 500 : 0)
      const { confirmationId, nonce, query, expiresAt } = item
      return reply({ sessionId, confirmationId, nonce, query, expiresAt })
    }),
    route('/decide', 'POST', async req => {
      if (req.headers.get('content-type') !== 'application/json') return reply(false, 415)
      const raw = await req.text()
      if (Buffer.byteLength(raw) > 4096) return reply(false, 413)
      let body
      try { body = JSON.parse(raw) } catch { return reply(false, 400) }
      const { sessionId, confirmationId, nonce, decision } = body ?? {}
      const item = pending.get(sessionId)
      if (!item || item.confirmationId !== confirmationId || !['approved', 'rejected'].includes(decision) ||
          typeof nonce !== 'string' || !/^[0-9a-f]{64}$/.test(nonce) ||
          !timingSafeEqual(Buffer.from(nonce), Buffer.from(item.nonce))) return reply(false, 403)
      if (!active(sessionId, item)) return reply(false, 409)
      if (decision === 'approved' && (item.readyAt === undefined || Date.now() < item.readyAt)) return reply(false, 409)
      item.finish(decision)
      return reply(true)
    }),
    ...['agent/status', 'agent/disposed'].map(event => ctx.on(event, ({ agent, status }) => {
      if (event === 'agent/status' && (status ?? agent.status) === 'running') return
      for (const item of pending.values()) if (item.agent === agent) item.finish('cancelled')
    })),
  ]
  server.listen({ path, exclusive: true })
  return { server, async stop() {
    for (const item of pending.values()) item.finish('cancelled')
    for (const socket of sockets) socket.destroy()
    await Promise.all([new Promise(resolve => server.close(resolve)), ...disposers.map(dispose => dispose())])
  } }
}
