import {
  API_BASE_URL,
  apiClient,
  apiFailureResponse,
  apiFailureResult,
  ApiRequestError,
  fetchWithAuth,
  isAbortError,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'
import type { PreviewScrcpyOptions, PreviewSessionAnswer, WebrtcStatusData } from '../types'

function failure<T = unknown>(code: string, message: string, retryable = false): ApiResponse<T> {
  return apiFailureResponse<T>(new ApiRequestError({ kind: 'api', code, message, retryable }))
}

function mapPreviewState(value: unknown): WebrtcStatusData {
  const state = isRecord(value) ? value : {}
  const live = isRecord(state.live) ? state.live : {}
  const snapshot = isRecord(state.snapshot) ? state.snapshot : {}
  const deviceViewers: Record<string, number> = {}
  if (isRecord(live.deviceViewers)) {
    for (const [device, count] of Object.entries(live.deviceViewers)) {
      if (typeof count === 'number' && Number.isFinite(count) && count > 0) deviceViewers[device] = count
    }
  }
  return {
    serverRunning: live.serverRunning === true,
    devices: Array.isArray(live.devices)
      ? live.devices.filter((item): item is string => typeof item === 'string')
      : [],
    viewers: typeof live.viewers === 'number' && Number.isFinite(live.viewers) ? live.viewers : 0,
    ...(Object.keys(deviceViewers).length > 0 ? { deviceViewers } : {}),
    udpPort: typeof live.udpPort === 'number' && Number.isFinite(live.udpPort) ? live.udpPort : 50000,
    ...(typeof live.note === 'string' && live.note ? { note: live.note } : {}),
    snapshotAvailable: snapshot.available === true,
    defaultMode: typeof state.defaultMode === 'string' ? state.defaultMode : 'snapshot',
    snapshotIntervalSeconds: typeof state.snapshotIntervalSeconds === 'number' ? state.snapshotIntervalSeconds : 10,
    frameUrl: typeof state.frameUrl === 'string' ? state.frameUrl : '/api/device/screenshot?source=preview',
  }
}

export async function getWebrtcStatus(profileId?: string, signal?: AbortSignal): Promise<ApiResponse<WebrtcStatusData>> {
  try {
    const parsed = await apiClient.GET('/api/device/preview', {
      ...(profileId ? { params: { query: { profileId } } } : {}),
      signal,
    })
    if (!parsed.success) return apiFailureResult(parsed)
    return { success: true, data: mapPreviewState(parsed.data), meta: parsed.meta }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<WebrtcStatusData>(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '预览状态读取失败', retryable: true,
    }))
  }
}

export async function createPreviewSession(
  profileId: string,
  deviceId: string,
  scrcpyOptions: PreviewScrcpyOptions,
  offerSdp: string,
  signal?: AbortSignal,
): Promise<ApiResponse<PreviewSessionAnswer>> {
  try {
    const parsed = await apiClient.POST('/api/device/preview/sessions', {
      body: {
        profileId: profileId || undefined,
        deviceId,
        offer: { type: 'offer', sdp: offerSdp },
        scrcpyOptions,
      },
      signal,
    })
    if (!parsed.success) return apiFailureResult<PreviewSessionAnswer>(parsed)
    const raw: unknown = parsed.data
    const data = isRecord(raw) ? raw : {}
    const answer = isRecord(data.answer) ? data.answer : {}
    if (typeof data.sessionId !== 'string' || !data.sessionId.trim() || typeof answer.sdp !== 'string' || !answer.sdp.trim()) {
      return failure<PreviewSessionAnswer>('preview.invalid_response', '实时预览服务返回了无效应答')
    }
    return {
      success: true,
      data: {
        sessionId: data.sessionId.trim(),
        answer: { type: typeof answer.type === 'string' ? answer.type : 'answer', sdp: answer.sdp },
      },
      meta: parsed.meta,
    }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<PreviewSessionAnswer>(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '实时预览会话启动失败', retryable: true,
    }))
  }
}

export function closePreviewSession(sessionId: string): void {
  if (!sessionId) return
  const request = fetchWithAuth(
    `${API_BASE_URL}/device/preview/sessions/${encodeURIComponent(sessionId)}`,
    { method: 'DELETE', keepalive: true },
  )
  void request.catch(() => {})
}

async function blobToDataUrl(blob: Blob): Promise<string> {
  return await new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(typeof reader.result === 'string' ? reader.result : '')
    reader.onerror = () => reject(reader.error ?? new Error('无法读取截图'))
    reader.readAsDataURL(blob)
  })
}

export async function captureScreen(profileId: string, signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const params = new URLSearchParams({ source: 'preview' })
    if (profileId) params.set('profileId', profileId)
    const response = await fetchWithAuth(`${API_BASE_URL}/device/screenshot?${params}`, { signal })
    if (!response.ok) {
      return await parseJsonResponse<ApiResponse>(response)
    }
    const blob = await response.blob()
    const dataUrl = await blobToDataUrl(blob)
    const comma = dataUrl.indexOf(',')
    const base64 = comma >= 0 ? dataUrl.slice(comma + 1) : ''
    return { success: true, data: { image: base64 } }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '截图失败', retryable: true,
    }))
  }
}
