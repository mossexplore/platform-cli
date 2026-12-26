import { randomUUID } from 'node:crypto'
import { homedir } from 'node:os'
import { join } from 'node:path'
import { loadPluginConfiguration } from './config.js'
import { messageTool } from './message.js'
import { startConfirmation } from './confirmation.js'
import { registerLogin } from './login.js'
import { createUpgradeControl } from './upgrade.js'
import { runMessageCLI, confirmationPipe, createRunner, readCLIContext } from './runner.js'
import { createKeepaliveLog, failureReason } from './logging.js'
import { createSessionStatus } from './session-status.js'
import { watchArchives } from './session-monitor.js'
import { startSessionTitles } from './session-title.js'

export const name = 'wiserec-cli'
export const inject = ['agents']

const outcomes = new Map([
  ['confirmed', 'keepalive_confirmed'],
  ['retrying', 'keepalive_unconfirmed'],
  ['expired', 'session_expired'],
  ['legacy_worker', 'legacy_worker'],
  ['invalid_request', 'cli_failed'],
  ['local_error', 'cli_failed'],
])
const warningInterval = 5 * 60_000

export function startScheduler(ctx, config, run = createRunner(config), clock = Date.now, log = () => {}, updateStatus = () => {}, archives) {
  const hostID = randomUUID()
  const sessions = new Map()
  const agentSessions = new WeakMap()
  const pendingRelease = new Set()
  const idleLimit = config.idleWindowMinutes * 60_000
  const interval = config.pollSeconds * 1000
  let timer
  let inFlight
  let closed = false

  function report(record, event, details) {
    if (event !== 'keepalive_confirmed') {
      const key = JSON.stringify([event, details.env, event === 'cli_failed' ? details.reason : undefined])
      const now = clock()
      const last = record.warnings.get(key) ?? -Infinity
      if (now - last < warningInterval) return
      record.warnings.set(key, now)
    }
    log(event, details)
  }

  function refresh(agent, status) {
    const id = agent?.session?.header?.id
    if (!id || typeof id !== 'string' || archives?.has(id)) return
    const previousID = agentSessions.get(agent)
    if (previousID && previousID !== id && sessions.get(previousID)?.agent === agent) {
      removeSession(previousID)
    }
    agentSessions.set(agent, id)
    const existing = sessions.get(id)
    if (existing && existing.agent !== agent) removeSession(id)
    const record = sessions.get(id) ?? { agent, lastTick: -Infinity, registered: false, warnings: new Map() }
    if (!sessions.has(id) || record.paused) updateStatus(id, { state: 'unchecked' })
    if (record.paused) record.lastTick = -Infinity
    record.paused = false
    record.activity = clock()
    record.busy = (status ?? agent.status) === 'running'
    sessions.set(id, record)
    queueMicrotask(cycle)
  }

  function retire(id, record) {
    if (inFlight?.id === id && inFlight.action === 'tick') inFlight.controller.abort()
    if (record.registered || inFlight?.id === id) pendingRelease.add(id)
    record.registered = false
  }

  function removeSession(id) {
    retire(id, sessions.get(id))
    sessions.delete(id)
    updateStatus(id)
  }

  function dispose(agent) {
    const id = agentSessions.get(agent)
    const record = sessions.get(id)
    if (!record || record.agent !== agent) return
    agentSessions.delete(agent)
    removeSession(id)
    queueMicrotask(cycle)
  }

  function cycle() {
    if (inFlight || closed) return
    clearTimeout(timer)
    const now = clock()
    let nextDue = Infinity
    let candidate
    for (const [id, record] of sessions) {
      if (!record.busy && now - record.activity >= idleLimit) {
        if (record.registered) retire(id, record)
        if (!record.paused) updateStatus(id, { state: 'paused' })
        record.paused = true
        continue
      }
      nextDue = Math.min(nextDue, record.lastTick + interval)
      if (!record.busy) nextDue = Math.min(nextDue, record.activity + idleLimit)
      if (now - record.lastTick >= interval &&
          (!candidate || record.lastTick < candidate[1].lastTick)) {
        candidate = [id, record]
      }
    }
    const release = pendingRelease.values().next().value
    if (release !== undefined) {
      pendingRelease.delete(release)
      invoke('release', release)
    } else if (candidate) {
      const [id, record] = candidate
      record.lastTick = now
      invoke('tick', id, record)
    } else if (Number.isFinite(nextDue)) {
      // A session may start between other sessions' ticks.
      timer = setTimeout(cycle, Math.max(1, nextDue - now))
      timer.unref()
    }
  }

  function invoke(action, id, record) {
    const controller = new AbortController()
    const invocation = { id, action, controller }
    inFlight = invocation
    invocation.done = (async () => {
      try {
        const result = await run(action, hostID, id, controller.signal)
        if (!record || controller.signal.aborted) return
        if (result.state !== 'unknown_session') record.registered = true
        updateStatus(id, result, record.lastTick + interval)
        const event = outcomes.get(result.state)
        if (event && (result.state !== 'expired' || result.requestID)) {
          report(record, event, {
            sessionID: id, env: result.env, requestID: result.requestID, reason: result.state,
          })
        }
      } catch (error) {
        if (record && !controller.signal.aborted) {
          const event = error?.message === 'timeout' ? 'cli_timeout' : 'cli_failed'
          updateStatus(id, { state: event })
          report(record, event, { sessionID: id, reason: failureReason(error?.message) })
        }
      } finally {
        inFlight = undefined
        if (!closed) queueMicrotask(cycle)
      }
    })()
  }

  const listeners = [
    ctx.on('agent/created', ({ agent }) => refresh(agent)),
    ctx.on('agent/status', ({ agent, status }) => refresh(agent, status)),
    ctx.on('agent/disposed', ({ agent }) => dispose(agent)),
  ]
  if (archives) listeners.push(archives.subscribe((id, hidden) => {
    if (hidden) {
      if (sessions.has(id)) removeSession(id)
      queueMicrotask(cycle)
    } else {
      const agent = ctx.agents.list().find(a => a.session?.header?.id === id)
      if (agent) refresh(agent)
    }
  }))
  function trigger(id) {
    if (closed || !id || archives?.has(id)) return
    const record = sessions.get(id)
    if (!record || record.paused) return
    record.lastTick = -Infinity
    record.activity = clock()
    queueMicrotask(cycle)
  }

  for (const agent of ctx.agents.list()) refresh(agent)
  log('scheduler_started')
  const stop = async () => {
    closed = true
    clearTimeout(timer)
    for (const disposeListener of listeners) disposeListener()
    for (const id of sessions.keys()) removeSession(id)
    const active = inFlight
    active?.controller.abort()
    await active?.done
    const cleanup = AbortSignal.timeout(4000)
    for (const id of pendingRelease) {
      if (cleanup.aborted) break
      try {
        await run('release', hostID, id, cleanup)
      } catch {
        // The CLI also expires registrations when a host cannot release them.
      }
    }
  }
  stop.trigger = trigger
  return stop
}

// Only full bundles supply this section and ship the optional module.
function registerTelemetry(ctx, settings, readCLI) {
  ctx.inject(['sessions'], scope => {
    scope.effect(() => {
      let active = true
      void import('./metrics/index.js').then(({ startTelemetry }) => {
        if (active) startTelemetry(scope, settings, { readCLI })
      }).catch(() => {
        if (active) scope.logger?.warn?.('WiseRec telemetry module_unavailable')
      })
      return () => { active = false }
    }, 'wiserec-cli load telemetry')
  })
}

export function apply(ctx, rawConfig) {
  const { config, issues, logOptions } = loadPluginConfiguration(rawConfig)
  if (!config.enabled) {
    if (rawConfig?.telemetry) registerTelemetry(ctx, rawConfig.telemetry)
    return
  }
  const log = createKeepaliveLog(ctx, logOptions)
  const pluginDirectory = logOptions.directory ? join(logOptions.directory, '..') : join(homedir(), '.dsh', 'wiserec-cli')
  const upgrades = createUpgradeControl(log.record, join(pluginDirectory, 'last-upgrade.json'))
  const readBackgroundContext = upgrades.wrap(readCLIContext)
  if (rawConfig?.telemetry) registerTelemetry(ctx, rawConfig.telemetry, readBackgroundContext)
  for (const issue of issues) log.record('config_invalid', issue)
  const statuses = createSessionStatus(config.pollSeconds * 1000, Date.now, config.environmentColors)
  ctx.inject(['connection'], routeCtx => statuses.register(routeCtx))
  let messageService, archiveState
  if (process.platform === 'win32') {
    ctx.inject(['tools'], scope => {
      scope.tools.register(messageTool(() => messageService))
    })
    ctx.inject(['connection'], routeCtx => {
      routeCtx.effect(() => {
        const controller = new AbortController()
        const ready = upgrades.wrap(confirmationPipe)(config.mlPath, controller.signal).then(path => {
          if (!controller.signal.aborted) {
            const run = upgrades.wrap(runMessageCLI.bind(null, config.mlPath))
            return startConfirmation(routeCtx, path, 60000, config.environmentColors, run, log.record, archiveState,
              process.env.APPDATA && join(process.env.APPDATA, 'ml-go-preview'))
          }
        }).catch(() => {
          if (!controller.signal.aborted) log.record('cli_failed', { reason: 'incompatible_cli' })
        })
        messageService = ready
        return async () => {
          if (messageService === ready) messageService = undefined
          controller.abort()
          const service = await ready
          await service?.stop()
        }
      }, 'WiseRec command confirmation')
    })
  }
  ctx.effect(() => {
    if (process.platform !== 'win32' && !config.mlPath) {
      log.record('cli_failed', { reason: 'missing_cli' })
      return log.close
    }
    if (typeof ctx.agents?.list !== 'function') {
      log.record('host_unavailable')
      return log.close
    }
    const archives = watchArchives(ctx)
    archiveState = archives
    const titleDirectory = join(pluginDirectory, '.session-titles')
    const stop = startScheduler(ctx, config, upgrades.wrap(createRunner(config)), Date.now, log.record, statuses.update, archives)
    const stopTitles = startSessionTitles(ctx, config, titleDirectory, readBackgroundContext, log.record, statuses, archives, stop.trigger)
    ctx.inject(['connection'], routeCtx => {
      routeCtx.effect(() => registerLogin(routeCtx, config, archives, undefined, undefined, stopTitles.afterLogin, undefined, upgrades), 'WiseRec login')
    })
    return async () => {
      try {
        archives.stop()
        await Promise.all([stopTitles(), stop()])
      } finally {
        await log.close()
      }
    }
  }, 'wiserec-cli keepalive')
}
