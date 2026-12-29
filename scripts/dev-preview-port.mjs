import { createSocket } from 'node:dgram'

const DEFAULT_PREVIEW_UDP_PORT = 50000
const MAX_PREVIEW_PORT_PROBES = 100

function resolveStartPort(value) {
  if (value === undefined || value.trim() === '') return DEFAULT_PREVIEW_UDP_PORT
  const input = value.trim()
  const port = Number(input)
  if (!/^\d+$/.test(input) || !Number.isInteger(port) || port < 1 || port > 65535) {
    throw new Error('LA_PLUMA_PREVIEW_UDP_PORT must be an integer between 1 and 65535')
  }
  return port
}

function isUdpPortAvailable(port) {
  return new Promise(resolve => {
    const socket = createSocket('udp4')
    let settled = false
    const finish = available => {
      if (settled) return
      settled = true
      resolve(available)
    }
    socket.once('error', () => {
      try {
        socket.close()
      } catch {
        socket.unref()
      }
      finish(false)
    })
    socket.once('listening', () => {
      socket.close(() => finish(true))
    })
    socket.bind(port)
  })
}

export async function choosePreviewUdpPort(preferred) {
  const start = resolveStartPort(preferred)
  const end = Math.min(65535, start + MAX_PREVIEW_PORT_PROBES - 1)
  for (let port = start; port <= end; port += 1) {
    if (await isUdpPortAvailable(port)) return port
  }
  throw new Error(`No available UDP port between ${start} and ${end} for live preview`)
}
