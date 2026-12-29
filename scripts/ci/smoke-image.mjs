import { spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { setTimeout } from 'node:timers/promises'
import assert from 'node:assert/strict'

const [image, ...options] = process.argv.slice(2)
if (!image || image.startsWith('-')) {
  throw new Error('Usage: node scripts/ci/smoke-image.mjs IMAGE [--base-path /la-pluma-next/]')
}

function readOptions(args) {
  const parsed = { basePath: '/' }
  for (let index = 0; index < args.length; index += 1) {
    const option = args[index]
    if (option !== '--base-path') throw new Error(`Unknown option: ${option}`)
    const value = args[index + 1]
    if (!value || value.startsWith('-')) throw new Error(`${option} requires a value`)
    if (!value.startsWith('/')) throw new Error(`Base path must start with "/": ${value}`)
    parsed.basePath = value.endsWith('/') ? value : `${value}/`
    index += 1
  }
  return parsed
}

const { basePath } = readOptions(options)
const port = 3000
const token = 'ci-smoke-token'
const directory = mkdtempSync(join(tmpdir(), 'la-pluma-smoke-'))
const certificates = join(directory, 'certs')
const legacyData = join(directory, 'legacy-data')

function docker(args, timeout = 120_000) {
  return spawnSync('docker', args, { encoding: 'utf8', timeout, maxBuffer: 32 * 1024 * 1024 })
}

function checked(args, timeout) {
  const result = docker(args, timeout)
  if (result.error || result.status !== 0) {
    throw new Error(result.error?.message || result.stderr || result.stdout)
  }
  return result.stdout.trim()
}

function resolveRuntimeIdentity() {
  if (typeof process.getuid !== 'function' || typeof process.getgid !== 'function') {
    throw new Error('Smoke requires a POSIX host to mirror the container user')
  }
  return { uid: process.getuid(), gid: process.getgid() }
}

const runtimeIdentity = resolveRuntimeIdentity()

function startContainer(name, {
  dataDirectory,
  certificateDirectory,
  args: extraArgs = [],
  env = {},
} = {}) {
  const args = ['run', '--detach', '--name', name, '--network=none']
  if (dataDirectory) args.push('--mount', `type=bind,source=${dataDirectory},target=/app/server/data`)
  else args.push('--tmpfs', '/app/server/data')
  for (const path of ['/app/config/maa', '/app/data/maa', '/app/state/maa', '/app/home']) {
    args.push('--tmpfs', path)
  }
  args.push('--env', `LA_PLUMA_TOKEN=${token}`)
  args.push('--env', 'LA_PLUMA_HOST=0.0.0.0')
  args.push('--env', `PUID=${runtimeIdentity.uid}`, '--env', `PGID=${runtimeIdentity.gid}`)
  for (const [key, value] of Object.entries(env)) args.push('--env', `${key}=${value}`)
  if (certificateDirectory) {
    args.push('--mount', `type=bind,source=${certificateDirectory},target=/app/certs,readonly`)
    args.push(
      '--env', 'LA_PLUMA_HTTPS_CERT_PATH=/app/certs/cert.pem',
      '--env', 'LA_PLUMA_HTTPS_KEY_PATH=/app/certs/key.pem',
    )
  }
  args.push(image, ...extraArgs)
  checked(args)
}

function assertRunsAsHostUser(name) {
  const status = checked(['exec', name, 'cat', '/proc/1/status'])
  const uidLine = /^Uid:\s+(\d+)\s+(\d+)/m.exec(status)
  if (!uidLine) throw new Error('Cannot read Uid from /proc/1/status')
  assert.equal(Number(uidLine[1]), runtimeIdentity.uid, 'container process still runs as root')
  assert.notEqual(Number(uidLine[1]), 0, 'container process must not run as root')
}

function parseCurlOutput(output) {
  const split = output.indexOf('\r\n\r\n')
  const separator = split >= 0 ? split : output.indexOf('\n\n')
  const headText = separator >= 0 ? output.slice(0, separator) : output
  const rawBody = separator >= 0 ? output.slice(separator + (split >= 0 ? 4 : 2)) : ''
  const lines = headText.split(/\r?\n/)
  const statusLine = lines.shift() || ''
  const status = Number(/^HTTP\/\S+\s+(\d+)/.exec(statusLine)?.[1])
  if (!Number.isFinite(status)) throw new Error(`Unparsable curl response: ${output.slice(0, 200)}`)
  const headers = {}
  for (const line of lines) {
    const index = line.indexOf(':')
    if (index > 0) headers[line.slice(0, index).trim().toLowerCase()] = line.slice(index + 1).trim()
  }
  return { status, headers, rawBody, body: () => rawBody }
}

function request(name, method, path, {
  auth = false,
  headers = {},
  scheme = 'http',
  insecure = false,
  data,
  timeoutMs = 10000,
} = {}) {
  const headerArgs = []
  for (const [key, value] of Object.entries(headers)) headerArgs.push('-H', `${key}: ${value}`)
  if (auth) headerArgs.push('-H', `Authorization: Bearer ${token}`)
  const args = [
    'exec', name, 'curl', '-sS', '-i', '--max-time', String(Math.ceil(timeoutMs / 1000)),
    ...(insecure ? ['-k'] : []),
    ...headerArgs,
  ]
  if (method !== 'GET') args.push('-X', method)
  if (data !== undefined) {
    args.push('-H', 'Content-Type: application/json', '--data-binary', JSON.stringify(data))
  }
  args.push(`${scheme}://127.0.0.1:${port}${path}`)
  const result = docker(args, timeoutMs + 5000)
  if (result.error) throw result.error
  if (result.status !== 0 && !result.stdout.includes('HTTP/')) {
    throw new Error(`curl failed (${result.status}): ${result.stderr || result.stdout}`)
  }
  return parseCurlOutput(result.stdout)
}

async function waitForHealth(name, { scheme = 'http', insecure = false } = {}) {
  const deadline = Date.now() + 60_000
  let lastError = ''
  while (Date.now() < deadline) {
    try {
      const health = request(name, 'GET', '/health', { scheme, insecure })
      if (health.status === 200 && health.body().includes('"status":"ok"')) return
      lastError = `unexpected /health response: ${health.status}`
    } catch (error) {
      lastError = error instanceof Error ? error.message : String(error)
    }
    const running = docker(['inspect', '--format', '{{.State.Running}}', name])
    if (running.status !== 0 || running.stdout.trim() !== 'true') {
      throw new Error(`Container stopped before becoming healthy: ${running.stderr.trim()}`)
    }
    await setTimeout(500)
  }
  throw new Error(`Production container did not become healthy within 60 seconds: ${lastError}`)
}

async function waitForRecoveryPage(name) {
  const deadline = Date.now() + 30_000
  let lastError = ''
  while (Date.now() < deadline) {
    try {
      const page = request(name, 'GET', '/')
      if (page.status === 200 && page.body().includes('恢复模式')) return page
      lastError = `unexpected recovery page response: ${page.status}`
    } catch (error) {
      lastError = error instanceof Error ? error.message : String(error)
    }
    const running = docker(['inspect', '--format', '{{.State.Running}}', name])
    if (running.status !== 0 || running.stdout.trim() !== 'true') {
      throw new Error(`Container stopped before entering recovery mode: ${running.stderr.trim()}`)
    }
    await setTimeout(300)
  }
  throw new Error(`Container did not serve recovery page within 30 seconds: ${lastError}`)
}

function assertBasePathAssets(name, shellPath, { scheme = 'http', insecure = false } = {}) {
  const shell = request(name, 'GET', shellPath, { scheme, insecure })
  assert.equal(shell.status, 200)
  assert.match(shell.headers['content-type'] || '', /text\/html/)
  assert.match(shell.headers['content-security-policy'] || '', /frame-ancestors 'none'/)
  assert.match(shell.headers['content-security-policy'] || '', /script-src 'self'/)
  assert.equal(shell.headers['cache-control'], 'no-cache')
  const html = shell.body()
  const assets = [...html.matchAll(/(?:src|href)="([^"]+\.(?:js|css))"/g)].map(match => match[1])
  assert(assets.some(path => path.endsWith('.js')), 'Missing production JavaScript')
  for (const path of assets) {
    assert(path.startsWith(basePath), `asset ${path} is outside the configured base path ${basePath}`)
    const asset = request(name, 'GET', path, { scheme, insecure })
    assert.equal(asset.status, 200, path)
    assert.match(asset.headers['content-type'] || '', /javascript|css/, path)
    if (path.includes('/assets/')) {
      assert.match(asset.headers['cache-control'] || '', /immutable/, `hashed asset not immutable: ${path}`)
    }
    assert(asset.body().length > 0, path)
  }
  const sw = request(name, 'GET', basePath === '/' ? '/sw.js' : `${basePath}sw.js`, { scheme, insecure })
  assert.equal(sw.status, 200)
  assert.equal(sw.headers['cache-control'], 'no-cache')
  const manifest = request(name, 'GET', basePath === '/' ? '/manifest.webmanifest' : `${basePath}manifest.webmanifest`, { scheme, insecure })
  assert.equal(manifest.status, 200)
  assert.match(manifest.headers['content-type'] || '', /manifest\+json/)
  const deepLink = request(name, 'GET', `${basePath}logs`, { scheme, insecure })
  assert.equal(deepLink.status, 200)
  assert.match(deepLink.body(), /<div id="root">/, 'SPA deep link did not return the application shell')
  const missingAsset = request(name, 'GET', `${basePath}assets/smoke-missing.js`, { scheme, insecure })
  assert.equal(missingAsset.status, 404)
  assert.match(missingAsset.headers['content-type'] || '', /application\/problem\+json/)
  assert.equal(JSON.parse(missingAsset.body()).code, 'request.not_found')
  if (basePath !== '/') {
    const root = request(name, 'GET', '/', { scheme, insecure })
    assert.equal(root.status, 404, 'a sub-path image must not serve the application at /')
  }
}

function assertApiAndSecurity(name, { scheme = 'http', insecure = false } = {}) {
  const requestOptions = { scheme, insecure }
  const health = request(name, 'GET', '/health', requestOptions)
  assert.equal(health.status, 200)
  assert.deepEqual(JSON.parse(health.body()), { status: 'ok' })
  assert.equal(health.headers['cache-control'], 'no-store')

  const readiness = request(name, 'GET', '/readiness', requestOptions)
  assert.equal(readiness.status, 503)
  assert.deepEqual(JSON.parse(readiness.body()), { status: 'not_ready' })
  assert.equal(readiness.headers['cache-control'], 'no-store')

  const version = request(name, 'GET', '/api/version', requestOptions)
  assert.equal(version.status, 200)
  assert.equal(JSON.parse(version.body()).apiVersion, '1')
  assert.equal(version.headers['cache-control'], 'no-store')

  const unauthorized = request(name, 'GET', '/api/runs', requestOptions)
  assert.equal(unauthorized.status, 401)
  assert.match(unauthorized.headers['content-type'] || '', /application\/problem\+json/)
  assert.equal(JSON.parse(unauthorized.body()).code, 'auth.unauthorized')
  assert.match(unauthorized.headers['www-authenticate'] || '', /Bearer/)

  const runs = request(name, 'GET', '/api/runs', { ...requestOptions, auth: true })
  assert.equal(runs.status, 200)
  assert.deepEqual(JSON.parse(runs.body()), { items: [], nextCursor: null })

  const taskTypes = request(name, 'GET', '/api/task-types', { ...requestOptions, auth: true })
  assert.equal(taskTypes.status, 200)
  assert(Array.isArray(JSON.parse(taskTypes.body()).items), 'task-types items missing')

  const openapi = request(name, 'GET', '/api/openapi.json', { ...requestOptions, auth: true })
  assert.equal(openapi.status, 200)
  assert.match(openapi.headers['content-type'] || '', /openapi\+json/)
  const document = JSON.parse(openapi.body())
  assert(document.paths?.['/api/runs']?.post, 'OpenAPI missing /api/runs')

  const missingRun = request(name, 'GET', '/api/runs/00000000-0000-4000-8000-000000000000', { ...requestOptions, auth: true })
  assert.equal(missingRun.status, 404)
  assert.match(missingRun.headers['content-type'] || '', /application\/problem\+json/)
  assert.equal(JSON.parse(missingRun.body()).code, 'run.not_found')

  const legacyRoute = request(name, 'GET', '/api/agent/manifest', { ...requestOptions, auth: true })
  assert.equal(legacyRoute.status, 404)
  assert.equal(JSON.parse(legacyRoute.body()).code, 'request.not_found')

  const uiConfig = request(name, 'GET', '/api/config/ui', { ...requestOptions, auth: true })
  assert.equal(uiConfig.status, 200)
  assert.equal(JSON.parse(uiConfig.body()).document.operatorId, 'char_002_amiya')

  const signaling = request(name, 'GET', '/webrtc-signaling', requestOptions)
  assert.equal(signaling.status, 404)
  assert.equal(JSON.parse(signaling.body()).code, 'request.not_found')

  const legacyLogin = request(name, 'POST', '/webrtc-signaling/api/login', {
    ...requestOptions,
    auth: true,
    data: {},
  })
  assert.equal(legacyLogin.status, 404)
  assert.equal(JSON.parse(legacyLogin.body()).code, 'request.not_found')

  const legacyConnect = request(name, 'GET', '/webrtc-signaling/connect_client?token=not-a-ticket', requestOptions)
  assert.equal(legacyConnect.status, 404)
  assert.equal(JSON.parse(legacyConnect.body()).code, 'request.not_found')

  const preview = request(name, 'GET', '/api/device/preview', { ...requestOptions, auth: true })
  assert.equal(preview.status, 200)
  const previewState = JSON.parse(preview.body())
  assert.equal(previewState.live.serverRunning, true)
  assert.equal(previewState.live.udpPort, 50000)
  assert(previewState.defaultMode, 'preview defaultMode missing')

  const previewNoToken = request(name, 'POST', '/api/device/preview/sessions', { ...requestOptions, data: {} })
  assert.equal(previewNoToken.status, 401)
  assert.match(previewNoToken.headers['content-type'] || '', /application\/problem\+json/)

  const previewInvalid = request(name, 'POST', '/api/device/preview/sessions', {
    ...requestOptions,
    auth: true,
    data: {},
  })
  assert.equal(previewInvalid.status, 422)
  assert.match(previewInvalid.headers['content-type'] || '', /application\/problem\+json/)

  const previewDelete = request(name, 'DELETE', '/api/device/preview/sessions/missing-session', {
    ...requestOptions,
    auth: true,
  })
  assert.equal(previewDelete.status, 204)

  checked(['exec', name, 'test', '-s', '/usr/share/doc/lpn/LICENSE-scrcpy.txt'])
  console.log(`API, static assets, CSP, auth and preview checks passed for ${basePath}`)
}

function createCertificate(target) {
  mkdirSync(target, { recursive: true })
  const result = spawnSync('openssl', [
    'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '1',
    '-subj', '/CN=localhost',
    '-keyout', join(target, 'key.pem'),
    '-out', join(target, 'cert.pem'),
  ], { encoding: 'utf8', timeout: 60_000 })
  if (result.error || result.status !== 0) {
    throw new Error(`HTTPS smoke requires openssl: ${result.error?.message || result.stderr}`)
  }
}

const legacyFiles = {
  'agent-runs.json': { version: 1, savedAt: '2025-01-01T00:00:00.000Z', runs: [] },
  'user-configs/automation-tasks.json': {
    taskFlow: [{
      id: 'startup-legacy',
      name: '启动游戏',
      commandId: 'startup',
      params: { clientType: 'Official', accountName: '' },
      enabled: true,
    }],
  },
  'user-configs/combat-tasks.json': {
    taskInputs: { copilot: '' },
    advancedParams: { copilot: { loopTimes: '1' } },
    series: 1,
  },
  'user-configs/training-queue.json': {
    queue: [{
      operatorId: 'char_2027_wang',
      currentElite: 0,
      targetElite: 2,
      priority: 1,
      status: 'pending',
      addedAt: '2025-01-01T00:00:00.000Z',
    }],
  },
}

function createLegacyDataVolume() {
  mkdirSync(join(legacyData, 'user-configs'), { recursive: true })
  for (const [name, content] of Object.entries(legacyFiles)) {
    writeFileSync(join(legacyData, name), `${JSON.stringify(content, null, 2)}\n`)
  }
}

function assertLegacyDataApi() {
  const profiles = request('smoke-legacy', 'GET', '/api/profiles', { auth: true })
  assert.equal(profiles.status, 200)
  const profileItems = JSON.parse(profiles.body()).items
  assert.equal(profileItems.length, 1, 'legacy automation profile was not imported')
  assert.equal(profileItems[0].active, true)
  const taskFlow = profileItems[0].taskFlow
  assert(taskFlow.some(entry => entry.id === 'startup-legacy'), 'legacy task flow was not imported')

  const queue = request('smoke-legacy', 'GET', '/api/training/queue', { auth: true })
  assert.equal(queue.status, 200)
  assert.equal(JSON.parse(queue.body()).queue[0].operatorId, 'char_2027_wang')
}

function assertLegacyFilesPreserved() {
  for (const [name, content] of Object.entries(legacyFiles)) {
    const actual = readFileSync(join(legacyData, name), 'utf8')
    assert.equal(actual, `${JSON.stringify(content, null, 2)}\n`, `legacy file was modified: ${name}`)
  }
  assert(existsSync(join(legacyData, 'state.db')), 'state.db was not created')
  assert(existsSync(join(legacyData, 'migration-report.json')), 'migration report was not created')
  console.log('legacy data migration and read-only source preservation passed')
}

const cleanup = []
function cleanupAll() {
  for (const name of cleanup) docker(['rm', '--force', name], 30_000)
  rmSync(directory, { recursive: true, force: true })
}

try {
  const name = 'smoke-root'
  cleanup.push(name)
  startContainer(name)
  await waitForHealth(name)
  assertRunsAsHostUser(name)
  assertApiAndSecurity(name)
  assertBasePathAssets(name, basePath)
  checked(['stop', '--time', '10', name])
  console.log('root path startup smoke passed')

  const httpsName = 'smoke-https'
  cleanup.push(httpsName)
  createCertificate(certificates)
  startContainer(httpsName, { certificateDirectory: certificates })
  await waitForHealth(httpsName, { scheme: 'https', insecure: true })
  assertRunsAsHostUser(httpsName)
  assertApiAndSecurity(httpsName, { scheme: 'https', insecure: true })
  assertBasePathAssets(httpsName, basePath, { scheme: 'https', insecure: true })
  const plain = docker(['exec', httpsName, 'curl', '-sS', '--max-time', '5', `http://127.0.0.1:${port}/health`])
  assert(plain.status !== 0 || !plain.stdout.includes('"status":"ok"'), 'HTTPS container answered plain HTTP')
  checked(['stop', '--time', '10', httpsName])
  console.log('HTTPS startup smoke passed')

  createLegacyDataVolume()
  const legacyName = 'smoke-legacy'
  cleanup.push(legacyName)
  startContainer(legacyName, { dataDirectory: legacyData })
  await waitForHealth(legacyName)
  assertLegacyDataApi()
  checked(['stop', '--time', '10', legacyName])
  assertLegacyFilesPreserved()
  console.log('legacy data volume smoke passed')

  const recoverName = 'smoke-recover'
  cleanup.push(recoverName)
  startContainer(recoverName, { args: ['lpn-server', '--recover'] })
  const recovery = await waitForRecoveryPage(recoverName)
  assert.match(recovery.body(), /manual_recovery/)
  assert.match(recovery.body(), /migration-report\.json/)
  assertRunsAsHostUser(recoverName)
  checked(['stop', '--time', '10', recoverName])
  console.log('manual recovery mode smoke passed')

  const crashData = join(directory, 'crash-loop')
  mkdirSync(crashData, { recursive: true })
  writeFileSync(join(crashData, 'startup-state.json'), JSON.stringify({ attempts: 3, lastError: 'simulated startup failure' }))
  const crashName = 'smoke-crash-loop'
  cleanup.push(crashName)
  startContainer(crashName, { dataDirectory: crashData })
  const crashPage = await waitForRecoveryPage(crashName)
  assert.match(crashPage.body(), /startup\.crash_loop/)
  assert.match(crashPage.body(), /startup-state\.json/)
  assertRunsAsHostUser(crashName)
  checked(['stop', '--time', '10', crashName])
  assert(!existsSync(join(crashData, 'state.db')), 'crash-loop smoke unexpectedly created state.db')
  console.log('crash-loop recovery mode smoke passed')
} finally {
  cleanupAll()
}
