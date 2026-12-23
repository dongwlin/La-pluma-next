import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'
import type { AgentRun, RunSnapshot, StopMode, StopRunResult } from '../types'
import { mapRunView as mapWireRun, type WireRunView } from './runMapping'

export interface TaskConfig {
  name?: string
  type?: string
  params?: Record<string, unknown>
  [key: string]: any
}

/**
 * 提交执行时可选的请求语义。新 API 的幂等作用域由服务端按 token 与 profile 区分，
 * 每次逻辑提交必须携带稳定 Idempotency-Key。
 */
export interface AgentRequestOptions {
  idempotencyKey?: string
  /** 执行配置 id；省略时服务端解析当前活动配置。 */
  profileId?: string
  allowResourceConsumption?: boolean
}

export interface RunStepInput {
  name?: string
  type: string
  params?: Record<string, unknown>
}

export interface SubmitRunOptions extends AgentRequestOptions {
  signal?: AbortSignal
  onFailure?: 'stop' | 'continue'
  pauseAfterEach?: boolean
  dryRun?: boolean
}

interface RunSubmissionPayload {
  runId?: string
  state?: string
  pollUrl?: string
  stopUrl?: string
  run?: AgentRun
  [key: string]: unknown
}

export interface RunActionData {
  runId: string
  state?: string
  run: AgentRun
  alreadyTerminal?: boolean
  alreadyStopping?: boolean
}

const legacyCommandTypes: Record<string, string> = {
  startup: 'StartUp',
  closedown: 'CloseDown',
  fight: 'Fight',
  infrast: 'Infrast',
  recruit: 'Recruit',
  mall: 'Mall',
  award: 'Award',
  operprogress: 'OperProgress',
  switchtheme: 'SwitchTheme',
  copilot: 'Copilot',
  ssscopilot: 'SSSCopilot',
  paradoxcopilot: 'ParadoxCopilot',
  roguelike: 'Roguelike',
  reclamation: 'Reclamation',
  depot: 'Depot',
  operbox: 'OperBox',
}

function submissionFromRun(wire: WireRunView): RunSubmissionPayload {
  return {
    runId: wire.id,
    state: wire.state,
    pollUrl: `/api/runs/${wire.id}`,
    stopUrl: `/api/runs/${wire.id}/stop`,
    run: mapWireRun(wire),
  }
}


async function submitSteps(
  steps: RunStepInput[],
  options: SubmitRunOptions = {},
): Promise<ApiResponse<RunSubmissionPayload>> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (options.idempotencyKey) headers['Idempotency-Key'] = options.idempotencyKey
  const body: Record<string, unknown> = {
    steps: steps.map(step => ({
      ...(step.name ? { name: step.name } : {}),
      type: step.type,
      params: step.params ?? {},
    })),
    onFailure: options.onFailure === 'continue' ? 'continue' : 'stop',
  }
  if (options.profileId) body.profileId = options.profileId
  if (options.pauseAfterEach) body.pauseAfterEach = true
  if (options.allowResourceConsumption) body.allowResourceConsumption = true
  if (options.dryRun) body.dryRun = true
  const response = await fetchWithAuth(`${API_BASE_URL}/runs`, {
    method: 'POST',
    headers,
    body: JSON.stringify(body),
    signal: options.signal,
  })
  const parsed = await parseJsonResponse<ApiResponse<WireRunView | Record<string, unknown>>>(response)
  if (!parsed.success) return parsed as ApiResponse<RunSubmissionPayload>
  if (options.dryRun) {
    return { success: true, data: parsed.data as RunSubmissionPayload, message: parsed.message, meta: parsed.meta }
  }
  const wire = parsed.data as WireRunView
  if (!wire || typeof wire !== 'object' || typeof wire.id !== 'string') {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '服务返回的 Run 数据无法识别',
    }))
  }
  return { success: true, data: submissionFromRun(wire), message: parsed.message, meta: parsed.meta }
}

export async function submitRunSteps(
  steps: RunStepInput[],
  options: SubmitRunOptions = {},
): Promise<ApiResponse<RunSubmissionPayload>> {
  return submitSteps(steps, options)
}

export async function submitRunStep(
  step: RunStepInput,
  options: SubmitRunOptions = {},
): Promise<ApiResponse<RunSubmissionPayload>> {
  return submitSteps([step], options)
}

function legacyStep(command: string, taskConfig: TaskConfig | null, taskName?: string | null): RunStepInput | null {
  if (taskConfig && typeof taskConfig.type === 'string' && taskConfig.type.trim()) {
    const params = isRecord(taskConfig.params) ? taskConfig.params : {}
    return {
      name: taskName || taskConfig.name || taskConfig.type,
      type: taskConfig.type,
      params,
    }
  }
  const normalized = command.trim().toLowerCase()
  if (normalized === 'run' && taskConfig?.type) {
    return { name: taskName || taskConfig.name, type: taskConfig.type, params: isRecord(taskConfig.params) ? taskConfig.params : {} }
  }
  const type = legacyCommandTypes[normalized] ?? command
  return type ? { name: taskName || type, type, params: {} } : null
}

export async function executeCommand(
  command: string,
  _args: string[] = [],
  taskConfig: TaskConfig | null = null,
  signal: AbortSignal | null = null,
  taskName: string | null = null,
  _taskType: string | null = null,
  _waitForCompletion: boolean = false,
  options: AgentRequestOptions = {}
): Promise<ApiResponse<RunSubmissionPayload>> {
  const step = legacyStep(command, taskConfig, taskName)
  if (!step) {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_REQUEST', message: '无法识别的任务类型',
    }))
  }
  return submitRunStep(step, {
    idempotencyKey: options.idempotencyKey,
    profileId: options.profileId,
    allowResourceConsumption: options.allowResourceConsumption,
    signal: signal ?? undefined,
  })
}

export async function executePredefinedTaskArgs(
  taskType: string,
  args: string[] = [],
  taskConfig: TaskConfig | null = null,
  signal: AbortSignal | null = null,
  taskName: string | null = null,
  _taskTypeLabel: string | null = null,
  waitForCompletion: boolean = false,
  options: AgentRequestOptions = {}
): Promise<ApiResponse<RunSubmissionPayload>> {
  return executeCommand(taskType, args, taskConfig, signal, taskName, _taskTypeLabel, waitForCompletion, options)
}

export async function executePredefinedTask(
  taskType: string,
  params: string,
  taskConfig: TaskConfig | null = null,
  signal: AbortSignal | null = null,
  taskName: string | null = null,
  taskTypeLabel: string | null = null,
  waitForCompletion: boolean = false,
  options: AgentRequestOptions = {}
): Promise<ApiResponse<RunSubmissionPayload>> {
  const args = params
    ? (params.match(/(?:[^\s"']+|"[^"]*"|'[^']*')+/g) || [])
        .map(arg => arg.replace(/^("|')|("|')$/g, ''))
        .filter(arg => arg.trim())
    : []
  return executePredefinedTaskArgs(taskType, args, taskConfig, signal, taskName, taskTypeLabel, waitForCompletion, options)
}

export async function getTaskStatus(signal?: AbortSignal): Promise<ApiResponse> {
  return parseResource(`${API_BASE_URL}/version`, { signal })
}

async function parseResource<T = unknown>(url: string, init: RequestInit = {}): Promise<ApiResponse<T>> {
  const response = await fetchWithAuth(url, init)
  return parseJsonResponse<ApiResponse<T>>(response)
}

/** 停止当前所有活动 Run，仅用于兼容旧导出；新调用方必须按 runId 停止。 */
export async function stopTask(): Promise<ApiResponse> {
  const list = await parseResource<{ items?: WireRunView[] }>(`${API_BASE_URL}/runs?state=active&limit=50`)
  if (!list.success) return list
  const items = list.data?.items ?? []
  for (const item of items) {
    if (typeof item.id === 'string') {
      await fetchWithAuth(`${API_BASE_URL}/runs/${encodeURIComponent(item.id)}/stop`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ mode: 'now' }),
      })
    }
  }
  return { success: true, data: { stopRequested: items.length > 0 } }
}

export async function continueRun(
  runId: string,
  signal?: AbortSignal,
): Promise<ApiResponse<RunActionData>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/runs/${encodeURIComponent(runId)}/continue`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: '{}',
    signal,
  })
  const parsed = await parseJsonResponse<ApiResponse<WireRunView>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<RunActionData>
  const wire = parsed.data
  if (!wire || typeof wire !== 'object' || typeof wire.id !== 'string') {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '继续 Run 响应格式不正确',
    }))
  }
  return { success: true, data: { runId: wire.id, state: wire.state, run: mapWireRun(wire) } }
}

export async function skipRun(
  runId: string,
  signal?: AbortSignal,
): Promise<ApiResponse<RunActionData>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/runs/${encodeURIComponent(runId)}/skip`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: '{}',
    signal,
  })
  const parsed = await parseJsonResponse<ApiResponse<WireRunView>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<RunActionData>
  const wire = parsed.data
  if (!wire || typeof wire !== 'object' || typeof wire.id !== 'string') {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '跳过 Run 响应格式不正确',
    }))
  }
  return { success: true, data: { runId: wire.id, state: wire.state, run: mapWireRun(wire) } }
}

export {
  getRun,
  getRunSnapshot,
  stopRun,
} from './runs'
export type { StopRunOptions } from './runs'
export type { StopMode, StopRunResult, RunSnapshot, AgentRun }
