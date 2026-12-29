import { spawn } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { choosePreviewUdpPort } from './dev-preview-port.mjs'

const pnpm = process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm'
const env = { ...process.env }
if (!env.LA_PLUMA_DATA_DIR) env.LA_PLUMA_DATA_DIR = 'apps/server/data'
const previewUdpPort = await choosePreviewUdpPort(env.LA_PLUMA_PREVIEW_UDP_PORT)
env.LA_PLUMA_PREVIEW_UDP_PORT = String(previewUdpPort)
console.log(`[preview] media UDP port ${previewUdpPort}`)
const tempDir = mkdtempSync(join(tmpdir(), 'la-pluma-next-dev-'))
const serverBinary = join(tempDir, process.platform === 'win32' ? 'server.exe' : 'server')

let buildProcess = null
let serverProcess = null
let clientProcess = null
let shuttingDown = false

function cleanup() {
  rmSync(tempDir, { recursive: true, force: true })
}

function shutdown(exitCode = 0, signal = 'SIGTERM') {
  if (shuttingDown) return
  shuttingDown = true
  process.exitCode = exitCode
  for (const child of [buildProcess, serverProcess, clientProcess]) {
    if (child && !child.killed) child.kill(signal)
  }
}

function buildServer() {
  return new Promise(resolve => {
    const child = spawn('go', ['build', '-o', serverBinary, './apps/server/cmd/server'], { stdio: 'inherit', env })
    buildProcess = child
    child.on('error', error => {
      console.error(error.message)
      if (buildProcess === child) buildProcess = null
      resolve(1)
    })
    child.on('exit', code => {
      if (buildProcess === child) buildProcess = null
      resolve(code ?? 1)
    })
  })
}

async function startServer() {
  if (shuttingDown) return
  const buildCode = await buildServer()
  if (shuttingDown) return
  if (buildCode !== 0) {
    shutdown(buildCode)
    return
  }
  const child = spawn(serverBinary, [], { stdio: 'inherit', env })
  serverProcess = child
  child.on('error', error => {
    console.error(error.message)
    if (serverProcess === child) serverProcess = null
    shutdown(1)
  })
  child.on('exit', (code, signal) => {
    if (serverProcess === child) serverProcess = null
    if (shuttingDown) return
    shutdown(code ?? (signal ? 1 : 0))
  })
}

const client = spawn(pnpm, ['--filter', 'la-pluma-next-client', 'dev'], { stdio: 'inherit', env })
clientProcess = client
client.on('error', error => {
  console.error(error.message)
  shutdown(1)
})
client.on('exit', (code, signal) => {
  if (clientProcess === client) clientProcess = null
  if (shuttingDown) return
  shutdown(code ?? (signal ? 1 : 0))
})

process.on('SIGINT', () => shutdown(0, 'SIGINT'))
process.on('SIGTERM', () => shutdown(0, 'SIGTERM'))
process.on('exit', cleanup)

void startServer()
