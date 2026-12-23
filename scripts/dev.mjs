import { spawn } from 'node:child_process'

const pnpm = process.platform === 'win32' ? 'pnpm.cmd' : 'pnpm'
const children = []

function run(command, args) {
  const child = spawn(command, args, { stdio: 'inherit', env: process.env })
  children.push(child)
  return child
}

const env = { ...process.env }
if (!env.LA_PLUMA_DATA_DIR) env.LA_PLUMA_DATA_DIR = 'apps/server/data'
const server = spawn('go', ['run', './apps/server/cmd/server'], { stdio: 'inherit', env })
children.push(server)
const client = run(pnpm, ['--filter', 'la-pluma-next-client', 'dev'])
let shuttingDown = false

function stop(signal = 'SIGTERM') {
  if (shuttingDown) return
  shuttingDown = true
  for (const child of children) {
    if (!child.killed) child.kill(signal)
  }
}

for (const child of [server, client]) {
  child.on('exit', code => {
    const wasShuttingDown = shuttingDown
    stop()
    if (!wasShuttingDown) process.exit(code ?? 1)
  })
  child.on('error', error => {
    console.error(error.message)
    stop()
    process.exit(1)
  })
}

process.on('SIGINT', () => stop('SIGINT'))
process.on('SIGTERM', () => stop('SIGTERM'))
