import {
  apiClient,
  apiFailureResponse,
  apiFailureResult,
  ApiRequestError,
  isAbortError,
  isRecord,
  type ApiResponse,
} from '@/shared/api'
import type {
  MiniGameApiEntry,
  MiniGameCatalogPayload,
} from '../types'

const isNullableTimestamp = (value: unknown): value is number | null => (
  value === null || (typeof value === 'number' && Number.isFinite(value))
)

const contractFailure = <T>(message: string): ApiResponse<T> => (
  apiFailureResponse<T>(new ApiRequestError({
    kind: 'contract',
    code: 'INVALID_DOMAIN_PAYLOAD',
    message,
  }))
)

function parseMiniGameEntry(value: unknown): MiniGameApiEntry | null {
  if (!isRecord(value)) return null
  if (
    typeof value.value !== 'string'
    || typeof value.display !== 'string'
    || typeof value.category !== 'string'
    || typeof value.tip !== 'string'
    || !isNullableTimestamp(value.startTime)
    || !isNullableTimestamp(value.endTime)
  ) {
    return null
  }
  const activity = typeof value.activity === 'string' && value.activity.trim() ? value.activity.trim() : undefined
  const minimumRequired = typeof value.minimumRequired === 'string' && value.minimumRequired.trim()
    ? value.minimumRequired.trim()
    : undefined
  return {
    value: value.value,
    display: value.display,
    tip: value.tip,
    category: value.category,
    ...(activity ? { activity } : {}),
    ...(minimumRequired ? { minimumRequired } : {}),
    startTime: value.startTime,
    endTime: value.endTime,
  }
}

function normalizeMiniGameCatalog(value: unknown): MiniGameCatalogPayload | null {
  if (!isRecord(value)) return null
  if (
    typeof value.status !== 'string'
    || !['active', 'none', 'unavailable', 'stale'].includes(value.status)
    || typeof value.clientType !== 'string'
    || typeof value.source !== 'string'
    || !isNullableTimestamp(value.dataUpdatedAt)
    || !Array.isArray(value.entries)
  ) {
    return null
  }
  const entries: MiniGameApiEntry[] = []
  for (const raw of value.entries) {
    const entry = parseMiniGameEntry(raw)
    if (!entry) return null
    entries.push(entry)
  }
  let failure: MiniGameCatalogPayload['failure'] = null
  if (value.failure !== null) {
    if (!isRecord(value.failure) || typeof value.failure.source !== 'string' || typeof value.failure.message !== 'string') {
      return null
    }
    failure = { source: value.failure.source, message: value.failure.message }
  }
  return {
    status: value.status as MiniGameCatalogPayload['status'],
    clientType: value.clientType || 'Official',
    source: value.source,
    entries,
    dataUpdatedAt: value.dataUpdatedAt,
    failure,
  }
}

export async function getMiniGames(
  profileId?: string,
  signal?: AbortSignal,
): Promise<ApiResponse<MiniGameCatalogPayload>> {
  try {
    const parsed = await apiClient.GET('/api/data/minigames', {
      params: { query: profileId ? { profileId } : {} },
      signal,
    })
    if (!parsed.success) return apiFailureResult<MiniGameCatalogPayload>(parsed)
    const catalog = normalizeMiniGameCatalog(parsed.data)
    if (!catalog) return contractFailure<MiniGameCatalogPayload>('小游戏条目格式不正确')
    return { ...parsed, data: catalog }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<MiniGameCatalogPayload>(new ApiRequestError({
      kind: 'transport',
      code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '小游戏条目读取失败',
      retryable: true,
    }))
  }
}
