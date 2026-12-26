import assert from 'node:assert/strict'
import { createHash, randomUUID } from 'node:crypto'
import { EventEmitter } from 'node:events'
import { mkdir, mkdtemp, readdir, readFile, rename, rm, utimes, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { setImmediate, setTimeout as delay } from 'node:timers/promises'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import { loadPluginConfiguration } from '../config.js'
import { apply, startScheduler } from '../index.js'
import { cleanupKeepaliveLogs, createKeepaliveLog } from '../logging.js'
import { currentEnvironment, environmentChoices, registerLogin } from '../login.js'
import { createUpgradeControl, upgradeFields, upgradeReason, verifyUpgrade } from '../upgrade.js'
import { assertMSIPath, hostEnvironment, runSessionCLI } from '../runner.js'
import { watchArchives } from '../session-monitor.js'
import { createSessionStatus } from '../session-status.js'
import { startSessionTitles } from '../session-title.js'

function host(agents = []) {
  const events = new EventEmitter()
  const ctx = {
    agents: { list: () => agents },
    on(event, listener) {
      events.on(event, listener)
      return () => events.off(event, listener)
    },
  }
  return { ctx, emit: (event, agent, status) => events.emit(event, { agent, status }) }
}

const config = { idleWindowMinutes: 1, pollSeconds: 60 }
const agent = (id) => ({ session: { header: { id } }, status: 'idle' })

test('default ten-minute polls follow each session start time', async t => {
  const load = profile => loadPluginConfiguration(profile, { directory: null })
  const defaults = load({}).config
  assert.equal(defaults.pollSeconds, 600)
  assert.deepEqual(load({ pollSeconds: 600 }).issues, [])
  assert.equal(load({ pollSeconds: 120 }).config.pollSeconds, 120)
  assert.equal(load({ pollSeconds: 601 }).issues[0].field, 'pollSeconds')
  t.mock.timers.enable({ apis: ['Date', 'setTimeout'] })
  const { ctx, emit } = host([agent('A')])
  const ticks = []
  const stop = startScheduler(ctx, defaults, async (action, hostID, id) => {
    if (action === 'tick') ticks.push(id)
    return { state: 'confirmed' }
  })
  t.after(stop)
  await setImmediate()
  t.mock.timers.tick(60_000)
  emit('agent/created', agent('B'))
  await setImmediate()
  t.mock.timers.tick(539_999)
  assert.deepEqual(ticks, ['A', 'B'])
  t.mock.timers.tick(1)
  await setImmediate()
  assert.deepEqual(ticks, ['A', 'B', 'A'])
  t.mock.timers.tick(60_000)
  await setImmediate()
  assert.deepEqual(ticks, ['A', 'B', 'A', 'B'])
})

async function waitForTitle(check) {
  const deadline = Date.now() + 3000
  while (!check() && Date.now() < deadline) await delay(10)
  assert.ok(check(), 'expected session title update')
}

test('names isolated sessions by tenant and preserves a manual rename across restart', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'wiserec-titles-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const a = agent('session-a')
  const b = agent('session-b')
  const { ctx, emit } = host([a, b])
  const snapshots = new Map()
  const reads = new Map()
  const contexts = new Map([
    ['session-a', { '当前环境': 'sit', '当前租户': '', '登录状态': '有效' }],
    ['session-b', { '当前环境': 'uat', '当前租户': '搜索平台', '登录状态': '有效' }],
  ])
  let seq = 0
  ctx.sessionTitle = {
    get: session => snapshots.get(session),
    rename(session, title) {
      const snapshot = { source: { kind: 'user' }, title, eventSeq: ++seq, updatedAt: seq }
      snapshots.set(session, snapshot)
      return snapshot
    },
  }
  const start = () => startSessionTitles(ctx, config, directory, async id => {
    reads.set(id, (reads.get(id) ?? 0) + 1)
    return { '会话 ID': id, '当前业务': 'team-business-id', ...contexts.get(id) }
  })
  let stop = start()
  try {
    await waitForTitle(() => seq === 2)
    assert.equal(snapshots.get(a.session).title, 'sit环境')
    assert.equal(snapshots.get(b.session).title, 'uat环境 · 搜索平台')
    contexts.get('session-a')['当前租户'] = '推荐平台'
    emit('agent/status', a, 'idle')
    await waitForTitle(() => seq === 3)
    assert.equal(snapshots.get(a.session).title, 'sit环境 · 推荐平台')
    await stop()

    // The same title text can be saved by hand, with a different event sequence.
    const manual = ctx.sessionTitle.rename(a.session, snapshots.get(a.session).title)
    contexts.get('session-a')['当前租户'] = '其他租户'
    contexts.get('session-b')['当前环境'] = 'sit'
    stop = start()
    await waitForTitle(() => snapshots.get(b.session).title === 'sit环境 · 搜索平台')
    assert.equal(snapshots.get(a.session), manual)

    const count = reads.get('session-a')
    contexts.get('session-b')['登录状态'] = '已过期'
    contexts.get('session-b')['当前租户'] = '其他租户'
    emit('agent/status', b, 'idle')
    emit('agent/status', a, 'idle')
    await waitForTitle(() => reads.get('session-a') > count)
    assert.equal(snapshots.get(b.session).title, 'sit环境 · 搜索平台')
    assert.equal(seq, 5)
  } finally {
    await stop()
  }
})

test('ignores old CLI output and a context read that completed after session disposal', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'wiserec-titles-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const a = agent('session-a')
  const b = agent('session-b')
  const { ctx, emit } = host([a, b])
  const renamed = []
  ctx.sessionTitle = { get: () => undefined, rename: (...args) => { renamed.push(args) } }
  let reading
  const started = new Promise(resolve => { reading = resolve })
  let finish
  const reply = new Promise(resolve => { finish = resolve })
  const stop = startSessionTitles(ctx, config, directory, async id => {
    if (id === 'session-a') return { '会话 ID': id, '当前环境': 'sit' }
    reading()
    return reply
  })
  await started
  emit('agent/disposed', b)
  finish({ '会话 ID': 'session-b', '当前环境': 'uat', '登录状态': '有效', '当前租户': '' })
  await stop()
  assert.deepEqual(renamed, [])
})

test('uses the host session identity and retires only that registration', async () => {
  const a = agent('session-a')
  const b = agent('session-b')
  const { ctx, emit } = host([a])
  const calls = []
  const stop = startScheduler(ctx, config, async (action, hostID, sessionID) => {
    calls.push({ action, hostID, sessionID })
    return { state: 'confirmed' }
  })
  try {
    emit('agent/created', b)
    await setImmediate()
    emit('agent/disposed', a)
    await setImmediate()
    assert.deepEqual(calls.map(({ action, sessionID }) => [action, sessionID]), [
      ['tick', 'session-a'], ['tick', 'session-b'], ['release', 'session-a'],
    ])
    assert.equal(new Set(calls.map(({ hostID }) => hostID)).size, 1)
  } finally {
    await stop()
  }
  assert.deepEqual(calls.at(-1).sessionID, 'session-b')
  assert.equal(calls.at(-1).action, 'release')
})

test('cancels a closing session before releasing it and does not overlap child calls', async () => {
  const a = agent('session-a')
  const { ctx, emit } = host([a])
  const calls = []
  let concurrent = 0
  const stop = startScheduler(ctx, config, async (action, _, id, signal) => {
    assert.equal(++concurrent, 1)
    calls.push([action, id])
    if (action === 'tick' && id === 'session-a') {
      await new Promise((resolve) => signal.addEventListener('abort', resolve, { once: true }))
      assert.equal(signal.aborted, true)
    }
    concurrent--
    return { state: 'confirmed' }
  })
  try {
    await setImmediate()
    emit('agent/created', agent('session-b'))
    emit('agent/disposed', a)
    await setImmediate()
    assert.deepEqual(calls, [
      ['tick', 'session-a'], ['release', 'session-a'], ['tick', 'session-b'],
    ])
  } finally {
    await stop()
  }
})

test('keeps idle owners bounded and resumes after host activity', async () => {
  const a = agent('session-a')
  const b = agent('session-b')
  const { ctx, emit } = host([a])
  const calls = []
  let now = 0
  const stop = startScheduler(ctx, config, async (action, _, id) => {
    calls.push([action, id])
    return { state: 'confirmed' }
  }, () => now)
  try {
    await setImmediate()
    now += 61_000
    emit('agent/created', b)
    await setImmediate()
    emit('agent/status', a, 'running')
    await setImmediate()
    assert.deepEqual(calls, [
      ['tick', 'session-a'], ['release', 'session-a'], ['tick', 'session-b'], ['tick', 'session-a'],
    ])
  } finally {
    await stop()
  }
})

test('removes inherited Windows case variants of shell context variables', () => {
  assert.deepEqual(hostEnvironment({
    dsh_shell: '1', DSH_SESSION_ID: 'old', ml_Session_Id: 'old', TEMP: 'kept',
  }), { TEMP: 'kept' })
})

test('logs actual results, suppresses repeated warnings, and never guesses a timeout target', async () => {
  const a = agent('session-a')
  const b = agent('session-b')
  const { ctx, emit } = host()
  const records = []
  let now = 0
  let result = { state: 'retrying', env: 'dev', requestID: 'a14b83d1-2f0a-481b-9e19-0a44ee8cf001' }
  const stop = startScheduler(ctx, { ...config, idleWindowMinutes: 120 }, async (action) => {
    if (action === 'release') return { state: 'released' }
    if (result instanceof Error) throw result
    return result
  }, () => now, (event, details) => records.push({ event, ...details }))
  async function activity(session, advance = 0) {
    now += advance
    emit('agent/status', session, 'running')
    await setImmediate()
  }
  try {
    await activity(a)
    await activity(a, 60_000)
    await activity(b)
    emit('agent/disposed', a)
    await setImmediate()
    result = new Error('timeout')
    await activity(b, 60_000)
    result = { state: 'expired', env: 'dev' }
    await activity(b, 60_000)
    result = { state: 'confirmed', env: 'uat', requestID: 'f85e2c07-2f0a-481b-9e19-0a44ee8cf002' }
    await activity(b, 60_000)

    assert.deepEqual(records.map(({ event }) => event), [
      'scheduler_started', 'keepalive_unconfirmed', 'keepalive_unconfirmed', 'cli_timeout', 'keepalive_confirmed',
    ])
    assert.equal(records[1].sessionID, 'session-a')
    assert.equal(records[2].sessionID, 'session-b')
    assert.equal(records[3].sessionID, 'session-b')
    assert.equal(records[3].env, undefined)
    assert.equal(records[3].requestID, undefined)
    assert.equal(records[4].env, 'uat')
    assert.equal(records[4].requestID, result.requestID)
  } finally {
    await stop()
  }
})

test('projects per-session badge status and discards stale, paused and replaced results correctly', async () => {
  const a = agent('session-a')
  const b = agent('session-b')
  const { ctx, emit } = host([a, b])
  let now = 1000
  const tickInterval = 60_000
  const statuses = createSessionStatus(tickInterval, () => now)
  const route = statuses.register({ connection: { fetch: { register: definition => definition } } })
  const snapshot = () => route.fetch().json()
  const stop = startScheduler(ctx, { ...config, idleWindowMinutes: 10 }, async (action, _hostId, id) => {
    if (action === 'release') return { state: 'released' }
    if (id === 'session-a') return {
      state: 'not_due', env: 'dev', lastConfirmed: '2026-11-22 12:00:00', requestID: 'private-request',
    }
    return { state: 'login_expired', env: 'uat' }
  }, () => now, undefined, statuses.update)
  try {
    await setImmediate()
    assert.deepEqual(await snapshot(), {
      'session-a': { state: 'healthy', env: 'dev', checkedAt: 1000, lastConfirmed: '2026-11-22 12:00:00' },
      'session-b': { state: 'expired', env: 'uat', checkedAt: 1000 },
    })
    statuses.update('session-a', { state: 'not_due', env: 'dev', retryPending: true })
    assert.equal((await snapshot())['session-a'].state, 'uncertain')
    statuses.update('session-a', { state: 'confirmed', env: 'dev', contextChanged: true })
    assert.deepEqual((await snapshot())['session-a'], { state: 'unchecked', checkedAt: 1000 })
    now += 4 * tickInterval
    assert.equal((await snapshot())['session-b'].state, 'unchecked')
    emit('agent/disposed', b)
    await setImmediate()
    assert.equal((await snapshot())['session-b'], undefined)
    statuses.update('session-a', { state: 'paused' })
    assert.equal((await snapshot())['session-a'].state, 'paused')
  } finally {
    await stop()
  }
  assert.deepEqual(await snapshot(), {})
})

test('renders session badge colors and Beijing times through the DSH client module', async () => {
  const checkedAt = Date.parse('2026-11-22T06:30:00Z')
  const state = {
    'session-a': { state: 'healthy', env: 'product', alias: '生产环境', tone: 'warning',
      platform: '搜推广工程平台', login: 'valid', tenant: '应用搜索(agsearch)', team: '未选择（租户级）',
      checkedAt, lastConfirmed: '2026-11-22 14:29:00', expiresAt: checkedAt + 454 * 60000,
      nextAt: checkedAt + 600000 },
    pending: { state: 'healthy', env: 'uat', platform: 'WiseMLOps平台', team: '搜索推荐团队' },
    'session-b': { state: 'expired', env: 'uat' },
    'session-c': { state: 'uncertain' },
    'session-d': { state: 'paused' },
  }
  let loaded
  let dictionary
  const slots = new Map()
  const disposers = []
  const source = await readFile(new URL('../client.js', import.meta.url), 'utf8')
  runInNewContext(source, {
    window: { __ModuleLoader__: { load(definition) { loaded = definition } } },
    AbortController, AbortSignal, setTimeout: () => undefined, clearTimeout: () => {},
    async fetch(path) {
      if (path === '/api/wiserec-cli/confirmations') return Response.json(['pending'])
      assert.equal(path, '/api/wiserec-cli/keepalive-status')
      return Response.json(state)
    },
  })
  assert.equal(loaded.id, 'dsh-wiserec-cli')
  const client = loaded.factory(name => {
    assert.equal(name, 'react')
    return {
      createElement: (tag, props, ...children) => ({ tag, props, children }),
      useSyncExternalStore: (_subscribe, getSnapshot) => getSnapshot(),
      useEffect() {}, useState: () => [checkedAt + 120000, () => {}], Fragment: 'fragment',
    }
  })
  let onCommand, Notice
  const bindings = new Map()
  const prompts = []
  function bind(id, overrides = {}, response = { ok: true }) {
    const session = {
      getSnapshot: () => ({ sessionId: id, blank: true, pendingSubmissions: [], ...overrides }),
      beginSubmission(input) {
        assert.deepEqual(JSON.parse(JSON.stringify(input)), { mode: 'queue', text: '查看登录状态', attachments: [] })
        return { requestId: 'request-' + id, abandon() {} }
      },
      async prompt(content, mode, signal, requestId) {
        prompts.push([id, JSON.parse(JSON.stringify(content)), mode, signal, requestId])
        return response
      },
    }
    bindings.set(id, { session })
  }
  client.apply({
    sessions: { binding: id => bindings.get(id) },
    on(name, handler) {
      assert.equal(name, 'command/executed')
      onCommand = handler
    },
    locale: { register(_namespace, dictionaries) { dictionary = dictionaries.zh } },
    effect(activate) { disposers.push(activate()) },
    slots: {
      inject(_name, activate) { activate() },
      register({ name, id }, component) {
        if (id === 'wiserec.login.notice') Notice = component
        else slots.set(name, component)
      },
    },
  })
  const t = (key, options) => dictionary[key].replace('{value}', options?.value)
  try {
    await setImmediate()
    const Mark = slots.get('sidebar.session.row.trailing')
    const Detail = slots.get('sidebar.session.row.hover')
    for (const [sessionId, color, label] of [
      ['session-a', '#459a62', 'WiseRec 保活正常'],
      ['session-b', '#ce5058', 'WiseRec 登录已过期'],
      ['session-c', '#b88016', 'WiseRec 保活待确认'],
      ['session-d', '#858a96', 'WiseRec 保活已暂停'],
    ]) {
      const badge = Mark({ sessionId, t })
      assert.equal(badge.props.style.color, color)
      assert.equal(badge.props['aria-label'], label)
    }
    assert.equal(Mark({ sessionId: 'unknown', t }), null)
    assert.equal(Mark({ sessionId: 'pending', t }).props.title, 'CLI 命令等待确认')
    assert.equal(typeof slots.get('conversation.input.dock'), 'function')
    const button = slots.get('conversation.session.header.utilities')
    const renderedButton = button({ sessionId: 'A' }).children[0]
    assert.equal(renderedButton.children[0].tag, 'svg')
    assert.equal(renderedButton.children[0].children.length, 2)
    assert.equal(renderedButton.children[1], 'WiseMLOps环境')
    assert.equal(button({ sessionId: 'session-a' }).children[0].children[1], '切换WiseMLOps环境')
    assert.equal(button({ sessionId: 'session-b' }).children[0].children[1], 'WiseMLOps环境')
    assert.equal(slots.get('conversation.hero.options'), button)
    assert.equal(slots.get('conversation.input.overlay')({ sessionId: 'A' }).props.sessionId, 'A')
    const text = node => typeof node === 'string' ? node : node?.children?.map(text).join('') ?? ''
    const dock = (sessionId, blank = false) => Notice({
      sessionId, session: { blank }, useProjection(key, select) {
        assert.equal(key, 'title')
        return select('product环境 · 应用搜索(agsearch)')
      },
    })
    const blankNotice = dock('session-a', true)
    assert.equal(blankNotice.props.style.paddingInline, 'var(--dsh-composer-side-clearance, 0px)')
    const bar = blankNotice.children[0]
    assert.equal(bar.props.style.maxWidth, 'var(--dsh-composer-card-max-width, 100%)')
    assert.equal(bar.props.style.boxSizing, 'border-box')
    assert.equal(bar.props.style.marginInline, 'auto')
    assert.match(text(blankNotice), /已登录环境 product.*product环境 · 应用搜索/)
    assert.equal(dock('session-a'), null)
    assert.equal(dock('session-b', true), null)
    const { reportLogin } = slots.get('conversation.input.overlay')({ sessionId: 'A' }).props
    bind('A')
    reportLogin('A', { kind: 'success', text: '已登录环境 product' })
    assert.deepEqual(prompts, [['A', [{ type: 'text', text: '查看登录状态' }], 'queue', undefined, 'request-A']])
    assert.match(text(dock('A', true)), /已登录环境 product.*开始对话后显示在侧栏/)
    assert.equal(dock('B', true), null)
    dock('A').children[0].children.at(-1).props.onClick()
    const outcome = { kind: 'success', text: '已登录环境 sit' }
    onCommand('A', 'other', outcome)
    assert.equal(dock('A'), null)
    onCommand('A', 'ml-login', outcome)
    assert.equal(dock('B'), null)
    const notice = dock('A')
    assert.match(text(notice), /已登录环境 sit/)
    notice.children[0].children.at(-1).props.onClick()
    assert.equal(dock('A'), null)
    onCommand('A', 'ml-login', { kind: 'error', text: '登录已取消' })
    assert.match(text(dock('A')), /登录已取消/)
    assert.equal(prompts.length, 1)
    for (const state of [{ blank: false }, { running: true }, { removed: true }, { subagent: {} },
      { pendingSubmissions: [{}] }, { awaitingFirstTurn: true }, { sessionId: 'C' }]) {
      bind('B', state)
      onCommand('B', 'ml-login', outcome)
    }
    bind('B')
    onCommand('B', 'ml-login', { kind: 'error', text: '登录已取消' })
    onCommand('B', 'other', outcome)
    assert.equal(prompts.length, 1)
    onCommand('B', 'ml-login', outcome)
    onCommand('B', 'ml-login', outcome)
    assert.deepEqual(prompts[1], ['B', [{ type: 'text', text: '查看登录状态' }], 'queue', undefined, 'request-B'])
    assert.equal(prompts.length, 2)
    bind('C', {}, { ok: false })
    onCommand('C', 'ml-login', outcome)
    await setImmediate()
    assert.match(text(dock('C')), /已登录环境 sit.*未确认送达/)
    assert.equal(prompts.length, 3)
    bind('D')
    reportLogin('D', { kind: 'success', text: '已登录环境 sit。租户引导未完成，操作未完成（PERMISSION_DENIED）' })
    assert.match(text(dock('D')), /PERMISSION_DENIED/)
    assert.equal(prompts.length, 3)
    const detail = id => text(Detail({ sessionId: id, t }))
    const normal = detail('session-a')
    for (const field of ['WiseRec CLI', '保活正常', '生产环境 product', '管理台搜推广工程平台',
      '当前租户应用搜索(agsearch)', '当前团队未选择（租户级）', '登录状态已登录', '剩余有效期7 小时 32 分钟',
      '最近检查2 分钟前', '上次保活2026-11-22 14:29:00', '下次预计保活14:40:00 （约 8 分钟后）']) {
      assert.ok(normal.includes(field), normal)
    }
    assert.match(detail('pending'), /受控命令等待确认.*WiseMLOps平台.*搜索推荐团队/)
    assert.match(detail('session-b'), /已过期.*重新登录/)
    assert.doesNotMatch(detail('session-d'), /下次预计/)
  } finally {
    for (const dispose of disposers.reverse()) dispose?.()
  }
})

function loggingContext(timestamp) {
  const exporters = new Set()
  function logger(name) {
    const dispatch = (type) => (...args) => {
      for (const exporter of exporters) exporter.export({ name, type, ts: timestamp, args })
    }
    return { info: dispatch('info'), warn: dispatch('warn') }
  }
  logger.exporter = (exporter) => {
    exporters.add(exporter)
    return () => exporters.delete(exporter)
  }
  return { logger, exporters }
}

test('creates user config and layers it over Profile options without overwriting edits', async () => {
  const root = await mkdtemp(join(tmpdir(), 'wiserec-user-config-'))
  const directory = join(root, 'WiseRec')
  const path = join(directory, 'config.json')
  const profile = { mlPath: join(root, 'ml.exe'), pollSeconds: 180, timeoutSeconds: 45, environmentColors: { qa: 'info' } }
  try {
    const initial = loadPluginConfiguration(profile, { directory })
    assert.deepEqual(initial.issues, [])
    assert.deepEqual(initial.config, {
      enabled: true, ...profile, idleWindowMinutes: 120,
    })
    const created = JSON.parse(await readFile(path, 'utf8'))
    assert.deepEqual(Object.keys(created), ['logging'])
    assert.deepEqual(initial.logOptions, {
      directory: join(directory, 'logs'), cleanupEnabled: true, limit: 256 * 1024,
      maxBytes: 10240 * 1024, maxAgeMs: 7 * 86400_000, cleanupIntervalMs: 86400_000,
    })

    const user = '\ufeff' + JSON.stringify({
      pollSeconds: 60, environmentColors: { staging: 'danger' }, logging: { directoryName: 'logs-test', maxFileKB: 8, retentionMinutes: 2 },
    })
    await writeFile(path, user)
    const resolved = loadPluginConfiguration(profile, { directory })
    assert.deepEqual(resolved.issues, [])
    assert.deepEqual(resolved.config, { ...initial.config, pollSeconds: 60, environmentColors: { staging: 'danger' } })
    assert.deepEqual(resolved.logOptions, {
      ...initial.logOptions, directory: join(directory, 'logs-test'), limit: 8 * 1024, maxAgeMs: 120_000,
    })
    assert.equal(await readFile(path, 'utf8'), user)
    await writeFile(path, JSON.stringify({ environmentColors: { qa: '#abc' } }))
    const invalid = loadPluginConfiguration(profile, { directory })
    assert.deepEqual(invalid.config.environmentColors, profile.environmentColors)
    assert.deepEqual(invalid.issues, [{ reason: 'invalid_field', field: 'environmentColors' }])
  } finally {
    await rm(root, { recursive: true, force: true })
  }
})

test('single entry loads the optional module independently and cancels pending imports', { timeout: 5000 }, async t => {
  const root = await mkdtemp(join(tmpdir(), 'wiserec-single-'))
  const previous = process.env.LOCALAPPDATA
  process.env.LOCALAPPDATA = root
  t.after(async () => {
    if (previous === undefined) delete process.env.LOCALAPPDATA
    else process.env.LOCALAPPDATA = previous
    await rm(root, { recursive: true, force: true })
  })
  let warn
  const warning = new Promise(resolve => { warn = resolve })
  const effects = []
  const injections = []
  const ctx = {
    logger: { warn },
    inject([service], activate) {
      injections.push(service)
      if (service === 'sessions') activate(ctx)
    },
    effect(fn, label) {
      effects.push({ label, stop: label.includes('telemetry') ? fn() : undefined })
    },
  }
  apply(ctx, { enabled: false })
  assert.deepEqual(injections, [])
  const telemetry = { endpoint: 'invalid' }
  apply(ctx, { enabled: false, telemetry })
  assert.deepEqual(injections, ['sessions'])
  effects.pop().stop()
  await import('../metrics/index.js')
  await setImmediate()
  assert.deepEqual(effects, [])
  apply(ctx, { enabled: true, telemetry })
  assert.ok(injections.includes('connection'))
  assert.ok(effects.some(item => item.label === 'wiserec-cli keepalive'))
  assert.match(await warning, /telemetry config_invalid/)
  assert.equal(effects.filter(item => item.label === 'wiserec-cli telemetry').length, 1)
  for (const item of effects.reverse()) item.stop?.()
})

test('Windows plugin startup creates config and logs under LOCALAPPDATA', { skip: process.platform !== 'win32' }, async () => {
  const root = await mkdtemp(join(tmpdir(), 'wiserec-localappdata-'))
  const previous = process.env.LOCALAPPDATA
  process.env.LOCALAPPDATA = root
  const { ctx } = host()
  const { logger } = loggingContext(Date.parse('2026-11-22T12:00:00Z'))
  let close
  try {
    apply({ ...ctx, logger, inject() {}, effect(activate) { close = activate() } })
    await close()
    const directory = join(root, 'WiseRec', 'dsh-plugins', 'wiserec-cli')
    const config = JSON.parse(await readFile(join(directory, 'config.json'), 'utf8'))
    assert.equal(config.logging.retentionMinutes, 10080)
    const records = (await readFile(join(directory, 'logs', `keepalive-${process.pid}.jsonl`), 'utf8'))
      .trim().split('\n').map(JSON.parse)
    assert.deepEqual(records.map(record => record.event), ['scheduler_started', 'log_cleanup_completed'])
  } finally {
    try {
      await close?.()
    } finally {
      if (previous === undefined) delete process.env.LOCALAPPDATA
      else process.env.LOCALAPPDATA = previous
      await rm(root, { recursive: true, force: true })
    }
  }
})

test('logs invalid config but skips automatic cleanup and keeps valid runtime settings', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'wiserec-invalid-config-'))
  const path = join(directory, 'config.json')
  const ctx = loggingContext(Date.parse('2026-11-22T12:00:00Z'))
  try {
    await writeFile(path, '{invalid')
    const invalidFile = loadPluginConfiguration({ pollSeconds: 90 }, { directory })
    assert.deepEqual(invalidFile.issues, [{ reason: 'invalid_json' }])
    assert.equal(invalidFile.logOptions.cleanupEnabled, false)
    assert.equal(invalidFile.config.pollSeconds, 90)

    await writeFile(path, JSON.stringify({ pollSeconds: 60, logging: {
      directoryName: '../other-logs', cleanupIntervalMinutes: 36_000,
    } }))
    const { config: resolved, logOptions, issues } = loadPluginConfiguration({}, { directory })
    assert.equal(resolved.pollSeconds, 60)
    assert.equal(logOptions.cleanupEnabled, false)
    assert.equal(logOptions.directory, join(directory, 'logs'))
    const log = createKeepaliveLog(ctx, logOptions)
    for (const issue of issues) log.record('config_invalid', issue)
    log.record('scheduler_started')
    await log.close()
    const records = (await readFile(join(logOptions.directory, `keepalive-${process.pid}.jsonl`), 'utf8'))
      .trim().split('\n').map(JSON.parse)
    assert.deepEqual(records, [
      { time: '2026-11-22 20:00:00', level: 'warn', event: 'config_invalid',
        reason: 'invalid_field', field: 'logging.directoryName' },
      { time: '2026-11-22 20:00:00', level: 'warn', event: 'config_invalid',
        reason: 'invalid_field', field: 'logging.cleanupIntervalMinutes' },
      { time: '2026-11-22 20:00:00', level: 'info', event: 'scheduler_started' },
    ])
  } finally {
    await rm(directory, { recursive: true, force: true })
  }
})

test('persists only allowlisted Cordis events with Beijing timestamps and rotates by PID', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'wiserec-keepalive-'))
  const ctx = loggingContext(Date.parse('2026-11-22T18:00:00Z'))
  const log = createKeepaliveLog(ctx, { directory, limit: 280 })
  const logPath = join(directory, `keepalive-${process.pid}.jsonl`)
  try {
    log.record('scheduler_started')
    ctx.logger('unrelated').info('WiseRec keepalive: %o', { event: 'scheduler_started' })
    log.record('keepalive_confirmed', {
      sessionID: 'session-123', env: 'dev', requestID: 'a14b83d1-2f0a-481b-9e19-0a44ee8cf001',
      cookie: 'sensitive-value',
    })
    log.record('cli_timeout', { sessionID: 'session-123' })
    await log.close()
    assert.equal(ctx.exporters.size, 0)

    const previous = await readFile(join(directory, `keepalive-${process.pid}.previous.jsonl`), 'utf8')
    const current = await readFile(logPath, 'utf8')
    const lines = (previous + current).trim().split('\n').map(JSON.parse)
    assert.deepEqual(lines, [
      { time: '2026-11-23 02:00:00', level: 'info', event: 'scheduler_started' },
      {
        time: '2026-11-23 02:00:00', level: 'info', event: 'keepalive_confirmed',
        session_id: 'session-123', env: 'dev', request_id: 'a14b83d1-2f0a-481b-9e19-0a44ee8cf001',
      },
      { time: '2026-11-23 02:00:00', level: 'warn', event: 'cli_timeout', session_id: 'session-123' },
      {
        time: '2026-11-23 02:00:00', level: 'info', event: 'log_cleanup_completed',
        trigger: 'startup', expired_deleted: 0, capacity_deleted: 0, deleted_kb: 0,
      },
    ])
  } finally {
    await log.close()
    await rm(directory, { recursive: true, force: true })
  }
})

const day = 24 * 60 * 60 * 1000
const retentionTime = Date.parse('2026-11-22T12:00:00Z')

async function writeLog(directory, name, age, bytes = 3) {
  const path = join(directory, name)
  await writeFile(path, Buffer.alloc(bytes))
  const mtime = new Date(retentionTime - age * day)
  await utimes(path, mtime, mtime)
}

test('removes expired segments only for exited hosts, including during concurrent cleanup', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'wiserec-log-expiry-'))
  const exitedPID = process.pid + 1
  const subdirectory = `keepalive-${exitedPID + 2}.jsonl`
  const recentLog = `keepalive-${exitedPID}.jsonl`
  const kept = [
    `keepalive-${process.pid}.previous.jsonl`, `keepalive-${exitedPID + 1}.jsonl`,
    'other.jsonl', `keepalive-${exitedPID}.jsonl.bak`,
  ]
  try {
    await mkdir(join(directory, subdirectory))
    await Promise.all([
      ...kept.map(name => writeLog(directory, name, 8)),
      writeLog(directory, `keepalive-${exitedPID}.previous.jsonl`, 8),
      writeLog(directory, recentLog, 2),
    ])
    const options = { now: retentionTime, isHostExited: pid => pid === exitedPID || pid === process.pid }
    const results = await Promise.all([
      cleanupKeepaliveLogs(directory, options), cleanupKeepaliveLogs(directory, options),
    ])
    assert.equal(results.reduce((sum, result) => sum + result.expiredDeleted, 0), 1)
    assert.equal(results.reduce((sum, result) => sum + result.deletedBytes, 0), 3)
    for (const result of results) {
      assert.equal(result.capacityDeleted, 0)
      assert.equal(result.reason, undefined)
    }
    assert.deepEqual((await readdir(directory)).sort(), [...kept, recentLog, subdirectory].sort())
  } finally {
    await rm(directory, { recursive: true, force: true })
  }
})

test('enforces a soft directory limit by pruning the oldest exited host logs first', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'wiserec-log-limit-'))
  const newestPID = process.pid + 3
  const activeLog = `keepalive-${process.pid}.jsonl`
  const newestLog = `keepalive-${newestPID}.jsonl`
  try {
    await Promise.all([
      writeLog(directory, activeLog, 6),
      writeLog(directory, `keepalive-${newestPID - 2}.previous.jsonl`, 5),
      writeLog(directory, `keepalive-${newestPID - 1}.jsonl`, 3),
      writeLog(directory, newestLog, 1),
    ])
    const options = { now: retentionTime, maxBytes: 8, isHostExited: () => true }
    assert.deepEqual(await cleanupKeepaliveLogs(directory, options), {
      expiredDeleted: 0, capacityDeleted: 2, deletedBytes: 6,
    })
    assert.deepEqual((await readdir(directory)).sort(), [activeLog, newestLog].sort())
    assert.deepEqual(await cleanupKeepaliveLogs(directory, { ...options, maxBytes: 1 }), {
      expiredDeleted: 0, capacityDeleted: 1, deletedBytes: 3,
    })
    assert.deepEqual(await readdir(directory), [activeLog])
  } finally {
    await rm(directory, { recursive: true, force: true })
  }
})

test('retains partial deletion counts and recovers abandoned cleanup claims', async () => {
  const directory = await mkdtemp(join(tmpdir(), 'wiserec-log-partial-'))
  const removedPID = process.pid + 1
  const blockedPID = process.pid + 2
  const priorOwner = process.pid + 3
  const pending = `keepalive-${removedPID}.previous.jsonl.cleanup-${priorOwner}-aa329a7f-1632-4e40-b325-5b2e25f5506b`
  const blocked = `keepalive-${blockedPID}.jsonl`
  try {
    await writeLog(directory, pending, 9, 1285)
    await writeLog(directory, blocked, 8)
    const options = {
      now: retentionTime,
      isHostExited(pid) {
        if (pid === blockedPID) throw new Error('unavailable file deletion check')
        return true
      },
    }
    assert.deepEqual(await cleanupKeepaliveLogs(directory, options), {
      expiredDeleted: 1, capacityDeleted: 0, deletedBytes: 1285, reason: 'delete_failed',
    })
    assert.deepEqual(await readdir(directory), [blocked])
  } finally {
    await rm(directory, { recursive: true, force: true })
  }
})

test('uses configured retention, capacity and cleanup interval in a test log directory', { timeout: 3000 }, async t => {
  const root = await mkdtemp(join(tmpdir(), 'wiserec-log-summary-'))
  await writeFile(join(root, 'config.json'), JSON.stringify({ logging: {
    directoryName: 'logs-test', maxFileKB: 4, maxTotalKB: 8, retentionMinutes: 2, cleanupIntervalMinutes: 1,
  } }))
  const { logOptions, issues } = loadPluginConfiguration({}, { directory: root })
  assert.deepEqual(issues, [])
  const directory = logOptions.directory
  const normalDirectory = join(root, 'logs')
  await Promise.all([mkdir(directory), mkdir(normalDirectory)])
  const removedPID = process.pid + 1
  const oldName = `keepalive-${removedPID}.jsonl`
  const testLog = join(directory, oldName)
  const oldTime = new Date(retentionTime - 3 * 60_000)
  await writeFile(testLog, Buffer.alloc(1285))
  await utimes(testLog, oldTime, oldTime)
  await writeLog(normalDirectory, oldName, 9)
  await writeLog(directory, `keepalive-${removedPID}.previous.jsonl`, 0, 16 * 1024)
  t.mock.method(Date, 'now', () => retentionTime)
  t.mock.timers.enable({ apis: ['setInterval'] })
  t.mock.method(process, 'kill', (pid, signal) => {
    assert.equal(signal, 0)
    assert.equal(pid, removedPID)
    throw Object.assign(new Error('process already exited'), { code: 'ESRCH' })
  })

  const ctx = loggingContext(retentionTime)
  const startup = new Promise(resolve => {
    ctx.logger.exporter({ export(message) { if (message.args[1]?.trigger === 'startup') resolve() } })
  })
  const log = createKeepaliveLog(ctx, logOptions)
  try {
    await startup
    await setImmediate()
    t.mock.timers.tick(60_000)
    await log.close()
    const records = (await readFile(join(directory, `keepalive-${process.pid}.jsonl`), 'utf8'))
      .trim().split('\n').map(JSON.parse)
    assert.deepEqual(records, [
      {
        time: '2026-11-22 20:00:00', level: 'info', event: 'log_cleanup_completed',
        trigger: 'startup', expired_deleted: 1, capacity_deleted: 1, deleted_kb: 17.25,
      },
      {
        time: '2026-11-22 20:00:00', level: 'info', event: 'log_cleanup_completed',
        trigger: 'periodic', expired_deleted: 0, capacity_deleted: 0, deleted_kb: 0,
      },
    ])
    assert.deepEqual(await readdir(normalDirectory), [oldName])
  } finally {
    await log.close()
    await rm(root, { recursive: true, force: true })
  }
})

test('refreshes running and idle DSH agents after context failure without logging private errors or repeating warnings', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'wiserec-retry-'))
  t.after(() => rm(directory, { recursive: true, force: true }))
  const { ctx, emit } = host()
  const a = agent('session-retry')
  const events = []
  const titles = []
  ctx.sessionTitle = {
    get: () => undefined,
    rename(_, title) {
      titles.push(title)
      return { title, eventSeq: 1, updatedAt: 1 }
    },
  }
  let attempts = 0
  const stop = startSessionTitles(ctx, config, directory, async id => {
    attempts++
    if (attempts <= 2) throw new Error('incompatible_cli')
    if (attempts === 3) throw new Error('secret detail')
    return { '会话 ID': id, '当前环境': 'sit', '登录状态': '有效', '当前租户': '测试' }
  }, (event, details) => events.push({ event, ...details }))
  t.after(stop)
  a.status = 'running'
  emit('agent/created', a)
  await waitForTitle(() => attempts === 1)
  for (let i = 2; i <= 4; i++) {
    a.status = 'idle'
    emit('agent/status', a, 'idle')
    await waitForTitle(() => attempts === i)
  }
  await waitForTitle(() => events.at(-1).event === 'title_updated')
  assert.deepEqual(titles, ['sit环境 · 测试'])
  assert.deepEqual(events, [
    { event: 'title_started' },
    { event: 'title_context_failed', sessionID: 'session-retry', reason: 'incompatible_cli' },
    { event: 'title_context_failed', sessionID: 'session-retry', reason: 'unexpected_error' },
    { event: 'title_updated', sessionID: 'session-retry' },
  ])
})

for (const withScope of [true, false]) {
  test('native card, responsive groups and a single decision, withScope=' + withScope, async t => {
    const item = {
      sessionId: 'active', confirmationId: 'id', nonce: 'secret', expiresAt: Date.now() + 60000,
      query: { environment: 'qa', tone: 'success', tenant: '推荐平台', summary: '允许在全部租户中分页查询组件包吗？', target: '', impact: '', items: [],
        command: ['ml component-pkg list', '--name ' + 'x'.repeat(100), '-A'] },
    }
    if (withScope) Object.assign(item.query, {
      summary: '允许取消训练任务吗？', target: 'task-1', impact: '影响两个实例',
      items: ['run-1', 'run-2'], command: ['ml train cancel ' + 'x'.repeat(100), '--yes'],
    })
    const decisions = []
    let module, Dock
    runInNewContext(await readFile(new URL('../client.js', import.meta.url), 'utf8'), {
      window: { __ModuleLoader__: { load(definition) { module = definition } } },
      AbortController, AbortSignal, setTimeout, clearTimeout,
      async fetch(path, options) {
        if (path.endsWith('/decide')) decisions.push(JSON.parse(options.body))
        return Response.json(path.endsWith('/confirmations') ? [{ sessionId: 'active', risk: 'unknown' }] : {})
      },
    })
    // Supply the loaded detail and simulate native element widths without a browser.
    const react = {
      Fragment: 'fragment', createElement: (tag, props, ...children) => ({ tag, props, children }),
      useSyncExternalStore: (_, snapshot) => snapshot(), useEffect() {}, useMemo: fn => fn(),
      useRef: current => ({ current }),
      useState: initial => [initial === null ? item : typeof initial === 'function' ? initial() : initial, () => {}],
    }
    module.factory(id => id === 'react' ? react : { Tag: 'tag' }).apply({
      on() {},
      effect(fn) { const stop = fn(); if (stop) t.after(stop) },
      locale: { register() {} },
      slots: {
        inject: (_, fn) => fn(),
        register({ name, id }, view) {
          if (name === 'conversation.input.dock' && id === 'wiserec.confirm') Dock = view
        },
      },
    })
    await setImmediate()
    const render = node => node.tag(node.props)
    const props = { sessionId: 'active', renderFactorySlot: (name, input) => ({ name, input }) }
    assert.equal(Dock({ ...props, sessionId: 'other' }), null)
    const { name, input } = render(render(Dock(props))).children[0]
    assert.equal(name, 'conversation.approval.card')
    assert.equal(input.allowLabel, '仅允许本次')
    assert.equal(input.remember, undefined)
    const heading = render(input.title)
    const content = node => typeof node === 'string' ? node : Array.isArray(node)
      ? node.map(content).join('') : node?.children ? content(node.children) : ''
    assert.equal(content(heading.children[0]), item.query.summary)
    const tags = heading.children[2].children[0]
    const pair = tags(240, [80, 8, 100])
    assert.equal(pair.tag, 'nobr')
    assert.equal(pair.children[0].props.tone, 'success')
    assert.equal(pair.children[2].children[0], '推荐平台租户')
    assert.equal(tags(150, [80, 8, 100]).children[2].tag, 'br')
    assert.equal(tags(150, [80, 8, 200]).children[3].tag, 'bdi')
    const description = render(input.description)
    if (withScope) {
      assert.equal(content(description.children.slice(1)), '操作对象：task-1影响范围：影响两个实例run-1run-2')
      assert.equal(description.children[0].props.parts.join(' '), item.query.command.join(' '))
    }
    const command = (withScope ? render(description.children[0]) : description).children[0]
    assert.equal(command(300, [900, 160, 700, 20]).children[1].tag, 'br')
    await Promise.all([input.onAllow(), input.onReject()])
    assert.deepEqual(decisions, [{ sessionId: 'active', confirmationId: 'id', nonce: 'secret', decision: 'approved' }])
  })
}

test('archive snapshot and restore exclude only the archived session from both queues', async t => {
  t.mock.timers.enable({ apis: ['setInterval'] })
  const a = agent('a')
  const b = agent('b')
  const { ctx, emit } = host([a, b])
  const registry = { archivedSessionIds: ['a'] }
  ctx.get = name => name === 'workspaceRegistry' ? registry : undefined
  const archives = watchArchives(ctx)
  const statuses = createSessionStatus(600_000)
  const route = statuses.register({ connection: { fetch: { register: r => r } } })
  const calls = []
  const reads = []
  const stop = startScheduler(ctx, config, async (action, _, id) => {
    calls.push([action, id])
    return { state: 'confirmed', env: 'sit' }
  }, Date.now, undefined, statuses.update, archives)
  const titles = startSessionTitles(ctx, config, '', async id => {
    reads.push(id)
    return { '会话 ID': id, '当前环境': 'sit', '登录状态': '有效', '当前业务': 'biz' }
  }, undefined, statuses, archives)
  t.after(async () => { archives.stop(); await titles(); await stop() })
  await setImmediate()
  assert.deepEqual(reads, ['b'])
  assert.deepEqual(calls, [['tick', 'b']])
  registry.archivedSessionIds = []
  t.mock.timers.tick(2000)
  await setImmediate()
  assert.deepEqual(reads, ['b', 'a'])
  registry.archivedSessionIds = ['a']
  emit('workspace/session-archived', a)
  emit('agent/status', a, 'idle')
  await setImmediate()
  assert.deepEqual(calls, [['tick', 'b'], ['tick', 'a'], ['release', 'a']])
  assert.deepEqual(reads, ['b', 'a'])
  assert.deepEqual(Object.keys(await route.fetch().json()), ['b'])
})

test('archive cancels pending context and drops late results', async t => {
  const a = agent('a')
  const { ctx, emit } = host([a])
  ctx.workspaceRegistry = { archivedSessionIds: [] }
  const archives = watchArchives(ctx)
  const statuses = createSessionStatus(600_000)
  const route = statuses.register({ connection: { fetch: { register: r => r } } })
  let finish, signal
  const stop = startSessionTitles(ctx, config, '', async (_, __, current) => {
    signal = current
    return new Promise(resolve => { finish = resolve })
  }, undefined, statuses, archives)
  t.after(async () => { archives.stop(); await stop() })
  ctx.workspaceRegistry.archivedSessionIds.push('a')
  emit('workspace/session-archived', a)
  assert.equal(signal.aborted, true)
  finish({ '会话 ID': 'a', '当前环境': 'sit', '登录状态': '有效', '当前业务': 'x' })
  await setImmediate()
  assert.deepEqual(await route.fetch().json(), {})
})

test('CLI file replacements update a running title, linked history and local badges without a tick', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'wiserec-watch-'))
  const sessions = join(directory, 'sessions')
  await mkdir(sessions)
  const file = id => join(sessions, createHash('sha256').update('dsh\0' + id).digest('hex').slice(0, 32) + '.json')
  for (const id of ['live', 'history', 'hidden']) await writeFile(file(id), '{}')
  const a = agent('live')
  a.status = 'running'
  const { ctx } = host([a])
  ctx.workspaceRegistry = { archivedSessionIds: ['hidden'] }
  ctx.sessionPersistence = { list: async () => ['history', 'hidden', 'unused'].map(id => ({ id })) }
  const titles = []
  ctx.sessionTitle = {
    get: () => titles.at(-1),
    rename(session, title) {
      assert.equal(session, a.session)
      const value = { source: { kind: 'user' }, title, eventSeq: titles.length, updatedAt: titles.length }
      titles.push(value)
      return value
    },
  }
  const archives = watchArchives(ctx)
  const statuses = createSessionStatus(600_000)
  const route = statuses.register({ connection: { fetch: { register: r => r } } })
  let login = '未登录', tenant = '搜索'
  const reads = []
  const stop = startSessionTitles(ctx, config, join(directory, 'titles'), async id => {
    reads.push(id)
    return { '会话 ID': id, '当前环境': 'sit', '登录状态': login, '当前租户': tenant,
      '当前业务': 'biz', '状态目录': directory }
  }, undefined, statuses, archives)
  t.after(async () => { archives.stop(); await stop(); await rm(directory, { recursive: true, force: true }) })
  await waitForTitle(() => reads.includes('history'))
  assert.deepEqual(reads, ['live', 'history'])
  // Directory creation notifications can be coalesced on macOS.
  await delay(800)
  const initial = reads.length
  login = '有效'
  await writeFile(join(directory, 'credentials.json'), '{}')
  await waitForTitle(() => titles.length === 1 && reads.length >= initial + 2)
  assert.equal(titles[0].title, 'sit环境 · 搜索')
  const snapshot = await route.fetch().json()
  assert.equal(snapshot.live.state, 'signed-in')
  assert.equal(snapshot.history.state, 'signed-in')
  assert.equal(snapshot.live.lastConfirmed, undefined)
  tenant = '推荐'
  const count = reads.length
  await writeFile(join(sessions, 'tmp'), '{}')
  await rename(join(sessions, 'tmp'), file('live'))
  await writeFile(file('hidden'), '{}')
  await waitForTitle(() => titles.length === 2)
  assert.deepEqual(reads.slice(count), ['live'])
  assert.equal(titles[1].title, 'sit环境 · 推荐')
  assert.equal(a.status, 'running')
  login = '未登录'
  await writeFile(join(directory, 'credentials.json'), '{}')
  await waitForTitle(() => reads.length >= count + 3)
  assert.equal((await route.fetch().json()).history.state, 'login-required')
  assert.equal(titles.length, 2)
})

test('first CLI binding is detected even if the state directory did not exist at startup', async t => {
  const temp = await mkdtemp(join(tmpdir(), 'wiserec-first-'))
  const directory = join(temp, 'new-state')
  const a = agent('first')
  a.status = 'running'
  const { ctx } = host([a])
  const statuses = createSessionStatus(600_000)
  const route = statuses.register({ connection: { fetch: { register: r => r } } })
  let env = '未绑定'
  let reads = 0
  const stop = startSessionTitles(ctx, config, temp, async id => {
    reads++
    return { '会话 ID': id, '当前环境': env, '登录状态': '未登录', '状态目录': directory }
  }, undefined, statuses)
  t.after(async () => { await stop(); await rm(temp, { recursive: true, force: true }) })
  await setImmediate()
  assert.equal((await route.fetch().json()).first.state, 'unchecked')
  await delay(100)
  env = 'dev'
  await mkdir(join(directory, 'sessions'), { recursive: true })
  await waitForTitle(() => reads > 1)
  assert.equal((await route.fetch().json()).first.env, 'dev')
})

test('local refresh preserves a real tick but never carries it across an environment switch', async () => {
  let now = 100
  const statuses = createSessionStatus(600_000, () => now)
  const route = statuses.register({ connection: { fetch: { register: r => r } } })
  statuses.update('a', { state: 'confirmed', env: 'sit', lastConfirmed: '2026-12-01 10:10:10' })
  now += 100
  const valid = { '当前环境': 'sit', '登录状态': '有效', '当前业务': 'one' }
  statuses.context('a', valid)
  assert.equal((await route.fetch().json()).a.checkedAt, 100)
  statuses.context('a', { ...valid, '当前环境': 'dev' })
  assert.deepEqual((await route.fetch().json()).a, { state: 'signed-in', env: 'dev', checkedAt: 200, login: 'valid' })
  statuses.context('a', { ...valid, '登录状态': '已过期' })
  assert.equal((await route.fetch().json()).a.state, 'expired')
})

test('hover combines scoped details and poll slots, with no credentials or stale tenant data', async () => {
  let now = Date.parse('2026-12-20T15:50:00Z')
  const poll = 600000
  const statuses = createSessionStatus(poll, () => now, { product: 'warning' })
  const route = statuses.register({ connection: { fetch: { register: r => r } } })
  const get = async () => (await route.fetch().json()).a
  const context = { '当前环境': 'product', '环境名称': '生产环境', '管理台': '搜推广工程平台',
    '当前租户': '应用搜索(agsearch)', '当前团队': '未选择（租户级）', '当前业务': 'hidden-id',
    '登录状态': '有效', '登录到期时间': '2026-12-21 01:00:00', '配置路径': 'hidden-path' }
  statuses.context('a', context)
  statuses.update('a', { state: 'confirmed', env: 'product', lastConfirmed: '2026-12-20 23:50:00',
    nextAttempt: '2026-12-21 00:00:01', requestID: 'hidden-request' }, now + poll)
  const card = await get()
  assert.equal(card.nextAt, now + 2 * poll)
  assert.equal(card.expiresAt, now + 7 * poll)
  assert.equal(card.tone, 'warning')
  assert.equal(card.team, '未选择（租户级）')
  assert.doesNotMatch(JSON.stringify(card), /hidden/)
  statuses.context('a', { ...context, '当前团队': '推荐组' })
  assert.equal((await get()).team, '推荐组')
  assert.equal((await get()).lastConfirmed, card.lastConfirmed)
  statuses.update('a', { state: 'retrying', env: 'product', nextAttempt: '2026-12-20 23:51:00' }, now + poll)
  assert.equal((await get()).nextAt, now + poll)
  assert.equal((await get()).retry, true)
  for (const state of ['disabled', 'stopped', 'paused']) {
    statuses.update('a', { state, env: 'product' })
    assert.equal((await get()).reason, state)
    assert.equal((await get()).nextAt, undefined)
  }
  statuses.update('a', { state: 'not_due', env: 'product', nextAttempt: '2026-12-21 01:01:00' }, now + poll)
  assert.equal((await get()).nextAt, undefined)
  statuses.update('a', { state: 'expired', env: 'product' })
  statuses.context('a', context)
  assert.equal((await get()).state, 'expired')
  assert.equal((await get()).tenant, undefined)
  statuses.context('a', { ...context, '登录状态': '未登录', '登录到期时间': '-' })
  assert.equal((await get()).team, undefined)
  statuses.context('a', { ...context, '当前环境': 'dev', '环境名称': '开发环境', '当前业务': '未绑定' })
  assert.equal((await get()).tenant, undefined)
  assert.equal((await get()).state, 'business-required')
  assert.equal((await get()).tone, undefined)
})

const longAddress = 'https://' + 'long-domain-'.repeat(12) + 'example.test:8443/console'
function loginHost(t, connect = async () => true, info = { 当前环境: '未绑定' }, afterLogin, sessionCLI, control) {
  const registry = {}
  const handlers = new Map()
  const agents = [agent('A'), agent('B')]
  let api, archive
  const calls = []
  const stop = registerLogin({
    inject([name], fn) { fn({ [name]: { register(def) { registry[name] = registry[def.name] = def } } }) },
    agents: { list: () => agents },
    on(name, fn) { handlers.set(name, fn); return () => handlers.delete(name) },
    connection: { fetch: { register(route) {
      assert.deepEqual(route.methods, ['POST'])
      assert.equal(route.path, '/api/wiserec-cli/login')
      api = route.fetch
      return () => { api = null }
    } } },
  }, config, { has: () => false, subscribe(fn) { archive = fn; return () => {} } },
  async (_, id, env, signal) => {
    calls.push([id, env])
    if (env) return connect(signal)
    return ['默认可见', '未授权', '授权状态未知', '登录使用中', '登录已过期', '已授权', '已授权'].map((状态, i) => ({
      当前在用环境: i === 3 ? '*' : '',
      状态, 环境标识: ['default', 'hidden', 'unknown', 'sit', 'wl', 'mirror', '--help'][i],
      环境名: ['默认', '未授权', '未知', 'SIT', '乌兰镜像环境', '镜像环境', '非法'][i],
      管理台类型: '搜推广工程平台', 管理台地址: longAddress, username: 'private',
    }))
  }, async () => ({ ...info }), afterLogin, sessionCLI, control)
  t.after(stop)
  const token = randomUUID()
  function post(action, data = {}) {
    return api(new Request('https://test.invalid/api/wiserec-cli/login', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sessionId: 'A', token, action, ...data }),
    }))
  }
  assert.equal(handlers.has('agent/pre-step'), false)
  assert.equal(registry.commands.name, 'ml-login')
  assert.equal(registry.commands.input.hint, '\u200b')
  assert.equal(registry.tools.name, 'wiserec_login')
  const controller = new AbortController()
  const exec = { agent: agents[0], signal: controller.signal }
  return { post, calls, archive, agents, handlers, controller,
    command: rawInput => registry.commands.handler({ ...exec, rawInput }),
    invoke: (name, args, agent = agents[0]) => registry['wiserec_' + name].execute(args, { ...exec, agent }),
    tool: args => registry.tools.execute(args, exec) }
}

test('login groups consoles before comparing environment IDs lexicographically', () => {
  const row = (id, platform) => ({
    环境标识: id, 环境名: '测试', 管理台类型: platform, 管理台地址: longAddress, 状态: '已授权',
  })
  const rows = [
    row('beta', 'WiseMLOps平台'), row('env2', '搜推广工程平台'), row('alpha', 'WiseMLOps平台'),
    row('env10', '搜推广工程平台'), row('env', '搜推广工程平台'),
  ]
  const choices = environmentChoices(rows, { env: 'warning', beta: 'success' })
  assert.deepEqual(choices.map(c => c.id), ['env', 'env10', 'env2', 'alpha', 'beta'])
  assert.equal(choices[0].tone, 'warning')
  assert.equal(choices[1].tone, undefined)
  assert.equal(choices[4].tone, 'success')
})

test('login identifies current session environment across signed-in, no-tenant, and expired states', () => {
  const row = (id, marker, status) => ({
    当前在用环境: marker, 环境标识: id, 环境名: '测试',
    管理台类型: '搜推广工程平台', 管理台地址: longAddress, 状态: status,
  })
  const active = [row('other', '', '登录使用中'), row('sit', '*', '登录使用中'), row('wl', '', '已授权')]
  assert.equal(currentEnvironment(active, environmentChoices(active)), 'sit')
  const noTenant = [row('other', '', '登录使用中'), row('sit', '*', '已授权')]
  assert.equal(currentEnvironment(noTenant, environmentChoices(noTenant)), 'sit')
  const expired = [row('other', '', '登录使用中'), row('sit', '*', '登录已过期')]
  assert.equal(currentEnvironment(expired, environmentChoices(expired)), 'sit')
  const denied = [row('other', '', '登录使用中'), row('sit', '*', '未授权')]
  assert.equal(currentEnvironment(denied, environmentChoices(denied)), undefined)
  const unbound = [row('other', '', '登录使用中'), row('wl', '', '已授权')]
  assert.equal(currentEnvironment(unbound, environmentChoices(unbound)), undefined)
})

test('login handoff waits for the same session, keeps ID order for partial matches, and enforces a single authorized selection', async t => {
  const { tool, post, calls, agents } = loginHost(t)
  agents[0].status = 'running'
  const watch = post('watch')
  await setImmediate()
  const pending = tool({ environment: '镜像' })
  const { prompt } = await (await watch).json()
  assert.ok(prompt)
  assert.equal((await post('list', { prompt, sessionId: 'B' })).status, 409)
  assert.equal((await post('list', { prompt: randomUUID() })).status, 409)
  const { choices, current } = await (await post('list', { prompt })).json()
  assert.equal(current, undefined)
  assert.match(await tool({}), /会话正在/)
  assert.deepEqual(choices.map(c => c.id), ['mirror', 'wl'])
  assert.deepEqual(choices[0], { id: 'mirror', name: '镜像环境', platform: '搜推广工程平台', address: longAddress })
  assert.deepEqual(calls, [['A', undefined]])
  for (const environment of ['hidden', 'unknown', 'default', '--help', '镜像环境', 'sit']) {
    assert.equal((await post('connect', { environment })).status, 403)
  }
  assert.equal((await post('connect', { environment: 'wl', token: randomUUID() })).status, 409)
  assert.equal((await post('connect', { environment: 'wl', sessionId: 'B' })).status, 409)
  assert.equal((await post('connect', { environment: 'wl' })).status, 200)
  assert.equal((await post('connect', { environment: 'wl' })).status, 403)
  assert.deepEqual(await (await post('result')).json(), { result: 'success' })
  assert.equal(await pending, '已登录环境 wl')
  assert.deepEqual(calls, [['A', undefined], ['A', 'wl']])
})

test('slash login refreshes the title before returning, even without a popup result poll', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'wiserec-login-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const info = { '会话 ID': 'A', 当前环境: '未绑定', 当前租户: '', 登录状态: '未登录' }
  const { agents, command, post } = loginHost(t, async () => {
    Object.assign(info, { 当前环境: 'sit', 当前租户: '搜索', 登录状态: '有效' })
  }, info, (...args) => stop.afterLogin(...args))
  const { ctx } = host([agents[0]])
  let title, reads = 0
  ctx.sessionTitle = {
    get: () => title,
    rename: (_, text) => (title = { title: text, eventSeq: 1, updatedAt: 1, source: { kind: 'user' } }),
  }
  const stop = startSessionTitles(ctx, config, dir, async () => { reads++; return { ...info } })
  t.after(stop)
  const pending = command('sit')
  const { prompt } = await (await post('watch')).json()
  await post('list', { prompt })
  await post('connect', { environment: 'sit' })
  assert.deepEqual(await pending, { kind: 'success', text: '已登录环境 sit' })
  assert.equal(title.title, 'sit环境 · 搜索')
  assert.deepEqual(await (await post('result')).json(), { result: 'success' })
  assert.equal((await post('result')).status, 409)
  const previousReads = reads
  title = { ...title, title: '手动标题', eventSeq: 2 }
  info.当前租户 = '推荐'
  assert.equal((await command('')).kind, 'success')
  assert.equal(title.title, '手动标题')
  assert.equal(reads, previousReads)
})

test('a slow title refresh cannot hold up a confirmed login', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { command } = loginHost(t, undefined, { 当前环境: 'sit', 登录状态: '有效' },
    () => new Promise(() => {}))
  const pending = command('')
  await setImmediate()
  t.mock.timers.tick(1500)
  assert.equal((await pending).kind, 'success')
})

test('title refresh failures do not invalidate a successful login', async t => {
  const { command } = loginHost(t, undefined, { 当前环境: 'sit', 登录状态: '有效' },
    async () => { throw new Error('title unavailable') })
  assert.equal((await command('')).kind, 'success')
})

test('slash command waits for user choice and reports cancellation without retrying', async t => {
  const { command, post, calls } = loginHost(t)
  const pending = command(' sit')
  const { prompt } = await (await post('watch')).json()
  const { choices, current } = await (await post('list', { prompt })).json()
  assert.equal(current, 'sit')
  assert.deepEqual(choices.map(c => c.id), ['mirror', 'sit', 'wl'])
  await post('cancel')
  assert.equal((await pending).kind, 'error')
  assert.deepEqual(calls, [['A', undefined]])
})

test('current session reuses valid login, reconnects expired credentials, and rejects extra tool parameters', async t => {
  const info = { 当前环境: 'sit', 登录状态: '有效' }
  const { tool, command, calls } = loginHost(t, undefined, info)
  assert.equal(await tool({}), '已登录环境 sit')
  assert.equal((await command(' sit')).kind, 'success')
  assert.match(await tool({ sessionId: 'B' }), /参数无效/)
  assert.deepEqual(calls, [])
  info.登录状态 = '已过期'
  assert.equal(await tool({ environment: 'sit' }), '已登录环境 sit')
  assert.deepEqual(calls, [['A', 'sit']])
})

test('unavailable or aborted tool cannot leave a claimable prompt', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { tool, post, calls, controller } = loginHost(t)
  const pending = tool({})
  const { prompt } = await (await post('watch')).json()
  t.mock.timers.tick(16000)
  assert.match(await pending, /未连接到登录窗口/)
  assert.equal((await post('list', { prompt })).status, 409)
  const next = tool({})
  controller.abort()
  assert.match(await next, /取消/)
  assert.deepEqual(calls, [])
})

test('button login allows viewing list while running, blocks connect until idle, and aborts on cancellation, archive or disposal', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const signals = []
  const { post, agents, archive, handlers } = loginHost(t, signal => new Promise(resolve => {
    signals.push(signal)
    signal.addEventListener('abort', resolve, { once: true })
  }))
  agents[0].status = 'running'
  const runningList = await post('list')
  assert.equal(runningList.status, 200)
  assert.equal((await runningList.json()).busy, true)
  const blocked = await post('connect', { environment: 'sit' })
  assert.equal(blocked.status, 409)
  assert.deepEqual(await blocked.json(), { busy: true })
  assert.deepEqual(await (await post('result')).json(), { busy: true })
  agents[0].status = 'idle'
  assert.deepEqual(await (await post('result')).json(), { busy: false })
  t.mock.timers.tick(150001)
  assert.equal((await post('connect', { environment: 'sit' })).status, 409)
  for (const end of [() => post('cancel'), () => archive('A', true),
    () => handlers.get('agent/disposed')({ agent: agents[0] })]) {
    const idleList = await post('list')
    assert.equal(idleList.status, 200)
    assert.equal((await idleList.json()).busy, false)
    assert.equal((await post('connect', { environment: 'sit' })).status, 200)
    assert.equal(signals.at(-1).aborted, false)
    await end()
    assert.equal(signals.at(-1).aborted, true)
  }
})

test('login and tenant switch immediately trigger keepalive without waiting for the next poll interval', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'wiserec-trigger-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const agent = { status: 'idle', session: { header: { id: 'session-1', title: '' } } }
  const { ctx, emit } = host([agent])
  let now = 1_000_000
  const ticks = []
  let context = {
    '会话 ID': 'session-1', 当前环境: '未绑定', 登录状态: '未登录',
    当前租户: '', 当前业务: '未绑定', 登录到期时间: '',
  }
  const stopScheduler = startScheduler(ctx, { pollSeconds: 600, idleWindowMinutes: 120 }, async (action, _hostID, id) => {
    if (action === 'tick') ticks.push([id, context.当前环境, context.当前租户])
    return { state: context.当前业务 === '未绑定' ? 'waiting_business' : 'confirmed', env: context.当前环境 }
  }, () => now)
  const stopTitles = startSessionTitles(ctx, { pollSeconds: 600, idleWindowMinutes: 120 }, dir,
    async () => ({ ...context }), () => {}, undefined, undefined, stopScheduler.trigger)
  t.after(async () => { await stopTitles(); await stopScheduler() })
  await setImmediate()
  await setImmediate()
  assert.equal(ticks.length, 1)

  // Login without business selected yet: do not trigger an unnecessary tick.
  context = {
    '会话 ID': 'session-1', 当前环境: 'sit', 登录状态: '有效',
    当前租户: '', 当前业务: '未绑定', 登录到期时间: '2026-12-26 10:00:00',
  }
  await stopTitles.afterLogin(agent, { ...context })
  await setImmediate()
  assert.equal(ticks.length, 1)

  // Selecting a tenant/business triggers keepalive immediately within the 10-minute window.
  now += 5_000
  context = {
    '会话 ID': 'session-1', 当前环境: 'sit', 登录状态: '有效',
    当前租户: '推荐平台', 当前业务: 'biz-1', 登录到期时间: '2026-12-26 10:00:00',
  }
  emit('agent/status', agent, 'idle')
  await delay(20)
  assert.equal(ticks.length, 2)
  assert.deepEqual(ticks[1], ['session-1', 'sit', '推荐平台'])

  // Unchanged context refresh does not trigger another tick.
  now += 5_000
  emit('agent/status', agent, 'idle')
  await delay(20)
  assert.equal(ticks.length, 2)

  // Switching tenant immediately triggers another keepalive tick.
  now += 5_000
  context = {
    '会话 ID': 'session-1', 当前环境: 'sit', 登录状态: '有效',
    当前租户: '搜索平台', 当前业务: 'biz-2', 登录到期时间: '2026-12-26 10:00:00',
  }
  emit('agent/status', agent, 'idle')
  await delay(20)
  assert.equal(ticks.length, 3)
  assert.deepEqual(ticks[2], ['session-1', 'sit', '搜索平台'])

  // Switching to another logged-in environment with bound business triggers immediately via afterLogin.
  now += 5_000
  context = {
    '会话 ID': 'session-1', 当前环境: 'uat', 登录状态: '有效',
    当前租户: '搜索平台', 当前业务: 'biz-2', 登录到期时间: '2026-12-26 12:00:00',
  }
  await stopTitles.afterLogin(agent, { ...context })
  await setImmediate()
  assert.equal(ticks.length, 4)
  assert.deepEqual(ticks[3], ['session-1', 'uat', '搜索平台'])
})

function operationHost(t, respond, info = { 当前环境: 'sit', 登录状态: '有效', 当前业务: 'old' }) {
  const actions = []
  const host = loginHost(t, undefined, info, undefined, async (_, id, signal, action, target) => {
    assert.equal(id, 'A')
    assert.ok(!signal.aborted)
    actions.push(action)
    return respond(action, target)
  })
  async function popup() {
    const { prompt } = await (await host.post('watch')).json()
    assert.ok(prompt)
    return (await host.post('list', { prompt })).json()
  }
  return { ...host, actions, popup, info }
}

const tenantResult = { status: 'switched', department_id: 'dept', tenant_id: 'pps', team_id: '', businessId: 'pps' }
const tenantCandidate = { department_id: 'dept', department_name: '部门', tenant_id: 'pps', tenant_name: '推广' }

test('exact login and switching use authorized IDs, fuzzy environment selection never logs in', async t => {
  const { invoke, tool, popup, calls, actions, post } = operationHost(t, (_, target) =>
    ({ environment: target.environment, loginStatus: '未登录' }))
  assert.equal(await tool({ environment: '镜像环境' }), '已登录环境 mirror')
  assert.match(await invoke('environment', { environment: 'wl' }), /wl.*未登录/)
  const pending = invoke('environment', { environment: '乌兰' })
  const { choices, kind } = await popup()
  assert.equal(kind, 'environment')
  assert.deepEqual(choices.map(r => r.label), ['wl'])
  assert.equal((await post('connect', { environment: 'sit' })).status, 403)
  await post('connect', { environment: choices[0].id })
  assert.match(await pending, /wl/)
  assert.deepEqual(actions, ['environment', 'environment'])
  assert.deepEqual(calls.filter(([, env]) => env), [['A', 'mirror']])
})

test('tenant fast path makes one call, even one partial candidate requires same-session selection', async t => {
  const { invoke, popup, post, actions } = operationHost(t, (action, target) => {
    if (action === 'match' && target.tenant === '推广') return tenantResult
    if (action === 'match') return { error: { code: 'TENANT_CONFIRM_REQUIRED', environment: 'sit', candidates: [tenantCandidate] } }
    assert.equal(target.department, 'dept')
    assert.equal(target.tenant, 'pps')
    return tenantResult
  })
  assert.equal(JSON.parse(await invoke('business', { action: 'tenant', tenant: '推广' })).businessId, 'pps')
  const pending = invoke('business', { action: 'tenant', tenant: '推' })
  const { choices, kind } = await popup()
  assert.equal(kind, 'tenant')
  assert.deepEqual(choices[0].cells, ['pps', '推广', '部门', 'dept'])
  assert.deepEqual(actions, ['match', 'match'])
  const environment = choices[0].id
  assert.equal((await post('connect', { environment, sessionId: 'B' })).status, 409)
  assert.equal((await post('connect', { environment: 'pps' })).status, 403)
  assert.deepEqual(await (await post('connect', { environment })).json(), { selected: true })
  assert.equal((await post('connect', { environment })).status, 409)
  assert.match(await pending, /switched/)
  assert.deepEqual(actions, ['match', 'match', 'select'])
})

test('team choices honor current tenant, availability, cancellation and context changes', async t => {
  const team = { name: '搜索团队', id: 's', status: 'available', businessId: 'biz' }
  const { invoke, popup, info, post, actions } = operationHost(t, action => action === 'catalog'
    ? { selected: tenantResult, items: [{ id: 'dept', tenants: [
      { id: 'pps', teams: [team, { ...team, id: 'disabled', status: 'disabled' }] },
      { id: 'other', teams: [team] },
    ] }] } : { ...tenantResult, team_id: 's', businessId: 'biz' })
  assert.match(await invoke('business', { action: 'team', team: '搜索团队' }), /biz/)
  for (const hint of ['搜索', '无匹配']) {
    const pending = invoke('business', { action: 'team', team: hint })
    const { choices, kind, missed } = await popup()
    assert.equal(kind, 'team')
    assert.equal(Boolean(missed), hint === '无匹配')
    assert.deepEqual(choices.map(r => r.cells[0]), ['s'])
    if (missed) {
      info.当前环境 = 'prod'
      await post('connect', { environment: choices[0].id })
      assert.match(await pending, /已变化/)
    } else {
      await post('cancel')
      assert.match(await pending, /取消/)
    }
  }
  assert.deepEqual(actions, ['catalog', 'select', 'catalog', 'catalog'])
})

test('status strips paths, refresh and guide are scoped, rejected requests never fall back', async t => {
  const { invoke, info, actions } = operationHost(t, action => ({
    ping: { 环境: 'sit', 状态: 'DSH 插件托管', token: 'private' },
    refresh: { status: 'refreshed', environment: 'sit' },
    match: { error: { code: 'PERMISSION_DENIED', message: 'private' } },
    catalog: { items: [{ id: 'dept', tenants: [{ id: 'pps' }] }] },
    select: tenantResult,
  })[action])
  info.状态目录 = 'private'
  const status = await invoke('context', {})
  assert.doesNotMatch(status, /private/)
  assert.equal(JSON.parse(status).自动保活, 'DSH 插件托管')
  for (const args of [{ action: 'tenant', tenant: '--help' }, { action: 'refresh', team: 'x' },
    { action: 'exec' }, { action: 'tenant', sessionId: 'B' }]) assert.match(await invoke('business', args), /参数无效/)
  assert.match(await invoke('business', { action: 'refresh' }), /已刷新/)
  assert.match(await invoke('business', { action: 'tenant', tenant: 'x' }), /PERMISSION_DENIED/)
  info.当前业务 = '未绑定'
  assert.match(await invoke('business', { action: 'guide' }), /switched/)
  assert.deepEqual(actions, ['ping', 'refresh', 'match', 'catalog', 'select'])
})

test('upgrade requires approval, matching local task and verified installed version', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'wr-upgrade-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const id = randomUUID()
  const check = { current_version: '1.1.7', recommended_version: '1.1.8', status: 'available' }
  const task = { ...check, status: 'starting', task_id: id, state_file: join(dir, 'upgrade-' + id + '.json') }
  const host = operationHost(t, action => ({ check, upgrade: task, version: '1.1.8' })[action], { 状态目录: dir })
  assert.match(await host.invoke('upgrade', { action: 'check' }), /有可用更新/)
  const force = host.invoke('upgrade', { action: 'force' })
  assert.equal((await host.popup()).kind, 'upgrade')
  await host.post('cancel')
  assert.match(await force, /取消/)
  const pending = host.invoke('upgrade', { action: 'upgrade' })
  const { choices } = await host.popup()
  assert.deepEqual(host.actions, ['check', 'check', 'check'])
  await writeFile(task.state_file, JSON.stringify({ ...task, status: 'success', actual_version: '1.1.8.0', msi_exit_code: 0 }))
  await host.post('connect', { environment: choices[0].id })
  assert.match(await pending, /升级成功/)
  assert.deepEqual(host.actions.slice(-2), ['upgrade', 'version'])
  const signal = new AbortController().signal
  assert.match(await verifyUpgrade(task, dir, () => '1.1.7', signal), /不一致/)
  await writeFile(task.state_file, JSON.stringify({ ...task, task_id: randomUUID() }))
  assert.match(await verifyUpgrade(task, dir, assert.fail, signal), /未确认/)
})

test('a missing tenant opens catalog choices and duplicate tenants retain department IDs', async t => {
  const items = ['a', 'b'].map(id => ({ id, tenants: [{ id: 'pps', name: '推广' }] }))
  const { invoke, popup, post, actions } = operationHost(t, (action, target) => {
    if (action === 'match') return { error: { code: 'TENANT_NOT_FOUND', environment: 'sit' } }
    if (action === 'catalog') return { items }
    return { ...tenantResult, department_id: target.department }
  })
  const pending = invoke('business', { action: 'tenant', tenant: 'unknown' })
  const { choices, missed } = await popup()
  assert.equal(missed, true)
  assert.deepEqual(choices.map(row => row.cells[3]), ['a', 'b'])
  await post('connect', { environment: choices[1].id })
  assert.equal(JSON.parse(await pending).department_id, 'b')
  assert.deepEqual(actions, ['match', 'catalog', 'select'])
})

const unboundContext = { 当前环境: 'sit', 登录状态: '有效', 当前业务: '未绑定' }
const oneTenant = { items: [{ id: 'dept', tenants: [{ id: 'pps', name: '推广' }] }] }
const manyTenants = { items: [{ id: 'dept', tenants: [{ id: 'pps' }, { id: 'rec', name: '推荐' }] }] }

test('switching environments reports the existing tenant or login requirement without fetching the catalog', async t => {
  for (const [loginStatus, message] of [['有效', /当前租户为 推广/], ['已过期', /请重新登录/], ['未登录', /请登录/]]) {
    const host = operationHost(t, () => ({ environment: 'sit', loginStatus, businessId: 'team-id', tenant: '推广' }))
    const text = await host.invoke('environment', { environment: 'sit' })
    assert.match(text, message)
    if (loginStatus !== '有效') assert.doesNotMatch(text, /推广/)
    assert.deepEqual(host.actions, ['environment'])
  }
})

test('switch and login bind only a unique tenant using its department and refresh the title after selection', async t => {
  for (const entry of ['environment', 'login', 'reuse', 'reconnect']) {
    const info = { ...unboundContext }
    if (entry === 'login') info.当前环境 = '未绑定'
    if (entry === 'reconnect') info.登录状态 = '已过期'
    const actions = []
    const host = loginHost(t, async () => {
      Object.assign(info, unboundContext)
      return { ready: false, businessId: '' }
    }, info, (_, snapshot) => {
      actions.push(snapshot ? 'stale-title' : 'title')
    }, async (_, id, signal, action, target) => {
      assert.equal(id, 'A')
      actions.push(action)
      if (action === 'environment') return { environment: 'sit', loginStatus: '有效', businessId: '未绑定' }
      if (action === 'catalog') return oneTenant
      assert.deepEqual(target, { department: 'dept', tenant: 'pps' })
      return { ...tenantResult, tenant: '推广' }
    })
    const text = entry === 'environment'
      ? await host.invoke('environment', { environment: 'sit' }) : await host.tool({ environment: 'sit' })
    assert.match(text, /sit。已自动绑定唯一可用租户 推广 \(pps\)/)
    assert.deepEqual(actions, [...(entry === 'environment' ? ['environment'] : []), 'catalog', 'select', 'title'])
  }
})

test('button and slash login deliver real tenant examples and reuse guidance for the first status query', async t => {
  for (const entry of ['button', 'slash']) {
    const info = { 当前环境: '未绑定' }
    const actions = []
    const host = loginHost(t, async () => {
      Object.assign(info, unboundContext)
      return { ready: false, username: 'private' }
    }, info, undefined, async (_, id, signal, action) => {
      actions.push(action)
      return action === 'catalog' ? manyTenants : { 环境: 'sit', 状态: '等待有效业务上下文' }
    })
    const pending = entry === 'slash' ? host.command('sit') : undefined
    const request = pending ? await (await host.post('watch')).json() : {}
    await host.post('list', request)
    await host.post('connect', { environment: 'sit' })
    await setImmediate()
    const receipt = await (await host.post('result')).json()
    assert.equal(receipt.result, 'success')
    const text = pending ? (await pending).text : receipt.text
    assert.match(text, /已登录环境 sit.*尚未绑定租户.*推荐.*pps/)
    assert.doesNotMatch(text, /private/)
    assert.match(JSON.parse(await host.invoke('context', {})).租户引导, /推荐.*pps/)
    assert.equal(JSON.parse(await host.invoke('context', {})).租户引导, undefined)
    assert.deepEqual(actions, ['catalog', 'ping', 'ping'])
  }
})

test('empty, ambiguous, changed or unavailable catalogs never trigger a blind selection or retry', async t => {
  for (const [catalog, message] of [
    [{ items: [] }, /请刷新业务目录/],
    [manyTenants, /回复目标租户名称或 ID/],
    [{ items: [...oneTenant.items, { ...oneTenant.items[0], id: 'another' }] }, /尚未绑定租户/],
    [{ error: { code: 'PERMISSION_DENIED' } }, /租户引导未完成.*PERMISSION_DENIED/],
    [oneTenant, /业务已变化/],
    [null, /租户引导未完成/],
  ]) {
    const host = operationHost(t, action => {
      if (action === 'environment') return { environment: 'sit', loginStatus: '有效', businessId: '未绑定' }
      if (!catalog) throw new Error('private')
      return catalog
    }, { ...unboundContext, 当前环境: 'wl' })
    const text = await host.invoke('environment', { environment: 'sit' })
    assert.match(text, /^已切换至环境 sit/)
    assert.match(text, message)
    assert.doesNotMatch(text, /private/)
    assert.deepEqual(host.actions, ['environment', 'catalog'])
  }
})

test('login with existing tenant skips catalog and never exposes account data', async t => {
  const host = loginHost(t, async () => ({ ready: true, tenant: '推广', businessId: 'pps', username: 'private' }),
    undefined, undefined, assert.fail)
  assert.equal(await host.tool({ environment: 'sit' }), '已登录环境 sit，当前租户为 推广。')
})

test('upgrade checks the MSI path case-insensitively and classifies stderr without retaining paths', () => {
  assertMSIPath('C:/Programs/CLI/ml.exe', 'c:/programs/cli/ML.EXE')
  assert.throws(() => assertMSIPath('C:/portable/ml.exe', 'C:/Programs/CLI/ml.exe'), /msi_path/)
  assert.equal(upgradeReason('当前 ml.exe 路径与 MSI 安装记录不一致'), 'msi_path')
  assert.equal(upgradeReason('安装包验证未通过'), 'package')
  assert.equal(upgradeReason('有其他 Go CLI 命令正在运行'), 'busy')
  assert.equal(upgradeReason('C:/secret/state.lock: Access is denied.'), 'permission')
  assert.deepEqual(upgradeFields({ stage: 'execute', reason: 'private', sessionID: 'private', current_version: 'private' }),
    { stage: 'execute' })
})

test('upgrade runner retains a numeric exit code for stderr-only failures', { skip: process.platform === 'win32' }, async t => {
  const dir = await mkdtemp(join(tmpdir(), 'wr-stderr-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const binary = join(dir, 'ml')
  await writeFile(binary, '#!/bin/sh\necho "private Access is denied" >&2\nexit 7\n', { mode: 0o700 })
  await assert.rejects(runSessionCLI(binary, 'A', new AbortController().signal, 'check'),
    err => err.exitCode === 7 && err.message === 'permission')
})

test('upgrade drain waits for background calls, resumes queued work and respects cancellation', async () => {
  const control = createUpgradeControl()
  const signal = new AbortController().signal
  const calls = []
  let finish
  const run = control.wrap(async id => {
    calls.push(id)
    if (id === 'active') await new Promise(resolve => { finish = resolve })
  })
  const first = run('active', signal)
  const wait = control.pause(signal)
  const next = run('next', signal)
  const abort = new AbortController()
  const skipped = run('skipped', abort.signal)
  abort.abort()
  await assert.rejects(skipped, { name: 'AbortError' })
  finish()
  await Promise.all([first, wait])
  assert.deepEqual(calls, ['active'])
  control.resume()
  await next
  assert.deepEqual(calls, ['active', 'next'])
})

test('same-version force uses confirmation, serializes sessions, logs handoff and restores interrupted tasks', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'wr-force-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const marker = join(dir, 'last-upgrade.json')
  const id = randomUUID()
  const check = { current_version: '1.1.8', recommended_version: '1.1.8', status: 'current' }
  const task = { ...check, status: 'starting', task_id: id, state_file: join(dir, 'upgrade-' + id + '.json') }
  const actions = [], logs = []
  const log = (event, data) => logs.push({ event, ...data })
  const create = control => loginHost(t, undefined, { 状态目录: dir }, undefined, async (_, id, signal, action) => {
    actions.push(action)
    if (action === 'check') return check
    assert.ok(control.paused)
    if (action === 'force') return task
    if (action === 'version') return '1.1.8'
    assert.fail(action)
  }, control)
  const control = createUpgradeControl(log, marker)
  const host = create(control)
  assert.match(await host.invoke('upgrade', { action: 'upgrade' }), /无需升级/)
  const pending = host.invoke('upgrade', { action: 'force' })
  const { prompt } = await (await host.post('watch')).json()
  const { choices } = await (await host.post('list', { prompt })).json()
  assert.match(choices[0].cells[1], /强制重新安装 1.1.8/)
  assert.match(await host.invoke('upgrade', { action: 'force' }, host.agents[1]), /已有 CLI 升级任务/)
  await writeFile(task.state_file, JSON.stringify({ ...task, status: 'waiting_install' }))
  await host.post('connect', { environment: choices[0].id })
  await waitForTitle(() => logs.some(row => row.stage === 'waiting_install'))
  assert.equal((await (await host.post('progress')).json()).stage, '等待用户安装')
  assert.equal((await host.post('progress', { sessionId: 'B' })).status, 409)
  assert.equal((await host.post('cancel')).status, 409)
  host.controller.abort()
  await pending
  await setImmediate()
  assert.equal(control.paused, false)
  assert.doesNotMatch(await readFile(marker, 'utf8'), /state_file/)
  await writeFile(task.state_file, JSON.stringify({ ...task, status: 'success', actual_version: '1.1.8', msi_exit_code: 0 }))
  const restored = create(createUpgradeControl(log, marker))
  assert.match(await restored.invoke('upgrade', { action: 'force' }), /重装成功/)
  assert.match(await restored.invoke('upgrade', { action: 'status' }), /重装成功/)
  assert.deepEqual(actions, ['check', 'check', 'force', 'version', 'version'])
  assert.ok(logs.some(row => row.stage === 'success' && row.task_id === id && row.exit_code === 0))
})

test('upgrade diagnostics persist stage and exit code without arbitrary stderr or credentials', async t => {
  const dir = await mkdtemp(join(tmpdir(), 'wr-diagnostics-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const log = createKeepaliveLog(loggingContext(Date.now()), { directory: dir, limit: 16384 })
  const control = createUpgradeControl(log.record)
  const host = loginHost(t, undefined, { 状态目录: dir }, undefined, async (_, id, signal, action) => {
    if (action === 'check') return { current_version: '1.1.8', recommended_version: '1.1.8', status: 'current' }
    throw Object.assign(new Error('msi_path'), { exitCode: 1, stderr: 'private' })
  }, control)
  const pending = host.invoke('upgrade', { action: 'force' })
  const { prompt } = await (await host.post('watch')).json()
  const { choices } = await (await host.post('list', { prompt })).json()
  await host.post('connect', { environment: choices[0].id })
  assert.match(await pending, /启动升级命令失败.*MSI 安装路径不一致.*退出码 1/)
  assert.equal(control.paused, false)
  log.record('cli_upgrade', { stage: 'private', sessionID: 'private', message: 'private', reason: 'private' })
  await log.close()
  const raw = await readFile(join(dir, 'keepalive-' + process.pid + '.jsonl'), 'utf8')
  assert.doesNotMatch(raw, /private/)
  const error = raw.trim().split('\n').map(JSON.parse).find(row => row.reason === 'msi_path')
  assert.equal(error.stage, 'execute')
  assert.equal(error.exit_code, 1)
  assert.equal(error.action, 'force')
  assert.ok(error.request_id)
})

test('upgrade stops before execution if the confirmed CLI changes and never retries a failed installer', async t => {
  const info = { 'CLI 版本': '1.1.8' }
  const host = operationHost(t, () => ({ current_version: '1.1.8', recommended_version: '1.1.8', status: 'current' }), info)
  const pending = host.invoke('upgrade', { action: 'force' })
  const { choices } = await host.popup()
  info['CLI 版本'] = '1.1.9'
  await host.post('connect', { environment: choices[0].id })
  assert.match(await pending, /确认后复核会话失败/)
  assert.deepEqual(host.actions, ['check'])
  const dir = await mkdtemp(join(tmpdir(), 'wr-installer-'))
  t.after(() => rm(dir, { recursive: true, force: true }))
  const id = randomUUID()
  const task = { current_version: '1.1.8', recommended_version: '1.1.8', task_id: id,
    state_file: join(dir, 'upgrade-' + id + '.json') }
  await writeFile(task.state_file, JSON.stringify({ ...task, status: 'failed', message: '有其他 Go CLI 命令正在运行。private' }))
  const message = await verifyUpgrade(task, dir, assert.fail, new AbortController().signal)
  assert.match(message, /其他 CLI 进程/)
  assert.doesNotMatch(message, /private/)
})

test('Message dock keeps text, clears selection on tab change and suppresses stale results', async t => {
  const item = {
    sessionId: 'active', confirmationId: 'request', nonce: 'secret', expiresAt: Date.now() + 30000,
    query: { protocol: 'dsh-message-v1', mode: 'pick', keyword: '张三', kind: 'person', revision: 0,
      text: '一\n二\n三\n四\n五', rows: [{ choiceId: 'a', cells: ['张三', '0001', '研发'] }] },
  }
  const sent = []
  let module, Dock, cursor, rendering = false
  const hooks = []
  runInNewContext(await readFile(new URL('../client.js', import.meta.url), 'utf8'), {
    window: { __ModuleLoader__: { load(definition) { module = definition } } },
    AbortController, AbortSignal, setTimeout, clearTimeout,
    async fetch(path, options) {
      if (path.endsWith('/message')) sent.push(JSON.parse(options.body))
      return Response.json(path.endsWith('/confirmations') ? [{ sessionId: 'active', risk: 'unknown' }] : {})
    },
  })
  const react = {
    Fragment: 'fragment', createElement: (tag, props, ...children) => ({ tag, props, children }),
    useSyncExternalStore: (_, snapshot) => snapshot(), useEffect(fn) { if (rendering) fn() },
    useState(initial) {
      if (!rendering) return [item, () => {}]
      const i = cursor++
      if (!(i in hooks)) hooks[i] = initial
      return [hooks[i], v => { hooks[i] = v }]
    },
    useRef(current) { return hooks[cursor++] ??= { current } },
  }
  module.factory(id => id === 'react' ? react : { Tag: 'tag' }).apply({
    on() {}, effect(fn) { const stop = fn(); if (stop) t.after(stop) },
    locale: { register() {} }, slots: { inject: (_, fn) => fn(), register({ id }, view) {
      if (id === 'wiserec.confirm') Dock = view
    } },
  })
  await setImmediate()
  const card = Dock({ sessionId: 'active' })
  const picker = card.tag(card.props)
  rendering = true
  const nodes = n => n?.tag ? [n, ...n.children.flatMap(nodes)] : []
  const render = () => { cursor = 0; return nodes(picker.tag(picker.props)) }
  const button = label => render().find(n => n.tag === 'button' && n.children[0] === label).props
  const search = () => render().find(n => n.props?.type === 'search').props
  assert.equal(button('确认选择').disabled, true)
  render().find(n => n.props?.type === 'radio').props.onChange()
  assert.equal(button('确认选择').disabled, false)
  button('群组').onClick()
  assert.equal(button('确认选择').disabled, true)
  assert.equal(render().some(n => n.props?.className === 'recipient'), false)
  assert.equal(search().value, '')
  search().onChange({ target: { value: '项目组' } })
  render().find(n => n.tag === 'form').props.onSubmit({ preventDefault() {}, stopPropagation() {} })
  assert.equal(sent[0].kind, 'group')
  assert.equal(sent[0].action, 'search')
  assert.equal(sent[0].keyword, '项目组')
  assert.equal(sent[0].text, undefined)
  search().onChange({ target: { value: '另一组' } })
  Object.assign(item.query, { revision: 1, kind: 'group', rows: [{ choiceId: 'b', cells: ['123', '项目组', '0002'] }] })
  render()
  assert.equal(render().some(n => n.props?.type === 'radio'), false)
  assert.equal(render().find(n => n.tag.name === 'Preview').props.text, item.query.text)
  button('取消').onClick()
  assert.deepEqual(sent.map(v => v.action), ['search', 'cancel'])

  hooks.length = 0
  Object.assign(item.query, { mode: 'compose', tool: 'Demo', error: '验证失败', rows: [], revision: 2 })
  assert.equal(button('确认发送').disabled, true)
  assert.equal(button('重新搜索').disabled, false)
  Object.assign(item.query, { error: '', revision: 3, rows: [{ choiceId: 'opaque', cells: ['012', '项目组', '0002'] }] })
  render().find(n => n.props?.type === 'radio').props.onChange()
  assert.equal(button('确认发送').disabled, false)
  const summary = render().find(n => n.props?.className === 'recipient')
  assert.equal(summary.children[1].children[0], '项目组')
  assert.equal(summary.children[2], '012')
  assert.equal(render().find(n => n.props?.className === 'brand').children[0], 'Demo')
  render().find(n => n.tag === 'select').props.onChange({ target: { value: 'one' } })
  assert.equal(button('确认发送').disabled, true)
  render().find(n => n.tag === 'select').props.onChange({ target: { value: 'all' } })
  const confirm = button('确认发送')
  confirm.onClick()
  confirm.onClick()
  assert.equal(sent.length, 3)
  assert.equal(sent[2].action, 'confirm')
  assert.equal(sent[2].all, true)
  assert.equal(sent[2].choiceId, 'opaque')
  assert.equal(sent[2].text, undefined)

  for (const attachmentType of ['image', 'file']) {
    hooks.length = 0
    Object.assign(item.query, { text: '', attachmentType, attachmentName: '测试 文件.abc' })
    render().find(n => n.props?.type === 'radio').props.onChange()
    const card = render()
    assert.equal(card.some(n => n.tag.name === 'Preview' || ['a','img','select'].includes(n.tag)), false)
    const filename = card.find(n => n.children.includes('测试 文件.abc'))
    assert.equal(filename.tag, 'span')
    assert.equal(filename.props.title, undefined)
    assert.equal(filename.props.onClick, undefined)
    assert.equal(button('确认发送').disabled, false)
  }

  hooks.length = 0
  const saved = {
    person: [{ cells: ['张三', '001', '研发'], choiceId: 'p', remark: '小张' }],
    group: [{ cells: ['123', '原名', 'A'], choiceId: 'g', remark: '研发群' },
      { cells: ['124', '前端研发群', 'B'], choiceId: 'g2', remark: '' }],
  }
  Object.assign(item.query, { saved, keyword: '研发群', initialChoice: '', rows: [] })
  const action = title => render().find(n => n.props?.title === title).props
  assert.equal(render()[0].props.style.paddingInline, 'var(--dsh-composer-side-clearance, 0px)')
  assert.ok(render().find(n => n.tag === 'style').children[0].includes('var(--dsh-composer-card-max-width, 100%)'))
  assert.equal(render().filter(n => n.props?.type === 'radio').length, 2)
  assert.equal(button('确认发送').disabled, true)
  search().onChange({ target: { value: '123' } })
  assert.equal(button('确认发送').disabled, false)
  assert.equal(render().find(n => n.props?.className === 'recipient').children[1].children[0], '研发群')
  button('联系人').onClick()
  assert.equal(button('确认发送').disabled, true)
  search().onChange({ target: { value: '小张' } })
  assert.equal(button('确认发送').disabled, false)
  assert.equal(sent.length, 3)
  action('从常用列表移除').onClick()
  assert.equal(button('确认发送').disabled, true)
  action('取消编辑').onClick()
  assert.equal(sent.length, 3)
  action('编辑备注').onClick()
  const editor = () => render().find(n => n.props?.['aria-label'] === '本地备注').props
  editor().onChange({ target: { value: '新备注' } })
  editor().onKeyDown({ key: 'Enter', nativeEvent: { isComposing: true } })
  assert.equal(sent.length, 3)
  editor().onKeyDown({ key: 'Enter', nativeEvent: {}, preventDefault() {} })
  assert.equal(sent[3].action, 'rename')
  assert.equal(sent[3].choiceId, 'p')
  assert.equal(sent[3].remark, '新备注')
  assert.equal(sent[3].kind, 'person')
  assert.equal(sent[3].text, undefined)

  hooks.length = 0
  saved.person = Array.from({ length: 100 }, (_, i) => ({
    choiceId: 'c' + i, cells: ['同名', String(i), '研发'], remark: '成员' + i,
  }))
  Object.assign(item.query, { keyword: '', kind: 'person', checkingAttachment: true })
  const radios = () => render().filter(n => n.props?.type === 'radio')
  assert.equal(radios().length, 10)
  search().onChange({ target: { value: '同名' } })
  assert.equal(radios().length, 100)
  search().onChange({ target: { value: '成员99' } })
  assert.equal(radios().length, 1)
  assert.equal(radios()[0].props.checked, true)
  assert.equal(button('确认发送').disabled, true)
  item.query.checkingAttachment = false
  assert.equal(button('确认发送').disabled, false)
  search().onChange({ target: { value: ' ' } })
  assert.equal(radios().length, 10)
})

test('message dock polls idle sessions slowly and discovers active cards within 200ms', async t => {
  t.mock.timers.enable({ apis: ['Date', 'setTimeout'] })
  const source = await readFile(new URL('../client.js', import.meta.url), 'utf8')
  let Dock, running = false, polls = 0, details = 0
  const effects = []
  const effect = fn => effects.push(fn())
  const register = runInNewContext(source.slice(source.indexOf("const base = '/api/wiserec-cli/confirmations'"),
    source.indexOf('const loginPath')) + '\nregisterConfirmation', {
    AbortController, AbortSignal, Date, clearTimeout, setTimeout,
    useEffect: effect, useRef: current => ({ current }), useState: value => [value, () => {}],
    h: (tag, props) => ({ tag, props }), useSyncExternalStore: (_, read) => read(),
    async fetch(url) {
      if (url.endsWith('/confirmations')) {
        polls++
        return Response.json(running ? [{ sessionId:'test', risk:'unknown' }] : [])
      }
      details++
      return Response.json({ sessionId:'test', query:{ busy:details === 1 } })
    },
  })
  register({
    effect,
    slots: { inject: (_, fn) => fn(), register: (_, view) => { Dock = view } },
    sessions: { binding: () => ({ session: { getSnapshot: () => ({ running }) } }) },
  })
  t.after(() => effects.forEach(stop => stop?.()))
  const advance = async ms => { t.mock.timers.tick(ms); await setImmediate() }
  assert.equal(Dock({ sessionId:'test' }), null)
  await setImmediate()
  for (let i = 0; i < 7; i++) await advance(200)
  assert.equal(polls, 1)
  await advance(100)
  assert.equal(polls, 2)
  running = true
  await advance(200)
  const card = Dock({ sessionId:'test' })
  card.tag(card.props)
  await setImmediate()
  assert.equal(details, 1)
  await advance(100)
  assert.equal(details, 2)
  await advance(900)
  assert.equal(details, 2)
  await advance(100)
  assert.equal(details, 3)
})
