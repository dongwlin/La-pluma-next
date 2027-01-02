import { isAbortError } from '@/shared/api'
import { normalizeLogRecord, openLogStream } from '../api'
import type { LogRecord, LogStreamStatus, LogVisibility } from '../types'
import { SseFrameParser } from './sseParser'

export const REALTIME_LOG_LIMIT = 2000

const RECONNECT_DELAYS_MS = [1000, 2000, 4000, 8000, 15000] as const

export interface RealtimeLogState {
  readonly logs: readonly LogRecord[]
  readonly status: LogStreamStatus
  readonly paused: boolean
  readonly error: string | null
  readonly lastEventId: string | null
  readonly hasConnected: boolean
  readonly runId: string | null
  readonly visibility: LogVisibility
}

export interface RealtimeLogParams {
  readonly runId?: string | null
  readonly visibility?: LogVisibility
}

function createInitialState(params: RealtimeLogParams = {}): RealtimeLogState {
  return {
    logs: [],
    status: 'idle',
    paused: false,
    error: null,
    lastEventId: null,
    hasConnected: false,
    runId: params.runId?.trim() || null,
    visibility: params.visibility ?? 'user',
  }
}

async function readStreamErrorMessage(response: Response): Promise<string> {
  if (response.status === 401) return '认证已失效，请重新登录'
  if (response.status === 403) return '当前令牌无权读取实时日志'
  try {
    const text = await response.text()
    if (text) {
      const parsed: unknown = JSON.parse(text)
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        const record = parsed as Record<string, unknown>
        if (typeof record.detail === 'string' && record.detail.trim()) return record.detail.trim()
        if (typeof record.title === 'string' && record.title.trim()) return record.title.trim()
      }
    }
  } catch {
    return `实时日志连接失败（HTTP ${response.status}）`
  }
  return `实时日志连接失败（HTTP ${response.status}）`
}

export class RealtimeLogSession {
  private state: RealtimeLogState
  private readonly listeners = new Set<() => void>()
  private started = false
  private documentVisible = true
  private manualPaused = false
  private abortController: AbortController | null = null
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null
  private reconnectAttempt = 0
  private connectionGeneration = 0
  private maxSeqSeen = 0
  private clearedBeforeSeq = 0

  constructor(params: RealtimeLogParams = {}) {
    this.state = createInitialState(params)
  }

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  readonly getState = (): RealtimeLogState => this.state

  start(): void {
    this.started = true
    if (this.manualPaused || !this.documentVisible) {
      this.updateState({ status: 'paused', paused: this.manualPaused })
      return
    }
    this.connect()
  }

  stop(): void {
    this.started = false
    this.teardownTransport()
  }

  setDocumentVisible(visible: boolean): void {
    if (this.documentVisible === visible) return
    this.documentVisible = visible
    if (!visible) {
      this.teardownTransport()
      if (this.started && !this.manualPaused) {
        this.updateState({ status: 'paused' })
      }
      return
    }
    if (this.started && !this.manualPaused) {
      this.reconnectAttempt = 0
      this.connect()
    }
  }

  pause(): void {
    this.manualPaused = true
    this.teardownTransport()
    this.updateState({ paused: true, status: 'paused' })
  }

  resume(): void {
    this.manualPaused = false
    this.updateState({ paused: false, error: null })
    if (this.started && this.documentVisible) {
      this.reconnectAttempt = 0
      this.connect()
    }
  }

  reconnect(): void {
    if (!this.started || this.manualPaused || !this.documentVisible) return
    this.reconnectAttempt = 0
    this.updateState({ error: null })
    this.connect()
  }

  clear(): void {
    this.clearedBeforeSeq = this.maxSeqSeen
    this.updateState({ logs: [] })
  }

  reset(): void {
    this.maxSeqSeen = 0
    this.clearedBeforeSeq = 0
    this.reconnectAttempt = 0
    this.updateState({
      logs: [],
      lastEventId: null,
      error: null,
      hasConnected: false,
      status: this.manualPaused ? 'paused' : 'idle',
    })
  }

  setParams(params: RealtimeLogParams): void {
    const nextRunId = params.runId?.trim() || null
    const nextVisibility = params.visibility ?? 'user'
    if (nextRunId === this.state.runId && nextVisibility === this.state.visibility) {
      return
    }
    this.teardownTransport()
    this.maxSeqSeen = 0
    this.clearedBeforeSeq = 0
    this.reconnectAttempt = 0
    this.updateState({
      runId: nextRunId,
      visibility: nextVisibility,
      logs: [],
      lastEventId: null,
      error: null,
      hasConnected: false,
      status: this.manualPaused || !this.documentVisible ? 'paused' : 'idle',
    })
    if (this.started && !this.manualPaused && this.documentVisible) {
      this.connect()
    }
  }

  private updateState(patch: Partial<RealtimeLogState>): void {
    this.state = { ...this.state, ...patch }
    for (const listener of this.listeners) listener()
  }

  private teardownTransport(): void {
    this.connectionGeneration += 1
    if (this.reconnectTimer !== null) {
      clearTimeout(this.reconnectTimer)
      this.reconnectTimer = null
    }
    if (this.abortController) {
      this.abortController.abort()
      this.abortController = null
    }
  }

  private canConnect(): boolean {
    return this.started && !this.manualPaused && this.documentVisible
  }

  private scheduleReconnect(errorMessage: string | null): void {
    if (!this.canConnect()) return
    const delayIndex = Math.min(this.reconnectAttempt, RECONNECT_DELAYS_MS.length - 1)
    const baseDelay = RECONNECT_DELAYS_MS[delayIndex]!
    this.reconnectAttempt += 1
    const jitter = Math.floor(Math.random() * 250)
    this.updateState({
      status: 'reconnecting',
      error: errorMessage,
    })
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null
      if (this.canConnect()) this.connect()
    }, baseDelay + jitter)
  }

  private connect(): void {
    this.teardownTransport()
    if (!this.canConnect()) return

    const generation = this.connectionGeneration
    const controller = new AbortController()
    this.abortController = controller
    const isReconnect = this.state.hasConnected || Boolean(this.state.lastEventId)

    this.updateState({
      status: isReconnect ? 'reconnecting' : 'connecting',
      paused: false,
    })

    void this.runStream(generation, controller)
  }

  private async runStream(generation: number, controller: AbortController): Promise<void> {
    const isStale = () => generation !== this.connectionGeneration || controller.signal.aborted
    try {
      const response = await openLogStream({
        runId: this.state.runId ?? undefined,
        visibility: this.state.visibility,
        lastEventId: this.state.lastEventId,
      }, controller.signal)

      if (isStale()) return

      if (!response.ok) {
        const message = await readStreamErrorMessage(response)
        if (isStale()) return
        if (response.status === 401 || response.status === 403) {
          this.updateState({ status: 'error', error: message })
          return
        }
        this.scheduleReconnect(message)
        return
      }

      if (!response.body) {
        this.scheduleReconnect('浏览器不支持流式日志读取')
        return
      }

      this.reconnectAttempt = 0
      this.updateState({
        status: 'connected',
        hasConnected: true,
        error: null,
      })

      const reader = response.body.getReader()
      const decoder = new TextDecoder('utf-8')
      let pendingRecords: LogRecord[] = []
      let pendingLastEventId: string | null = null

      const parser = new SseFrameParser({
        onEvent: event => {
          if (event.id) pendingLastEventId = event.id
          if (event.event !== 'log' && event.event !== 'message') return
          try {
            const parsed: unknown = JSON.parse(event.data)
            const record = normalizeLogRecord(parsed)
            if (record) pendingRecords.push(record)
          } catch {
            return
          }
        },
      })

      try {
        while (true) {
          const { value, done } = await reader.read()
          if (isStale()) {
            await reader.cancel().catch(() => undefined)
            return
          }
          if (done) break
          if (value && value.byteLength > 0) {
            parser.feed(decoder.decode(value, { stream: true }))
            if (pendingRecords.length > 0 || pendingLastEventId !== null) {
              this.ingestBatch(pendingRecords, pendingLastEventId)
              pendingRecords = []
              pendingLastEventId = null
            }
          }
        }
        const tail = decoder.decode()
        if (tail) parser.feed(tail)
        parser.flush()
        if (pendingRecords.length > 0 || pendingLastEventId !== null) {
          this.ingestBatch(pendingRecords, pendingLastEventId)
        }
      } finally {
        reader.releaseLock()
      }

      if (!isStale()) {
        this.scheduleReconnect('实时日志流已断开，正在重连')
      }
    } catch (error) {
      if (isStale() || isAbortError(error)) return
      const message = error instanceof Error && error.message
        ? error.message
        : '实时日志连接异常，正在重连'
      this.scheduleReconnect(message)
    } finally {
      if (this.abortController === controller) {
        this.abortController = null
      }
    }
  }

  private ingestBatch(batch: readonly LogRecord[], eventId: string | null): void {
    let logs = this.state.logs
    let mutated = false
    let nextLastEventId = eventId ?? this.state.lastEventId

    if (batch.length > 0) {
      const existingSeqs = new Set<number>()
      for (const item of logs) {
        if (item.seq > 0) existingSeqs.add(item.seq)
      }
      const nextLogs = [...logs]
      for (const record of batch) {
        if (record.seq > 0 && record.seq < this.maxSeqSeen) {
          nextLogs.length = 0
          existingSeqs.clear()
          this.maxSeqSeen = 0
          this.clearedBeforeSeq = 0
          mutated = true
        }
        if (record.seq > this.maxSeqSeen) {
          this.maxSeqSeen = record.seq
          nextLastEventId = String(record.seq)
        }
        if (record.seq > 0 && record.seq <= this.clearedBeforeSeq) continue
        if (record.seq > 0 && existingSeqs.has(record.seq)) continue
        if (record.seq > 0) existingSeqs.add(record.seq)
        nextLogs.push(record)
        mutated = true
      }
      if (mutated) {
        logs = nextLogs.length > REALTIME_LOG_LIMIT
          ? nextLogs.slice(nextLogs.length - REALTIME_LOG_LIMIT)
          : nextLogs
      }
    }

    if (mutated || nextLastEventId !== this.state.lastEventId) {
      this.updateState({
        ...(mutated ? { logs } : {}),
        lastEventId: nextLastEventId,
      })
    }
  }
}
