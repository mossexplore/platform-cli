import { test } from 'node:test'
import assert from 'node:assert/strict'
import { mkdtemp, readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { recipientStore, snapshot } from '../message-cache.js'

const identity = { tool_name: '通信 A', environment: 'demo', uid: '001' }
const contact = { cells: ['刘一', '00123', '服务部'] }
const group = { cells: ['00123', '示例小组', '0021'] }
async function setup(t) {
  const root = await mkdtemp(join(tmpdir(), 'recipients-'))
  t.after(() => rm(root, { recursive: true, force: true }))
  return { root, store: recipientStore(root, identity), path: join(root, 'message', '通信 A', 'demo', '001.json') }
}

test('isolate accounts, environments and tools, reject unsafe path segments', async t => {
  const { root, store, path } = await setup(t)
  await store.sent('person', contact)
  assert.equal(JSON.parse(await readFile(path, 'utf8')).persons[0].id, '00123')
  for (const field of Object.keys(identity)) {
    assert.deepEqual(await recipientStore(root, { ...identity, [field]: 'other' }).load(), { persons: [], groups: [] })
    for (const value of ['', undefined, '..', 'a/b', 'a\\b', 'NUL', 'x.', 'C:secret', ' abc', 'a\nb']) {
      assert.equal(recipientStore(root, { ...identity, [field]: value }), null)
    }
  }
})

test('concurrent sends persist counts, retain remarks and update only verified names', async t => {
  const { root, store } = await setup(t)
  const other = recipientStore(root, identity)
  await Promise.all([store.sent('person', contact), ...Array.from({length: 8}, () => other.sent('group', group))])
  await store.change('group', '00123', '  项目群  ')
  const saved = snapshot(await store.load()).group[0]
  await other.sent('group', { cells: ['00123', '新组名', '0033'] })
  await store.sent('group', saved)
  const data = await other.load()
  assert.equal(data.groups[0].send_count, 10)
  assert.equal(data.persons[0].send_count, 1)
  assert.equal(data.groups[0].remark, '项目群')
  assert.equal(data.groups[0].owner, '0033')
  assert.equal(data.groups[0].name, '新组名')
  assert.equal(JSON.stringify(snapshot(data)).includes('send_count'), false)
  await store.change('group', '00123', '')
  assert.equal((await store.load()).groups[0].remark, '')
  await store.change('group', '00123', null)
  await other.sent('group', saved)
  assert.equal((await store.load()).groups.length, 0)
  assert.equal((await store.load()).persons.length, 1)
})

test('rank by recency then count, regenerate per-card tokens', () => {
  const data = { persons: [[1,9],[2,1],[2,2]].map(([last_used_at,send_count], i) =>
    ({ last_used_at, send_count, id: String(i) })), groups: [] }
  const view = snapshot(data)
  assert.deepEqual(view.person.map(r => r.cells[1]), ['2','1','0'])
  assert.notEqual(view.person[0].choiceId, snapshot(data).person[0].choiceId)
})

test('corrupted JSON and invalid records are backed up without exposing candidates', async t => {
  const { store, path, root } = await setup(t)
  await store.sent('person', contact)
  for (const raw of ['{', '{"groups":[],"persons":[{}]}']) {
    await writeFile(path, raw)
    assert.deepEqual(await store.load(), { persons: [], groups: [] })
  }
  const files = await readdir(join(root, 'message', '通信 A', 'demo'))
  assert.equal(files.filter(name => name.endsWith('.bak')).length, 2)
  await store.sent('group', group)
  assert.equal((await store.load()).groups.length, 1)
})
