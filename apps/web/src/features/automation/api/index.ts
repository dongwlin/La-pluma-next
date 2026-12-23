import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'
import { submitRunSteps, type RunStepInput } from '@/features/task-execution'
import type { TaskFlowWireItem } from '../types'

const isActivityPayload = (payload: unknown): boolean => isRecord(payload)

const isScheduleExecutionPayload = (payload: unknown): boolean => isRecord(payload)

const isInfrastScheduleListPayload = (payload: unknown): boolean => (
  isRecord(payload) && typeof payload.directory === 'string' && Array.isArray(payload.schedules)
)

const isInfrastScheduleDocumentPayload = (payload: unknown): boolean => (
  isRecord(payload) && typeof payload.name === 'string' && isRecord(payload.document)
)

function record(value: unknown): Record<string, unknown> {
  return isRecord(value) ? value : {}
}

function nullableNumber(value: unknown): number | null {
  return typeof value === 'number' && Number.isFinite(value) ? value : null
}

function nullableString(value: unknown): string | null {
  return typeof value === 'string' && value.trim() ? value : null
}

function mapActivity(view: unknown): Record<string, unknown> {
  const data = record(view)
  const failure = isRecord(data.failure) ? data.failure : null
  const activities = Array.isArray(data.activities)
    ? data.activities.flatMap(entry => {
        if (!isRecord(entry)) return []
        return [{
          code: nullableString(entry.code),
          name: nullableString(entry.name),
          startTime: nullableNumber(entry.startTime),
          endTime: nullableNumber(entry.endTime),
          stages: Array.isArray(entry.stages) ? entry.stages.filter((item): item is string => typeof item === 'string') : [],
          rerun: entry.rerun === true,
        }]
      })
    : []
  const status = typeof data.status === 'string' && ['active', 'none', 'unavailable', 'stale'].includes(data.status)
    ? data.status
    : 'unavailable'
  const failureMessage = failure && typeof failure.message === 'string' ? failure.message : ''
  const dataUpdatedAt = nullableNumber(data.dataUpdatedAt)
  return {
    status,
    clientType: typeof data.clientType === 'string' && data.clientType ? data.clientType : 'Official',
    available: status !== 'unavailable' && failure === null,
    message: failureMessage || (status === 'active' ? '活动进行中' : status === 'none' ? '当前没有进行中的活动' : ''),
    code: nullableString(data.code),
    name: nullableString(data.name),
    source: nullableString(data.source) ?? 'local',
    startTime: nullableNumber(data.startTime),
    endTime: nullableNumber(data.endTime),
    stages: Array.isArray(data.stages) ? data.stages.filter((item): item is string => typeof item === 'string') : [],
    rerun: data.rerun === true,
    activities,
    lastSuccessAt: dataUpdatedAt,
    dataUpdatedAt,
    failure,
  }
}

export async function getActivity(
  profileId: string,
  clientType?: string,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  const params = new URLSearchParams({ profileId })
  if (clientType) params.set('clientType', clientType)
  const response = await fetchWithAuth(`${API_BASE_URL}/data/activity?${params}`, { signal })
  const parsed = await parseJsonResponse<ApiResponse<unknown>>(response)
  if (!parsed.success) return parsed
  const mapped = mapActivity(parsed.data)
  if (!isActivityPayload(mapped)) {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '活动信息格式不正确', retryable: false,
    }))
  }
  return { success: true, data: mapped, meta: parsed.meta }
}

function mapRunToScheduleExecution(run: Record<string, unknown>): Record<string, unknown> {
  const progress = record(run.progress)
  const steps = Array.isArray(progress.steps) ? progress.steps : []
  const plan = record(run.plan)
  const defs = Array.isArray(plan.steps) ? plan.steps : []
  const currentStep = typeof progress.currentStep === 'number' && progress.currentStep > 0 ? progress.currentStep - 1 : null
  const currentDef = currentStep !== null ? defs[currentStep] : null
  return {
    isRunning: true,
    runId: run.id,
    planId: run.planId ?? progress.planId ?? null,
    currentProfileIndex: progress.currentProfileIndex ?? null,
    totalProfiles: progress.totalProfiles,
    profiles: progress.profiles ?? [],
    currentStep,
    totalSteps: progress.totalSteps ?? steps.length,
    currentTask: isRecord(currentDef) ? (currentDef.name ?? currentDef.type ?? null) : (progress.currentType ?? null),
    currentTaskId: isRecord(currentDef) ? (currentDef.sourceTaskKey ?? null) : null,
    message: progress.stopIntent ? '正在停止' : null,
    startTime: typeof run.createdAt === 'string' ? Date.parse(run.createdAt) : null,
    shouldStop: Boolean(progress.stopIntent),
    taskResults: [],
  }
}

export async function getScheduleExecutionStatus(signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const [activeResponse, terminalResponse] = await Promise.all([
      fetchWithAuth(`${API_BASE_URL}/runs?state=active&limit=50`, { signal }),
      fetchWithAuth(`${API_BASE_URL}/runs?state=terminal&limit=1`, { signal }),
    ])
    const activeParsed = await parseJsonResponse<ApiResponse<{ items?: Record<string, unknown>[] }>>(activeResponse)
    if (!activeParsed.success) return activeParsed
    const terminalParsed = await parseJsonResponse<ApiResponse<{ items?: Record<string, unknown>[] }>>(terminalResponse)
    const activeItems = Array.isArray(activeParsed.data?.items) ? activeParsed.data!.items! : []
    const current = activeItems[0] ?? null
    const result: Record<string, unknown> = current
      ? mapRunToScheduleExecution(current)
      : { isRunning: false }
    if (terminalParsed.success) {
      const latest = Array.isArray(terminalParsed.data?.items) ? terminalParsed.data!.items![0] : null
      if (latest && typeof latest === 'object') {
        const profileId = typeof latest.profileId === 'string' ? latest.profileId : null
        const resultObject = record(latest.result)
        const summary = record(resultObject.summary)
        result.lastResult = profileId ? { ...summary, profileId } : summary
        result.lastTaskName = typeof latest.operationId === 'string' ? latest.operationId : null
      }
    }
    if (!isScheduleExecutionPayload(result)) {
      return apiFailureResponse(new ApiRequestError({
        kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '定时任务执行状态格式不正确', retryable: false,
      }))
    }
    return { success: true, data: result, meta: activeParsed.meta }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '无法读取执行状态', retryable: true,
    }))
  }
}

export interface ScheduleExecutionOptions {
  waitForCompletion?: boolean
  idempotencyKey?: string
  profileId?: string
  signal?: AbortSignal
}

const COMMAND_TYPES: Record<string, string> = {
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
  userdataupdate: 'UserDataUpdate',
  depotmaintain: 'DepotMaintain',
}

function flowToSteps(flow: TaskFlowWireItem[]): RunStepInput[] {
  const steps: RunStepInput[] = []
  for (const task of flow) {
    if (!task || task.enabled === false) continue
    const taskRecord = task as unknown as Record<string, unknown>
    const type = typeof taskRecord.taskType === 'string' && COMMAND_TYPES[task.commandId]
      ? taskRecord.taskType
      : COMMAND_TYPES[task.commandId] ?? task.taskType
    if (!type) {
      throw new Error(`无法识别的任务类型：${task.commandId}`)
    }
    if (type === 'UserDataUpdate' || type === 'DepotMaintain') {
      throw new Error('数据更新/库存保持需要通过计划执行')
    }
    const params = isRecord(task.params) ? { ...task.params } : {}
    if (type === 'Fight') {
      const stages = Array.isArray(params.stages) ? params.stages : []
      const entries = stages.flatMap(entry => {
        if (typeof entry === 'string' && entry.trim()) return [{ stage: entry.trim(), times: params.times }]
        if (isRecord(entry) && typeof entry.stage === 'string' && entry.stage.trim()) return [{ stage: entry.stage.trim(), times: entry.times }]
        return []
      })
      if (entries.length === 0) {
        const stage = typeof params.stage === 'string' ? params.stage.trim() : ''
        entries.push({ stage, times: params.times })
      }
      delete params.stages
      delete params.stage
      delete params.times
      for (const entry of entries) {
        if (!entry.stage) continue
        const entryParams: Record<string, unknown> = { ...params, stage: entry.stage }
        if (entry.times !== undefined && entry.times !== null && entry.times !== '') entryParams.times = entry.times
        steps.push({ name: task.name || type, type, params: entryParams })
      }
      continue
    }
    if (type === 'CloseDown') {
      if (params.recognizeDepotBeforeClose === true) {
        steps.push({ name: '关闭前仓库识别', type: 'Depot', params: { enable: true } })
      }
      if (params.recognizeOperBoxBeforeClose === true) {
        steps.push({ name: '关闭前干员识别', type: 'OperBox', params: { enable: true } })
      }
      delete params.recognizeDepotBeforeClose
      delete params.recognizeOperBoxBeforeClose
    }
    steps.push({ name: task.name || type, type, params })
  }
  return steps
}

export async function executeScheduleNow(
  _scheduleId: string,
  taskFlow: TaskFlowWireItem[],
  options: ScheduleExecutionOptions = {},
): Promise<ApiResponse> {
  let steps: RunStepInput[]
  try {
    steps = flowToSteps(taskFlow)
  } catch (error) {
    return apiFailureResponse(new ApiRequestError({
      kind: 'api', code: 'validation.invalid_argument', message: error instanceof Error ? error.message : '任务流程不合法',
    }))
  }
  if (steps.length === 0) {
    return apiFailureResponse(new ApiRequestError({
      kind: 'api', code: 'validation.invalid_argument', message: '任务流程没有可执行的任务',
    }))
  }
  return submitRunSteps(steps, {
    idempotencyKey: options.idempotencyKey,
    profileId: options.profileId,
    signal: options.signal,
  })
}

export async function getNotificationConfig(signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const response = await fetchWithAuth(`${API_BASE_URL}/notifications`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<{ document?: unknown; revision?: number }>>(response)
    if (!parsed.success) return parsed
    const document = isRecord(parsed.data) && 'document' in parsed.data ? parsed.data.document : parsed.data
    return { success: true, data: document, meta: { ...(parsed.meta ?? {}), revision: parsed.data?.revision } }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '通知配置读取失败', retryable: true,
    }))
  }
}

export async function saveNotificationConfig(
  config: unknown,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  const response = await fetchWithAuth(`${API_BASE_URL}/notifications`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ document: config }),
    signal,
  })
  const parsed = await parseJsonResponse<ApiResponse<{ document?: unknown }>>(response)
  if (!parsed.success) return parsed
  return { success: true, data: parsed.data?.document ?? parsed.data, meta: parsed.meta }
}

export async function testNotificationChannel(
  channel: string,
  config: unknown,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  const response = await fetchWithAuth(`${API_BASE_URL}/notifications/test`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ channel, config }),
    signal,
  })
  const parsed = await parseJsonResponse<ApiResponse<Record<string, unknown>>>(response)
  if (!parsed.success) return parsed
  const data = record(parsed.data)
  return {
    success: data.success !== false,
    data: { success: data.success !== false, message: typeof data.message === 'string' ? data.message : '' },
    message: typeof data.message === 'string' ? data.message : undefined,
  }
}

export async function listInfrastSchedules(signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const response = await fetchWithAuth(`${API_BASE_URL}/infrast/schedules`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<{ items?: Record<string, unknown>[] }>>(response)
    if (!parsed.success) return parsed
    const schedules = Array.isArray(parsed.data?.items)
      ? parsed.data!.items!.flatMap(item => {
          if (!isRecord(item) || typeof item.name !== 'string') return []
          return [{
            name: item.name,
            title: typeof item.title === 'string' ? item.title : null,
            planCount: typeof item.planCount === 'number' ? item.planCount : 0,
            valid: item.valid !== false,
            updatedAt: typeof item.updatedAt === 'string' ? item.updatedAt : null,
          }]
        })
      : []
    const payload = { directory: 'infrast', schedules }
    if (!isInfrastScheduleListPayload(payload)) {
      return apiFailureResponse(new ApiRequestError({
        kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '排班文件列表格式不正确', retryable: false,
      }))
    }
    return { success: true, data: payload, meta: parsed.meta }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '排班文件列表读取失败', retryable: true,
    }))
  }
}

export async function readInfrastSchedule(name: string, signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const response = await fetchWithAuth(`${API_BASE_URL}/infrast/schedules/${encodeURIComponent(name)}`, { signal })
    const parsed = await parseJsonResponse<ApiResponse<unknown>>(response)
    if (!parsed.success) return parsed
    const data = record(parsed.data)
    const payload = { name: typeof data.name === 'string' ? data.name : name, document: record(data.document) }
    if (!isInfrastScheduleDocumentPayload(payload)) {
      return apiFailureResponse(new ApiRequestError({
        kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '排班文件格式不正确', retryable: false,
      }))
    }
    return { success: true, data: payload, meta: parsed.meta }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '排班文件读取失败', retryable: true,
    }))
  }
}

export async function saveInfrastSchedule(name: string, document: unknown): Promise<ApiResponse> {
  const response = await fetchWithAuth(`${API_BASE_URL}/infrast/schedules/${encodeURIComponent(name)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(document),
  })
  const parsed = await parseJsonResponse<ApiResponse<unknown>>(response)
  if (!parsed.success) return parsed
  const data = record(parsed.data)
  return { success: true, data: { name: typeof data.name === 'string' ? data.name : name, document: record(data.document) }, meta: parsed.meta }
}

