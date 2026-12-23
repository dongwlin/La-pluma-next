import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'

function formatRecordMessage(record: Record<string, unknown>): string {
  const msg = typeof record.msg === 'string' && record.msg.trim()
    ? record.msg
    : typeof record.message === 'string' && record.message.trim()
      ? record.message
      : typeof record.what === 'string' ? record.what : ''
  const parts: string[] = [msg]
  if (typeof record.what === 'string' && record.what.trim() && record.what !== msg) {
    parts.push(`[${record.what}]`)
  }
  if (typeof record.taskchain === 'string' && record.taskchain.trim()) {
    parts.push(`taskchain=${record.taskchain}`)
  }
  if (typeof record.subtask === 'string' && record.subtask.trim()) {
    parts.push(`subtask=${record.subtask}`)
  }
  const fields = isRecord(record.fields) ? record.fields : null
  if (fields && Object.keys(fields).length > 0) {
    try {
      parts.push(JSON.stringify(fields))
    } catch {
      // 字段无法序列化时保留主消息
    }
  }
  return parts.filter(Boolean).join(' ')
}

function mapLogRecord(record: Record<string, unknown>): Record<string, unknown> {
  const ts = typeof record.ts === 'number' && Number.isFinite(record.ts)
    ? record.ts
    : Date.parse(typeof record.ts === 'string' ? record.ts : '')
  const time = Number.isFinite(ts) ? new Date(ts).toISOString() : ''
  const seq = typeof record.seq === 'number' ? record.seq : undefined
  const fields = isRecord(record.fields) ? record.fields : {}
  const operationId = typeof fields.operationId === 'string' ? fields.operationId : undefined
  const runId = typeof record.runId === 'string' && record.runId ? record.runId : undefined
  return {
    ...(typeof record.source === 'string' ? { source: record.source } : {}),
    ...(runId ? { runId } : {}),
    ...(operationId ? { operationId } : {}),
    ...(seq !== undefined ? { sequence: seq, id: `realtime:${seq}` } : {}),
    time,
    level: typeof record.level === 'string' ? record.level : 'info',
    message: formatRecordMessage(record),
    ...(isRecord(record.fields) ? { fields: record.fields } : {}),
  }
}

async function readLogsPage(
  params: URLSearchParams,
  signal?: AbortSignal,
): Promise<ApiResponse<Record<string, unknown>[]>> {
  try {
    const response = await fetchWithAuth(`${API_BASE_URL}/logs?${params}`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<{ items?: Record<string, unknown>[] }>>(response)
    if (!parsed.success) return parsed as unknown as ApiResponse<Record<string, unknown>[]>
    const records = Array.isArray(parsed.data?.items) ? parsed.data!.items! : []
    return { success: true, data: records, meta: parsed.meta }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '日志读取失败', retryable: true,
    }))
  }
}

export async function getRealtimeLogs(
  lines: number = 100,
  signal?: AbortSignal,
  runId?: string,
): Promise<ApiResponse> {
  const params = new URLSearchParams({ limit: String(Math.max(1, Math.min(1000, lines))) })
  if (runId) params.set('runId', runId)
  const page = await readLogsPage(params, signal)
  if (!page.success) return page
  return { ...page, data: (page.data ?? []).map(mapLogRecord) }
}

export async function clearRealtimeLogs(signal?: AbortSignal): Promise<ApiResponse> {
  void signal
  return { success: true, data: { cleared: true }, message: '本地日志视图已清空' }
}

export async function getLogFiles(profileId?: string, signal?: AbortSignal): Promise<ApiResponse> {
  void profileId
  try {
    const response = await fetchWithAuth(`${API_BASE_URL}/runs?limit=50`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<{ items?: Record<string, unknown>[] }>>(response)
    if (!parsed.success) return parsed as unknown as ApiResponse
    const items = Array.isArray(parsed.data?.items) ? parsed.data!.items! : []
    const files = items.flatMap(run => {
      if (!isRecord(run) || typeof run.id !== 'string') return []
      const createdAt = typeof run.createdAt === 'string' ? run.createdAt : ''
      const updatedAt = typeof run.finishedAt === 'string' && run.finishedAt ? run.finishedAt : createdAt
      return [{
        name: `${run.id}.jsonl`,
        path: run.id,
        size: 0,
        modified: updatedAt,
      }]
    })
    return { success: true, data: files, meta: parsed.meta }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '日志文件列表读取失败', retryable: true,
    }))
  }
}

export async function readLogFile(
  filePath: string,
  lines: number = 1000,
  profileId?: string,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  void profileId
  const params = new URLSearchParams({
    runId: filePath,
    limit: String(Math.max(1, Math.min(1000, lines))),
  })
  const page = await readLogsPage(params, signal)
  if (!page.success) return page
  const content = (page.data ?? []).map(record => {
    const ts = typeof record.ts === 'number' ? record.ts : Date.parse(typeof record.time === 'string' ? record.time : '')
    const date = Number.isFinite(ts) ? new Date(ts) : new Date(0)
    const stamp = date.toISOString().replace('T', ' ').slice(0, 19)
    const level = typeof record.level === 'string' ? record.level.toUpperCase() : 'INFO'
    return `[${stamp}][${level}] ${formatRecordMessage(record)}`
  }).join('\n')
  return { success: true, data: { content }, meta: page.meta }
}

export async function cleanupLogs(
  maxSizeMB: number = 10,
  profileId?: string,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  void maxSizeMB
  void profileId
  void signal
  return { success: true, message: '日志文件按服务端 7 天/500MB 策略自动清理' }
}
