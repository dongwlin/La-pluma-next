import {
  apiClient,
  apiFailureResponse,
  apiFailureResult,
  ApiRequestError,
  isRecord,
  type ApiResponse,
  type components,
} from '@/shared/api'
import type { AgentRun, RunSnapshot, StopMode, StopRunResult } from '../types'
import {
  buildRunSnapshot,
  mapRunView,
  mapStopResponse,
} from './runMapping'

type Schemas = components['schemas']

export interface StopRunOptions {
  mode?: StopMode
}

async function fetchWireRun(runId: string, signal?: AbortSignal): Promise<ApiResponse<AgentRun>> {
  const parsed = await apiClient.GET('/api/runs/{runId}', {
    params: { path: { runId } },
    signal,
  })
  if (!parsed.success) return apiFailureResult<AgentRun>(parsed)
  const wire = parsed.data
  if (!wire || typeof wire !== 'object' || typeof wire.id !== 'string') {
    return apiFailureResponse<AgentRun>(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: 'Run 响应格式不正确',
    }))
  }
  return { success: true, data: mapRunView(wire), message: parsed.message, meta: parsed.meta }
}

export async function getRunSnapshot(signal?: AbortSignal): Promise<ApiResponse<RunSnapshot>> {
  const activeParsed = await apiClient.GET('/api/runs', {
    params: { query: { state: 'active', limit: 50 } },
    signal,
  })
  if (!activeParsed.success) return apiFailureResult<RunSnapshot>(activeParsed)
  const terminalParsed = await apiClient.GET('/api/runs', {
    params: { query: { state: 'terminal', limit: 1 } },
    signal,
  })
  if (!terminalParsed.success) return apiFailureResult<RunSnapshot>(terminalParsed)
  const activeData: Partial<Schemas['RunListPage']> = isRecord(activeParsed.data) ? activeParsed.data : {}
  const terminalData: Partial<Schemas['RunListPage']> = isRecord(terminalParsed.data) ? terminalParsed.data : {}
  const active = Array.isArray(activeData.items) ? activeData.items : []
  const latestTerminal = Array.isArray(terminalData.items) ? terminalData.items[0] ?? null : null
  return {
    success: true,
    data: buildRunSnapshot(active, latestTerminal && typeof latestTerminal === 'object' ? latestTerminal : null),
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
  const parsed = await apiClient.POST('/api/runs/{runId}/stop', {
    params: { path: { runId } },
    body: { mode },
  })
  if (!parsed.success) return apiFailureResult<StopRunResult>(parsed)
  const wire = parsed.data
  if (!wire || typeof wire !== 'object' || typeof wire.id !== 'string') {
    return apiFailureResponse<StopRunResult>(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '停止 Run 响应格式不正确',
    }))
  }
  return { success: true, data: mapStopResponse(wire, options.mode ?? 'now'), meta: parsed.meta }
}
