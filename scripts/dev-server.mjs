import { spawn } from 'node:child_process'
import { choosePreviewUdpPort } from './dev-preview-port.mjs'

const env = { ...process.env }
const previewUdpPort = await choosePreviewUdpPort(env.LA_PLUMA_PREVIEW_UDP_PORT)
env.LA_PLUMA_PREVIEW_UDP_PORT = String(previewUdpPort)
console.log(`[preview] media UDP port ${previewUdpPort}`)

const command = process.platform === 'win32' ? 'go.exe' : 'go'
const child = spawn(command, ['run', './apps/server/cmd/server'], { stdio: 'inherit', env })
let shuttingDown = false

function forwardSignal(signal) {
  if (shuttingDown) return
  shuttingDown = true
  if (!child.killed) child.kill(signal)
}

process.on('SIGINT', () => forwardSignal('SIGINT'))
process.on('SIGTERM', () => forwardSignal('SIGTERM'))
child.on('error', error => {
  console.error(error.message)
  process.exit(1)
})
child.on('exit', (code, signal) => {
  process.exit(code ?? (signal ? 1 : 0))
})
