// Exercise the packaged runner against the actual Go binary without touching the user's CLI state.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

const bundle = resolve(process.argv[2])
const binary = resolve(process.argv[3])
const root = await mkdtemp(join(tmpdir(), 'wiserec-context-'))
try {
  Object.assign(process.env, { HOME: root, APPDATA: root, XDG_CONFIG_HOME: root,
    ML_SESSION_ID: 'unrelated', DSH_SESSION_ID: 'parent', DSH_SHELL: '1' })
  const { readCLIContext, confirmationPipe, runLoginCLI, runSessionCLI } = await import(pathToFileURL(join(bundle, 'runner.js')))
  const { environmentChoices } = await import(pathToFileURL(join(bundle, 'login.js')))
  const release = JSON.parse(await readFile(join(bundle, 'release.json'), 'utf8'))
  const capabilities = JSON.parse(execFileSync(binary, ['auth', 'ping', 'tick', '--capabilities'], { encoding: 'utf8' }))
  assert.equal(capabilities.confirm_protocol, 'dsh-confirm-v1')
  assert.equal(capabilities.confirm_protocol, release.confirm_protocol)
  if (process.platform === 'win32') assert.equal(await confirmationPipe(binary), capabilities.confirm_pipe)
  assert.deepEqual(release.cli_context_args, ['context', '-o', 'json'])
  for (const id of ['session-a', 'session-b']) {
    const rows = await runLoginCLI(binary, id, undefined, AbortSignal.timeout(10000))
    assert.deepEqual(environmentChoices(rows), []) // No credentials, so default visibility is insufficient.
    const ping = await runSessionCLI(binary, id, AbortSignal.timeout(10000), 'ping')
    assert.equal(ping.环境, '未绑定')
    assert.ok(ping.状态)
    assert.equal(await runSessionCLI(binary, id, AbortSignal.timeout(10000), 'version'), release.cli_version)
    const context = await readCLIContext(id, binary)
    assert.equal(context['会话 ID'], id)
    assert.equal(context['CLI 版本'], release.cli_version)
    assert.equal(context['当前环境'], '未绑定')
    assert.equal(context['上下文模式'], '会话隔离 (dsh)')
  }
} finally {
  await rm(root, { recursive: true, force: true })
}
