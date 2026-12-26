import { execFile } from 'node:child_process'
import { access } from 'node:fs/promises'
import { isAbsolute, join, win32 } from 'node:path'
import { upgradeReason } from './upgrade.js'

export const protocol = 'dsh-keepalive-v1'
const sessionVariables = new Set(['DSH_SHELL', 'DSH_SESSION_ID', 'ML_SESSION_ID'])
const requestIdPattern = /^[a-z0-9-]{1,64}$/i

export function hostEnvironment(environment) {
  return Object.fromEntries(Object.entries(environment).filter(([key]) => !sessionVariables.has(key.toUpperCase())))
}

function execute(binary, args, { timeout, signal, input, sessionID, messageEnv, acceptErrorResponse = false, upgrade = false, installer = false, maxBuffer = 16 * 1024 }) {
  const env = hostEnvironment(process.env)
  if (messageEnv) Object.assign(env, messageEnv)
  if (sessionID !== undefined) {
    for (const key of Object.keys(env)) {
      if (key.toUpperCase() === 'ML_HISTORY') delete env[key]
    }
    env.DSH_SHELL = '1'
    env.DSH_SESSION_ID = sessionID
    env.ML_HISTORY = '0'
  }
  return new Promise((resolve, reject) => {
    const child = execFile(binary, args, {
      timeout, signal, windowsHide: !installer, encoding: 'utf8', maxBuffer,
      env,
    }, (error, stdout, stderr) => {
      if (error && upgrade) {
        const reason = signal?.aborted ? 'cancelled' : error.killed ? 'timeout' :
          upgradeReason(stderr) || upgradeReason(error.code) || upgradeReason(stdout) || 'invocation_failed'
        const failure = new Error(reason)
        if (Number.isInteger(error.code)) failure.exitCode = error.code
        reject(failure)
        return
      }
      if (error && !(acceptErrorResponse && Number.isInteger(error.code) && stdout && !signal?.aborted)) {
        if (args[0] === 'context' && error.code === 2 && /unknown (?:shorthand )?flag/.test(stderr)) {
          reject(new Error('incompatible_cli'))
          return
        }
        const reason = signal?.aborted ? 'cancelled' : error.killed ? 'timeout' : 'invocation_failed'
        reject(new Error(reason))
      } else {
        resolve(stdout)
      }
    })
    child.stdin?.on('error', () => {})
    child.stdin?.end(input)
  })
}

async function registeredCLI(environment, signal) {
  const root = environment.SystemRoot
  if (!root || !isAbsolute(root)) throw new Error('msi_missing')
  const output = await execute(join(root, 'System32', 'reg.exe'), [
    'query', 'HKCU\\Software\\WiseRec\\CLIGo', '/v', 'Path', '/reg:64',
  ], { timeout: 4000, signal, upgrade: true }).catch(error => {
    if (error.message === 'invocation_failed') error.message = 'msi_missing'
    throw error
  })
  const folder = /^\s*Path[ \t]+REG_SZ[ \t]+([^\r\n]+)/im.exec(output)?.[1]?.trim()
  if (!folder || !isAbsolute(folder)) throw new Error('msi_missing')
  return join(folder, 'ml.exe')
}

export function assertMSIPath(actual, installed) {
  if (!actual || !installed || !win32.isAbsolute(actual) ||
      win32.normalize(actual).toLowerCase() !== win32.normalize(installed).toLowerCase()) throw new Error('msi_path')
}

export async function verifyMSIPath(actual, signal) {
  if (process.platform !== 'win32') throw new Error('msi_missing')
  const installed = await registeredCLI(process.env, signal)
  assertMSIPath(actual, installed)
  return installed
}

export async function findCLI(configured, environment = process.env, platform = process.platform) {
  if (configured) return checkExecutable(configured)
  if (platform !== 'win32') throw new Error('missing_cli')
  try {
    return await checkExecutable(await registeredCLI(environment))
  } catch {
    // A portable installation can still use an explicit path.
  }
  const local = environment.LOCALAPPDATA
  if (local && isAbsolute(local)) {
    return checkExecutable(join(local, 'Programs', 'WiseRecCLIGo', 'ml.exe'))
  }
  throw new Error('missing_cli')
}

async function checkExecutable(path) {
  try {
    await access(path)
    return path
  } catch (error) {
    throw new Error(error.code === 'ENOENT' || error.code === 'ENOTDIR' ? 'missing_cli' : 'cli_access_failed')
  }
}

function parseResponse(stdout) {
  try {
    const result = JSON.parse(stdout)
    if (result && typeof result === 'object' && !Array.isArray(result)) return result
  } catch {
    // The child may return malformed output or no compatible protocol.
  }
  throw new Error('invalid_response')
}

export async function confirmationPipe(mlPath, signal) {
  const binary = await findCLI(mlPath)
  const stdout = await execute(binary, ['auth', 'ping', 'tick', '--capabilities'], { timeout: 6000, signal })
  const capability = parseResponse(stdout)
  const path = capability.confirm_pipe
  if (capability.protocol !== protocol ||
      capability.confirm_protocol !== 'dsh-confirm-v1' ||
      typeof path !== 'string' ||
      !/^\\\\\.\\pipe\\wiserec-dsh-confirm-S-1-(?:\d+-)*\d+$/.test(path)) throw new Error('incompatible_cli')
  return path
}

export async function readCLIContext(sessionID, mlPath, signal, upgrade = false) {
  const binary = await findCLI(mlPath)
  const stdout = await execute(binary, ['context', '-o', 'json'], { timeout: 6000, signal, sessionID, upgrade })
  const context = parseResponse(stdout)
  if (['会话 ID', '当前环境', '登录状态', '当前租户', '当前业务'].some(key => typeof context[key] !== 'string')) {
    throw new Error('invalid_response')
  }
  if (context['会话 ID'] !== sessionID) throw new Error('session_mismatch')
  return context
}

export function createRunner(config) {
  let connection
  return async (action, hostID, sessionID, signal) => {
    if (!connection) {
      const binary = await findCLI(config.mlPath)
      const stdout = await execute(binary, ['auth', 'ping', 'tick', '--capabilities'], { timeout: 6000, signal })
      const capability = parseResponse(stdout)
      if (capability.protocol !== protocol || !Number.isSafeInteger(capability.budget_ms) ||
          capability.budget_ms < 1000 || capability.budget_ms > 240_000) {
        throw new Error('incompatible_cli')
      }
      const timeout = capability.budget_ms + 5000
      if (config.timeoutSeconds && config.timeoutSeconds * 1000 < timeout) {
        throw new Error('invalid_timeout')
      }
      connection = { binary, timeout: config.timeoutSeconds ? config.timeoutSeconds * 1000 : timeout }
    }
    try {
      const stdout = await execute(connection.binary, ['auth', 'ping', 'tick', '--json'], {
        timeout: connection.timeout, signal, acceptErrorResponse: true,
        input: JSON.stringify({ protocol, action, host_id: hostID, session_id: sessionID }),
      })
      const result = parseResponse(stdout)
      if (result.protocol !== protocol || typeof result.state !== 'string') throw new Error('invalid_response')
      return {
        state: result.state,
        env: result.env,
        lastConfirmed: result.last_confirmed_at,
        nextAttempt: result.next_attempt,
        retryPending: result.retry_pending === true,
        contextChanged: result.context_changed === true,
        requestID: typeof result.request_id === 'string' && requestIdPattern.test(result.request_id) ? result.request_id : '',
      }
    } catch (error) {
      if (!signal?.aborted) connection = undefined
      throw error
    }
  }
}

// Fixed argv only. Do not forward the CLI context, account, credentials or stderr to the UI.
export async function runLoginCLI(mlPath, sessionID, environment, signal) {
  const binary = await findCLI(mlPath)
  const list = environment === undefined
  const args = list ? ['env', 'list', '--agent'] : ['env', 'connect', environment, '--agent']
  const stdout = await execute(binary, args, {
    sessionID, signal, timeout: list ? 30000 : 600000, maxBuffer: 1024 * 1024,
  })
  const result = parseResponse(stdout)
  if (list && Array.isArray(result.items)) return result.items
  if (!list && result.environment === environment && result.loginStatus === '有效') {
    const { loginStatus, businessId, tenant, ready } = result
    return { environment, loginStatus, businessId, tenant, ready }
  }
  throw new Error('invalid_response')
}

// Only fixed operations are available to the session tools. Never accept a command line.
export async function runSessionCLI(mlPath, sessionID, signal, operation, target = {}) {
  const { department, tenant, team, environment } = target
  const commands = {
    ping: ['auth', 'ping', 'status'],
    environment: ['env', 'use', environment],
    catalog: ['business', 'list'],
    match: ['business', 'use', tenant],
    select: ['business', 'use', '--department', department, '--tenant', tenant, ...(team ? ['--team', team] : [])],
    refresh: ['business', 'refresh'],
    check: ['upgrade', '--check'],
    upgrade: ['upgrade'],
    force: ['upgrade', '--force'],
    version: ['--version'],
  }
  const args = commands[operation]
  if (!Array.isArray(args) || [department, tenant, team, environment].some(value =>
    value !== undefined && (typeof value !== 'string' || !value.trim() || /^\s*-|[\p{Cc}\p{Cf}]/u.test(value)))) {
    throw new Error('invalid_target')
  }
  const binary = await findCLI(mlPath)
  if (operation === 'version') {
    const text = await execute(binary, args, { sessionID, signal, timeout: 6000, upgrade: true })
    return /^ml (\d+\.\d+\.\d+(?:\.\d+)?)$/.exec(text.trim())?.[1]
  }
  const installer = operation === 'upgrade' || operation === 'force'
  if (installer) await verifyMSIPath(binary, signal)
  const stdout = await execute(binary, [...args, '--agent'], {
    installer, upgrade: installer || operation === 'check',
    sessionID, signal, timeout: ['refresh', 'upgrade', 'force'].includes(operation) ? 600000 : 60000,
    maxBuffer: 8 * 1024 * 1024, acceptErrorResponse: true,
  })
  return parseResponse(stdout)
}

export async function runMessageCLI(path, sessionID, args, input, messageEnv, signal) {
  const binary = await findCLI(path)
  const timeout = args[0] === 'install' ? 660000 : args[0] === 'login' ? 360000 : 150000
  const raw = await execute(binary, ['message', ...args, '--agent'], {
    sessionID, signal, input, timeout, messageEnv, acceptErrorResponse: true, maxBuffer: 1024 * 1024,
  })
  return JSON.parse(raw)
}
