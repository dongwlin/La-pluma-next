export interface GachaSubmission {
  readonly type: 'Gacha'
  readonly name: string
  readonly params: { once: boolean }
}

export interface GachaDeviceStatus {
  readonly connected: boolean
  readonly state: string
  readonly address: string
  readonly coreAvailable: boolean
  readonly coreConnected: boolean
  readonly corePoisoned: boolean
  readonly error: string | null
}
