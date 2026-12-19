import test from 'node:test'
import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { createConnection } from 'node:net'
import { once } from 'node:events'
import { setTimeout as wait } from 'node:timers/promises'
import { startConfirmation } from '../confirmation.js'

const base = '/api/wiserec-cli/confirmations'
const path = process.platform === 'win32' ? String.raw`\\.\pipe\wiserec-test-` + randomUUID() : '/tmp/wiserec-test-' + randomUUID()
function probe(sessionId, environment = 'sit', overrides = {}) {
  const socket = createConnection(path)
  const confirmationId = randomUUID()
  socket.setEncoding('utf8')
  const result = new Promise((resolve, reject) => {
    let output = ''
    socket.on('data', chunk => { output += chunk })
    socket.on('error', reject)
    socket.on('close', () => resolve(output ? JSON.parse(output).decision : 'closed'))
  })
  socket.write(JSON.stringify({
    protocol: 'dsh-confirm-v1', confirmationId, sessionId, environment,
    username: 'alice', businessId: 'business-a', tenant: '示例', platform: 'wiserec',
    type: 'java', name: 'demo', version: '', allBusiness: true, page: 1, size: 10, ...overrides,
  }) + '\n')
  return { socket, result }
}

async function host(t, timeout, colors) {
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
  }, path, timeout, colors)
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
  return { stop, summary, list, agents, events, detail, decide: body => request('/decide', body) }
}

test('concurrent requests, isolated decisions, busy, nonce and replay', async t => {
  const { list, detail, decide } = await host(t)
  const a = probe('A', 'product')
  const b = probe('B')
  const first = await detail('A')
  const second = await detail('B')
  assert.equal(first.query.environment, 'product')
  assert.equal(first.query.allBusiness, true)
  assert.equal(first.query.businessId, 'business-a')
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
  await b.result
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
  for (const overrides of [{ name: 'bad\nvalue' }, { size: 201 }, { protocol: 'unknown' }]) {
    assert.equal(await probe('A', 'custom', overrides).result, 'closed')
    assert.deepEqual(await list(), [])
  }
  const request = probe('A', 'custom')
  const item = await detail('A')
  agents[0].status = 'idle'
  assert.equal((await decide({ ...item, decision: 'approved' })).status, 409)
  assert.equal(await request.result, 'cancelled')
})

test('Go client exchanges legacy and dynamic approvals, with ancestor verification on Windows', {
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
  assert.equal(item.query.platform, 'mlops')
  assert.equal(item.query.page, 2)
  assert.equal(item.query.allBusiness, true)
  assert.equal((await decide({ ...item, decision: 'approved' })).status, 200)
  const next = await detail('A')
  assert.equal(next.query.command.join(' '), 'ml train cancel task --yes')
  assert.deepEqual(next.query.items, ['run1', 'run2'])
  const { sessionId, confirmationId, nonce } = next
  assert.equal((await decide({ sessionId, confirmationId, nonce, decision: 'approved' })).status, 200)
  await client
})

test('native card uses configured tones and canonical query flags only', async t => {
  const { detail, decide } = await host(t, 60000, { 'custom-west': 'danger' })
  const a = probe('A', 'custom-west', {
    name: "O'Brien data", version: '-rc', explicit: ['page', 'type'], output: 'agent',
    command: 'ignore this', tone: 'success',
  })
  const first = await detail('A')
  assert.equal(first.query.tone, 'danger')
  assert.deepEqual(first.query.command, [
    'ml component-pkg list', "--name 'O''Brien data'", '--version=-rc', '--type java', '--page 1', '-A', '--agent',
  ])
  await decide({ ...first, decision: 'rejected' })
  assert.equal(await a.result, 'rejected')
  const b = probe('B', 'constructor', { name: '', allBusiness: false, type: 'mix', size: 50, output: 'JSON' })
  const second = await detail('B')
  assert.equal(second.query.tone, 'neutral')
  assert.deepEqual(second.query.command, ['ml component-pkg list', '--type mix', '--page-size 50', '-o json'])
  await decide({ ...second, decision: 'approved' })
  assert.equal(await b.result, 'approved')
  assert.equal(await probe('A', 'qa', { output: 'invalid' }).result, 'closed')
  assert.equal(await probe('A', 'qa', { explicit: ['token'] }).result, 'closed')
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
