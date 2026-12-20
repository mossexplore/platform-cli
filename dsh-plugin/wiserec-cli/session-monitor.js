import { createHash } from 'node:crypto'
import { watch, watchFile, unwatchFile } from 'node:fs'
import { readdir } from 'node:fs/promises'
import { isAbsolute, join } from 'node:path'

// Some hosts expose the archive snapshot without publishing change events.
export function watchArchives(ctx) {
  const listeners = new Set()
  let archived = new Set()
  let available = false
  function sync() {
    let ids
    try { ids = (ctx.get ? ctx.get('workspaceRegistry') : ctx.workspaceRegistry)?.archivedSessionIds }
    catch { return } // Keep the last known snapshot while the registry restarts.
    if (!Array.isArray(ids)) return
    available = true
    if (ids.length === archived.size && ids.every(id => archived.has(id))) return
    const previous = archived
    archived = new Set(ids)
    for (const id of archived) if (!previous.has(id)) notify(id, true)
    for (const id of previous) if (!archived.has(id)) notify(id, false)
  }
  function notify(id, hidden) {
    for (const listener of listeners) listener(id, hidden)
  }
  sync()
  const timer = setInterval(sync, 2000)
  timer.unref()
  const off = ctx.on('workspace/session-archived', sync)
  return {
    get available() { return available },
    has: id => archived.has(id),
    subscribe(fn) { listeners.add(fn); return () => listeners.delete(fn) },
    stop() { clearInterval(timer); off(); listeners.clear() },
  }
}

// Match Go Paths.SessionFile without reading the contents of any CLI file.
function filename(id) {
  return createHash('sha256').update('dsh\0' + id).digest('hex').slice(0, 32) + '.json'
}

export function watchContextFiles(onSession, onCredentials) {
  const sessions = new Map()
  const watchers = new Map()
  const timers = new Map()
  let root, waiting
  function debounce(key, fn) {
    clearTimeout(timers.get(key))
    const timer = setTimeout(() => {
      timers.delete(key)
      fn()
    }, 500)
    timer.unref()
    timers.set(key, timer)
  }
  function listen(path, callback) {
    if (watchers.has(path)) return
    try {
      const watcher = watch(path, { persistent: false }, (_, name) => callback(name))
      watchers.set(path, watcher)
      watcher.on('error', () => {
        watcher.close()
        watchers.delete(path)
      })
    } catch { /* The first environment binding may still be pending. */ }
  }
  function listenSessions() {
    listen(join(root, 'sessions'), name => {
      const id = sessions.get(name)
      if (id) debounce(name, () => { if (sessions.get(name) === id) onSession(id) })
    })
  }
  function stopWaiting() {
    if (waiting) unwatchFile(waiting, created)
    waiting = undefined
  }
  function created(stat) {
    if (!waiting || !stat.isDirectory()) return
    stopWaiting()
    connect(root)
    // The first session may have been written before the watcher attached.
    debounce('sessions', () => {
      for (const id of sessions.values()) onSession(id)
    })
  }
  function connect(directory) {
    if (typeof directory !== 'string' || !isAbsolute(directory)) return
    if (root && root !== directory) close()
    root = directory
    listen(root, name => {
      if (name === 'credentials.json') debounce(name, onCredentials)
    })
    listenSessions()
    const path = join(root, 'sessions')
    // A read-only ml context does not create the state directory on first use.
    if (!watchers.has(path) && !waiting) {
      waiting = path
      watchFile(path, { persistent: false, interval: 1000 }, created)
    }
  }
  function close() {
    stopWaiting()
    for (const timer of timers.values()) clearTimeout(timer)
    for (const watcher of watchers.values()) watcher.close()
    timers.clear()
    watchers.clear()
  }
  return {
    connect, close,
    track(id) { sessions.set(filename(id), id) },
    forget(id) { sessions.delete(filename(id)) },
    async bound(ids) {
      if (!root) return []
      const files = new Set(await readdir(join(root, 'sessions')))
      return ids.filter(id => files.has(filename(id)))
    },
  }
}
