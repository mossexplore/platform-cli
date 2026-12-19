import test from 'node:test'
import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { createConnection } from 'node:net'
import { once } from 'node:events'
import { setTimeout as wait } from 'node:timers/promises'
import { startConfirmation } from '../confirmation.js'

const base = '/api/wiserec-cli/confirmations'
const path = process.platform === 'win32' ? String.raw`\\.\pipe\wiserec-test-` + randomUUID() : '/tmp/' + randomUUID()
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
  t.after(service.stop)
  function request(suffix, body) {
    const url = new URL('http://test' + base + suffix)
    const route = routes.get(url.pathname)
    return route.fetch(new Request(url, body && {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
    }))
  }
  const list = async () => (await request('')).json()
  async function detail(id) {
    for (let i = 0; i < 200; i++) {
      const item = await (await request('/detail?sessionId=' + id)).json()
      if (item) return item
      await wait(10)
    }
    throw Error('missing card for ' + id)
  }
  return { list, agents, events, detail, decide: body => request('/decide', body) }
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

test('Windows Go client verifies the Node ancestor and receives one approval', {
  skip: process.platform !== 'win32', timeout: 120000,
}, async t => {
  const { execFile } = await import('node:child_process')
  const { promisify } = await import('node:util')
  const { fileURLToPath } = await import('node:url')
  const { list, detail, decide } = await host(t)
  const client = promisify(execFile)('go', [
    'test', '-count=1', '-run', '^TestWindowsPluginPipe$', './internal/command',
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
