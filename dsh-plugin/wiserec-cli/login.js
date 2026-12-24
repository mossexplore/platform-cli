import { randomUUID } from 'node:crypto'
import { runLoginCLI } from './runner.js'

const visible = new Set(['已授权', '登录使用中', '登录已过期'])
const clean = value => typeof value === 'string' && value.trim() && !/[\p{Cc}\p{Cf}]/u.test(value)
const reply = (body, status = 200) => Response.json(body, { status, headers: { 'Cache-Control': 'no-store' } })

// Only a standalone user request. Never consume steering, tools, images or a batch of messages.
export function loginHint({ step, messages }) {
  if (step !== 1 || messages?.length !== 1) return
  const [message] = messages
  if (message.role !== 'user' || message.source?.kind !== 'user' || message.source.principal ||
      message.content?.length !== 1) return
  const [part] = message.content
  if (part.type !== 'text' || typeof part.text !== 'string') return
  const match = /^(?:请 *)?(?:帮我 *)?(?:重新)?登录(?:一下)?[ \t]*(.{0,80}?)[。！!]?$/u.exec(part.text.trim())
  if (!match) return
  const target = match[1].trim()
  if (!target || target === '环境' || target === '当前环境') return ''
  // Explicit names may themselves contain words such as 日志、查询 or 并发.
  if (target.endsWith('环境')) {
    const name = target.slice(0, -2).trim()
    if (!/^[\p{Script=Han}a-zA-Z0-9_. -]+$/u.test(name)) return
    if (/环境|(?:然后|并|再|后)(?:帮我|请|查询|查看|执行|切换|选择|部署)/u.test(name)) return
    return name
  }
  // With no 环境 suffix, only accept a single CLI identifier, not free-form text.
  if (/^[a-z0-9][a-z0-9_.-]*$/i.test(target) && !/^(wiki|jupyter|studio|github)$/i.test(target)) return target
}

export function environmentChoices(items, hint) {
  const choices = []
  for (const item of items) {
    if (!visible.has(item?.状态)) continue
    const { 环境标识: id, 环境名: name, 管理台类型: platform, 管理台地址: address } = item
    if (![id, name, platform, address].every(clean) || id.trim() !== id || id.startsWith('-')) continue
    choices.push({ id, name, platform, address })
  }
  const key = hint.toLowerCase()
  function rank(row) {
    const names = [row.id.toLowerCase(), row.name.toLowerCase().replace(/环境$/, '')]
    return names.includes(key) ? 0 : names.some(n => n.includes(key)) ? 1 : 2
  }
  return key ? choices.sort((a, b) => rank(a) - rank(b)) : choices
}

export function registerLogin(ctx, config, archives, run = runLoginCLI) {
  const watches = new Map()
  const prompts = new Map()
  const dialogs = new Map()
  const agentFor = id => Array.from(ctx.agents.list()).find(a => a.session?.header?.id === id)
  function clear(id) {
    const dialog = dialogs.get(id)
    if (dialog) {
      clearTimeout(dialog.timer)
      dialog.controller.abort()
      dialogs.delete(id)
    }
  }
  function dispose(id) {
    watches.get(id)?.(null)
    prompts.get(id)?.finish(false)
    clear(id)
  }

  // Wait for a mounted dialog to claim this specific prompt before skipping inference.
  // A missing, disconnected or incompatible client leaves the normal flow intact.
  const offStep = ctx.on('agent/pre-step', async (payload, next) => {
    const id = payload.agent?.session?.header?.id
    const hint = loginHint(payload)
    const { signal } = payload
    if (hint === undefined || !id || signal.aborted || archives.has(id) || prompts.has(id) || dialogs.has(id)) return next()
    const token = randomUUID()
    const claimed = await new Promise(resolve => {
      const abort = () => finish(false)
      const timer = setTimeout(abort, 1800)
      function finish(ok) {
        clearTimeout(timer)
        signal.removeEventListener('abort', abort)
        prompts.delete(id)
        resolve(ok)
      }
      prompts.set(id, { token, hint, finish })
      signal.addEventListener('abort', abort, { once: true })
      watches.get(id)?.(token)
    })
    signal.throwIfAborted()
    return claimed ? { kind: 'enter', messages: [] } : next()
  }, { prepend: true })

  // One outstanding long poll per visible session. No CLI calls while idle.
  function watch(id, signal) {
    const prompt = prompts.get(id)
    if (prompt || signal.aborted) return reply({ prompt: prompt?.token })
    watches.get(id)?.(null)
    return new Promise(resolve => {
      const abort = () => finish(null)
      const timer = setTimeout(abort, 12000)
      function finish(token) {
        clearTimeout(timer)
        signal.removeEventListener('abort', abort)
        watches.delete(id)
        resolve(reply({ prompt: token }))
      }
      watches.set(id, finish)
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
    const current = dialogs.get(id)
    if (action === 'list') {
      const pending = prompts.get(id)
      if (current || (prompt ? prompt !== pending?.token : pending || agent.status === 'running')) return reply(null, 409)
      pending?.finish(true)
      const dialog = { token, controller: new AbortController(), timer: setTimeout(() => clear(id), 120000) }
      dialogs.set(id, dialog)
      try {
        const items = await run(config.mlPath, id, undefined, dialog.controller.signal)
        if (dialogs.get(id) !== dialog) return reply(null, 409)
        const choices = environmentChoices(items, pending?.hint ?? '')
        dialog.allowed = new Set(choices.map(row => row.id))
        return reply({ choices, unknown: items.some(row => row?.状态 === '授权状态未知'),
          initial: items.some(row => row?.状态 === '默认可见') })
      } catch (error) {
        if (dialogs.get(id) === dialog) clear(id)
        return reply({ error: error.message === 'missing_cli' ? 'missing' : 'list' })
      }
    }
    if (!current || current.token !== token) return reply(null, 409)
    if (action === 'cancel') {
      clear(id)
      return reply({})
    }
    if (action === 'result') {
      if (current.result) clear(id)
      return reply({ result: current.result })
    }
    if (action !== 'connect' || !current.allowed?.has(environment)) return reply(null, 403)
    if (agent.status === 'running') return reply(null, 409)
    // Consume the allowlist synchronously. Browser login can outlive the HTTP request.
    current.allowed = undefined
    clearTimeout(current.timer)
    current.timer = setTimeout(() => clear(id), 390000)
    run(config.mlPath, id, environment, current.controller.signal).then(
      () => { current.result = 'success' },
      () => { current.result = 'failed' },
    )
    return reply({})
  }

  const offRoute = ctx.connection.fetch.register({
    path: '/api/wiserec-cli/login', methods: ['POST'], requestBody: 'buffered', fetch: handle,
  })
  const offDispose = ctx.on('agent/disposed', ({ agent }) => dispose(agent.session?.header?.id))
  const offArchive = archives.subscribe((id, hidden) => { if (hidden) dispose(id) })
  return () => {
    offStep()
    offRoute()
    offDispose()
    offArchive()
    for (const id of [...watches.keys(), ...prompts.keys(), ...dialogs.keys()]) dispose(id)
  }
}
