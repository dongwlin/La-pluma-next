import {
  apiClient,
  apiFailureResponse,
  ApiRequestError,
  isAbortError,
  isRecord,
  type ApiResponse,
  type components,
} from '@/shared/api'

type Schemas = components['schemas']
type ConfigResource = Schemas['ConfigResource']

async function readConfig(namespace: string, signal?: AbortSignal): Promise<ApiResponse<ConfigResource>> {
  try {
    return await apiClient.GET('/api/config/{namespace}', {
      params: { path: { namespace } },
      signal,
    })
  } catch (error) {
    if (isAbortError(error)) throw error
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
  const body: Schemas['ConfigPutBody'] = { document }
  if (typeof revision === 'number') body.revision = revision
  return apiClient.PUT('/api/config/{namespace}', {
    params: { path: { namespace } },
    body,
  })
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
    return await apiClient.GET('/api/config/{namespace}', {
      params: { path: { namespace: 'maintenance' } },
      signal,
    })
  } catch (error) {
    if (isAbortError(error)) throw error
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
      if (isAbortError(error)) throw error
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
            intervalMinutes: typeof input.intervalMinutes === 'number' ? input.intervalMinutes : 30,
            updateCore: input.updateCore !== false,
            updateResource: input.updateResource === true,
            warnOnFailure: input.warnOnFailure === true,
          },
        }
      })
      if (!result.success) return result
      return { success: true, data: isRecord(result.data?.document) ? result.data.document.autoUpdate : {} }
    } catch (error) {
      if (isAbortError(error)) throw error
      return apiFailureResponse(new ApiRequestError({
        kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '保存配置失败', retryable: true,
      }))
    }
  }
  try {
    const result = await updateConfigDocument('automation', () => (isRecord(data) ? data : {}))
    return result.success ? { success: true, data } : result
  } catch (error) {
    if (isAbortError(error)) throw error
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
        intervalMinutes: typeof autoUpdate.intervalMinutes === 'number' ? autoUpdate.intervalMinutes : 30,
        updateCore: autoUpdate.updateCore !== false,
        updateResource: autoUpdate.updateResource === true,
        warnOnFailure: autoUpdate.warnOnFailure === true,
      },
      meta: result.meta,
    }
  }
  const result = await readConfig('automation', signal)
  if (!result.success) return result
  return { success: true, data: result.data?.document ?? {}, meta: result.meta }
}
