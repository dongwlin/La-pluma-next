import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'

async function responseFailure(message: string, retryable = true): Promise<ApiResponse> {
  return apiFailureResponse(new ApiRequestError({ kind: 'transport', code: 'NETWORK_ERROR', message, retryable }))
}

export async function parseDepotData(profileId: string, signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const response = await fetchWithAuth(
      `${API_BASE_URL}/data/depot?profileId=${encodeURIComponent(profileId)}`,
      { signal },
    )
    const parsed = await parseJsonResponse<ApiResponse<Record<string, unknown>>>(response)
    if (!parsed.success) return parsed
    const data = isRecord(parsed.data) ? parsed.data : {}
    const items = Array.isArray(data.items)
      ? data.items.flatMap(entry => {
          if (!isRecord(entry) || typeof entry.id !== 'string') return []
          return [{
            id: entry.id,
            name: typeof entry.name === 'string' ? entry.name : entry.id,
            iconId: typeof entry.iconId === 'string' ? entry.iconId : typeof entry.icon === 'string' ? entry.icon : entry.id,
            count: typeof entry.count === 'number' ? entry.count : 0,
            classifyType: typeof entry.classifyType === 'string' ? entry.classifyType : '',
          }]
        })
      : []
    const timestamp = typeof data.timestamp === 'string' ? data.timestamp : typeof data.capturedAt === 'string' ? data.capturedAt : ''
    if (!timestamp && items.length === 0) {
      return apiFailureResponse(new ApiRequestError({
        kind: 'api', code: 'data.snapshot_missing', message: '仓库识别结果尚未生成',
      }))
    }
    return {
      success: true,
      data: { itemCount: typeof data.itemCount === 'number' ? data.itemCount : items.length, items, timestamp },
      meta: parsed.meta,
    }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return responseFailure(error instanceof Error ? error.message : '仓库识别结果读取失败')
  }
}

export async function parseOperBoxData(profileId: string, signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const response = await fetchWithAuth(
      `${API_BASE_URL}/data/operbox?profileId=${encodeURIComponent(profileId)}`,
      { signal },
    )
    const parsed = await parseJsonResponse<ApiResponse<Record<string, unknown>>>(response)
    if (!parsed.success) return parsed
    const data = isRecord(parsed.data) ? parsed.data : {}
    const owned = Array.isArray(data.data) ? data.data : []
    const allOpers = Array.isArray(data.allOpers)
      ? data.allOpers.map(entry => {
          if (!isRecord(entry)) return entry
          return entry.owned === undefined && entry.own !== undefined ? { ...entry, owned: entry.own === true } : entry
        })
      : []
    const recognition = isRecord(data.recognition) ? data.recognition : null
    const timestamp = typeof data.timestamp === 'string' ? data.timestamp : typeof data.capturedAt === 'string' ? data.capturedAt : ''
    if (!timestamp && owned.length === 0) {
      return apiFailureResponse(new ApiRequestError({
        kind: 'api', code: 'data.snapshot_missing', message: '干员识别结果尚未生成',
      }))
    }
    return {
      success: true,
      data: {
        operCount: typeof data.operCount === 'number' ? data.operCount : owned.length,
        data: owned,
        allOpers,
        operTotal: typeof data.operTotal === 'number' ? data.operTotal : allOpers.length,
        ...(recognition ? {
          recognition: {
            status: recognition.status === 'complete' ? 'complete' : 'partial',
            total: typeof recognition.total === 'number' ? recognition.total : allOpers.length,
            owned: typeof recognition.owned === 'number' ? recognition.owned : owned.length,
          },
        } : {}),
        timestamp,
      },
      meta: parsed.meta,
    }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return responseFailure(error instanceof Error ? error.message : '干员识别结果读取失败')
  }
}

function mapDropRecord(entry: Record<string, unknown>): Record<string, unknown> {
  const items = Array.isArray(entry.items)
    ? entry.items.flatMap(item => {
        if (!isRecord(item)) return []
        return [{
          itemId: typeof item.itemId === 'string' ? item.itemId : undefined,
          name: typeof item.name === 'string' ? item.name : '',
          count: typeof item.count === 'number' ? item.count : 0,
        }]
      })
    : []
  return {
    id: entry.id,
    businessDate: entry.businessDate,
    timestamp: entry.timestamp,
    stage: entry.stage,
    times: entry.times,
    sanity: entry.sanity ?? null,
    sanityBefore: entry.sanityBefore,
    maxSanity: entry.maxSanity,
    medicine: entry.medicine ?? 0,
    stone: entry.stone ?? 0,
    source: entry.source,
    mode: entry.mode,
    items,
    recordKey: entry.recordKey,
  }
}

export async function getTodayDrops(profileId: string, signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const stagesResponse = await fetchWithAuth(
      `${API_BASE_URL}/data/stages/open?profileId=${encodeURIComponent(profileId)}`,
      { signal },
    )
    const stagesParsed = await parseJsonResponse<ApiResponse<Record<string, unknown>>>(stagesResponse)
    const gameDate = stagesParsed.success && isRecord(stagesParsed.data) && typeof stagesParsed.data.gameDate === 'string'
      ? stagesParsed.data.gameDate
      : ''
    const params = new URLSearchParams({ profileId, limit: '200' })
    if (gameDate) {
      params.set('from', gameDate)
      params.set('to', gameDate)
    }
    const response = await fetchWithAuth(`${API_BASE_URL}/data/drops?${params}`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<{ items?: Record<string, unknown>[] }>>(response)
    if (!parsed.success) return parsed
    const records = Array.isArray(parsed.data?.items) ? parsed.data!.items!.map(mapDropRecord) : []
    return { success: true, data: { records }, meta: parsed.meta }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return responseFailure(error instanceof Error ? error.message : '今日掉落读取失败')
  }
}

export async function getDropStatistics(
  profileId: string,
  days: number = 7,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  try {
    const params = new URLSearchParams({ profileId, groupBy: 'stage' })
    const to = new Date()
    const from = new Date(to.getTime() - Math.max(1, days - 1) * 24 * 3600 * 1000)
    const format = (date: Date) => {
      const year = date.getFullYear()
      const month = String(date.getMonth() + 1).padStart(2, '0')
      const day = String(date.getDate()).padStart(2, '0')
      return `${year}-${month}-${day}`
    }
    params.set('from', format(from))
    params.set('to', format(to))
    const response = await fetchWithAuth(`${API_BASE_URL}/data/drops/stats?${params}`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<Record<string, unknown>>>(response)
    if (!parsed.success) return parsed
    const data = isRecord(parsed.data) ? parsed.data : {}
    const total = isRecord(data.total) ? data.total : {}
    const itemsRaw = isRecord(data.items) ? data.items : {}
    const items: Record<string, unknown> = {}
    for (const [name, raw] of Object.entries(itemsRaw)) {
      if (!isRecord(raw)) continue
      items[name] = {
        count: typeof raw.count === 'number' ? raw.count : 0,
        id: typeof raw.id === 'string' ? raw.id : null,
        iconId: typeof raw.iconId === 'string' ? raw.iconId : null,
      }
    }
    const stagesRaw = isRecord(data.stages) ? data.stages : {}
    const stages: Record<string, unknown> = {}
    for (const [name, raw] of Object.entries(stagesRaw)) {
      if (!isRecord(raw)) continue
      stages[name] = {
        battles: typeof raw.battles === 'number' ? raw.battles : 0,
        sanity: typeof raw.sanity === 'number' ? raw.sanity : 0,
        items: isRecord(raw.items) ? raw.items : {},
      }
    }
    const dateRange = isRecord(data.dateRange) ? data.dateRange : {}
    return {
      success: true,
      data: {
        total: {
          sanity: typeof total.sanity === 'number' ? total.sanity : 0,
          battles: typeof total.battles === 'number' ? total.battles : 0,
          medicine: typeof total.medicine === 'number' ? total.medicine : 0,
          stone: typeof total.stone === 'number' ? total.stone : 0,
        },
        items,
        stages,
        dailyTrend: Array.isArray(data.dailyTrend) ? data.dailyTrend : [],
        dateRange: {
          start: typeof dateRange.start === 'string' ? dateRange.start : '',
          end: typeof dateRange.end === 'string' ? dateRange.end : '',
          days: typeof dateRange.days === 'number' ? dateRange.days : 0,
        },
      },
      meta: parsed.meta,
    }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return responseFailure(error instanceof Error ? error.message : '掉落统计读取失败')
  }
}

export async function getOpenTodayStages(profileId: string, signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const response = await fetchWithAuth(
      `${API_BASE_URL}/data/stages/open?profileId=${encodeURIComponent(profileId)}`,
      { signal },
    )
    const parsed = await parseJsonResponse<ApiResponse<Record<string, unknown>>>(response)
    if (!parsed.success) return parsed
    const data = isRecord(parsed.data) ? parsed.data : {}
    const open = Array.isArray(data.open) ? data.open : []
    const closed = Array.isArray(data.closed) ? data.closed : []
    return { success: true, data: { ...data, open, closed }, meta: parsed.meta }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return responseFailure(error instanceof Error ? error.message : '今日开放关卡读取失败')
  }
}
