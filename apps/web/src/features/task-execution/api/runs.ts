import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'
import type { AgentRun, RunSnapshot, StopMode, StopRunResult } from '../types'
import {
  buildRunSnapshot,
  mapRunView,
  mapStopResponse,
  type WireRunView,
} from './runMapping'

export interface StopRunOptions {
  mode?: StopMode
}

async function fetchWireRun(runId: string, signal?: AbortSignal): Promise<ApiResponse<AgentRun>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/runs/${encodeURIComponent(runId)}`, { signal })
  const parsed = await parseJsonResponse<ApiResponse<WireRunView>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<AgentRun>
  const wire = parsed.data
  if (!wire || typeof wire !== 'object' || typeof wire.id !== 'string') {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: 'Run 响应格式不正确',
    }))
  }
  return { success: true, data: mapRunView(wire), message: parsed.message, meta: parsed.meta }
}

export async function getRunSnapshot(signal?: AbortSignal): Promise<ApiResponse<RunSnapshot>> {
  const activeResponse = await fetchWithAuth(`${API_BASE_URL}/runs?state=active&limit=50`, { signal })
  const activeParsed = await parseJsonResponse<ApiResponse<{ items?: WireRunView[] }>>(activeResponse)
  if (!activeParsed.success) return activeParsed as unknown as ApiResponse<RunSnapshot>
  const terminalResponse = await fetchWithAuth(`${API_BASE_URL}/runs?state=terminal&limit=1`, { signal })
  const terminalParsed = await parseJsonResponse<ApiResponse<{ items?: WireRunView[] }>>(terminalResponse)
  if (!terminalParsed.success) return terminalParsed as unknown as ApiResponse<RunSnapshot>
  const active = activeParsed.data?.items ?? []
  const latestTerminal = terminalParsed.data?.items?.[0] ?? null
  return {
    success: true,
    data: buildRunSnapshot(Array.isArray(active) ? active : [], latestTerminal && typeof latestTerminal === 'object' ? latestTerminal : null),
    meta: activeParsed.meta,
  }
}

export async function getRun(runId: string, signal?: AbortSignal): Promise<ApiResponse<AgentRun>> {
  return fetchWireRun(runId, signal)
}

export async function stopRun(
  runId: string,
  options: StopRunOptions = {},
): Promise<ApiResponse<StopRunResult>> {
  const mode = options.mode === 'after-combat' ? 'afterCombat' : 'now'
  const response = await fetchWithAuth(`${API_BASE_URL}/runs/${encodeURIComponent(runId)}/stop`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ mode }),
  })
  const parsed = await parseJsonResponse<ApiResponse<WireRunView & { alreadyStopping?: boolean; alreadyTerminal?: boolean }>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<StopRunResult>
  const wire = parsed.data
  if (!wire || typeof wire !== 'object' || typeof wire.id !== 'string') {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '停止 Run 响应格式不正确',
    }))
  }
  return { success: true, data: mapStopResponse(wire, options.mode ?? 'now'), meta: parsed.meta }
}
