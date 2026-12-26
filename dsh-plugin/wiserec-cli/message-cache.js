import { lstat, mkdir, open, readFile, rename, rm, writeFile } from 'node:fs/promises'
import { isAbsolute, join } from 'node:path'
import { randomUUID } from 'node:crypto'
import { setTimeout as wait } from 'node:timers/promises'

const clean = s => typeof s === 'string' && !/[\p{Cc}\p{Cf}\p{Cs}]/u.test(s)
export const validRemark = s => clean(s) && s.length <= 128
const segment = s => clean(s) && s.trim() === s && s.length > 0 && s.length <= 128 &&
  !/[<>:"/\\|?*]|\.$/.test(s) && !/^(con|prn|aux|nul|com[1-9¹²³]|lpt[1-9¹²³]) *(?:\.|$)/i.test(s)
const recipientLimit = 100
const byRecency = (a, b) => b.last_used_at - a.last_used_at || b.send_count - a.send_count
const bucket = kind => kind === 'group' ? 'groups' : 'persons'
const empty = () => ({ persons: [], groups: [] })

function validList(rows, detail) {
  return Array.isArray(rows) && rows.every(r => r && clean(r.id) && r.id && !/^-|\s/.test(r.id) &&
    clean(r.name) && clean(r[detail]) && validRemark(r.remark) &&
    Number.isSafeInteger(r.last_used_at) && r.last_used_at >= 0 && Number.isSafeInteger(r.send_count) && r.send_count >= 0) &&
    new Set(rows.map(r => r.id)).size === rows.length
}

// Keep different DSH windows from overwriting each other's receipts or edits.
async function transaction(file, fn, valid = data => validList(data?.persons, 'department') && validList(data?.groups, 'owner'), initial = empty) {
  const lock = file + '.lock'
  let handle
  for (let i = 0; ; i++) {
    try { handle = await open(lock, 'wx', 0o600); break }
    catch (err) {
      if (err.code !== 'EEXIST' || i >= 50) throw err
      if (Date.now() - (await lstat(lock).catch(() => null))?.mtimeMs > 60000) await rm(lock, { force: true })
      await wait(20)
    }
  }
  const tmp = file + '.' + randomUUID() + '.tmp'
  try {
    let data = initial()
    try {
      const stat = await lstat(file)
      if (!stat.isFile()) throw Error('invalid cache path')
      const parsed = JSON.parse(await readFile(file, 'utf8'))
      if (!valid(parsed)) throw new SyntaxError()
      data = parsed
    } catch (err) {
      if (err instanceof SyntaxError) await rename(file, file + '.' + randomUUID() + '.bak')
      else if (err.code !== 'ENOENT') throw err
    }
    if (fn) {
      const next = fn(data)
      if (next === null) {
        await rm(file, { force: true })
        return null
      }
      if (next !== undefined) data = next
      await writeFile(tmp, JSON.stringify(data, null, 2) + '\n', { flag: 'wx', mode: 0o600 })
      await rename(tmp, file)
    }
    return data
  } finally {
    await handle.close()
    await rm(lock, { force: true })
    await rm(tmp, { force: true })
  }
}

// A previous identity locates the local list only. Sending still requires a live CLI identity.
const validIdentity = r => [r?.tool_name, r?.environment, r?.uid].every(segment) &&
  clean(r.config_id) && !!r.config_id && r.config_id.length <= 128 && !/\s/.test(r.config_id) &&
  (r.tool_stamp === undefined || typeof r.tool_stamp === 'string' && /^[0-9a-f]{64}$/.test(r.tool_stamp))

async function messageDir(root) {
  const dir = join(root, 'message')
  await mkdir(dir, { recursive: true, mode: 0o700 })
  if (!(await lstat(dir)).isDirectory()) throw Error('invalid cache directory')
  return dir
}

export async function identityCache(root, value) {
  if (!root || !isAbsolute(root)) return null
  const file = join(await messageDir(root), 'identity.json')
  if (value === undefined) {
    try {
      if (!(await lstat(file)).isFile()) return null
      const record = JSON.parse(await readFile(file, 'utf8'))
      return validIdentity(record) ? record : null
    } catch { return null }
  }
  if (value !== null && !validIdentity(value)) return null
  return transaction(file, () => {
    if (value === null) return null
    const { tool_name, environment, uid, config_id, tool_stamp } = value
    return { tool_name, environment, uid, config_id, tool_stamp }
  }, validIdentity, () => null)
}

export function recipientStore(root, { tool_name, environment, uid }) {
  if (!root || !isAbsolute(root) || ![tool_name, environment, uid].every(segment)) return null
  async function access(fn) {
    let dir = await messageDir(root)
    for (const part of [tool_name, environment]) {
      dir = join(dir, part)
      await mkdir(dir, { recursive: true, mode: 0o700 })
      if (!(await lstat(dir)).isDirectory()) throw Error('invalid cache directory')
    }
    return transaction(join(dir, uid + '.json'), fn)
  }
  return {
    load: () => access(),
    change: (kind, id, remark) => access(data => {
      const rows = data[bucket(kind)]
      const index = rows.findIndex(r => r.id === id)
      if (index < 0) throw Error('removed')
      if (remark === null) rows.splice(index, 1)
      else if (validRemark(remark)) rows[index].remark = remark.trim()
      else throw Error('invalid remark')
    }),
    sent: (kind, row) => access(data => {
      const rows = data[bucket(kind)]
      const [id, name, detail] = kind === 'group' ? row.cells : [row.cells[1], row.cells[0], row.cells[2]]
      let record = rows.find(r => r.id === id)
      if (!record) {
        if (row.saved) return // Removed in a different window.
        rows.push(record = { id, remark: '', send_count: 0 })
      }
      if (!row.saved) Object.assign(record, { name, [kind === 'group' ? 'owner' : 'department']: detail })
      record.last_used_at = Math.floor(Date.now() / 1000)
      record.send_count++
      if (rows.length > recipientLimit) {
        // Keep the current recipient even when every older entry has a remark.
        const others = rows.filter(r => r !== record)
        others.sort((a, b) => Number(!!b.remark) - Number(!!a.remark) || byRecency(a, b))
        data[bucket(kind)] = [record, ...others.slice(0, recipientLimit - 1)]
      }
    }),
  }
}

// Send only display fields and one-card choice tokens to the renderer.
export function snapshot(data) {
  const result = {}
  for (const kind of ['group', 'person']) {
    result[kind] = data[bucket(kind)].sort(byRecency)
      .map(r => ({ choiceId: randomUUID(), saved: true, remark: r.remark,
        cells: kind === 'group' ? [r.id, r.name, r.owner] : [r.name, r.id, r.department] }))
  }
  return result
}
