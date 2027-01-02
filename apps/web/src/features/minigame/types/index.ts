export type MiniGameCategory = 'current' | 'permanent' | 'feature'

export type MiniGameParamKind =
  | 'none'
  | 'secretFront'
  | 'stronghold'
  | 'reclamation'
  | 'eventShop'
  | 'yellowTicket'
  | 'autoRaisePotential'

export type MiniGameSource = 'builtin' | 'current'

export interface MiniGameEntry {
  readonly id: string
  readonly value: string
  readonly display: string
  readonly category: MiniGameCategory
  readonly tip: string
  readonly paramKind: MiniGameParamKind
  readonly source: MiniGameSource
  readonly activity?: string
  readonly startTime?: number | null
  readonly endTime?: number | null
}

export type SecretFrontEnding = 'A' | 'B' | 'C' | 'D' | 'E'

export interface SecretFrontParams {
  ending: SecretFrontEnding
  event: string
}

export type StrongholdMode = 'badge' | 'score'
export type StrongholdTheme = 'Alliance' | 'Regulation'

export interface StrongholdParams {
  mode: StrongholdMode
  theme: StrongholdTheme
  target: 3 | 6
  runs: string
}

export type ReclamationTheme = 'Tales' | 'RelaunchAnchor'

export interface ReclamationParams {
  theme: ReclamationTheme
  mode: string
  toolsToCraft: string
  incrementMode: '0' | '1'
  numBatches: string
  clearStore: boolean
}

export interface EventShopParams {
  dataSupplementInstrument: boolean
  dataSupplementStick: boolean
  lmd: boolean
  furniturePart: boolean
  other: boolean
  otherKeywords: string
}

export interface YellowTicketParams {
  headhuntingPermit: boolean
  moduleDataBlock: boolean
}

export interface AutoRaisePotentialParams {
  useNormalToken: boolean
}

export interface MiniGameParamsState {
  secretFront: SecretFrontParams
  stronghold: StrongholdParams
  reclamation: ReclamationParams
  eventShop: EventShopParams
  yellowTicket: YellowTicketParams
  autoRaisePotential: AutoRaisePotentialParams
}

export interface MiniGameFieldError {
  key: string
  message: string
}

export interface MiniGameTip {
  readonly tone: 'info' | 'warning'
  readonly content: string
}

export interface MiniGameSubmission {
  readonly type: 'MiniGame' | 'StrongholdProtocol' | 'Reclamation'
  readonly name: string
  readonly params: Record<string, unknown>
}

export interface MiniGameApiEntry {
  readonly value: string
  readonly display: string
  readonly tip: string
  readonly category: string
  readonly activity?: string
  readonly minimumRequired?: string
  readonly startTime: number | null
  readonly endTime: number | null
}

export interface MiniGameCatalogPayload {
  readonly status: 'active' | 'none' | 'unavailable' | 'stale'
  readonly clientType: string
  readonly source: string
  readonly entries: readonly MiniGameApiEntry[]
  readonly dataUpdatedAt: number | null
  readonly failure: { readonly source: string; readonly message: string } | null
}
