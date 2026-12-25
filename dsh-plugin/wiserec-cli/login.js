import { randomUUID } from 'node:crypto'
import { readCLIContext, runLoginCLI } from './runner.js'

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
  const match = items.find(item => item?.['当前在用环境'] === '*' && item?.状态 === '登录使用中' && allowed.has(item?.环境标识))
  return match?.环境标识
}

const failed = '登录未完成，请核对当前环境和登录状态，不要自动重试。'
const cancelled = '登录已取消，不要自动重试。'
const busy = '会话正在处理其他操作，请稍后再试。'
const unavailable = '未连接到登录窗口，请打开对应的 DSH 会话并检查插件。'
const empty = '未查到已确认授权的环境。首次登录请先在终端使用 ml env connect 环境标识。'
const success = environment => '已登录环境 ' + environment

export function registerLogin(ctx, config, archives, run = runLoginCLI, context = readCLIContext, afterLogin) {
  const watches = new Map()
  const jobs = new Map()
  const receipts = new Map()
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
      receipts.set(job.id, { timer, token: job.token, result: ok ? 'success' : 'failed' })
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
    if (!id || agentFor(id) !== agent || agent.session.header.origin === 'subagent' ||
        archives.has(id) || signal?.aborted || jobs.has(id) ||
        (source === 'command' && agent.status === 'running')) return
    clearReceipt(id)
    const job = { id, agent, source, signal, controller: new AbortController(), prompt: randomUUID() }
    job.done = new Promise(resolve => { job.resolve = resolve })
    job.cancel = () => finish(job, cancelled)
    jobs.set(id, job)
    signal?.addEventListener('abort', job.cancel, { once: true })
    deadline(job, 15000, unavailable)
    return job
  }

  async function loggedIn(job, environment, snapshot) {
    if (jobs.get(job.id) !== job) return
    if (job.agent.session?.header?.id !== job.id) return job.cancel()
    // Keep slow background probes from delaying an already confirmed login.
    clearTimeout(job.timer)
    job.timer = setTimeout(() => finish(job, success(environment), true), 1500)
    // A title service failure must never turn a confirmed login into a retry.
    try { await afterLogin?.(job.agent, snapshot) } catch { /* periodic refresh remains active */ }
    if (jobs.get(job.id) !== job) return
    finish(job, success(environment), true)
  }

  // Command and tool calls wait for the real result, including cancellation.
  async function invoke(source, { agent, signal }, input) {
    if (typeof input !== 'string' || input.length > 256 || (input && !clean(input))) {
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
        if (info['登录状态'] !== '有效') {
          if (!mayRun(job) || current.startsWith('-')) throw new Error('busy')
          deadline(job, 390000, failed)
          await run(config.mlPath, job.id, current, job.controller.signal)
        }
        void loggedIn(job, current, info['登录状态'] === '有效' ? info : undefined)
      } else {
        job.waiting = true
        deadline(job, 15000, unavailable)
        watches.get(job.id)?.(job.prompt)
      }
    } catch { finish(job, failed) }
    return job.done
  }

  // Use the public ToolDefinition JSON schema contract without bundling a second host SDK.
  const tool = {
    name: 'wiserec_login', host: 'independent', timeoutMs: 600000,
    description: '仅在用户明确要求登录 WiseRec 或 WiseMLOps 时调用。未绑定或切换环境时等待用户选择。失败或取消后停止。',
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
      return reply({ result: receipt.result })
    }
    let job = jobs.get(id)
    if (action === 'list') {
      if (prompt) {
        if (!job?.waiting || job.prompt !== prompt || job.agent !== agent) return reply(null, 409)
      } else job = start(agent, 'button')
      if (!job) return reply(null, 409)
      job.waiting = false
      job.token = token
      deadline(job, 150000, cancelled)
      try {
        const items = await run(config.mlPath, id, undefined, job.controller.signal)
        if (jobs.get(id) !== job) return reply(null, 409)
        const choices = environmentChoices(items, config.environmentColors)
        const current = currentEnvironment(items, choices)
        const unknown = items.some(row => row?.状态 === '授权状态未知')
        const initial = items.some(row => row?.状态 === '默认可见')
        if (!choices.length) finish(job, unknown ? '无法确认授权，请检查权限服务。' : initial ? empty : '暂无已授权环境。')
        else job.allowed = new Set(choices.map(row => row.id))
        return reply({ choices, current, busy: !mayRun(job), unknown, initial })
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
    job.allowed = undefined
    job.environment = environment
    deadline(job, 390000, failed)
    run(config.mlPath, id, environment, job.controller.signal).then(
      () => loggedIn(job, environment),
      () => finish(job, failed),
    )
    return reply({})
  }

  const offRoute = ctx.connection.fetch.register({
    path: '/api/wiserec-cli/login', methods: ['POST'], requestBody: 'buffered', fetch: handle,
  })
  ctx.inject(['commands'], scope => { scope.commands.register(command) })
  ctx.inject(['tools'], scope => { scope.tools.register(tool) })
  const offDispose = ctx.on('agent/disposed', ({ agent }) => dispose(agent.session?.header?.id))
  const offArchive = archives.subscribe((id, hidden) => { if (hidden) dispose(id) })
  return () => {
    offRoute()
    offDispose()
    offArchive()
    for (const id of [...watches.keys(), ...jobs.keys(), ...receipts.keys()]) dispose(id)
  }
}
