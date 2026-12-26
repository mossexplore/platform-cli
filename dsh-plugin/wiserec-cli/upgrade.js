import { addAbortListener } from 'node:events'
import { randomUUID } from 'node:crypto'
import { mkdir, readFile, rename, writeFile } from 'node:fs/promises'
import { dirname, isAbsolute, join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'

const stages = {
  history: '检查已有任务', context: '读取会话', check: '检查版本', path: '核验 MSI 安装路径', confirm: '等待确认',
  approved: '确认后复核会话', draining: '等待后台命令结束', execute: '启动升级命令',
  handoff: '接收安装任务', recover: '恢复安装任务', starting: '启动安装程序',
  waiting_install: '等待用户安装', checking_version: '安装程序检查版本', verify: '复核实际版本',
  success: '安装成功', current: '无需安装', available: '有可用更新', newer: '禁止降级',
  canceled: '已取消', restart_required: '需要重启', failed: '安装失败', unknown: '结果未确认',
}
const errors = {
  missing_cli: '未找到 WiseRec CLI，请检查安装路径',
  msi_missing: '未找到当前用户的 MSI 安装记录，请使用 Windows x64 MSI 安装',
  msi_path: '当前 ml.exe 与 MSI 安装路径不一致，请检查插件 mlPath 和 where.exe ml',
  invalid_response: 'CLI 未返回有效的 JSON 结果',
  session_mismatch: 'CLI 返回的会话与当前会话不一致',
  session_changed: '会话状态已变化',
  timeout: '等待超时，请检查安装窗口及任务状态',
  cli_access_failed: '无法访问 CLI 文件',
  permission: '访问被拒绝，请检查当前用户权限',
  busy: '其他 CLI 进程仍在运行，请先结束相关任务',
  locked: '文件正在使用，请检查保活进程及其他安装任务',
  download: '升级包下载失败，请核对网络和推荐版本的下载配置',
  package: 'MSI 安装包校验失败，请检查产品、架构和版本',
  desktop: '请在 Windows 交互桌面上运行安装程序',
  state: '无法读写或核实升级任务状态，请检查安装窗口',
  launch: '无法启动 Windows 升级进程，请检查 PowerShell 和安装权限',
  mismatch: '版本复核不一致，请用 where.exe ml 检查安装路径',
  policy: '权限服务拒绝或版本策略不允许此次操作',
  login: '请先登录环境并绑定业务',
  installer: '安装未完成，请查看 Windows Installer 日志',
  invocation_failed: 'CLI 命令执行失败，未识别到具体原因',
}

// CLI stderr and installer messages can contain credentials, signed URLs and local paths.
// Map known failures to fixed descriptions before crossing the runner boundary.
export function upgradeReason(message) {
  const rules = [
    [/路径.*不一致|默认命令指向|默认版本不匹配/, 'msi_path'],
    [/MSI 安装记录|无法确认.*MSI 安装路径/, 'msi_missing'],
    [/其他 Go CLI|后台保活进程|CLI 尚未退出/, 'busy'],
    [/已有升级在运行|being used by another process|sharing violation|文件被占用/i, 'locked'],
    [/PERMISSION_DENIED|CLI_VERSION_BLOCKED|USER_CONFIRMATION_REJECTED|禁止降级/, 'policy'],
    [/AUTH_REQUIRED|AUTH_EXPIRED|BUSINESS_NOT_BOUND|ENV_NOT_BOUND/, 'login'],
    [/Access is denied|permission denied|拒绝访问|访问被拒绝|EACCES|EPERM/i, 'permission'],
    [/安装包验证|安装包文件名|包内版本|升级包版本|安装包与推荐版本/, 'package'],
    [/下载|升级说明地址|256 MiB|NETWORK_ERROR/, 'download'],
    [/交互桌面/, 'desktop'], [/任务状态文件/, 'state'], [/PowerShell|启动 Windows 升级进程/i, 'launch'],
  ]
  return rules.find(([pattern]) => pattern.test(message))?.[1]
}

const version = value => typeof value === 'string' && /^\d+\.\d+\.\d+(\.\d+)?$/.test(value)
  ? value.split('.').map(Number).concat(0).slice(0, 4).join('.') : null
const uuid = /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/
const uncertain = '尚未确认安装结果，请检查安装窗口和 CLI 版本，不要重复启动升级。'

export function upgradeFields(source) {
  const fields = {}
  if (['check', 'upgrade', 'force', 'status'].includes(source.action)) fields.action = source.action
  if (Object.hasOwn(stages, source.stage)) fields.stage = source.stage
  if (Object.hasOwn(errors, source.reason)) fields.reason = source.reason
  for (const key of ['current_version', 'recommended_version', 'actual_version']) {
    if (version(source[key])) fields[key] = source[key]
  }
  for (const key of ['requestID', 'task_id']) {
    if (typeof source[key] === 'string' && uuid.test(source[key])) fields[key] = source[key]
  }
  if (Number.isSafeInteger(source.exit_code)) fields.exit_code = source.exit_code
  return fields
}

// One coordinator per plugin host. Defer new background probes and drain existing
// ones without killing a process while it is writing CLI state.
export function createUpgradeControl(log = () => {}, marker) {
  let resume, paused, pending
  const running = new Set()
  return {
    get paused() { return Boolean(paused) },
    wrap(run) {
      return async (...args) => {
        const signal = args.at(-1)
        while (paused) {
          signal.throwIfAborted()
          let listener
          const cancelled = new Promise((_, reject) => {
            listener = addAbortListener(signal, () => reject(signal.reason))
          })
          try { await Promise.race([paused, cancelled]) } finally { listener[Symbol.dispose]() }
          signal.throwIfAborted()
        }
        const work = run(...args)
        running.add(work)
        try { return await work } finally { running.delete(work) }
      }
    },
    async pause(signal) {
      if (paused) throw new Error('busy')
      paused = new Promise(resolve => { resume = resolve })
      await Promise.allSettled([...running])
      signal.throwIfAborted()
    },
    resume() {
      resume?.()
      paused = resume = undefined
    },
    log,
    async previous() {
      if (pending || !marker) return pending
      try { return JSON.parse(await readFile(marker, 'utf8')) }
      catch (error) { if (error.code !== 'ENOENT') throw new Error('state') }
    },
    async remember(task, finished, trace) {
      const { task_id, current_version, recommended_version } = task
      pending = { task_id, current_version, recommended_version, finished }
      if (!marker) return
      try {
        await mkdir(dirname(marker), { recursive: true })
        const tmp = marker + '.' + process.pid + '.tmp'
        await writeFile(tmp, JSON.stringify(pending), { mode: 0o600 })
        await rename(tmp, marker)
      } catch { trace('handoff', { reason: 'state' }) }
    },
  }
}

function validTask(task, dir) {
  return typeof task?.task_id === 'string' && uuid.test(task.task_id) && dir && isAbsolute(dir) &&
    task.state_file === join(dir, 'upgrade-' + task.task_id + '.json') &&
    version(task.recommended_version) && version(task.current_version)
}

export async function verifyUpgrade(task, dir, call, signal, trace = () => {}) {
  if (!validTask(task, dir)) return uncertain
  const { task_id: id, state_file: file, recommended_version: target, current_version: current } = task
  let last
  while (!signal.aborted) {
    let state
    try { state = JSON.parse((await readFile(file, { encoding: 'utf8', signal })).replace(/^\uFEFF/, '')) }
    catch { return uncertain }
    if (state?.task_id !== id || version(state.current_version) !== version(current) ||
        version(state.recommended_version) !== version(target)) return uncertain
    const { status, msi_exit_code: exit_code } = state
    if (status === 'failed') {
      const reason = upgradeReason(state.message) || 'installer'
      trace('failed', { reason, exit_code })
      return '安装失败，' + errors[reason] + (Number.isInteger(exit_code) ? '（MSI 退出码 ' + exit_code + '）' : '') + '。不要自动重试。'
    }
    if (status === 'restart_required' || status === 'canceled') {
      trace(status, { exit_code })
      return status === 'canceled' ? '用户已取消安装。' : '安装需要重启系统，重启后请复核 CLI 版本。'
    }
    if (status === 'success' && exit_code === 0 && version(state.actual_version) === version(target)) {
      trace('verify')
      const actual = await call('version')
      if (version(actual) !== version(target)) {
        trace('verify', { reason: 'mismatch', actual_version: actual })
        return errors.mismatch + '。'
      }
      trace('success', { actual_version: actual, exit_code })
      return (version(current) === version(actual) ? '重装成功' : '升级成功') +
        '，原版本 ' + current + '，目标版本 ' + target + '，实际版本 ' + actual
    }
    if (!['starting', 'waiting_install', 'checking_version'].includes(status)) return uncertain
    if (status !== last) trace(status)
    last = status
    await delay(3000, undefined, { signal })
  }
  return uncertain
}

export async function runUpgrade(action, io) {
  const { control, signal, call, pick } = io
  const details = { requestID: randomUUID(), action }
  let stage, terminal = false, ownsPause = false
  function trace(next, extra = {}) {
    stage = next
    if (['success', 'failed', 'canceled', 'restart_required'].includes(stage) || extra.reason === 'mismatch') terminal = true
    io.progress?.(stages[stage])
    try { control.log('cli_upgrade', upgradeFields({ ...details, stage, ...extra })) } catch { /* diagnostics are optional */ }
  }
  async function pause() {
    trace('draining')
    signal.throwIfAborted()
    if (control.paused || !io.canPause()) throw new Error('busy')
    ownsPause = true
    await control.pause(signal)
  }
  const cancelled = () => trace(ownsPause ? 'unknown' : 'canceled')
  signal.addEventListener('abort', cancelled, { once: true })
  try {
    trace('context')
    const before = await io.context()
    const dir = before.状态目录
    let task
    if (action !== 'check') {
      trace('history')
      const previous = await control.previous()
      if (previous && (!previous.finished || action === 'status')) {
        if (!uuid.test(previous.task_id) || !dir) throw new Error('state')
        task = { ...previous, state_file: join(dir, 'upgrade-' + previous.task_id + '.json') }
        await pause()
        trace('recover')
      } else if (action === 'status') return '没有可恢复的插件升级任务，未启动安装。'
    }
    if (!task) {
      trace('check')
      const check = await call('check')
      if (check.error) throw new Error(upgradeReason(check.error.code) || upgradeReason(check.error.message) || 'invocation_failed')
      if (!version(check.current_version) || !version(check.recommended_version) ||
          !['current', 'newer', 'available'].includes(check.status)) throw new Error('invalid_response')
      const { current_version, recommended_version } = check
      Object.assign(details, { current_version, recommended_version })
      const summary = '当前版本 ' + current_version + '，推荐版本 ' + recommended_version
      if (action === 'check' || check.status === 'newer' || (check.status === 'current' && action !== 'force')) {
        trace(check.status)
        return summary + ({ available: '，有可用更新。', newer: '，当前版本更高，禁止降级。', current: '，无需升级。' })[check.status]
      }
      trace('path')
      await io.preflight?.(before)
      trace('confirm')
      const label = check.status === 'current' ? '强制重新安装 ' + recommended_version : '升级至 ' + recommended_version
      await pick('upgrade', [{ cells: [summary, label] }], false, before, () => trace('approved'))
      await pause()
      trace('execute')
      task = await call(action)
      if (task.error) throw new Error(upgradeReason(task.error.code) || upgradeReason(task.error.message) || 'invocation_failed')
      if (['current', 'newer'].includes(task.status)) {
        trace(task.status)
        return '无需升级，已保留当前版本。'
      }
      if (task.status !== 'starting' || !validTask(task, dir)) {
        trace('handoff')
        throw new Error('state')
      }
      await control.remember(task, false, trace)
    }
    if (!validTask(task, dir)) throw new Error('state')
    const { task_id, current_version, recommended_version } = task
    Object.assign(details, { task_id, current_version, recommended_version })
    trace('handoff')
    const result = await verifyUpgrade(task, dir, call, signal, trace)
    if (terminal && !signal.aborted) await control.remember(task, true, trace)
    else if (result === uncertain) trace('unknown', { reason: 'state' })
    return task.finished !== undefined ? '原安装任务：' + result : result
  } catch (err) {
    if (signal.aborted) return uncertain
    const reason = Object.hasOwn(errors, err.message) ? err.message : 'invocation_failed'
    const code = err.exitCode
    trace(stage, { reason, exit_code: code })
    return stages[stage] + '失败，' + errors[reason] + (Number.isInteger(code) ? '（退出码 ' + code + '）' : '') + '。不要自动重试。'
  } finally {
    signal.removeEventListener('abort', cancelled)
    if (ownsPause) control.resume()
  }
}
