import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'
import { getItemIconCacheVersion } from '../model/itemIconCache'

const GAME_ASSET_PATH = '/game-assets'

const getGameAssetBaseUrl = (): string =>
  typeof window === 'undefined' ? GAME_ASSET_PATH : `${window.location.origin}${GAME_ASSET_PATH}`

export const getItemIconUrl = (
  key: string | number,
  version: number = getItemIconCacheVersion(),
): string =>
  `${getGameAssetBaseUrl()}/item/${encodeURIComponent(String(key))}.png?v=${version}`

export type OperatorAvatarVariant = 'base' | '1' | '2'

const OPERATOR_AVATAR_SUFFIXES: Record<OperatorAvatarVariant, string> = {
  base: '',
  '1': '_1',
  '2': '_2',
}

export const getOperatorAvatarUrl = (
  operatorId: string,
  variant: OperatorAvatarVariant = 'base',
  version: number = getItemIconCacheVersion(),
): string =>
  `${getGameAssetBaseUrl()}/avatar/${encodeURIComponent(operatorId)}${OPERATOR_AVATAR_SUFFIXES[variant]}.png?v=${version}`

export async function getDepotData(profileId: string, signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const response = await fetchWithAuth(
      `${API_BASE_URL}/data/depot?profileId=${encodeURIComponent(profileId)}`,
      { signal },
    )
    const parsed = await parseJsonResponse<ApiResponse<Record<string, unknown>>>(response)
    if (!parsed.success) return parsed
    const data = isRecord(parsed.data) ? parsed.data : {}
    const items = Array.isArray(data.items)
      ? data.items.flatMap(item => {
          if (!isRecord(item) || typeof item.id !== 'string') return []
          return [{
            id: item.id,
            name: typeof item.name === 'string' ? item.name : item.id,
            iconId: typeof item.iconId === 'string' && item.iconId ? item.iconId : item.id,
            count: typeof item.count === 'number' ? item.count : 0,
            classifyType: typeof item.classifyType === 'string' ? item.classifyType : '',
          }]
        })
      : []
    const itemCount = typeof data.itemCount === 'number' ? data.itemCount : items.length
    if (itemCount === 0 && items.length === 0) {
      return { success: true, data: null, meta: parsed.meta }
    }
    return {
      success: true,
      data: {
        itemCount,
        items,
        timestamp: typeof data.timestamp === 'string' ? data.timestamp : typeof data.capturedAt === 'string' ? data.capturedAt : '',
      },
      meta: parsed.meta,
    }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '仓库数据读取失败', retryable: true,
    }))
  }
}

export async function getOperBoxData(profileId: string, signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const response = await fetchWithAuth(
      `${API_BASE_URL}/data/operbox?profileId=${encodeURIComponent(profileId)}`,
      { signal },
    )
    const parsed = await parseJsonResponse<ApiResponse<Record<string, unknown>>>(response)
    if (!parsed.success) return parsed
    const data = isRecord(parsed.data) ? parsed.data : {}
    const recognition = isRecord(data.recognition) ? data.recognition : null
    const owned = Array.isArray(data.data) ? data.data : []
    const allOpers = Array.isArray(data.allOpers) ? data.allOpers : []
    const operCount = typeof data.operCount === 'number' ? data.operCount : owned.length
    if (operCount === 0 && owned.length === 0 && !recognition) {
      return { success: true, data: null, meta: parsed.meta }
    }
    return {
      success: true,
      data: {
        operCount,
        data: owned.map(entry => {
          const record = isRecord(entry) ? entry : {}
          return {
            id: typeof record.id === 'string' ? record.id : '',
            name: typeof record.name === 'string' ? record.name : '',
            rarity: typeof record.rarity === 'number' ? record.rarity : 0,
            profession: typeof record.profession === 'string' ? record.profession : '',
            position: typeof record.position === 'string' ? record.position : undefined,
            level: typeof record.level === 'number' ? record.level : 0,
            elite: typeof record.elite === 'number' ? record.elite : 0,
            potential: typeof record.potential === 'number' ? record.potential : 0,
            currentElite: typeof record.currentElite === 'number' ? record.currentElite : typeof record.elite === 'number' ? record.elite : 0,
          }
        }),
        allOpers: allOpers.map(entry => {
          const record = isRecord(entry) ? entry : {}
          return {
            id: typeof record.id === 'string' ? record.id : '',
            name: typeof record.name === 'string' ? record.name : '',
            owned: record.owned === true || record.own === true,
            ...(isRecord(record.names) ? { names: record.names as Record<string, string> } : {}),
            ...(typeof record.rarity === 'number' ? { rarity: record.rarity } : {}),
          }
        }),
        operTotal: typeof data.operTotal === 'number' ? data.operTotal : allOpers.length,
        ...(recognition ? {
          recognition: {
            status: recognition.status === 'complete' ? 'complete' : 'partial',
            total: typeof recognition.total === 'number' ? recognition.total : allOpers.length,
            owned: typeof recognition.owned === 'number' ? recognition.owned : owned.length,
          },
        } : {}),
        timestamp: typeof data.timestamp === 'string' ? data.timestamp : typeof data.capturedAt === 'string' ? data.capturedAt : '',
      },
      meta: parsed.meta,
    }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '干员数据读取失败', retryable: true,
    }))
  }
}

export async function getAllOperators(signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const response = await fetchWithAuth(`${API_BASE_URL}/data/operators`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<{ items?: Record<string, unknown>[] }>>(response)
    if (!parsed.success) return parsed
    const items = Array.isArray(parsed.data?.items) ? parsed.data!.items! : []
    const operators = items.flatMap(entry => {
      if (!isRecord(entry) || typeof entry.id !== 'string') return []
      return [{
        id: entry.id,
        name: typeof entry.name === 'string' ? entry.name : entry.id,
        rarity: typeof entry.rarity === 'number' ? entry.rarity : 0,
        profession: typeof entry.profession === 'string' ? entry.profession : '',
        position: typeof entry.position === 'string' ? entry.position : undefined,
        level: 0,
        elite: 0,
        potential: 0,
      }]
    })
    return { success: true, data: operators, meta: parsed.meta }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '干员目录读取失败', retryable: true,
    }))
  }
}
