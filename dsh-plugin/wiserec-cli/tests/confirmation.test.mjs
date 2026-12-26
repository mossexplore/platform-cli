import test from 'node:test'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { createConnection } from 'node:net'
import { once } from 'node:events'
import { setTimeout as wait } from 'node:timers/promises'
import { identityCache, recipientStore } from '../message-cache.js'
import { messageTool } from '../message.js'
import { startConfirmation } from '../confirmation.js'

const base = '/api/wiserec-cli/confirmations'
const path = process.platform === 'win32' ? String.raw`\\.\pipe\wiserec-test-` + randomUUID() : '/tmp/wiserec-test-' + randomUUID()
function probe(sessionId, environment = 'sit', overrides = {}) {
  const request = dynamic({ session_id: sessionId, environment, ...overrides })
  return { socket: request.socket, result: request.result.then(reply => reply?.decision ?? 'closed') }
}

async function host(t, timeout, colors, run, stateRoot) {
  const routes = new Map()
  const events = new Map()
  const agents = ['A', 'B'].map(id => ({ session: { header: { id } }, status: 'running' }))
  const service = startConfirmation({
    agents: { list: () => agents },
    on(event, cb) { events.set(event, cb); return () => events.delete(event) },
    connection: { fetch: { register(route) {
      routes.set(route.path, route)
      return () => routes.delete(route.path)
    } } },
  }, path, timeout, colors, run, undefined, undefined, stateRoot)
  await once(service.server, 'listening')
  let closing
  const stop = () => closing ??= service.stop()
  t.after(stop)
  function request(suffix, body) {
    const url = new URL('http://test' + base + suffix)
    const route = routes.get(url.pathname)
    return route.fetch(new Request(url, body && {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
    }))
  }
  const summary = async () => (await request('')).json()
  const list = async () => (await summary()).map(item => item.sessionId)
  async function detail(id) {
    for (let i = 0; i < 200; i++) {
      const item = await (await request('/detail?sessionId=' + id)).json()
      if (item) return item
      await wait(10)
    }
    throw Error('missing card for ' + id)
  }
  return { service, stop, summary, list, agents, events, detail, choose: body => request('/message', body), decide: body => request('/decide', body) }
}

test('concurrent requests, isolated decisions, busy, nonce and replay', async t => {
  const { list, detail, decide } = await host(t)
  const a = probe('A', 'product')
  const b = probe('B')
  const first = await detail('A')
  const second = await detail('B')
  assert.equal(first.query.environment, 'product')
  assert.equal(first.query.businessId, 'biz-a')
  assert.deepEqual((await list()).sort(), ['A', 'B'])
  assert.equal(await probe('A').result, 'busy')
  assert.equal(await probe('C').result, 'session_not_running')
  const approval = { ...first, decision: 'approved' }
  assert.equal((await decide({ ...approval, sessionId: 'B' })).status, 403)
  assert.equal((await decide({ ...approval, nonce: '0'.repeat(64) })).status, 403)
  await wait(510)
  assert.equal((await decide(approval)).status, 200)
  assert.equal((await decide(approval)).status, 403)
  assert.deepEqual(await list(), ['B'])
  assert.equal((await decide({ ...second, decision: 'rejected' })).status, 200)
  assert.equal(await a.result, 'approved')
  assert.equal(await b.result, 'rejected')
  assert.deepEqual(await list(), [])
})
test('timeout closes the card', async t => {
  const { list } = await host(t, 100)
  assert.equal(await probe('A').result, 'timeout')
  assert.deepEqual(await list(), [])
})
test('session disposal and client termination clean pending items', async t => {
  const { list, events, agents, detail, decide } = await host(t)
  const a = probe('A')
  const pending = await detail('A')
  events.get('agent/disposed')({ agent: agents[0] })
  assert.equal(await a.result, 'cancelled')
  assert.equal((await decide({ ...pending, decision: 'approved' })).status, 403)
  const b = probe('B')
  await detail('B')
  b.socket.destroy()
  await assert.rejects(b.result, { code: 'ERR_STREAM_PREMATURE_CLOSE' })
  for (let i = 0; i < 100 && (await list()).length; i++) await wait(10)
  assert.deepEqual(await list(), [])
})
test('bad frames cannot open a card', async t => {
  const { list } = await host(t)
  for (const frame of ['{}\n', 'bad\n', 'x'.repeat(16385), '{}\n{}\n']) {
    const socket = createConnection(path)
    await once(socket, 'connect')
    socket.write(frame)
    await once(socket, 'close')
    assert.deepEqual(await list(), [])
  }
})

test('invalid query and session changes never authorize a query', async t => {
  const { agents, list, detail, decide } = await host(t)
  for (const overrides of [{ summary: 'bad\nvalue' }, { timeout_ms: 0 }, { protocol: 'unknown' }]) {
    assert.equal(await probe('A', 'custom', overrides).result, 'closed')
    assert.deepEqual(await list(), [])
  }
  const request = probe('A', 'custom')
  const item = await detail('A')
  agents[0].status = 'idle'
  assert.equal((await decide({ ...item, decision: 'approved' })).status, 409)
  assert.equal(await request.result, 'cancelled')
})

test('Go client exchanges dynamic approvals, with ancestor verification on Windows', {
  skip: process.platform !== 'win32' && !process.env.WISEREC_TEST_GO, timeout: 120000,
}, async t => {
  const { execFile } = await import('node:child_process')
  const { promisify } = await import('node:util')
  const { fileURLToPath } = await import('node:url')
  const { list, detail, decide } = await host(t)
  const client = promisify(execFile)('go', [
    'test', '-count=1', '-run', '^Test(Windows|Unix)PluginPipe$', './internal/command',
  ], {
    cwd: fileURLToPath(new URL('../../../cli-go/', import.meta.url)),
    env: { ...process.env, WISEREC_TEST_PIPE: path }, signal: t.signal,
  })
  const item = await Promise.race([
    client.then(() => assert.fail('client returned before approval')),
    (async () => {
      while (!t.signal.aborted && !(await list()).length) await wait(100)
      return detail('A')
    })(),
  ])
  assert.equal(item.query.command.join(' '), 'ml train cancel task --yes')
  assert.deepEqual(item.query.items, ['run1', 'run2'])
  const { sessionId, confirmationId, nonce } = item
  assert.equal((await decide({ sessionId, confirmationId, nonce, decision: 'approved' })).status, 200)
  await client
})

test('retired fixed query frames cannot open a card', async t => {
  const { list } = await host(t)
  const request = sendFrame({
    protocol: 'dsh-confirm-v1', confirmationId: randomUUID(), sessionId: 'A', environment: 'sit',
    username: 'alice', businessId: 'business-a', tenant: '示例', platform: 'wiserec',
    type: 'java', name: 'demo', version: '', allBusiness: true, page: 1, size: 10,
  })
  assert.equal(await request.result, null)
  assert.deepEqual(await list(), [])
})

function dynamic(overrides = {}) {
  const frame = {
    protocol: 'dsh-confirm-v1', session_id: 'A', invocation_id: randomUUID(),
    confirmation_id: randomUUID().replaceAll('-', ''), environment: 'east', risk_level: 'non_production',
    platform_type: 'mlops', tenant: '推荐平台', business_id: 'biz-a', username: 'alice',
    command: 'ml train cancel', summary: '允许取消训练任务吗？', target: 'task-1',
    impact: '取消 2 个实例', items: ['run-1', 'run-2'],
    display_command: 'ml train cancel task-1 --yes --agent', timeout_ms: 60000, ...overrides,
  }
  return sendFrame(frame)
}

function sendFrame(frame) {
  const socket = createConnection(path)
  const result = (async () => {
    let raw = ''
    for await (const chunk of socket.setEncoding('utf8')) raw += chunk
    return raw ? JSON.parse(raw) : null
  })()
  socket.write(JSON.stringify(frame) + '\n')
  return { socket, frame, result }
}

test('dynamic card binds both IDs, limits sidebar data, enforces first-view delay and single use', async t => {
  const { summary, detail, decide } = await host(t)
  const { result, frame } = dynamic({ risk_level: 'production' })
  const first = await detail('A')
  assert.deepEqual(await summary(), [{ sessionId: 'A', count: 1, risk: 'production' }])
  assert.equal(first.query.command.join(' '), frame.display_command)
  assert.equal(first.query.summary, frame.summary)
  assert.equal(first.query.target, frame.target)
  assert.deepEqual(first.query.items, frame.items)
  assert.equal(first.query.tone, 'neutral')
  assert.equal(first.query.username, undefined)
  assert.equal((await detail('A')).expiresAt, first.expiresAt)
  assert.equal((await probe('A').result), 'busy')
  const body = { ...first, decision: 'approved' }
  assert.equal((await decide(body)).status, 409)
  await wait(510)
  const replies = await Promise.all([decide(body), decide(body)])
  assert.deepEqual(replies.map(r => r.status).sort(), [200, 403])
  assert.deepEqual(await result, { protocol: frame.protocol, invocation_id: frame.invocation_id,
    confirmation_id: frame.confirmation_id, decision: 'approved', reason: 'user_approved' })
  assert.deepEqual(await summary(), [])
})

test('dynamic refusal, shortened deadline, session stop and stale nonce', async t => {
  const { detail, decide, events, agents, list } = await host(t, 60000, { east: 'danger' })
  const a = dynamic()
  const item = await detail('A')
  assert.equal(item.query.tone, 'danger')
  assert.equal((await decide({ ...item, decision: 'rejected' })).status, 200)
  assert.equal((await a.result).decision, 'rejected')
  assert.equal((await dynamic({ timeout_ms: 60 }).result).decision, 'timeout')
  const b = dynamic({ confirmation_id: a.frame.confirmation_id })
  await detail('A')
  assert.equal((await decide({ ...item, decision: 'approved' })).status, 403)
  events.get('agent/status')({ agent: agents[0], status: 'idle' })
  assert.equal((await b.result).decision, 'cancelled')
  assert.deepEqual(await list(), [])
})

test('reject ambiguous and malformed dynamic requests and enforce 16 KiB including LF', async t => {
  const { detail, decide, list } = await host(t)
  for (const override of [{ confirmation_id: '' }, { invocation_id: undefined }, { sessionId: 'B' },
    { items: null }, { items: ['id\u202e'] }, { impact: 'a\nb' }, { target: 'a\u0000' },
    { summary: ' ' }, { command: 'ml train --yes' }, { display_command: 'x' },
    { timeout_ms: 60001 }, { timeout_ms: -1 }, { risk_level: 'test' }, { platform_type: null }]) {
    assert.equal(await dynamic(override).result, null)
  }
  const first = dynamic({ impact: '' })
  const n = 16384 - Buffer.byteLength(JSON.stringify(first.frame) + '\n')
  await decide({ ...await detail('A'), decision: 'rejected' })
  await first.result
  const limit = dynamic({ impact: 'x'.repeat(n) })
  const last = await detail('A')
  assert.equal(last.query.impact.length, n)
  const { sessionId, confirmationId, nonce } = last
  assert.equal((await decide({ sessionId, confirmationId, nonce, decision: 'rejected' })).status, 200)
  assert.equal((await limit.result).decision, 'rejected')
  assert.equal(await dynamic({ impact: 'x'.repeat(n + 1) }).result, null)
  assert.deepEqual(await list(), [])
})

test('host accepts at most 16 active cards and closes stalled connections', async t => {
  const { agents, list, detail, decide } = await host(t)
  const stalled = createConnection(path)
  const closed = once(stalled, 'close')
  stalled.write('{"partial":')
  const requests = []
  for (let i = 0; i < 16; i++) {
    const id = 'card' + i
    agents.push({ session: { header: { id } }, status: 'running' })
    requests.push(dynamic({ session_id: id }))
    await detail(id)
  }
  assert.equal((await dynamic().result).decision, 'busy')
  assert.equal((await list()).length, 16)
  for (const request of requests) {
    await decide({ ...await detail(request.frame.session_id), decision: 'rejected' })
    assert.equal((await request.result).decision, 'rejected')
  }
  await closed
})

test('plugin unload withdraws the pending decision and releases the pipe', async t => {
  const first = await host(t)
  const before = dynamic()
  const item = await first.detail('A')
  await first.stop()
  const reply = await before.result
  assert.ok(!reply || reply.decision === 'cancelled')
  const next = await host(t)
  assert.deepEqual(await next.list(), [])
  const after = dynamic({ confirmation_id: item.confirmationId })
  const current = await next.detail('A')
  assert.equal((await next.decide({ ...item, decision: 'approved' })).status, 403)
  assert.equal((await next.decide({ ...current, decision: 'rejected' })).status, 200)
  assert.equal((await after.result).decision, 'rejected')
})

function messageFrame(overrides = {}) {
  return { protocol: 'dsh-message-v1', sessionId: 'A', confirmationId: 'a'.repeat(32), revision: 0,
    mode: 'pick', keyword: '张三', text: '会议\n通知', kind: 'person', target: '', at: '', all: false,
    rows: [{ choiceId: '1'.repeat(32), cells: ['张三', '001', '研发'] }], ...overrides }
}
function messageSocket(t, frame) {
  const socket = createConnection(path)
  t.after(() => socket.destroy())
  socket.write(JSON.stringify(frame) + '\n')
  return socket
}
test('Message picker isolates sessions, keeps preview, rejects stale choices and never grants approval', async t => {
  const { detail, choose, decide, summary } = await host(t)
  const socket = messageSocket(t, messageFrame())
  const first = await detail('A')
  assert.equal(first.query.text, '会议\n通知')
  assert.doesNotMatch(JSON.stringify(await summary()), /会议|张三|001/)
  assert.equal((await decide({ ...first, decision: 'approved' })).status, 403)
  const action = { ...first, action: 'search', revision: 0, kind: 'group', keyword: '项目' }
  for (const invalid of [{ sessionId: 'B' }, { action: 'confirm' }, { keyword: '' }, { revision: 2 }, { nonce: 'bad' }]) {
    assert.equal((await choose({ ...action, ...invalid })).status, 403)
  }
  const query = once(socket, 'data')
  assert.ok((await choose(action)).ok)
  assert.equal(JSON.parse((await query)[0]).keyword, '项目')
  assert.equal((await choose(action)).status, 403)
  const choiceId = '2'.repeat(32)
  socket.write(JSON.stringify(messageFrame({ revision: 1, keyword: '项目', kind: 'group',
    rows: [{ choiceId, cells: ['009','项目组','001'] }] })) + '\n')
  let next
  for (let i=0; i<50; i++) {
    next = await detail('A')
    if (next.query.revision === 1) break
    await wait(10)
  }
  assert.notEqual(next.nonce, first.nonce)
  const select = { ...next, revision: 1, action: 'select', choiceId }
  assert.equal((await choose({ ...select, choiceId: first.query.rows[0].choiceId })).status, 403)
  const result = once(socket, 'data')
  assert.ok((await choose(select)).ok)
  assert.equal(JSON.parse((await result)[0]).choiceId, choiceId)
  assert.equal((await choose(select)).status, 403)
})
test('Message confirmation and cancellation are independent of search and single use', async t => {
  const { detail, choose } = await host(t)
  for (const action of ['cancel','confirm']) {
    const socket = messageSocket(t, messageFrame({ mode:'send', kind:'group', target:'0001', rows:[], all:true }))
    const item = await detail('A')
    const answer = { ...item, revision:0, action }
    assert.equal((await choose({ ...answer, action:'search', kind:'person', keyword:'x' })).status, 403)
    const result = once(socket, 'data')
    assert.ok((await choose(answer)).ok)
    assert.equal(JSON.parse((await result)[0]).action, action)
    assert.equal((await choose(answer)).status, 403)
  }
})

async function settled(detail) {
  for (let i = 0; i < 100; i++) {
    const item = await detail('A')
    if (!item.query.busy) return item
    await wait(5)
  }
  assert.fail('card did not leave loading state')
}

const identity = { tool_name: 'Demo', config_id: 'config', uid: '0001', environment: 'pro' }
const actionFor = ({ sessionId, confirmationId, query, nonce }, action, fields = {}) =>
  ({ sessionId, confirmationId, revision: query.revision, nonce, action, ...fields })

test('message tool opens before search, retries in place, binds a single group confirmation to its child', async t => {
  const calls = []
  const text = '会议\n通知'
  let attempts = 0
  const { service, agents, detail, choose } = await host(t, undefined, {}, async (session, argv, input, env) => {
    calls.push(argv)
    assert.equal(session, 'A')
    assert.equal(env.ML_MESSAGE_NAME, 'Demo')
    if (argv[0] === 'status') return { ...identity, status: 'ready' }
    assert.equal(env.ML_MESSAGE_CONFIG, 'config')
    if (argv[0] === 'search') {
      if (++attempts === 1) return { ...identity, status: 'verification_failed', message: '验证失败' }
      return { ...identity, status: 'success', type: argv[1], items: [{ name: '同名', id: argv[1] === 'group' ? '012' : '007' }] }
    }
    assert.deepEqual(argv, ['send', 'group', '012', '--sender-uid', '0001', '--text-stdin', '--at', '007'])
    assert.equal(input, text)
    const frame = messageFrame({ mode: 'send', target: '012', kind: 'group', at: '007', rows: [],
      tool: 'Demo', ticket: env.ML_MESSAGE_TICKET, uid: '0001', environment: 'pro', configId: 'config' })
    for (const bad of [{ target: '013' }, { uid: '2' }, { ticket: 'forged' }, { text: '改写' }, { all: true }]) {
      const socket = messageSocket(t, { ...frame, ...bad })
      const [data] = await Promise.race([once(socket, 'data'), once(socket, 'end')])
      assert.equal(data, undefined)
    }
    const socket = messageSocket(t, frame)
    assert.equal(JSON.parse((await once(socket, 'data'))[0]).action, 'confirm')
    const replay = messageSocket(t, frame)
    const [again] = await Promise.race([once(replay, 'data'), once(replay, 'end')])
    assert.equal(again, undefined)
    return { ...identity, status: 'sent', message_ids: ['M1'] }
  })
  const tool = messageTool(() => service)
  assert.equal(tool.name, 'wiserec_message_send')
  const done = tool.execute({ receiver: '研发', receiver_type: 'group', text, tool_name: 'Demo' }, { agent: agents[0] })
  await wait(0)
  assert.deepEqual(calls, [])
  const initial = await detail('A')
  assert.equal(initial.query.busy, '正在准备…')
  assert.equal(initial.query.text, text)
  const failed = await settled(detail)
  assert.equal(failed.query.error, '验证失败')
  assert.equal(failed.query.rows.length, 0)
  const retry = actionFor(failed, 'search', { keyword: '研发', kind: 'group' })
  assert.ok((await choose(retry)).ok)
  assert.equal((await choose(retry)).status, 403)
  const group = await settled(detail)
  const choiceId = group.query.rows[0].choiceId
  assert.ok((await choose(actionFor(group, 'member', { choiceId, keyword: '同名' }))).ok)
  const last = await settled(detail)
  const submit = actionFor(last, 'confirm', { choiceId, memberId: last.query.members[0].choiceId, all: false })
  for (const bad of [{ all: true }, { nonce: group.nonce }, { choiceId: '013' }, { memberId: '007' }]) {
    assert.equal((await choose({ ...submit, ...bad })).status, 403)
  }
  assert.ok((await choose(submit)).ok)
  assert.equal((await choose(submit)).status, 403)
  assert.match(await done, /M1/)
  assert.equal(calls.filter(([cmd]) => cmd === 'send').length, 1)
})

test('message tool rejects injection and requires explicit install, login and send actions', async t => {
  const calls = []
  const { service, agents, detail, choose } = await host(t, undefined, {}, async (_, args) => {
    calls.push(args)
    const status = ['not_installed', 'install_success', 'not_authenticated', 'login_success', 'ready'][calls.length - 1]
    return { ...identity, status, package: '@demo/tool', registry: 'https://registry.example.org', install_available: true, insecure: true }
  })
  const exec = { agent: agents[0] }
  const tool = messageTool(() => service)
  for (const args of [{ text: ' ' }, { text: 'hi', confirmed: true }, { text: 'x', receiver: '--help' }]) {
    assert.match(await tool.execute(args, exec), /无效/)
  }
  const done = tool.execute({ text: 'hi' }, exec)
  await detail('A')
  const install = await settled(detail)
  assert.match(install.query.error, /关闭证书/)
  assert.equal((await choose(actionFor(install, 'login'))).status, 403)
  assert.ok((await choose(actionFor(install, 'install'))).ok)
  const login = await settled(detail)
  assert.equal(login.query.prompt, 'login')
  assert.ok((await choose(actionFor(login, 'login'))).ok)
  const card = await settled(detail)
  assert.equal(card.query.keyword, '')
  assert.ok((await choose(actionFor(card, 'cancel'))).ok)
  assert.match(await done, /取消/)
  assert.deepEqual(calls, [['status'], ['install','--yes'], ['status'], ['login'], ['status']])
})

test('message tool stops on tool mismatch, account changes or session disposal', async t => {
  let status = 'tool_mismatch'
  const { service, agents, detail, events } = await host(t, undefined, {}, async (_, args) =>
    ({ ...identity, uid: args[0] === 'status' ? '0001' : '0002', status }))
  const send = () => messageTool(() => service).execute({ receiver: '张三', text: 'abc' }, { agent: agents[0] })
  const first = send()
  await detail('A')
  assert.match(await first, /不匹配/)
  status = 'ready'
  const second = send()
  await detail('A')
  assert.match(await second, /身份变化/)
  const third = send()
  await wait(0)
  events.get('agent/disposed')({ agent: agents[0] })
  assert.match(await third, /取消/)
})

for (const targetType of ['user', 'group']) {
  for (const media of ['image', 'file']) {
    test('compose ' + media + ' for ' + targetType + ' shows only basename and binds attachment to approval', async t => {
      const name = media === 'file' ? '评审 A&B.pdf' : '设计图 (2).png'
      const source = (process.platform === 'win32' ? 'D:/private-dir/' : '/private-dir/') + name
      const key = 'a'.repeat(64)
      const kind = targetType === 'group' ? 'group' : 'person'
      const calls = []
      const { service, agents, detail, choose } = await host(t, undefined, {}, async (_, argv, input, env) => {
        calls.push(argv[0])
        if (argv[0] === 'status') {
          assert.equal(input, source)
          assert.equal(env.ML_MESSAGE_PREVIEW, media)
          return { ...identity, status: 'ready', attachment_name: name, attachment_key: key }
        }
        if (argv[0] === 'search') return { ...identity, status: 'success', type: kind, items: [{ name: '测试', id: '002' }] }
        assert.deepEqual(argv, ['send', targetType, '002', '--sender-uid', '0001', '--' + media, source])
        assert.equal(input, undefined)
        const frame = messageFrame({ mode: 'send', text: '', rows: [], kind: targetType, target: '002',
          tool: 'Demo', ticket: env.ML_MESSAGE_TICKET, uid: '0001', environment: 'pro', configId: 'config',
          attachmentType: media, attachmentName: name, attachmentKey: key })
        for (const invalid of [{ attachmentKey: 'b'.repeat(64) }, { attachmentName: 'other.pdf' },
          { attachmentType: media === 'file' ? 'image' : 'file' }, { text: 'unexpected' }]) {
          const socket = messageSocket(t, { ...frame, ...invalid })
          const [answer] = await Promise.race([once(socket, 'data'), once(socket, 'end')])
          assert.equal(answer, undefined)
        }
        const socket = messageSocket(t, frame)
        assert.equal(JSON.parse((await once(socket, 'data'))[0]).action, 'confirm')
        return { ...identity, status: 'sent', message_ids: ['M2'] }
      })
      const done = messageTool(() => service).execute({ receiver: '测试', receiver_type: kind, [media]: source }, { agent: agents[0] })
      const card = await settled(detail)
      assert.equal(card.query.attachmentName, name)
      assert.equal(card.query.attachmentType, media)
      assert.equal(card.query.text, '')
      assert.doesNotMatch(JSON.stringify(card), /private-dir|a{64}/)
      const confirm = actionFor(card, 'confirm', { choiceId: card.query.rows[0].choiceId, all: false })
      assert.equal((await choose({ ...confirm, all: true })).status, 403)
      assert.equal((await choose({ ...confirm, action: 'member', keyword: 'X' })).status, 403)
      assert.ok((await choose(confirm)).ok)
      assert.equal((await choose(confirm)).status, 403)
      assert.match(await done, /M2/)
      assert.deepEqual(calls, ['status', 'search', 'send'])
    })
  }
}

test('message tool rejects missing, mixed, remote and relative attachment inputs', async () => {
  const tool = messageTool(() => assert.fail('invalid input must not launch a job'))
  for (const args of [{}, { file: '' }, { image: null }, { text: 'x', file: '/a' }, { file: '/a', image: '/b' },
    { image: 'a.png' }, { file: 'https://example.org/file' }, { file: '//host/share/a' }, { file: ['a'] }]) {
    assert.match(await tool.execute(args, {}), /无效/)
  }
})

for (const kind of ['person','group']) {
  test('saved ' + kind + ' through the confirmation pipe: search, rename, reuse, refresh, remove', async t => {
    const root = await mkdtemp(join(tmpdir(), 'message-test-'))
    t.after(() => rm(root, { recursive: true, force: true }))
    const calls = []
    let status = 'sent', name = '原名称'
    const { service, agents, detail, choose } = await host(t, undefined, {}, async (_, argv, text, env) => {
      calls.push(argv[0])
      if (argv[0] === 'status') return { ...identity, status: 'ready' }
      if (argv[0] === 'search') return { ...identity, type: kind, status: 'success', items: [{ id: '0012', name }] }
      assert.equal(argv[2], '0012')
      assert.equal(argv[1], kind === 'person' ? 'user' : 'group')
      const socket = messageSocket(t, messageFrame({ mode: 'send', target: '0012', kind: argv[1], text, rows: [],
        tool: 'Demo', ticket: env.ML_MESSAGE_TICKET, uid: '0001', environment: 'pro', configId: 'config' }))
      assert.equal(JSON.parse((await once(socket, 'data'))[0]).action, 'confirm')
      return { ...identity, status, message_ids: status === 'sent' ? ['M5'] : [] }
    }, root)
    const data = async () => JSON.parse(await readFile(join(root, 'message', 'Demo', 'pro', '0001.json'), 'utf8'))[kind + 's']
    const start = (receiver, receiver_type = kind) => service.compose({ receiver, receiver_type, text: '私密正文' }, { agent: agents[0] })
    const post = async (item, action, fields) => assert.ok((await choose(actionFor(item, action, fields))).ok)
    let done = start('原名称')
    const first = await settled(detail)
    assert.equal(first.query.online, true)
    await post(first, 'confirm', { all: false, choiceId: first.query.rows[0].choiceId })
    assert.match(await done, /M5/)
    assert.equal((await data())[0].send_count, 1)
    assert.doesNotMatch(JSON.stringify(await data()), /私密正文/)
    done = start('原名称')
    let card = await settled(detail)
    const old = card.query.initialChoice
    assert.equal(old, card.query.saved[kind][0].choiceId)
    assert.equal((await choose(actionFor(card, 'remove', { choiceId: '0012', kind }))).status, 403)
    await post(card, 'rename', { kind, choiceId: old, remark: '常用' })
    card = await settled(detail)
    assert.equal(card.query.saved[kind][0].remark, '常用')
    assert.equal((await choose(actionFor(card, 'confirm', { choiceId: old, all: false }))).status, 403)
    await post(card, 'cancel')
    await done
    done = start('常用', 'unknown')
    card = await settled(detail)
    assert.equal(card.query.kind, kind)
    await post(card, 'confirm', { all: false, kind, choiceId: card.query.initialChoice })
    assert.match(await done, /M5/)
    assert.deepEqual(calls, ['status','search','send','send'])
    for (status of ['send_failed','send_unknown']) {
      done = start('0012')
      card = await settled(detail)
      await post(card, 'confirm', { all: false, kind, choiceId: card.query.initialChoice })
      await done
      assert.equal((await data())[0].send_count, 2)
    }
    status = 'sent'
    name = '新名称'
    done = start('常用')
    await post(await settled(detail), 'search', { keyword: name, kind })
    card = await settled(detail)
    await post(card, 'confirm', { all: false, choiceId: card.query.rows[0].choiceId })
    assert.match(await done, /M5/)
    const [updated] = await data()
    assert.equal(updated.name, name)
    assert.equal(updated.remark, '常用')
    assert.equal(updated.send_count, 3)
    done = start('')
    card = await settled(detail)
    await post(card, 'remove', { choiceId: card.query.saved[kind][0].choiceId, kind })
    card = await settled(detail)
    assert.deepEqual(card.query.saved[kind], [])
    await post(card, 'cancel')
    await done
    assert.deepEqual(await data(), [])
  })
}

async function warmHost(t, run) {
  const root = await mkdtemp(join(tmpdir(), 'fast-card-'))
  t.after(() => rm(root, {recursive:true, force:true}))
  await identityCache(root, identity)
  await recipientStore(root, identity).sent('group', { cells: ['0007', '测试组', '0002'] })
  return { root, ...await host(t, undefined, {}, run, root) }
}

test('preloaded card makes no CLI calls before confirm and refuses a changed identity', async t => {
  let calls = 0
  const { root, service, agents, detail, choose } = await warmHost(t, async (_, args, input, env) => {
    calls++
    assert.equal(args[0], 'send')
    assert.equal(env.ML_MESSAGE_ENVIRONMENT, identity.environment)
    return { ...identity, status:'auth_unknown', uid:'0099' }
  })
  const done = service.compose({ text:'hello', receiver:'测试组' }, { agent: agents[0] })
  const item = await settled(detail)
  assert.equal(calls, 0)
  assert.equal(item.query.kind, 'group')
  await choose(actionFor(item, 'confirm', { choiceId:item.query.initialChoice, all:false }))
  assert.match(await done, /身份变化/)
  assert.equal(calls, 1)
  assert.equal(await identityCache(root), null)
})

test('expired login on cached send reopens login and requires a fresh choice before sending', async t => {
  const calls = []
  const { service, agents, detail, choose } = await warmHost(t, async (_, args) => {
    calls.push(args[0])
    return { ...identity, status: ['not_authenticated','login_success','ready'][calls.length-1] }
  })
  const done = service.compose({ text:'hello', receiver:'测试组' }, { agent:agents[0] })
  const before = await settled(detail)
  await choose(actionFor(before,'confirm',{ choiceId:before.query.initialChoice, all:false }))
  const prompt = await settled(detail)
  assert.equal(prompt.query.prompt,'login')
  await choose(actionFor(prompt,'login'))
  const fresh = await settled(detail)
  assert.equal(fresh.query.text,'hello')
  assert.ok(fresh.query.initialChoice)
  assert.notEqual(fresh.query.initialChoice,before.query.initialChoice)
  assert.equal((await choose(actionFor(fresh,'confirm',{choiceId:before.query.initialChoice,all:false}))).status,403)
  assert.deepEqual(calls,['send','login','status'])
  await choose(actionFor(fresh,'cancel'))
  await done
})

test('cached file card exposes rows before hashing finishes but blocks early approval', async t => {
  let release
  const preview = new Promise(resolve => { release = resolve })
  const { service, agents, detail, choose } = await warmHost(t, async (_, args, input, env) => {
    assert.equal(env.ML_MESSAGE_PREVIEW_ONLY,'1')
    assert.equal(args[0],'status')
    await preview
    return { ...identity, status:'attachment_ready', attachment_key:'a'.repeat(64), attachment_name:'report.pdf' }
  })
  const done = service.compose({ file:join(tmpdir(),'report.pdf'), receiver:'测试组' }, { agent:agents[0] })
  const card = await settled(detail)
  assert.ok(card.query.initialChoice)
  assert.equal(card.query.checkingAttachment,true)
  assert.equal((await choose(actionFor(card,'confirm',{ choiceId:card.query.initialChoice,all:false }))).status,403)
  release()
  await wait(5)
  const after = await settled(detail)
  assert.equal(after.query.checkingAttachment,false)
  assert.equal(after.nonce,card.nonce)
  await choose(actionFor(after,'cancel'))
  await done
})
