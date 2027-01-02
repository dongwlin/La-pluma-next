export type LogVisibility = 'user' | 'debug' | 'all'

export type LogLevel = 'debug' | 'info' | 'warn' | 'error'

export type LogTone = 'default' | 'muted' | 'info' | 'success' | 'warn' | 'error' | 'rare'

export type LogCardSplit = 'none' | 'before' | 'after'

export type LogViewMode = 'readable' | 'debug'

export type LogLevelFilter = 'all' | LogLevel

export type LogStreamStatus = 'idle' | 'connecting' | 'connected' | 'reconnecting' | 'paused' | 'error'

export interface LogRecord {
  readonly seq: number
  readonly ts: number
  readonly level: LogLevel
  readonly visibility: LogVisibility
  readonly source: string
  readonly kind: string
  readonly tone?: LogTone
  readonly cardSplit?: LogCardSplit
  readonly runId?: string
  readonly stepIndex?: number
  readonly taskChain?: string
  readonly taskId?: number
  readonly what?: string
  readonly subTask?: string
  readonly summary: string
  readonly data?: Readonly<Record<string, unknown>>
  readonly raw?: string
}

export interface LogPage {
  readonly items: readonly LogRecord[]
  readonly nextCursor: string
  readonly hasMore: boolean
}

export interface LogFileItem {
  readonly runId: string
  readonly filename: string
  readonly sizeBytes: number
  readonly updatedAt: string
}

export interface LogCleanupResult {
  readonly removedFiles: number
  readonly freedBytes: number
}

export interface LogCleanupParams {
  readonly maxAgeDays?: number
  readonly maxBytes?: number
}

export interface LogDropItem {
  readonly itemId: string
  readonly name: string
  readonly add: number
  readonly total: number
}
