import { randomBytes, timingSafeEqual } from 'node:crypto'

const protocol = 'dsh-welink-v1'
const token = () => randomBytes(32).toString('hex')
const id = value => typeof value === 'string' && /^[0-9a-f]{32}$/.test(value)
const plain = v => typeof v === 'string' && !/[\p{Cc}\p{Cf}]/u.test(v)
const kind = v => v === 'person' || v === 'group'

function valid(q) {
  if (!q || q.protocol !== protocol || !id(q.confirmationId) || !plain(q.sessionId) || !q.sessionId ||
    !plain(q.keyword) || typeof q.text !== 'string' || !plain(q.target) || !plain(q.at) ||
    typeof q.all !== 'boolean' || !Array.isArray(q.rows) || !['pick', 'search', 'send'].includes(q.mode)) return false
  if (q.mode === 'send') return !!q.target && !!q.text.trim() && !q.rows.length &&
    (q.kind === 'group' ? !(q.all && q.at) : q.kind === 'user' && !q.all && !q.at)
  return kind(q.kind) && q.rows.every(r => r && (r.choiceId === '' || id(r.choiceId)) &&
    Array.isArray(r.cells) && r.cells.length === 3 && r.cells.every(plain))
}

// One live CLI connection owns the candidate snapshots. The browser submits
// opaque row IDs only. Neither search nor select can approve a send.
export function openWeLink(socket, frame, pending, running) {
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
      next.mode !== frame.mode || next.text !== frame.text || next.kind !== waiting.kind ||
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
