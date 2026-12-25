import { createHash, randomUUID } from 'node:crypto'
import { mkdir, readFile, rename, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { failureReason } from './logging.js'
import { watchContextFiles } from './session-monitor.js'
import { readCLIContext } from './runner.js'

function desiredTitle(context, id) {
  if (context?.['会话 ID'] !== id || context['登录状态'] !== '有效' ||
      typeof context['当前环境'] !== 'string' || typeof context['当前租户'] !== 'string') return
  const singleLine = value => value.replace(/[\p{Cc}\p{Zl}\p{Zp}]+/gu, ' ').trim()
  const env = singleLine(context['当前环境'])
  if (!env || env === '未绑定') return
  const tenant = singleLine(context['当前租户'])
  return tenant ? `${env}环境 · ${tenant}` : `${env}环境`
}

async function readOwnership(path) {
  try {
    return JSON.parse(await readFile(path, 'utf8'))
  } catch (error) {
    if (error.code !== 'ENOENT') throw error
  }
}

async function saveOwnership(path, accepted, desired) {
  const temp = `${path}.${randomUUID()}.tmp`
  const { title, eventSeq, updatedAt } = accepted
  try {
    await writeFile(temp, JSON.stringify({ title, eventSeq, updatedAt, desired }), { flag: 'wx', mode: 0o600 })
    await rename(temp, path)
  } finally {
    await rm(temp, { force: true })
  }
}

export function startSessionTitles(ctx, config, directory, readContext = readCLIContext, log = () => {}, statuses, archives, onKeepaliveTrigger) {
  const service = name => ctx.get ? ctx.get(name) : ctx[name]
  const records = new Map()
  const logins = new Map()
  const urgent = new Set()
  const pending = new Set()
  const lifetime = new AbortController()
  let active, scanning
  let root
  let closed = false
  const files = watchContextFiles(id => enqueue(records.get(id), true), () => {
    // Credentials are shared. Probe one representative per environment first.
    const seen = new Set()
    for (const record of records.values()) {
      if (!record.env || record.env === '未绑定' || seen.has(record.env)) continue
      seen.add(record.env)
      enqueue(record, true)
    }
  })

  function warn(record, event, reason) {
    const now = Date.now()
    const previous = record.warning
    if (previous?.event === event && previous.reason === reason && now - previous.time < 300_000) return
    record.warning = { event, reason, time: now }
    log(event, { sessionID: record.id, reason })
  }

  async function update(record, signal, snapshot, forceTrigger = false) {
    const { id, agent } = record
    const session = agent?.session
    const stale = () => signal.aborted || archives?.has(id) || (agent &&
      (agent.session !== session || session.header?.id !== id))
    let context
    try {
      context = snapshot ?? await readContext(id, config.mlPath, signal)
    } catch (error) {
      if (!stale()) warn(record, 'title_context_failed', failureReason(error?.message))
      return
    }
    if (stale() || context['会话 ID'] !== id) return
    if (context['状态目录']) {
      const changed = root !== context['状态目录']
      root = context['状态目录']
      files.connect(root)
      if (changed) scanHistory()
    }
    const env = context['当前环境']
    const login = context['登录状态']
    const tenant = context['当前租户']
    const business = context['当前业务']
    const expires = context['登录到期时间']
    const contextChanged = record.seenContext && (
      record.env !== env || record.login !== login ||
      record.tenant !== tenant || record.business !== business ||
      record.expires !== expires
    )
    if (env && env !== '未绑定' && record.env === env && record.login !== login && !record.followUp) {
      for (const peer of records.values()) {
        if (peer !== record && peer.env === env && peer.login !== login) {
          peer.followUp = true
          enqueue(peer)
        }
      }
    }
    record.followUp = false
    record.seenContext = true
    record.env = env
    record.login = login
    record.tenant = tenant
    record.business = business
    record.expires = expires
    statuses?.context(id, context)
    if (agent && (contextChanged || forceTrigger) &&
        env && env !== '未绑定' && login === '有效' &&
        business && business !== '未绑定') {
      onKeepaliveTrigger?.(id)
    }
    const desired = desiredTitle(context, id)
    if (!agent || !desired) return
    const titles = service('sessionTitle')
    if (!titles?.get || !titles.rename) {
      warn(record, 'title_service_unavailable')
      return
    }
    const key = createHash('sha256').update(id).digest('hex')
    const path = join(directory, `${key}.json`)
    const owned = await readOwnership(path)
    await mkdir(directory, { recursive: true, mode: 0o700 })
    if (stale()) return

    // The host records both plugin and manual renames as user titles. Only
    // replace a pinned title when its exact event belongs to this plugin.
    const current = titles.get(session)
    if (owned) {
      if (current?.source?.kind !== 'user' || current.eventSeq !== owned.eventSeq ||
          current.updatedAt !== owned.updatedAt || current.title !== owned.title) return
      if (owned.desired === desired) return
    } else if (current?.source?.kind === 'user') {
      return
    }
    const accepted = titles.rename(session, desired)
    await saveOwnership(path, accepted, desired)
    record.warning = undefined
    log('title_updated', { sessionID: id })
  }

  function drain() {
    if (closed || active) return
    const queue = urgent.size ? urgent : pending
    const record = logins.keys().next().value ?? queue.values().next().value
    if (!record) return
    urgent.delete(record)
    pending.delete(record)
    const login = logins.get(record)
    logins.delete(record)
    const controller = new AbortController()
    const done = update(record, controller.signal, login?.snapshot, Boolean(login))
      .catch(() => {
        if (!controller.signal.aborted) warn(record, 'title_update_failed')
      })
      .finally(() => {
        login?.resolve()
        active = undefined
        drain()
      })
    active = { record, controller, done }
  }

  function enqueue(record, immediate = false) {
    if (!record || closed || archives?.has(record.id)) return
    if (immediate) {
      pending.delete(record)
      record.followUp = false
      record.lastActivity = Date.now()
    }
    if (!urgent.has(record)) (immediate ? urgent : pending).add(record)
    drain()
  }

  function remove(id) {
    const record = records.get(id)
    if (!record) return
    logins.get(record)?.resolve()
    logins.delete(record)
    records.delete(id)
    files.forget(id)
    pending.delete(record)
    urgent.delete(record)
    if (active?.record === record) active.controller.abort()
    statuses?.update(id)
  }

  function track(id, agent) {
    if (!id || typeof id !== 'string' || archives?.has(id) || closed) return
    let record = records.get(id)
    if (record && record.agent !== agent) {
      remove(id)
      record = undefined
    }
    if (!record) {
      record = { id, agent, lastActivity: Date.now() }
      records.set(id, record)
      files.track(id)
    }
    return record
  }

  const byAgent = new WeakMap()
  function refresh(agent, priority = true) {
    const id = agent.session?.header?.id
    const previous = byAgent.get(agent)
    if (previous !== id && records.get(previous)?.agent === agent) remove(previous)
    byAgent.set(agent, id)
    const record = track(id, agent)
    if (record && (priority || !statuses?.paused(id))) enqueue(record, priority)
  }

  // Inspect headers and CLI filenames only. Never materialize a past DSH
  // session, start its keepalive or rename it just to display its badge.
  function scanHistory() {
    if (closed || scanning || !root || !statuses || !archives?.available) return
    const scannedRoot = root
    const persistence = service('sessionPersistence')
    if (!persistence?.list) return
    scanning = (async () => {
      const headers = await persistence.list(lifetime.signal)
      if (closed || scannedRoot !== root) return
      const known = new Set(headers.map(h => h.id))
      for (const record of records.values()) {
        if (!record.agent && !known.has(record.id)) remove(record.id)
      }
      const ids = [...known].filter(id => !records.has(id) && !archives.has(id))
      if (!ids.length || closed) return
      const bound = await files.bound(ids)
      if (scannedRoot !== root) return
      for (const id of bound) if (!records.has(id)) enqueue(track(id))
    })().catch(() => { /* retry on the next background scan */ })
      .finally(() => {
        scanning = undefined
        if (scannedRoot !== root) scanHistory()
      })
  }

  function refreshAll() {
    const agents = [...ctx.agents.list()]
    for (const agent of agents) if (agent.status === 'running') refresh(agent)
    for (const agent of agents) if (agent.status !== 'running') refresh(agent, false)
    for (const record of records.values()) {
      if (!record.agent && Date.now() - record.lastActivity < config.idleWindowMinutes * 60_000) enqueue(record)
    }
    scanHistory()
  }

  const listeners = [
    ctx.on('agent/created', ({ agent }) => refresh(agent)),
    ctx.on('agent/status', ({ agent, status }) => {
      if ((status ?? agent.status) !== 'running' || !records.has(agent.session?.header?.id)) refresh(agent)
    }),
    ctx.on('agent/disposed', ({ agent }) => {
      const id = byAgent.get(agent)
      if (records.get(id)?.agent === agent) remove(id)
      byAgent.delete(agent)
    }),
  ]
  if (archives) listeners.push(archives.subscribe((id, hidden) => {
    if (hidden) return remove(id)
    const agent = ctx.agents.list().find(a => a.session?.header?.id === id)
    if (agent) refresh(agent)
    else enqueue(track(id), true)
  }))
  if (process.platform === 'win32' && process.env.APPDATA && !ctx.agents.list().length && statuses) {
    // No live session can report the resolved state directory yet.
    root = join(process.env.APPDATA, 'ml-go-preview')
    files.connect(root)
  }
  if (service('sessionTitle')) log('title_started')
  refreshAll()
  const timer = setInterval(refreshAll, config.pollSeconds * 1000)
  timer.unref()
  async function stop() {
    closed = true
    clearInterval(timer)
    for (const dispose of listeners) dispose()
    lifetime.abort()
    files.close()
    for (const login of logins.values()) login.resolve()
    logins.clear()
    pending.clear()
    urgent.clear()
    active?.controller.abort()
    await active?.done
  }
  // Serialize with any in-flight title write, ahead of background checks.
  stop.afterLogin = (agent, snapshot) => {
    const record = track(agent.session?.header?.id, agent)
    if (!record) return
    logins.get(record)?.resolve()
    return new Promise(resolve => {
      logins.set(record, { snapshot, resolve })
      enqueue(record, true)
    })
  }
  return stop
}
