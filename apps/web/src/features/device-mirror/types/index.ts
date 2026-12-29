export interface PreviewScrcpyOptions {
  maxFps: number
  maxSize: number
  bitrate: number
}

export interface PreviewSessionAnswer {
  sessionId: string
  answer: {
    type: string
    sdp: string
  }
}

export interface WebrtcStatusData {
  serverRunning: boolean
  devices: string[]
  viewers: number
  deviceViewers?: Record<string, number>
  udpPort: number
  note?: string
  snapshotAvailable: boolean
  defaultMode: string
  snapshotIntervalSeconds: number
  frameUrl: string
}
