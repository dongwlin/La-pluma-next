import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'

type ConfigResource = {
  namespace: string
  revision: number
  document?: Record<string, unknown>
}

async function readConfig(namespace: string, signal?: AbortSignal): Promise<ApiResponse<ConfigResource>> {
  try {
    const response = await fetchWithAuth(`${API_BASE_URL}/config/${encodeURIComponent(namespace)}`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<ConfigResource>>(response)
    return parsed
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '读取配置失败', retryable: true,
    }))
  }
}

async function writeConfig(
  namespace: string,
  document: Record<string, unknown>,
  revision?: number,
): Promise<ApiResponse<ConfigResource>> {
  const body: Record<string, unknown> = { document }
  if (typeof revision === 'number') body.revision = revision
  const response = await fetchWithAuth(`${API_BASE_URL}/config/${encodeURIComponent(namespace)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  return parseJsonResponse<ApiResponse<ConfigResource>>(response)
}

async function updateConfigDocument(
  namespace: string,
  mutate: (document: Record<string, unknown>) => Record<string, unknown>,
): Promise<ApiResponse<ConfigResource>> {
  for (let attempt = 0; attempt < 3; attempt += 1) {
    const current = await readConfig(namespace)
    if (!current.success) return current
    const next = mutate(isRecord(current.data?.document) ? current.data.document : {})
    const written = await writeConfig(namespace, next, current.data?.revision)
    if (written.success) return written
    if (written.errorInfo?.code === 'config.revision_conflict' && attempt < 2) continue
    return written
  }
  return apiFailureResponse(new ApiRequestError({
    kind: 'api', code: 'config.revision_conflict', message: '配置已被更新，请重试',
  }))
}

async function readMaintenanceConfig(signal?: AbortSignal): Promise<ApiResponse<ConfigResource>> {
  try {
    const response = await fetchWithAuth(`${API_BASE_URL}/config/maintenance`, { signal })
    return parseJsonResponse<ApiResponse<ConfigResource>>(response)
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '读取维护配置失败', retryable: true,
    }))
  }
}

export async function saveUserConfig(configType: string, data: any): Promise<ApiResponse> {
  if (configType === 'combat-tasks' || configType === 'roguelike-tasks') {
    const key = configType === 'combat-tasks' ? 'combatTasks' : 'roguelikeTasks'
    try {
      const result = await updateConfigDocument('ui', document => ({
        ...document,
        [key]: isRecord(data) ? data : {},
      }))
      if (!result.success) return result
      return { success: true, data: isRecord(result.data?.document) ? result.data.document[key] : {} }
    } catch (error) {
      if (error instanceof Error && error.name === 'AbortError') throw error
      return apiFailureResponse(new ApiRequestError({
        kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '保存配置失败', retryable: true,
      }))
    }
  }
  if (configType === 'auto-update') {
    try {
      const input = isRecord(data) ? data : {}
      const result = await updateConfigDocument('maintenance', document => {
        const previous = isRecord(document.autoUpdate) ? document.autoUpdate : {}
        return {
          ...document,
          autoUpdate: {
            ...previous,
            enabled: input.enabled === true,
            ...(typeof input.updateCore === 'boolean' ? { updateCore: input.updateCore } : {}),
          },
        }
      })
      if (!result.success) return result
      return { success: true, data: isRecord(result.data?.document) ? result.data.document.autoUpdate : {} }
    } catch (error) {
      if (error instanceof Error && error.name === 'AbortError') throw error
      return apiFailureResponse(new ApiRequestError({
        kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '保存配置失败', retryable: true,
      }))
    }
  }
  try {
    const result = await updateConfigDocument('automation', () => (isRecord(data) ? data : {}))
    return result.success ? { success: true, data } : result
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '保存配置失败', retryable: true,
    }))
  }
}

export async function loadUserConfig(configType: string, signal?: AbortSignal): Promise<ApiResponse> {
  if (configType === 'combat-tasks' || configType === 'roguelike-tasks') {
    const key = configType === 'combat-tasks' ? 'combatTasks' : 'roguelikeTasks'
    const result = await readConfig('ui', signal)
    if (!result.success) return result
    const document = isRecord(result.data?.document) ? result.data.document : {}
    return { success: true, data: isRecord(document[key]) ? document[key] : {}, meta: result.meta }
  }
  if (configType === 'auto-update') {
    const result = await readMaintenanceConfig(signal)
    if (!result.success) return result
    const document = isRecord(result.data?.document) ? result.data.document : {}
    const autoUpdate = isRecord(document.autoUpdate) ? document.autoUpdate : {}
    return {
      success: true,
      data: {
        enabled: autoUpdate.enabled === true,
        updateCore: autoUpdate.updateCore !== false,
        updateCli: false,
        time: '',
      },
      meta: result.meta,
    }
  }
  const result = await readConfig('automation', signal)
  if (!result.success) return result
  return { success: true, data: result.data?.document ?? {}, meta: result.meta }
}
