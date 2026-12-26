import { identityCache, recipientStore, snapshot, validRemark } from './message-cache.js'
import { randomBytes, randomUUID, timingSafeEqual } from 'node:crypto'
import { isAbsolute, basename } from 'node:path'

const protocol = 'dsh-message-v1'
const token = () => randomBytes(32).toString('hex')
const id = value => typeof value === 'string' && /^[0-9a-f]{32}$/.test(value)
const plain = v => typeof v === 'string' && !/[\p{Cc}\p{Cf}]/u.test(v)
const kind = v => v === 'person' || v === 'group'

const attachmentKind = value => value === 'image' || value === 'file'
const safeName = name => plain(name) && !!name.trim() && name !== '.' && name !== '..' && !/[\\/]/.test(name)

function valid(q) {
  if (!q || q.protocol !== protocol || !id(q.confirmationId) || !plain(q.sessionId) || !q.sessionId ||
    !plain(q.keyword) || typeof q.text !== 'string' || !plain(q.target) || !plain(q.at) ||
    typeof q.all !== 'boolean' || !Array.isArray(q.rows) || !['pick', 'search', 'send'].includes(q.mode)) return false
  if (q.attachmentType !== undefined || q.attachmentName !== undefined) {
    if (!attachmentKind(q.attachmentType) || !safeName(q.attachmentName) || q.text || q.all || q.at || q.mode === 'search') return false
  } else if (q.mode === 'send' && !q.text.trim()) return false
  if (q.mode === 'send') return !!q.target && !q.rows.length &&
    (q.kind === 'group' ? !(q.all && q.at) : q.kind === 'user' && !q.all && !q.at)
  return kind(q.kind) && q.rows.every(r => r && (r.choiceId === '' || id(r.choiceId)) &&
    Array.isArray(r.cells) && r.cells.length === 3 && r.cells.every(plain))
}

// One live CLI connection owns the candidate snapshots. The browser submits
// opaque row IDs only. Neither search nor select can approve a send.
export function openMessage(socket, frame, pending, running) {
  if (!valid(frame) || frame.revision !== 0) return socket.destroy()
  const { sessionId, confirmationId } = frame
  const agent = running(sessionId)
  if (!agent || pending.has(sessionId) || pending.size >= 16) return socket.destroy()
  const lifetime = 300000
  const item = { agent, socket, confirmationId, nonce: token(), query: frame, expiresAt: Date.now() + lifetime, finish }
  const timer = setTimeout(() => finish('cancel'), lifetime)
  function finish(action) {
    if (pending.get(sessionId) !== item) return
    clearTimeout(timer)
    pending.delete(sessionId)
    if (action && !socket.destroyed) socket.end(JSON.stringify({
      protocol, confirmationId, revision: item.query.revision, action: 'cancel',
    }) + '\n')
  }
  let waiting
  item.update = next => {
    if (!waiting || !valid(next) || next.sessionId !== sessionId || next.confirmationId !== confirmationId ||
      next.mode !== frame.mode || next.text !== frame.text ||
      next.attachmentType !== frame.attachmentType || next.attachmentName !== frame.attachmentName ||
      next.kind !== waiting.kind ||
      next.keyword !== waiting.keyword || next.revision !== item.query.revision + 1) return socket.destroy()
    item.query = next
    item.nonce = token()
    waiting = undefined
  }
  item.respond = body => {
    const { action, revision, nonce, choiceId } = body
    const q = item.query
    if (revision !== q.revision || typeof nonce !== 'string' || !/^[0-9a-f]{64}$/.test(nonce) ||
      !timingSafeEqual(Buffer.from(nonce), Buffer.from(item.nonce))) return false
    if (action === 'cancel') { finish('cancel'); return true }
    if (waiting) return false
    const answer = { protocol, confirmationId, revision, action }
    if (q.mode === 'send') {
      if (action !== 'confirm') return false
    } else if (action === 'search') {
      if (!kind(body.kind) || (q.mode === 'search' && body.kind !== q.kind) ||
        !plain(body.keyword) || !body.keyword.trim() || body.keyword.trim().startsWith('-')) return false
      answer.kind = body.kind
      answer.keyword = body.keyword.trim()
      waiting = answer
      socket.write(JSON.stringify(answer) + '\n')
      return true
    } else if (action === 'select' && id(choiceId) && q.rows.some(r => r.choiceId === choiceId)) {
      answer.choiceId = choiceId
    } else return false
    finish()
    socket.end(JSON.stringify(answer) + '\n')
    return true
  }
  pending.set(sessionId, item)
  socket.once('end', () => finish())
  socket.once('close', () => finish())
}

// The host owns the draft, identity and candidate snapshots. Only a confirmed
// draft may answer a matching challenge from the child process it launched.
const opaque = () => randomBytes(16).toString('hex')
const validKeyword = value => plain(value) && value.trim() && !value.trim().startsWith('-')
const budget = 300000
const unknown = '发送结果未知，请在通信工具中核对，禁止自动重发。'
const cancelled = '操作已取消，未发送。'
const fields = {
  tool_name: { type: 'string', description: '仅填写用户明确指定的通信工具名称' },
  receiver: { type: 'string', description: '原样传入姓名、备注、账号、群名或群号，插件优先匹配常用对象' },
  receiver_type: { type: 'string', enum: ['person', 'group', 'unknown'] },
  text: { type: 'string', description: '完整消息正文，保留原文和换行' },
  image: { type: 'string', description: '作为图片发送的本地文件绝对路径' },
  file: { type: 'string', description: '作为附件发送的本地文件绝对路径' },
}

export function messageTool(service) {
  return {
    name: 'wiserec_message_send', host: 'independent', timeoutMs: 1800000,
    description: '用户明确要求给联系人或群组发消息、发送图片或文件、通知或同步结果时调用一次。text、image、file 必须三选一。打开选择和发送确认卡片。仅拟稿、咨询、查人或预览时不要调用。',
    parameters: { type: 'object', properties: fields, oneOf: ['text', 'image', 'file'].map(key => ({ required: [key] })), additionalProperties: false },
    output: { schema: { type: 'string' }, render: (_, text) => [{ type: 'text', text }] },
    async execute(args, exec) {
      if (!args || typeof args !== 'object' || Array.isArray(args) ||
          Object.keys(args).some(k => !Object.hasOwn(fields, k)) ||
          ['text', 'image', 'file'].filter(key => Object.hasOwn(args, key)).length !== 1 ||
          Object.hasOwn(args, 'text') && (typeof args.text !== 'string' || !args.text.trim() || /[\0\p{Cs}]/u.test(args.text)) ||
          args.tool_name !== undefined && (!plain(args.tool_name) || !args.tool_name.trim()) ||
          args.receiver !== undefined && !validKeyword(args.receiver) ||
          args.receiver_type !== undefined && !fields.receiver_type.enum.includes(args.receiver_type)) {
        return '消息参数无效，请核对接收对象，并且仅提供一条正文、一张图片或一个文件。'
      }
      for (const key of ['file', 'image']) {
        if (!Object.hasOwn(args, key)) continue
        const path = args[key]
        if (!plain(path) || !isAbsolute(path) || !safeName(basename(path)) || /^[\\/]{2}|[\\/]$/.test(path) ||
            process.platform === 'win32' && !/^[a-z]:[\\/]/i.test(path)) return '附件路径无效，请提供单个本地文件的绝对路径。'
      }
      const host = await service()
      return host?.compose(args, exec) ?? '消息交互不可用，请检查插件和 CLI，未发送。'
    },
  }
}

export function composeMessage(pending, running, run, args, { agent, signal }, record = () => {}, stateRoot) {
  const sessionId = agent?.session?.header?.id
  if (!sessionId || running(sessionId) !== agent || agent.session.header.origin === 'subagent' ||
      pending.has(sessionId) || pending.size >= 16 || signal?.aborted) return '当前会话不可用或正在处理其他操作，未发送。'

  const requestID = randomUUID()
  const started = Date.now()
  const trace = (stage, status) => record('message_stage', { requestID, stage, status, elapsedMs: Date.now() - started })
  const controller = new AbortController()
  const confirmationId = opaque()
  const text = args.text ?? ''
  const media = args.image ? 'image' : args.file ? 'file' : null
  const path = media && args[media]
  let attachmentKey, store, restoreTarget
  const q = { protocol, mode: 'compose', revision: 0, kind: args.receiver_type === 'group' ? 'group' : 'person',
    keyword: args.receiver?.trim() || '', text, rows: [], busy: '正在准备…' }
  if (media) {
    q.attachmentType = media
    q.attachmentName = basename(path)
  }
  const item = { agent, confirmationId, query: q, nonce: token(), finish, respond, authorize, begin }
  const env = { ML_MESSAGE_CONFIG: '', ML_MESSAGE_TOOL_STAMP: '', ML_MESSAGE_ENVIRONMENT: '', ML_MESSAGE_NAME: args.tool_name?.trim() || '' }
  let timer, resolve, identity, approved, submitted = false, loginTried = false, installed = false
  const result = new Promise(done => { resolve = done })
  const current = () => pending.get(sessionId) === item && running(sessionId) === agent && !signal?.aborted
  const abort = () => finish('cancelled')
  function deadline(ms) {
    clearTimeout(timer)
    item.expiresAt = Date.now() + ms
    timer = setTimeout(() => finish('timeout'), ms)
  }
  function finish(reason, message) {
    if (pending.get(sessionId) !== item) return
    pending.delete(sessionId)
    trace('finished', reason || (submitted ? 'send_unknown' : 'stopped'))
    clearTimeout(timer)
    signal?.removeEventListener('abort', abort)
    controller.abort()
    resolve(message || (submitted ? unknown : reason === 'timeout' ? '交互超时，未发送。' : cancelled))
  }
  function update(changes) {
    Object.assign(q, { error: '', busy: '', prompt: '' }, changes)
    q.revision++
    item.nonce = token()
  }
  async function call(argv, input, ticket, previewOnly = false) {
    if (!current()) throw Error('closed')
    const preview = media && argv[0] === 'status'
    const r = await run(sessionId, argv, preview ? path : input, {
      ...env, ML_MESSAGE_PREVIEW_ONLY: previewOnly ? '1' : '', ML_MESSAGE_TICKET: ticket || '', ML_MESSAGE_PREVIEW: preview ? media : '',
    }, controller.signal)
    if (!current()) throw Error('closed')
    if (!r || typeof r.status !== 'string') throw Error('invalid_result')
    if (r.status === 'tool_mismatch' || r.status === 'not_configured' ||
        env.ML_MESSAGE_CONFIG && r.config_id !== env.ML_MESSAGE_CONFIG) {
      await forget()
      finish(null, (r.status === 'not_configured' ? '请先配置通信工具' : '工具配置不匹配，当前工具为 ' + (r.tool_name || '未知')) + '，未发送。')
      throw Error('configuration')
    }
    if (r.tool_stamp) env.ML_MESSAGE_TOOL_STAMP = r.tool_stamp
    return r
  }
  function launch(operation) {
    operation().catch(() => finish(null, submitted ? unknown : '通信工具调用异常，请检查 CLI 和插件，未发送。'))
  }
  async function forget() {
    await identityCache(stateRoot, null).catch(() => {})
  }
  async function remember(r) {
    if (!store || !r.uid || !r.environment) return
    await identityCache(stateRoot, r).catch(() => trace('identity', 'write_failed'))
  }
  function bind(r) {
    env.ML_MESSAGE_CONFIG = r.config_id
    env.ML_MESSAGE_TOOL_STAMP = r.tool_stamp || ''
    env.ML_MESSAGE_ENVIRONMENT = r.environment
    q.tool = r.tool_name
    identity = { uid: r.uid, environment: r.environment }
    store = recipientStore(stateRoot, r)
  }
  async function loadRecipients() {
    if (store) {
      try { q.saved = snapshot(await store.load()) }
      catch { q.cacheError = '常用对象暂时不可用，请在线搜索。' }
    }
    if (!current()) return false
    if (q.keyword) {
      const key = q.keyword.toLowerCase()
      const matches = type => (q.saved?.[type] || []).filter(row =>
        [...row.cells.slice(0, 2), row.remark].some(v => v.toLowerCase().includes(key)))
      const unknownType = !restoreTarget && (!args.receiver_type || args.receiver_type === 'unknown')
      if (unknownType && q.kind === 'person' && !matches('person').length && matches('group').length) q.kind = 'group'
      const rows = matches(q.kind)
      if (!rows.length) { trace('cache', 'miss'); return false }
      if (restoreTarget) {
        q.initialChoice = rows.find(row => row.cells[q.kind === 'group' ? 0 : 1] === restoreTarget)?.choiceId || ''
      } else if (rows.length === 1 && !(unknownType && q.kind === 'person' && matches('group').length)) {
        q.initialChoice = rows[0].choiceId
      }
    }
    trace('cache', 'hit')
    update({})
    return true
  }
  // Start local reads during dock discovery. No subprocess until /detail connects.
  async function preload() {
    const r = await identityCache(stateRoot).catch(() => null)
    if (!current() || !r || env.ML_MESSAGE_NAME && env.ML_MESSAGE_NAME.toLowerCase() !== r.tool_name.toLowerCase()) return null
    bind(r)
    trace('identity', 'cached')
    q.checkingAttachment = !!media
    return { hit: await loadRecipients() }
  }
  function checkAttachment(r) {
    if (r.attachment_name !== q.attachmentName || !/^[a-f0-9]{64}$/.test(r.attachment_key || '')) {
      finish(null, '无法核对附件，请检查文件和 CLI 是否支持附件发送。')
      return false
    }
    if (attachmentKey && attachmentKey !== r.attachment_key) {
      finish(null, '附件已变更，请重新确认，未发送。')
      return false
    }
    attachmentKey = r.attachment_key
    trace('attachment', 'ready')
    return true
  }
  async function verifyFile() {
    const r = await call(['status'], undefined, undefined, true)
    if (r.status === 'invalid_attachment') return finish(null, '附件无效，请检查文件路径及读取权限，未发送。')
    if (!['attachment_ready', 'ready', 'refresh_pending'].includes(r.status) || changed(r)) {
      await forget()
      return finish(null, '无法核实附件或登录身份，请重新打开卡片，未发送。')
    }
    if (!checkAttachment(r)) return
    // Do not invalidate an ongoing selection or a concurrent search response.
    q.checkingAttachment = false
  }
  function begin() {
    trace('opened')
    item.begin = undefined
    deadline(budget)
    launch(async () => {
      const local = await warm
      if (!current()) return
      if (!local) return prepare('status')
      if (media) launch(verifyFile)
      if (!local.hit) return search(q.kind, q.keyword)
    })
  }
  function loginPrompt() {
    approved = null
    store = null
    item.memberGroup = undefined
    update({ saved: undefined, initialChoice: '', online: false, rows: [], members: [], more: false,
      prompt: 'login', error: '请重新登录后核对接收对象。' })
  }
  function changed(r) {
    return r.status === 'auth_unknown' || r.uid && r.uid !== identity.uid ||
      r.environment && r.environment !== identity.environment
  }
  async function prepare(action) {
    const r = await call(action === 'install' ? ['install', '--yes'] : [action])
    deadline(budget)
    if (['login_success','install_success','already_installed'].includes(r.status) && action !== 'status') return prepare('status')
    if (!r.config_id || !r.tool_name) throw Error('incompatible')
    env.ML_MESSAGE_CONFIG = r.config_id
    q.tool = r.tool_name
    if (r.status === 'not_installed' && r.install_available && !installed) {
      const version = r.install_version || '默认版本'
      return update({ prompt: 'install', error: '将从 ' + r.registry + ' 全局安装 ' + r.package + '（' + version + '）' +
        (r.insecure ? '，警告：已关闭证书校验' : '，启用证书校验') })
    }
    if (r.status === 'not_authenticated' && !loginTried) return update({ prompt: 'login', error: '请在独立 CMD 窗口中完成认证。' })
    if (!['ready','refresh_pending'].includes(r.status)) return finish(null, (r.message || '通信工具不可用') + (r.install_url ? ' ' + r.install_url : '') + '，未发送。')
    if (!r.uid || !r.environment) return finish(null, '无法核实当前登录账号或环境，未发送。')
    if (media && !checkAttachment(r)) return
    q.checkingAttachment = false
    if (loginTried) {
      q.reset = true
      q.initialChoice = ''
      if (identity && changed(r)) {
        restoreTarget = undefined
        q.keyword = ''
        q.cacheError = '登录身份已变化，请重新选择接收对象。'
      }
    }
    bind(r)
    trace('identity', 'verified')
    const [hit] = await Promise.all([loadRecipients(), remember(r)])
    if (!hit && current()) return search(q.kind, q.keyword)
  }
  async function search(type, keyword, member = false) {
    trace('search')
    update(member ? { busy: '正在搜索提醒对象…', members: [] } :
      { busy: '正在搜索…', kind: type, keyword, rows: [], members: [], more: false, online: true, initialChoice: '' })
    const r = await call(['search', type, keyword])
    if (r.status === 'not_authenticated' && !loginTried) {
      await forget()
      return loginPrompt()
    }
    if (changed(r) || ['not_installed','invalid_cli','not_authenticated'].includes(r.status)) {
      await forget()
      return finish(null, '工具或登录身份变化，请重新打开卡片核对，未发送。')
    }
    trace('results', r.status)
    const rows = []
    if (r.status === 'success') {
      if (!r.uid || !r.environment || r.type !== type || !Array.isArray(r.items)) throw Error('snapshot')
      await remember(r)
      for (const c of r.items) {
        if (!validKeyword(c.id) || /\s/.test(c.id)) continue
        const cells = type === 'group' ? [c.id, c.name, c.owner] : [c.name, c.id, c.department]
        rows.push({ choiceId: opaque(), cells: cells.map(v => v || '') })
      }
    }
    const error = rows.length ? '' : r.message || '未找到匹配对象，请修改关键词。'
    update(member ? { members: rows, error } : { rows, error, more: !!r.more_results })
  }
  function authorize(socket, frame) {
    if (!approved || !current() || submitted || Date.now() >= item.expiresAt || !valid(frame) ||
        Object.entries(approved).some(([key, value]) => frame[key] !== value)) return socket.destroy()
    trace('submitted')
    submitted = true
    approved = null
    socket.end(JSON.stringify({ protocol, confirmationId: frame.confirmationId, revision: 0, action: 'confirm' }) + '\n')
  }
  async function maintain(action, row, remark) {
    try {
      const saved = snapshot(await store.change(q.kind, row.cells[q.kind === 'group' ? 0 : 1], action === 'remove' ? null : remark))
      update({ saved, cacheError: '' })
    } catch {
      update({ cacheError: '未能更新常用对象，请重新打开卡片核对。' })
    }
  }
  async function send(row, at, all) {
    const target = row.cells[q.kind === 'group' ? 0 : 1]
    const type = q.kind === 'group' ? 'group' : 'user'
    const ticket = token()
    approved = { sessionId, mode: 'send', revision: 0, ticket, text, kind: type, target, at, all,
      uid: identity.uid, environment: identity.environment, configId: env.ML_MESSAGE_CONFIG, tool: q.tool }
    const argv = ['send', type, target, '--sender-uid', identity.uid]
    if (media) {
      Object.assign(approved, { attachmentType: media, attachmentName: q.attachmentName, attachmentKey })
      argv.push('--' + media, path)
    } else argv.push('--text-stdin')
    if (at) argv.push('--at', at)
    if (all) argv.push('--at-all')
    const r = await call(argv, media ? undefined : text, ticket)
    if (!submitted && r.status === 'not_authenticated' && !loginTried) {
      restoreTarget = target
      if (row.saved) q.keyword = target
      await forget()
      return loginPrompt()
    }
    if (!submitted && (changed(r) || ['not_installed','invalid_cli','not_authenticated'].includes(r.status))) {
      await forget()
      return finish(null, '工具或登录身份变化，请重新打开卡片核对，未发送。')
    }
    if (media && (r.status === 'attachment_changed' || !submitted && r.status === 'confirmation_required')) {
      return finish(null, '附件已变更或无法核对，请重新选择并确认，未发送。')
    }
    if (submitted && r.status === 'sent' && r.message_ids?.length) {
      const receipt = '通信服务已接受消息，回执：' + r.message_ids.join('、')
      await remember(r)
      try { await store?.sent(q.kind, row) }
      catch { return finish('sent', receipt + '。未能保存常用对象，请勿重复发送。') }
      return finish('sent', receipt)
    }
    if (r.status === 'send_failed') {
      return finish('send_failed', '通信服务拒绝发送，请核对登录状态和权限。')
    }
    finish(null, submitted || r.status === 'send_unknown' ? unknown : '发送确认或身份校验未完成，未发送。')
  }
  function respond(body) {
    if (!current() || body.nonce !== item.nonce || body.revision !== q.revision) return false
    if (body.action === 'cancel') { finish('cancelled'); return true }
    if (q.busy || item.begin) return false
    if (q.prompt) {
      if (body.action !== q.prompt) return false
      const install = q.prompt === 'install'
      if (install) installed = true
      else loginTried = true
      update({ busy: install ? '正在安装…' : '请在 CMD 完成登录…' })
      deadline(install ? 660000 : 360000)
      launch(() => prepare(body.action))
      return true
    }
    if (body.action === 'search' && kind(body.kind) && validKeyword(body.keyword)) {
      launch(() => search(body.kind, body.keyword.trim()))
      return true
    }
    if (media && (body.action === 'member' || body.all || body.memberId)) return false
    if (body.kind !== undefined && !kind(body.kind)) return false
    const type = body.kind ?? q.kind
    const saved = q.saved?.[type].find(r => r.choiceId === body.choiceId)
    const row = saved || (type === q.kind && q.rows.find(r => r.choiceId === body.choiceId))
    if (!row) return false
    if (body.action === 'rename' || body.action === 'remove') {
      if (!store || !saved || body.action === 'rename' && !validRemark(body.remark)) return false
      update({ busy: '正在保存…', kind: type, keyword: '', online: false, rows: [], members: [], more: false, initialChoice: '' })
      launch(() => maintain(body.action, row, body.remark))
      return true
    }
    const group = type === 'group'
    if (body.action === 'member' && group && validKeyword(body.keyword)) {
      if (saved) Object.assign(q, { kind: type, online: false, rows: [], more: false, initialChoice: '' })
      item.memberGroup = body.choiceId
      launch(() => search('person', body.keyword.trim(), true))
      return true
    }
    if (body.action !== 'confirm' || media && !attachmentKey || typeof body.all !== 'boolean' ||
        (!group && (body.all || body.memberId)) || body.all && body.memberId) return false
    const member = q.members?.find(r => r.choiceId === body.memberId)
    if (body.memberId && (!member || item.memberGroup !== body.choiceId)) return false
    trace('confirmed')
    update({ busy: '正在发送…', kind: type })
    launch(() => send(row, member?.cells[1] || '', body.all))
    return true
  }
  pending.set(sessionId, item)
  signal?.addEventListener('abort', abort, { once: true })
  const warm = preload()
  deadline(15000) // Wait for a connected client before invoking any external command.
  return result
}
