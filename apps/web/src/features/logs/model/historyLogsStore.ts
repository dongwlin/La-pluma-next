import { isAbortError } from '@/shared/api'
import { fetchLogFiles, fetchLogPage } from '../api'
import type { LogFileItem, LogRecord, LogVisibility } from '../types'

export const HISTORY_PAGE_LIMIT = 500

export type HistoryFilesPhase = 'idle' | 'loading' | 'ready' | 'error'
export type HistoryReadPhase = 'idle' | 'loading' | 'loading-more' | 'ready' | 'error'
export type HistoryFilesOutcome = 'ready' | 'error' | 'cancelled'

export interface HistoryLogsState {
  readonly files: readonly LogFileItem[]
  readonly filesPhase: HistoryFilesPhase
  readonly filesError: string | null
  readonly viewing: boolean
  readonly selectedFile: LogFileItem | null
  readonly logs: readonly LogRecord[]
  readonly nextCursor: string
  readonly hasMore: boolean
  readonly visibility: LogVisibility
  readonly readPhase: HistoryReadPhase
  readonly error: string | null
}

const initialState: HistoryLogsState = {
  files: [],
  filesPhase: 'idle',
  filesError: null,
  viewing: false,
  selectedFile: null,
  logs: [],
  nextCursor: '',
  hasMore: false,
  visibility: 'user',
  readPhase: 'idle',
  error: null,
}

function mergeRecords(
  existing: readonly LogRecord[],
  incoming: readonly LogRecord[],
): { readonly merged: readonly LogRecord[]; readonly addedCount: number } {
  if (incoming.length === 0) return { merged: existing, addedCount: 0 }
  const seen = new Set<number>()
  for (const item of existing) {
    if (item.seq > 0) seen.add(item.seq)
  }
  const appended: LogRecord[] = []
  for (const record of incoming) {
    if (record.seq > 0 && seen.has(record.seq)) continue
    if (record.seq > 0) seen.add(record.seq)
    appended.push(record)
  }
  if (appended.length === 0) return { merged: existing, addedCount: 0 }
  return { merged: [...existing, ...appended], addedCount: appended.length }
}

export class HistoryLogsStore {
  private state: HistoryLogsState = initialState
  private readonly listeners = new Set<() => void>()
  private started = false
  private filesAbort: AbortController | null = null
  private readAbort: AbortController | null = null
  private filesSeq = 0
  private readSeq = 0

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  readonly getState = (): HistoryLogsState => this.state

  start(): void {
    this.started = true
    if (this.state.filesPhase === 'idle' || this.state.filesPhase === 'error') {
      void this.reloadFiles()
    }
    if (this.state.viewing && this.state.selectedFile && this.state.readPhase === 'idle') {
      void this.loadFile(this.state.selectedFile, this.state.visibility, false)
    }
  }

  stop(): void {
    this.started = false
    this.filesSeq += 1
    this.readSeq += 1
    const abortedFiles = this.filesAbort !== null
    const abortedRead = this.readAbort !== null
    this.filesAbort?.abort()
    this.filesAbort = null
    this.readAbort?.abort()
    this.readAbort = null
    if (abortedFiles || abortedRead) {
      this.updateState({
        ...(abortedFiles && this.state.filesPhase === 'loading' ? { filesPhase: 'idle' } : {}),
        ...(abortedRead && (this.state.readPhase === 'loading' || this.state.readPhase === 'loading-more')
          ? { readPhase: this.state.logs.length > 0 ? 'ready' : 'idle' }
          : {}),
      })
    }
  }

  setVisibility(visibility: LogVisibility): void {
    if (this.state.visibility === visibility) return
    this.updateState({ visibility })
    if (this.state.viewing && this.state.selectedFile) {
      void this.loadFile(this.state.selectedFile, visibility, false)
    }
  }

  selectFile(file: LogFileItem): void {
    this.updateState({
      viewing: true,
      selectedFile: file,
      logs: [],
      nextCursor: '',
      hasMore: false,
      error: null,
      readPhase: 'loading',
    })
    void this.loadFile(file, this.state.visibility, false)
  }

  backToRealtime(): void {
    this.readSeq += 1
    this.readAbort?.abort()
    this.readAbort = null
    this.updateState({
      viewing: false,
      selectedFile: null,
      logs: [],
      nextCursor: '',
      hasMore: false,
      error: null,
      readPhase: 'idle',
    })
  }

  retry(): void {
    if (!this.state.viewing || !this.state.selectedFile) return
    void this.loadFile(this.state.selectedFile, this.state.visibility, false)
  }

  loadMore(): void {
    if (!this.state.viewing || !this.state.selectedFile || !this.state.nextCursor) return
    if (this.state.readPhase === 'loading' || this.state.readPhase === 'loading-more') return
    void this.loadFile(this.state.selectedFile, this.state.visibility, true)
  }

  async reloadFiles(): Promise<HistoryFilesOutcome> {
    this.filesAbort?.abort()
    const controller = new AbortController()
    this.filesAbort = controller
    const seq = ++this.filesSeq
    this.updateState({ filesPhase: 'loading', filesError: null })

    try {
      const response = await fetchLogFiles(controller.signal)
      if (seq !== this.filesSeq || controller.signal.aborted) return 'cancelled'
      if (!response.success || !response.data) {
        const message = response.message || response.errorInfo?.message || response.error || '读取历史日志文件失败'
        this.updateState({ filesPhase: 'error', filesError: message })
        return 'error'
      }
      this.updateState({
        files: response.data,
        filesPhase: 'ready',
        filesError: null,
      })
      return 'ready'
    } catch (error) {
      if (seq !== this.filesSeq || isAbortError(error)) return 'cancelled'
      this.updateState({
        filesPhase: 'error',
        filesError: error instanceof Error && error.message ? error.message : '读取历史日志文件失败',
      })
      return 'error'
    } finally {
      if (this.filesAbort === controller) this.filesAbort = null
    }
  }

  reconcileSelection(): boolean {
    const selected = this.state.selectedFile
    if (!selected) return false
    const stillExists = this.state.files.some(file => file.runId === selected.runId)
    if (stillExists) return false
    this.backToRealtime()
    return true
  }

  private async loadFile(
    file: LogFileItem,
    visibility: LogVisibility,
    append: boolean,
  ): Promise<void> {
    if (!this.started && !this.state.viewing) return
    this.readAbort?.abort()
    const controller = new AbortController()
    this.readAbort = controller
    const seq = ++this.readSeq
    const cursor = append ? this.state.nextCursor : ''

    this.updateState({
      readPhase: append ? 'loading-more' : 'loading',
      error: null,
    })

    try {
      const response = await fetchLogPage({
        runId: file.runId,
        visibility,
        ...(cursor ? { cursor } : {}),
        limit: HISTORY_PAGE_LIMIT,
      }, controller.signal)
      if (seq !== this.readSeq || controller.signal.aborted) return
      if (!response.success || !response.data) {
        const message = response.message || response.errorInfo?.message || response.error || '读取历史日志失败'
        this.updateState({ readPhase: 'error', error: message })
        return
      }
      const { items, nextCursor } = response.data
      if (append) {
        const { merged, addedCount } = mergeRecords(this.state.logs, items)
        this.updateState({
          logs: merged,
          nextCursor,
          hasMore: addedCount > 0 && nextCursor !== cursor,
          readPhase: 'ready',
          error: null,
        })
      } else {
        this.updateState({
          logs: items,
          nextCursor,
          hasMore: Boolean(nextCursor),
          readPhase: 'ready',
          error: null,
        })
      }
    } catch (error) {
      if (seq !== this.readSeq || isAbortError(error)) return
      this.updateState({
        readPhase: 'error',
        error: error instanceof Error && error.message ? error.message : '读取历史日志失败',
      })
    } finally {
      if (this.readAbort === controller) this.readAbort = null
    }
  }

  private updateState(patch: Partial<HistoryLogsState>): void {
    this.state = { ...this.state, ...patch }
    for (const listener of this.listeners) listener()
  }
}
