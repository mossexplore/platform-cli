import { randomUUID } from 'node:crypto'
import { readCLIContext, runLoginCLI, runSessionCLI, verifyMSIPath } from './runner.js'
import { createUpgradeControl } from './upgrade.js'
import { environmentResult, matchEnvironments, operation, sessionTools } from './operations.js'

const visible = new Set(['已授权', '登录使用中', '登录已过期'])
const clean = value => typeof value === 'string' && value.trim() && !/[\p{Cc}\p{Cf}]/u.test(value)
const reply = (body, status = 200) => Response.json(body, { status, headers: { 'Cache-Control': 'no-store' } })

function platformOrder(platform) {
  if (platform === '搜推广工程平台') return 0
  if (platform === 'WiseMLOps平台') return 2
  return 1
}

export function environmentChoices(items, colors = {}) {
  const choices = []
  for (const item of items) {
    if (!visible.has(item?.状态)) continue
    const { 环境标识: id, 环境名: name, 管理台类型: platform, 管理台地址: address } = item
    if (![id, name, platform, address].every(clean) || id.trim() !== id || id.startsWith('-')) continue
    const choice = { id, name, platform, address }
    if (Object.hasOwn(colors, id)) choice.tone = colors[id]
    choices.push(choice)
  }
  return choices.sort((a, b) => {
    const group = platformOrder(a.platform) - platformOrder(b.platform)
    if (group) return group
    return a.id < b.id ? -1 : a.id > b.id ? 1 : 0
  })
}

export function currentEnvironment(items, choices) {
  const allowed = new Set(choices.map(row => row.id))
  const match = items.find(item => item?.['当前在用环境'] === '*' && allowed.has(item?.环境标识))
  return match?.环境标识
}

const failed = '登录未完成，请核对当前环境和登录状态，不要自动重试。'
const cancelled = '登录已取消，不要自动重试。'
const incomplete = '操作结果未确认，请检查当前状态，不要自动重试。'
const busy = '会话正在处理其他操作，请稍后再试。'
const unavailable = '未连接到登录窗口，请打开对应的 DSH 会话并检查插件。'
const empty = '未查到已确认授权的环境。首次登录请先在终端使用 ml env connect 环境标识。'

export function registerLogin(ctx, config, archives, run = runLoginCLI, context = readCLIContext, afterLogin, sessionCLI = runSessionCLI, control = createUpgradeControl()) {
  const watches = new Map()
  const jobs = new Map()
  const receipts = new Map()
  // Blank conversations submit a single status query after a button or slash login.
  const recentGuidance = new WeakMap()
  function clearReceipt(id) {
    clearTimeout(receipts.get(id)?.timer)
    receipts.delete(id)
  }
  const agentFor = id => Array.from(ctx.agents.list()).find(a => a.session?.header?.id === id)
  const mayRun = job => job.agent.status !== 'running' || job.source === 'tool'

  function finish(job, text, ok = false) {
    if (jobs.get(job.id) !== job) return
    jobs.delete(job.id)
    // Only the popup needs a receipt. Command completion never depends on its next poll.
    if (job.token && job.environment && (ok || text === failed)) {
      const timer = setTimeout(() => clearReceipt(job.id), 30000)
      receipts.set(job.id, {
        timer, token: job.token, result: ok ? 'success' : 'failed',
        text: job.source === 'button' && ok ? text : undefined,
      })
    }
    clearTimeout(job.timer)
    job.signal?.removeEventListener('abort', job.cancel)
    job.controller.abort()
    job.resolve({ kind: ok ? 'success' : 'error', text })
  }
  function deadline(job, ms, message) {
    clearTimeout(job.timer)
    job.timer = setTimeout(() => finish(job, message), ms)
  }
  function dispose(id) {
    clearReceipt(id)
    watches.get(id)?.(null)
    jobs.get(id)?.cancel()
  }
  function start(agent, source, signal) {
    const id = agent?.session?.header?.id
    if (control.paused || !id || agentFor(id) !== agent || agent.session.header.origin === 'subagent' ||
        archives.has(id) || signal?.aborted || jobs.has(id) ||
        (source === 'command' && agent.status === 'running')) return
    clearReceipt(id)
    const recent = recentGuidance.get(agent)
    recentGuidance.delete(agent)
    const job = { id, agent, recent, source, signal, controller: new AbortController(), prompt: randomUUID() }
    job.done = new Promise(resolve => { job.resolve = resolve })
    job.cancel = () => finish(job, job.picker ? '操作已取消，不要自动重试。' : job.operation ? incomplete : cancelled)
    jobs.set(id, job)
    signal?.addEventListener('abort', job.cancel, { once: true })
    deadline(job, 15000, unavailable)
    return job
  }

  function sessionIO(job) {
    const signal = job.controller.signal
    function guard() {
      signal.throwIfAborted()
      if (agentFor(job.id) !== job.agent || archives.has(job.id) || !mayRun(job)) throw new Error('session_changed')
    }
    return {
      signal, guard,
      context() {
        guard()
        return context(job.id, config.mlPath, signal, job.upgrading)
      },
      call(action, target) {
        guard()
        return sessionCLI(config.mlPath, job.id, signal, action, target)
      },
    }
  }

  function loggedIn(job, environment, result, snapshot) {
    void completeLogin(job, environment, result, snapshot).catch(() => finish(job, failed))
  }

  async function completeLogin(job, environment, result, snapshot) {
    if (jobs.get(job.id) !== job) return
    if (job.agent.session?.header?.id !== job.id) return job.cancel()
    clearTimeout(job.timer)
    job.timer = setTimeout(() => finish(job, '已登录环境 ' + environment +
      '。租户引导未完成，请核对当前业务，不要自动重试。', true), 135000)
    const outcome = await environmentResult('已登录环境 ', {
      environment, loginStatus: '有效', businessId: result?.businessId, tenant: result?.tenant, ready: result?.ready,
    }, sessionIO(job))
    if (jobs.get(job.id) !== job) return
    if (outcome.guidance && !outcome.bound && job.source !== 'tool') {
      recentGuidance.set(job.agent, { environment, guidance: outcome.guidance, expires: Date.now() + 60000 })
    }
    const complete = () => finish(job, outcome.text, true)
    clearTimeout(job.timer)
    job.timer = setTimeout(complete, 1500)
    // A unique tenant may have been selected since the login snapshot.
    try { await afterLogin?.(job.agent, outcome.bound ? undefined : snapshot) } catch { /* periodic refresh remains active */ }
    complete()
  }

  function sameContext(before, after) {
    return ['当前环境', '当前业务', '当前租户', '当前团队', '登录状态', '登录到期时间'].every(k => before[k] === after[k])
  }

  async function invokeOperation(name, args, { agent, signal }) {
    const upgrading = name === 'wiserec_upgrade'
    if (control.paused || (upgrading && [...jobs.values()].some(other => other.upgrading))) {
      return '已有 CLI 升级任务，请等待完成，不要重复启动。'
    }
    const job = start(agent, 'tool', signal)
    if (!job) return busy
    const abort = job.controller.signal
    job.operation = true
    job.upgrading = upgrading
    const io = sessionIO(job)
    async function pick(kind, rows, missed, before, approved) {
      io.guard()
      job.waiting = true
      job.picker = { kind, rows, missed }
      deadline(job, 15000, '未连接到选择窗口，请打开对应的 DSH 会话。')
      const choice = await new Promise((resolve, reject) => {
        job.picker.resolve = resolve
        abort.addEventListener('abort', () => reject(abort.reason), { once: true })
        watches.get(job.id)?.(job.prompt)
      })
      approved?.()
      deadline(job, 660000, upgrading ? '升级等待超时，请查询原任务状态，不要重复启动。' : incomplete)
      const current = await io.context()
      if (upgrading && (!sameContext(before, current) || before['CLI 路径'] !== current['CLI 路径'] ||
          before['CLI 版本'] !== current['CLI 版本'] || before.状态目录 !== current.状态目录)) throw new Error('session_changed')
      if (!sameContext(before, current)) {
        finish(job, '会话环境或业务已变化，本次操作已停止。')
        abort.throwIfAborted()
      }
      return choice
    }
    deadline(job, 660000, incomplete)
    operation(name, args, {
      ...io, pick, recent: job.recent,
      control,
      progress: stage => { job.stage = stage },
      canPause: () => jobs.size === 1,
      preflight: sessionCLI === runSessionCLI ? before => verifyMSIPath(before['CLI 路径'], abort) : undefined,
      environments: async () => environmentChoices(await run(config.mlPath, job.id, undefined, abort), config.environmentColors),
    }).then(result => {
      if (jobs.get(job.id) !== job) return
      if (result.changed) void Promise.resolve().then(() => afterLogin?.(agent)).catch(() => {})
      finish(job, result.text ?? result, true)
    }).catch(error => finish(job, error.message === 'missing_cli' ? '未找到 WiseRec CLI，请检查安装路径。' : incomplete))
    return (await job.done).text
  }

  // Command and tool calls wait for the real result, including cancellation.
  async function invoke(source, { agent, signal }, input) {
    if (typeof input !== 'string' || input.trim().startsWith('-') || input.length > 256 || (input && !clean(input))) {
      return { kind: 'error', text: '只接受一个环境标识或名称。' }
    }
    const hint = input.trim()
    const job = start(agent, source, signal)
    if (!job) return { kind: 'error', text: busy }
    try {
      const info = await context(job.id, config.mlPath, job.controller.signal)
      if (jobs.get(job.id) !== job) return job.done
      const current = info['当前环境']
      if (current && current !== '未绑定' && (!hint || hint === current)) {
        if (info['登录状态'] === '有效') {
          loggedIn(job, current, { businessId: info.当前业务, tenant: info.当前租户 }, info)
        } else {
          if (!mayRun(job) || current.startsWith('-')) throw new Error('busy')
          deadline(job, 610000, failed)
          const result = await run(config.mlPath, job.id, current, job.controller.signal)
          loggedIn(job, current, result)
        }
      } else {
        if (source === 'tool' && hint) {
          deadline(job, 45000, failed)
          const items = await run(config.mlPath, job.id, undefined, job.controller.signal)
          if (jobs.get(job.id) !== job) return job.done
          const choices = environmentChoices(items, config.environmentColors)
          const match = matchEnvironments(choices, hint)
          if (match.unique) {
            const target = match.rows[0].id
            deadline(job, 610000, failed)
            const result = await run(config.mlPath, job.id, target, job.controller.signal)
            loggedIn(job, target, result)
            return job.done
          }
          job.list = { items, choices: match.rows, missed: match.missed }
        }
        job.before = info
        job.waiting = true
        deadline(job, 15000, unavailable)
        watches.get(job.id)?.(job.prompt)
      }
    } catch { finish(job, failed) }
    return job.done
  }

  // Use the public ToolDefinition JSON schema contract without bundling a second host SDK.
  const tool = {
    name: 'wiserec_login', host: 'independent', timeoutMs: 900000,
    description: '仅在用户明确要求登录 WiseRec 或 WiseMLOps 时调用。唯一精确匹配直接登录，模糊时等待用户选择。失败或取消后停止。',
    parameters: { type: 'object', additionalProperties: false, properties: {
      environment: { type: 'string', description: '用户给出的环境标识或名称，登录当前环境时省略' },
    } },
    output: { schema: { type: 'string' }, render: (_, text) => [{ type: 'text', text }] },
    async execute(args, exec) {
      if (!args || typeof args !== 'object' || Array.isArray(args) ||
          Object.keys(args).some(k => k !== 'environment')) return '参数无效，请仅提供环境标识或名称。'
      const result = await invoke('tool', exec, args.environment === undefined ? '' : args.environment)
      return result.text
    },
  }
  const command = {
    name: 'ml-login', description: '登录 WiseRec 或 WiseMLOps 环境', recordInput: false,
    // DSH rc4 requires a nonempty hint to route /ml-login sit as a command.
    input: { hint: '\u200b' }, // Zero-width space keeps the placeholder visually empty.
    handler: invocation => invoke('command', invocation, invocation.rawInput.trim()),
  }

  function watch(id, signal) {
    const job = jobs.get(id)
    if (job?.waiting || signal.aborted) return reply({ prompt: job?.waiting ? job.prompt : null })
    watches.get(id)?.(null)
    return new Promise(resolve => {
      const abort = () => resolveWatch(null)
      const timer = setTimeout(abort, 12000)
      function resolveWatch(prompt) {
        clearTimeout(timer)
        signal.removeEventListener('abort', abort)
        watches.delete(id)
        resolve(reply({ prompt }))
      }
      watches.set(id, resolveWatch)
      signal.addEventListener('abort', abort, { once: true })
    })
  }

  async function handle(req) {
    if (req.headers.get('content-type') !== 'application/json') return reply(null, 415)
    const text = await req.text()
    if (text.length > 2048) return reply(null, 413)
    let body
    try { body = JSON.parse(text) } catch { return reply(null, 400) }
    const { action, sessionId: id, token, prompt, environment } = body ?? {}
    if (!clean(id) || id.length > 256 || archives.has(id)) return reply(null, 403)
    const agent = agentFor(id)
    if (!agent) return reply(null, 409)
    if (action === 'watch') return watch(id, req.signal)
    if (typeof token !== 'string' || !/^[a-f0-9-]{36}$/.test(token)) return reply(null, 400)
    const receipt = receipts.get(id)
    if (action === 'connect' && receipt?.token === token) return reply(null, 403)
    if (action === 'result' && receipt?.token === token) {
      clearReceipt(id)
      return reply({ result: receipt.result, text: receipt.text })
    }
    let job = jobs.get(id)
    if (action === 'progress') {
      if (job?.progressToken !== token || job.agent !== agent) return reply(null, 409)
      return reply({ stage: job.stage })
    }
    if (action === 'list') {
      if (prompt) {
        if (!job?.waiting || job.prompt !== prompt || job.agent !== agent) return reply(null, 409)
      } else job = start(agent, 'button')
      if (!job) return reply(null, 409)
      job.waiting = false
      job.token = token
      if (job.picker) {
        // The browser only returns a one-use handle. All CLI arguments stay on the host.
        const { kind, rows, missed } = job.picker
        deadline(job, 150000, '选择已超时，本次操作已停止。')
        job.allowed = new Map()
        const choices = rows.map(({ value, cells }) => {
          const id = randomUUID()
          job.allowed.set(id, value)
          return cells ? { id, cells } : { ...value, id, label: value.id }
        })
        return reply({ kind, choices, missed })
      }
      deadline(job, 150000, cancelled)
      try {
        const items = job.list?.items ?? await run(config.mlPath, id, undefined, job.controller.signal)
        if (jobs.get(id) !== job) return reply(null, 409)
        const choices = job.list?.choices ?? environmentChoices(items, config.environmentColors)
        const current = job.list ? undefined : currentEnvironment(items, choices)
        const unknown = items.some(row => row?.状态 === '授权状态未知')
        const initial = items.some(row => row?.状态 === '默认可见')
        if (!choices.length) finish(job, unknown ? '无法确认授权，请检查权限服务。' : initial ? empty : '暂无已授权环境。')
        else job.allowed = new Set(choices.map(row => row.id))
        return reply({ choices, current, missed: job.list?.missed, busy: !mayRun(job), unknown, initial })
      } catch (error) {
        finish(job, failed)
        return reply({ error: error.message === 'missing_cli' ? 'missing' : 'list' })
      }
    }
    if (!job || job.token !== token || job.agent !== agent) return reply(null, 409)
    if (action === 'cancel') {
      job.cancel()
      return reply({})
    }
    if (action === 'result') return reply({ busy: !mayRun(job) })
    if (action !== 'connect' || !job.allowed?.has(environment)) return reply(null, 403)
    if (!mayRun(job)) return reply({ busy: true }, 409)
    if (job.picker) {
      if (job.upgrading) job.progressToken = token
      const value = job.allowed.get(environment)
      job.allowed = undefined
      job.token = undefined
      job.picker.resolve(value)
      job.picker = undefined
      return reply({ selected: true })
    }
    job.allowed = undefined
    job.environment = environment
    deadline(job, 610000, failed)
    const connect = async () => {
      if (job.before && !sameContext(job.before, await context(id, config.mlPath, job.controller.signal))) {
        throw new Error('context_changed')
      }
      job.controller.signal.throwIfAborted()
      return run(config.mlPath, id, environment, job.controller.signal)
    }
    connect().then(result => loggedIn(job, environment, result)).catch(() => finish(job, failed))
    return reply({})
  }

  const offRoute = ctx.connection.fetch.register({
    path: '/api/wiserec-cli/login', methods: ['POST'], requestBody: 'buffered', fetch: handle,
  })
  ctx.inject(['commands'], scope => { scope.commands.register(command) })
  ctx.inject(['tools'], scope => {
    for (const definition of sessionTools(invokeOperation)) scope.tools.register(definition)
    scope.tools.register(tool)
  })
  const offDispose = ctx.on('agent/disposed', ({ agent }) => dispose(agent.session?.header?.id))
  const offArchive = archives.subscribe((id, hidden) => { if (hidden) dispose(id) })
  return () => {
    offRoute()
    offDispose()
    offArchive()
    for (const id of [...watches.keys(), ...jobs.keys(), ...receipts.keys()]) dispose(id)
  }
}
