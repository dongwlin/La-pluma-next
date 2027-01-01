import {
  apiClient,
  apiFailureResponse,
  apiFailureResult,
  ApiRequestError,
  isAbortError,
  isRecord,
  type ApiResponse,
} from '@/shared/api'
import {
  DASHBOARD_READINESS_REFERENCE_STATUSES,
  type DashboardReadinessDevice,
  type DashboardReadinessDiagnostics,
  type DashboardReadinessReferenceData,
  type DashboardReadinessReferenceGroup,
  type DashboardReadinessReferenceStatus,
} from '../model/readiness'

const readString = (value: unknown): string | undefined => (
  typeof value === 'string' && value.trim() ? value.trim() : undefined
)

async function fetchJson<T>(request: Promise<ApiResponse<T>>): Promise<ApiResponse<T>> {
  try {
    return await request
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<T>(new ApiRequestError({
      kind: 'transport',
      code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '暂时无法连接服务器',
      retryable: true,
    }))
  }
}

const contractFailure = <T>(message: string): ApiResponse<T> => (
  apiFailureResponse<T>(new ApiRequestError({
    kind: 'contract',
    code: 'INVALID_DOMAIN_PAYLOAD',
    message,
  }))
)

const normalizeReferenceStatus = (value: unknown): DashboardReadinessReferenceStatus | null => {
  if (typeof value !== 'string') return null
  const statuses: readonly string[] = DASHBOARD_READINESS_REFERENCE_STATUSES
  return statuses.includes(value) ? value as DashboardReadinessReferenceStatus : null
}

const normalizeReferenceGroup = (value: unknown): DashboardReadinessReferenceGroup | null => {
  if (!isRecord(value)) return null
  const status = normalizeReferenceStatus(value.status)
  if (!status) return null
  const updatedAt = readString(value.updatedAt)
  const lastError = readString(value.lastError)
  return {
    status,
    ...(updatedAt ? { updatedAt } : {}),
    ...(lastError ? { lastError } : {}),
  }
}

export const normalizeDashboardReadinessReferenceData = (
  value: unknown,
): DashboardReadinessReferenceData | null => {
  if (!isRecord(value)) return null
  const status = normalizeReferenceStatus(value.status)
  const gamedata = normalizeReferenceGroup(value.gamedata)
  const penguin = normalizeReferenceGroup(value.penguin)
  if (!status || !gamedata || !penguin) return null
  const lastError = readString(value.lastError)
  return {
    status,
    gamedata,
    penguin,
    ...(lastError ? { lastError } : {}),
  }
}

const normalizeActivePointer = (value: unknown): { readonly version: string } | null => {
  if (!isRecord(value)) return null
  const version = readString(value.version)
  return version ? { version } : null
}

const normalizeLastJob = (
  value: unknown,
): DashboardReadinessDiagnostics['lastJob'] => {
  if (!isRecord(value)) return null
  const kind = readString(value.kind)
  if (!kind) return null
  const rawProgress = value.progressPercent
  const progressPercent = typeof rawProgress === 'number' && Number.isFinite(rawProgress)
    ? Math.min(100, Math.max(0, Math.round(rawProgress)))
    : undefined
  return {
    kind,
    ...(progressPercent !== undefined ? { progressPercent } : {}),
  }
}

const normalizeDiagnostics = (value: unknown): DashboardReadinessDiagnostics | null => {
  if (!isRecord(value)) return null
  const resourceVersion = readString(value.resourceVersion)
  return {
    active: value.active === true,
    lastJob: normalizeLastJob(value.lastJob),
    coreActive: normalizeActivePointer(value.coreActive),
    resourceActive: normalizeActivePointer(value.resourceActive),
    resourceReady: value.resourceReady === true,
    ...(resourceVersion ? { resourceVersion } : {}),
    referenceData: normalizeDashboardReadinessReferenceData(value.referenceData),
  }
}

const normalizeDevice = (value: unknown): DashboardReadinessDevice | null => {
  if (!isRecord(value)) return null
  if (typeof value.address !== 'string'
    || typeof value.state !== 'string'
    || typeof value.connected !== 'boolean'
    || !isRecord(value.core)
    || typeof value.core.available !== 'boolean') {
    return null
  }
  const coreVersion = readString(value.core.version)
  const lastErrorMessage = isRecord(value.lastError) ? readString(value.lastError.message) : undefined
  const lastErrorCode = isRecord(value.lastError) ? readString(value.lastError.code) : undefined
  const lastError = lastErrorMessage
    ? {
        ...(lastErrorCode ? { code: lastErrorCode } : {}),
        message: lastErrorMessage,
      }
    : undefined
  return {
    address: value.address.trim(),
    state: value.state.trim() || 'unknown',
    connected: value.connected,
    core: {
      available: value.core.available,
      ...(coreVersion ? { version: coreVersion } : {}),
    },
    ...(lastError ? { lastError } : {}),
  }
}

export async function getDashboardReadinessDiagnostics(
  signal?: AbortSignal,
): Promise<ApiResponse<DashboardReadinessDiagnostics>> {
  const result = await fetchJson(apiClient.GET('/api/maintenance/diagnostics', { signal }))
  if (!result.success) return apiFailureResult<DashboardReadinessDiagnostics>(result)
  const data = normalizeDiagnostics(result.data)
  if (!data) return contractFailure<DashboardReadinessDiagnostics>('维护诊断结果格式不正确')
  return { ...result, data }
}

export async function getDashboardReadinessDevice(
  signal?: AbortSignal,
): Promise<ApiResponse<DashboardReadinessDevice>> {
  const result = await fetchJson(apiClient.GET('/api/device', { signal }))
  if (!result.success) return apiFailureResult<DashboardReadinessDevice>(result)
  const data = normalizeDevice(result.data)
  if (!data) return contractFailure<DashboardReadinessDevice>('设备状态格式不正确')
  return { ...result, data }
}

export async function refreshDashboardReferenceData(): Promise<ApiResponse<DashboardReadinessReferenceData>> {
  const result = await fetchJson(apiClient.POST('/api/maintenance/reference/refresh'))
  if (!result.success) return apiFailureResult<DashboardReadinessReferenceData>(result)
  const data = normalizeDashboardReadinessReferenceData(result.data)
  if (!data) return contractFailure<DashboardReadinessReferenceData>('参考数据状态格式不正确')
  return { ...result, data }
}
