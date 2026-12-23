import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'
import type { WebrtcStatusData } from '../types'

function failure(code: string, message: string, retryable = false): ApiResponse {
  return apiFailureResponse(new ApiRequestError({ kind: 'api', code, message, retryable }))
}

function mapPreviewState(value: unknown): WebrtcStatusData {
  const state = isRecord(value) ? value : {}
  const live = isRecord(state.live) ? state.live : {}
  const snapshot = isRecord(state.snapshot) ? state.snapshot : {}
  return {
    installed: true,
    built: true,
    runtimeVersion: null,
    serverRunning: live.serverRunning === true || live.reachable === true,
    agentRunning: live.reachable === true,
    signalingUrl: typeof live.signalingUrl === 'string' && live.signalingUrl ? live.signalingUrl : '/webrtc-signaling',
    directSignalingUrl: typeof live.signalingUrl === 'string' && live.signalingUrl ? live.signalingUrl : '/webrtc-signaling',
    deviceId: typeof state.defaultMode === 'string' && state.defaultMode ? 'mumu-la-pluma' : undefined,
    devices: Array.isArray(live.devices) ? live.devices.filter((item): item is string => typeof item === 'string') : [],
    previewState: state,
    snapshotAvailable: snapshot.available === true,
    defaultMode: typeof state.defaultMode === 'string' ? state.defaultMode : 'snapshot',
    snapshotIntervalSeconds: typeof state.snapshotIntervalSeconds === 'number' ? state.snapshotIntervalSeconds : 10,
    frameUrl: typeof state.frameUrl === 'string' ? state.frameUrl : '/api/device/screenshot?source=preview',
  }
}

export async function getWebrtcStatus(signal?: AbortSignal): Promise<ApiResponse<WebrtcStatusData>> {
  try {
    const response = await fetchWithAuth(`${API_BASE_URL}/device/preview`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<unknown>>(response)
    if (!parsed.success) return parsed as unknown as ApiResponse<WebrtcStatusData>
    return { success: true, data: mapPreviewState(parsed.data), meta: parsed.meta }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '预览状态读取失败', retryable: true,
    })) as unknown as ApiResponse<WebrtcStatusData>
  }
}

export async function startWebrtc(
  _profileId: string,
  deviceId: string = 'mumu-la-pluma',
  signal?: AbortSignal,
): Promise<ApiResponse<WebrtcStatusData>> {
  try {
    const ticketResponse = await fetchWithAuth(`${API_BASE_URL}/device/preview/ticket`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ deviceId }),
      signal,
    })
    const ticket = await parseJsonResponse<ApiResponse<unknown>>(ticketResponse)
    if (!ticket.success) return ticket as unknown as ApiResponse<WebrtcStatusData>
    return getWebrtcStatus(signal)
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '实时预览启动失败', retryable: true,
    })) as unknown as ApiResponse<WebrtcStatusData>
  }
}

export async function installWebrtc(): Promise<ApiResponse> {
  return failure('request.unsupported', '实时预览组件需预装或由外部服务提供，Web 不再安装/升级组件')
}

export async function startWebrtcServer(): Promise<ApiResponse> {
  const status = await getWebrtcStatus()
  if (!status.success) return status
  const ticket = await fetchWithAuth(`${API_BASE_URL}/device/preview/ticket`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ deviceId: 'mumu-la-pluma' }),
  })
  const parsed = await parseJsonResponse<ApiResponse<unknown>>(ticket)
  if (!parsed.success) return parsed
  return status
}

export async function stopWebrtcServer(): Promise<ApiResponse> {
  return failure('request.unsupported', '信令服务由服务端托管，随服务关闭而停止')
}

export async function startWebrtcAgent(_profileId: string): Promise<ApiResponse> {
  return startWebrtcServer()
}

export async function stopWebrtcAgent(): Promise<ApiResponse> {
  return failure('request.unsupported', '设备端 Agent 由外部或预装服务管理')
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
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '截图失败', retryable: true,
    })) as unknown as ApiResponse
  }
}

export async function getDeviceStats(_address?: string, signal?: AbortSignal): Promise<ApiResponse> {
  void _address
  void signal
  return { success: true, data: null }
}
