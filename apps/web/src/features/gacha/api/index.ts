import {
  apiClient,
  apiFailureResponse,
  apiFailureResult,
  ApiRequestError,
  isAbortError,
  isRecord,
  type ApiResponse,
  type components,
} from '@/shared/api'
import type { GachaDeviceStatus } from '../types'

type Schemas = components['schemas']

const contractFailure = <T>(message: string): ApiResponse<T> => (
  apiFailureResponse<T>(new ApiRequestError({
    kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message,
  }))
)

export async function getGachaDeviceStatus(signal?: AbortSignal): Promise<ApiResponse<GachaDeviceStatus>> {
  try {
    const parsed = await apiClient.GET('/api/device', { signal })
    if (!parsed.success) return apiFailureResult<GachaDeviceStatus>(parsed)
    const data: Partial<Schemas['DeviceView']> = isRecord(parsed.data) ? parsed.data : {}
    if (
      typeof data.connected !== 'boolean'
      || typeof data.state !== 'string'
      || typeof data.address !== 'string'
      || !isRecord(data.core)
      || typeof data.core.available !== 'boolean'
      || typeof data.core.connected !== 'boolean'
      || typeof data.core.poisoned !== 'boolean'
    ) {
      return contractFailure<GachaDeviceStatus>('设备状态格式不正确')
    }
    const errorMessage = isRecord(data.lastError) && typeof data.lastError.message === 'string'
      ? data.lastError.message
      : null
    return {
      ...parsed,
      data: {
        connected: data.connected,
        state: data.state,
        address: data.address,
        coreAvailable: data.core.available,
        coreConnected: data.core.connected,
        corePoisoned: data.core.poisoned,
        error: errorMessage,
      },
    }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<GachaDeviceStatus>(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '设备状态读取失败', retryable: true,
    }))
  }
}
