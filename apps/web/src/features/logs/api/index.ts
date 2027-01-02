import {
  API_BASE_URL,
  apiClient,
  apiFailureResponse,
  apiFailureResult,
  ApiRequestError,
  fetchWithAuth,
  isAbortError,
  isRecord,
  type ApiResponse,
} from '@/shared/api'
import type {
  LogCardSplit,
  LogCleanupParams,
  LogCleanupResult,
  LogFileItem,
  LogLevel,
  LogPage,
  LogRecord,
  LogTone,
  LogVisibility,
} from '../types'

const VALID_LEVELS = new Set<LogLevel>(['debug', 'info', 'warn', 'error'])
const VALID_VISIBILITIES = new Set<LogVisibility>(['user', 'debug', 'all'])
const VALID_TONES = new Set<LogTone>(['default', 'muted', 'info', 'success', 'warn', 'error', 'rare'])
const VALID_CARD_SPLITS = new Set<LogCardSplit>(['none', 'before', 'after'])

function normalizeLevel(value: unknown): LogLevel {
  if (typeof value === 'string') {
    const lower = value.toLowerCase()
    if (VALID_LEVELS.has(lower as LogLevel)) return lower as LogLevel
  }
  return 'info'
}

function normalizeVisibility(value: unknown, level: LogLevel): LogVisibility {
  if (typeof value === 'string' && VALID_VISIBILITIES.has(value as LogVisibility)) {
    return value as LogVisibility
  }
  return level === 'debug' ? 'debug' : 'user'
}

function normalizeTone(value: unknown): LogTone | undefined {
  if (typeof value === 'string' && VALID_TONES.has(value as LogTone)) {
    return value as LogTone
  }
  return undefined
}

function normalizeCardSplit(value: unknown): LogCardSplit | undefined {
  if (typeof value === 'string' && VALID_CARD_SPLITS.has(value as LogCardSplit)) {
    return value as LogCardSplit
  }
  return undefined
}

export function normalizeLogRecord(value: unknown): LogRecord | null {
  if (!isRecord(value)) return null
  const seq = typeof value.seq === 'number' && Number.isFinite(value.seq) ? value.seq : 0
  const ts = typeof value.ts === 'number' && Number.isFinite(value.ts) ? value.ts : 0
  const level = normalizeLevel(value.level)
  const visibility = normalizeVisibility(value.visibility, level)
  const source = typeof value.source === 'string' ? value.source : ''
  const kind = typeof value.kind === 'string' ? value.kind : 'raw'
  const summary = typeof value.summary === 'string' ? value.summary : ''
  const tone = normalizeTone(value.tone)
  const cardSplit = normalizeCardSplit(value.cardSplit)
  const runId = typeof value.runId === 'string' && value.runId ? value.runId : undefined
  const stepIndex = typeof value.stepIndex === 'number' && Number.isFinite(value.stepIndex)
    ? value.stepIndex
    : undefined
  const taskChain = typeof value.taskChain === 'string' && value.taskChain ? value.taskChain : undefined
  const taskId = typeof value.taskId === 'number' && Number.isFinite(value.taskId)
    ? value.taskId
    : undefined
  const what = typeof value.what === 'string' && value.what ? value.what : undefined
  const subTask = typeof value.subTask === 'string' && value.subTask ? value.subTask : undefined
  const data = isRecord(value.data) ? value.data : undefined
  const raw = typeof value.raw === 'string' && value.raw ? value.raw : undefined

  return {
    seq,
    ts,
    level,
    visibility,
    source,
    kind,
    ...(tone ? { tone } : {}),
    ...(cardSplit ? { cardSplit } : {}),
    ...(runId ? { runId } : {}),
    ...(stepIndex !== undefined ? { stepIndex } : {}),
    ...(taskChain ? { taskChain } : {}),
    ...(taskId !== undefined ? { taskId } : {}),
    ...(what ? { what } : {}),
    ...(subTask ? { subTask } : {}),
    summary,
    ...(data ? { data } : {}),
    ...(raw ? { raw } : {}),
  }
}

export interface FetchLogPageParams {
  readonly runId?: string
  readonly visibility?: LogVisibility
  readonly level?: string
  readonly keyword?: string
  readonly beforeSeq?: number
  readonly cursor?: string
  readonly limit?: number
}

export async function fetchLogPage(
  params: FetchLogPageParams,
  signal?: AbortSignal,
): Promise<ApiResponse<LogPage>> {
  const query: {
    runId?: string
    visibility?: string
    level?: string
    keyword?: string
    beforeSeq?: number
    cursor?: string
    limit?: number
  } = {}
  if (params.runId) query.runId = params.runId
  if (params.visibility) query.visibility = params.visibility
  if (params.level) query.level = params.level
  if (params.keyword) query.keyword = params.keyword
  if (params.beforeSeq !== undefined && Number.isFinite(params.beforeSeq) && params.beforeSeq > 0) {
    query.beforeSeq = params.beforeSeq
  }
  if (params.cursor) query.cursor = params.cursor
  if (params.limit !== undefined) query.limit = Math.max(1, Math.min(1000, params.limit))

  try {
    const parsed = await apiClient.GET('/api/logs', { params: { query }, signal })
    if (!parsed.success) return apiFailureResult(parsed)
    const rawItems = Array.isArray(parsed.data?.items) ? parsed.data.items : []
    const items = rawItems.flatMap(entry => {
      const normalized = normalizeLogRecord(entry)
      return normalized ? [normalized] : []
    })
    const nextCursor = typeof parsed.data?.nextCursor === 'string' ? parsed.data.nextCursor : ''
    const hasMore = parsed.data?.hasMore === true
    return {
      success: true,
      data: { items, nextCursor, hasMore },
      meta: parsed.meta,
    }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport',
      code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '日志读取失败',
      retryable: true,
    }))
  }
}

function normalizeLogFile(value: unknown): LogFileItem | null {
  if (!isRecord(value)) return null
  if (typeof value.runId !== 'string' || !value.runId) return null
  if (typeof value.filename !== 'string' || !value.filename) return null
  const sizeBytes = typeof value.sizeBytes === 'number' && Number.isFinite(value.sizeBytes)
    ? value.sizeBytes
    : 0
  const updatedAt = typeof value.updatedAt === 'string' ? value.updatedAt : ''
  return {
    runId: value.runId,
    filename: value.filename,
    sizeBytes,
    updatedAt,
  }
}

export async function fetchLogFiles(signal?: AbortSignal): Promise<ApiResponse<readonly LogFileItem[]>> {
  try {
    const parsed = await apiClient.GET('/api/logs/files', { signal })
    if (!parsed.success) return apiFailureResult(parsed)
    const rawItems = Array.isArray(parsed.data?.items) ? parsed.data.items : []
    const items = rawItems.flatMap(entry => {
      const normalized = normalizeLogFile(entry)
      return normalized ? [normalized] : []
    })
    return {
      success: true,
      data: items,
      meta: parsed.meta,
    }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport',
      code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '日志文件列表读取失败',
      retryable: true,
    }))
  }
}

export async function cleanupLogFiles(
  params?: LogCleanupParams,
  signal?: AbortSignal,
): Promise<ApiResponse<LogCleanupResult>> {
  try {
    const body = params && (params.maxAgeDays !== undefined || params.maxBytes !== undefined)
      ? params
      : undefined
    const parsed = await apiClient.POST('/api/logs/cleanup', {
      ...(body ? { body } : {}),
      signal,
    })
    if (!parsed.success) return apiFailureResult(parsed)
    const raw: unknown = parsed.data
    const data = isRecord(raw) ? raw : {}
    return {
      success: true,
      data: {
        removedFiles: typeof data.removedFiles === 'number' && Number.isFinite(data.removedFiles)
          ? data.removedFiles
          : 0,
        freedBytes: typeof data.freedBytes === 'number' && Number.isFinite(data.freedBytes)
          ? data.freedBytes
          : 0,
      },
      meta: parsed.meta,
    }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport',
      code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '清理历史日志失败',
      retryable: true,
    }))
  }
}

export interface OpenLogStreamParams {
  readonly runId?: string
  readonly visibility: LogVisibility
  readonly lastEventId?: string | null
}

export function openLogStream(
  params: OpenLogStreamParams,
  signal: AbortSignal,
): Promise<Response> {
  const search = new URLSearchParams()
  search.set('visibility', params.visibility)
  if (params.runId) search.set('runId', params.runId)

  const headers: Record<string, string> = {
    Accept: 'text/event-stream',
    'Cache-Control': 'no-cache',
  }
  if (params.lastEventId) {
    headers['Last-Event-ID'] = params.lastEventId
  }

  return fetchWithAuth(`${API_BASE_URL}/logs/stream?${search.toString()}`, {
    method: 'GET',
    headers,
    signal,
  })
}
