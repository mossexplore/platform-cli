import { test } from 'node:test'
import assert from 'node:assert/strict'
import { mkdtemp, readdir, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { identityCache, recipientStore, snapshot } from '../message-cache.js'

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

test('identity persists only display location and version markers, never credentials or content', async t => {
  const { root } = await setup(t)
  const expected = { ...identity, config_id: 'test', tool_stamp: 'a'.repeat(64) }
  await identityCache(root, { ...expected, token: 'private', text: 'private', path: 'private' })
  assert.deepEqual(await identityCache(root), expected)
  const file = join(root, 'message', 'identity.json')
  assert.doesNotMatch(await readFile(file, 'utf8'), /private/)
  for (const bad of ['{', '{}', JSON.stringify({ ...expected, uid: '../bad' })]) {
    await writeFile(file, bad)
    assert.equal(await identityCache(root), null)
  }
  await identityCache(root, expected)
  assert.deepEqual(await identityCache(root), expected)
  await identityCache(root, null)
  assert.equal(await identityCache(root), null)
})

test('each list is capped only after a successful send, preserving remarks, frequency ties and the new entry', async t => {
  const { store, path } = await setup(t)
  await store.load()
  const records = Array.from({length: 101}, (_, i) => ({
    name: 'name', id: String(i), remark: 'keep', department: '', last_used_at: i, send_count: 1,
  }))
  const groups = records.map(r => ({ ...r, owner: '' }))
  records[5].remark = records[6].remark = records[7].remark = ''
  records[7].send_count = 2
  records[7].last_used_at = 6
  await writeFile(path, JSON.stringify({ persons: records, groups }))
  await store.change('person', '1', '新备注')
  assert.equal((await store.load()).persons.length, 101)
  const { persons, groups: unchanged } = await store.sent('person', contact)
  assert.equal(unchanged.length, 101)
  assert.equal(persons.length, 100)
  assert.deepEqual(['0','5','6','7','00123'].map(id => persons.some(r => r.id === id)), [true,false,false,true,true])
  const trimmed = await store.sent('group', group)
  assert.equal(trimmed.groups.length, 100)
  assert.equal(trimmed.groups.some(r => ['0','1'].includes(r.id)), false)
  assert.ok(trimmed.groups.some(r => r.id === '00123'))
  await store.sent('group', group)
  assert.equal((await store.load()).groups.length, 100)
})
