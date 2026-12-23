import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'
import type { ExecutionPlan, ExecutionPlanSchedule, ExecutionProfilesDocument, ExecutionProfile } from '../model/types'
import { mapRunView } from '@/features/task-execution'

type WireProfile = {
  id: string
  name: string
  active: boolean
  taskFlow?: unknown
  connection?: Record<string, unknown>
  instanceOptions?: Record<string, unknown>
  createdAt?: string
  updatedAt?: string
}

type WirePlan = {
  id: string
  name: string
  profileIds?: string[]
  failurePolicy?: string
  schedule?: { enabled?: boolean; times?: string[]; pausedTimes?: string[]; lastError?: string | null; registeredAt?: string | null }
  timezoneProfileId?: string | null
  planRevision?: string
  createdAt?: string
  updatedAt?: string
}

const COMMAND_TO_TYPE: Record<string, string> = {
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

const TYPE_TO_COMMAND: Record<string, string> = {
  StartUp: 'startup',
  CloseDown: 'closedown',
  Fight: 'fight',
  Infrast: 'infrast',
  Recruit: 'recruit',
  Mall: 'mall',
  Award: 'award',
  OperProgress: 'operprogress',
  SwitchTheme: 'switchtheme',
  Copilot: 'copilot',
  SSSCopilot: 'ssscopilot',
  ParadoxCopilot: 'paradoxcopilot',
  Roguelike: 'roguelike',
  Reclamation: 'reclamation',
  Depot: 'depot',
  OperBox: 'operbox',
  UserDataUpdate: 'userdataupdate',
  DepotMaintain: 'depotmaintain',
}

const SUPPORTED_TYPES = new Set(Object.keys(TYPE_TO_COMMAND))

function resolveLegacyType(item: Record<string, unknown>): string | null {
  const taskType = typeof item.taskType === 'string' ? item.taskType.trim() : ''
  if (taskType && SUPPORTED_TYPES.has(taskType)) return taskType
  const command = typeof item.commandId === 'string' && item.commandId.trim()
    ? item.commandId.trim()
    : String(item.id ?? '').split('-')[0] ?? ''
  const mapped = COMMAND_TO_TYPE[command.toLowerCase()]
  if (mapped) return mapped
  if (taskType && (taskType === 'UserDataUpdate' || taskType === 'DepotMaintain')) return taskType
  return null
}

function normalizeLegacyTimes(value: unknown): string | number | null {
  if (typeof value === 'number' && Number.isFinite(value) && value > 0) return value
  if (typeof value === 'string' && value.trim()) {
    const numeric = Number(value)
    if (Number.isFinite(numeric) && numeric > 0) return value.trim()
  }
  return null
}

function convertLegacyFlowToWire(flow: readonly unknown[]): Record<string, unknown>[] {
  const out: Record<string, unknown>[] = []
  for (const raw of flow) {
    if (!isRecord(raw)) continue
    const type = resolveLegacyType(raw)
    if (!type) continue
    const id = typeof raw.id === 'string' && raw.id.trim() ? raw.id.trim() : `${type.toLowerCase()}-${out.length}`
    const params = isRecord(raw.params) ? { ...raw.params } : {}
    const name = typeof raw.name === 'string' && raw.name.trim() ? raw.name.trim() : type
    const enabled = typeof raw.enabled === 'boolean' ? raw.enabled : true
    const base: Record<string, unknown> = { id, name, type, params, enabled }
    if (typeof raw.required === 'boolean') base.required = raw.required
    if (Array.isArray(raw.daysOfWeek)) base.daysOfWeek = raw.daysOfWeek
    if (raw.dailyOnce === true) base.dailyOnce = true
    if (type === 'CloseDown') {
      const depot = params.recognizeDepotBeforeClose === true
      const operbox = params.recognizeOperBoxBeforeClose === true
      delete params.recognizeDepotBeforeClose
      delete params.recognizeOperBoxBeforeClose
      if (depot) {
        out.push({
          id: `${id}#depot`, name: '关闭前仓库识别', type: 'Depot', params: { enable: true }, enabled,
          ...(typeof raw.required === 'boolean' ? { required: raw.required } : {}),
        })
      }
      if (operbox) {
        out.push({
          id: `${id}#operbox`, name: '关闭前干员识别', type: 'OperBox', params: { enable: true }, enabled,
          ...(typeof raw.required === 'boolean' ? { required: raw.required } : {}),
        })
      }
      out.push(base)
      continue
    }
    if (type === 'Fight') {
      const stages = Array.isArray(params.stages) ? params.stages : []
      const entries: Array<{ stage: string; times: string | number | null }> = []
      for (const stageRaw of stages) {
        if (typeof stageRaw === 'string' && stageRaw.trim()) {
          entries.push({ stage: stageRaw.trim(), times: normalizeLegacyTimes(params.times) })
        } else if (isRecord(stageRaw) && typeof stageRaw.stage === 'string' && stageRaw.stage.trim()) {
          entries.push({ stage: stageRaw.stage.trim(), times: normalizeLegacyTimes(stageRaw.times) })
        }
      }
      if (entries.length === 0) {
        const stage = typeof params.stage === 'string' ? params.stage.trim() : ''
        if (!stage) continue
        entries.push({ stage, times: normalizeLegacyTimes(params.times) })
      }
      delete params.stages
      delete params.stage
      delete params.times
      delete params.smart
      delete params.pinned
      delete params.trainingOperators
      entries.forEach((entry, index) => {
        const entryParams: Record<string, unknown> = { ...params, stage: entry.stage }
        if (entry.times !== null) entryParams.times = entry.times
        out.push({
          ...base,
          id: index === 0 ? id : `${id}#${index + 1}`,
          params: entryParams,
        })
      })
      continue
    }
    out.push(base)
  }
  return out
}

function mapParamsForLegacy(value: unknown): Record<string, unknown> {
  const source = isRecord(value) ? { ...value } : {}
  const rename = (from: string, to: string) => {
    if (from in source && !(to in source)) {
      source[to] = source[from]
    }
    delete source[from]
  }
  rename('client_type', 'clientType')
  rename('account_name', 'accountName')
  rename('medicine_expire_days', 'medicineExpireDays')
  for (const key of ['buy_first', 'blacklist', 'first_tags', 'preserve_tags']) {
    const current = source[key]
    if (Array.isArray(current)) {
      source[key] = current.filter(item => typeof item === 'string').join(',')
    }
  }
  return source
}

function convertWireFlowToLegacy(flow: unknown): unknown[] {
  if (!Array.isArray(flow)) return []
  const entries = flow.filter((item): item is Record<string, unknown> => isRecord(item))
  const out: unknown[] = []
  let index = 0
  while (index < entries.length) {
    const item = entries[index]!
    const type = typeof item.type === 'string' ? item.type : ''
    const id = typeof item.id === 'string' ? item.id : `task-${index}`
    if (type === 'Fight') {
      const baseMatch = /^(.*)#\d+$/.exec(id)
      const baseKey = baseMatch ? baseMatch[1] : id
      const stages: Array<{ stage: string; times: string }> = []
      const group: Record<string, unknown>[] = [item]
      let cursor = index + 1
      while (cursor < entries.length) {
        const next = entries[cursor]!
        if (next.type !== 'Fight') break
        const nextId = typeof next.id === 'string' ? next.id : ''
        const nextBase = /^(.*)#\d+$/.exec(nextId)?.[1] ?? nextId
        if (nextBase !== baseKey) break
        group.push(next)
        cursor += 1
      }
      const firstParams = mapParamsForLegacy(item.params)
      for (const entry of group) {
        const params = isRecord(entry.params) ? entry.params : {}
        const stage = typeof params.stage === 'string' ? params.stage : ''
        if (!stage) continue
        const times = params.times === undefined || params.times === null ? '' : String(params.times)
        stages.push({ stage, times })
      }
      const combinedParams: Record<string, unknown> = { ...firstParams, stages }
      delete combinedParams.stage
      delete combinedParams.times
      out.push({
        id: baseKey,
        name: item.name ?? type,
        commandId: 'fight',
        taskType: 'Fight',
        params: combinedParams,
        enabled: item.enabled !== false,
        ...(typeof item.required === 'boolean' ? { required: item.required } : {}),
        ...(Array.isArray(item.daysOfWeek) ? { daysOfWeek: item.daysOfWeek } : {}),
        ...(item.dailyOnce === true ? { dailyOnce: true } : {}),
      })
      index = cursor
      continue
    }
    if (type === 'CloseDown') {
      const params: Record<string, unknown> = mapParamsForLegacy(item.params)
      if (typeof id === 'string') {
        const depotId = `${id}#depot`
        const operboxId = `${id}#operbox`
        const depot = entries.find(entry => entry.type === 'Depot' && entry.id === depotId)
        const operbox = entries.find(entry => entry.type === 'OperBox' && entry.id === operboxId)
        if (depot) params.recognizeDepotBeforeClose = true
        if (operbox) params.recognizeOperBoxBeforeClose = true
        out.push({
          id,
          name: item.name ?? type,
          commandId: 'closedown',
          taskType: 'CloseDown',
          params,
          enabled: item.enabled !== false,
          ...(typeof item.required === 'boolean' ? { required: item.required } : {}),
        })
        index += 1
        while (index < entries.length && (entries[index] === depot || entries[index] === operbox)) index += 1
        continue
      }
    }
    const commandId = TYPE_TO_COMMAND[type] ?? type.toLowerCase()
    out.push({
      id,
      name: item.name ?? type,
      commandId,
      taskType: type,
      params: mapParamsForLegacy(item.params),
      enabled: item.enabled !== false,
      ...(typeof item.required === 'boolean' ? { required: item.required } : {}),
      ...(Array.isArray(item.daysOfWeek) ? { daysOfWeek: item.daysOfWeek } : {}),
      ...(item.dailyOnce === true ? { dailyOnce: true } : {}),
    })
    index += 1
  }
  // CloseDown 的 Depot/OperBox 前缀可能出现在 CloseDown 之前，需要过滤掉已被折叠的项。
  const foldedIds = new Set<string>()
  for (const item of out) {
    if (isRecord(item) && item.commandId === 'closedown') {
      const id = typeof item.id === 'string' ? item.id : ''
      const params = isRecord(item.params) ? item.params : {}
      if (params.recognizeDepotBeforeClose === true) foldedIds.add(`${id}#depot`)
      if (params.recognizeOperBoxBeforeClose === true) foldedIds.add(`${id}#operbox`)
    }
  }
  return out.filter(item => {
    if (!isRecord(item)) return false
    const id = typeof item.id === 'string' ? item.id : ''
    if (!foldedIds.has(id)) return true
    return false
  })
}

function mapWireProfile(profile: WireProfile): ExecutionProfile {
  return {
    id: profile.id,
    name: profile.name,
    taskFlow: convertWireFlowToLegacy(profile.taskFlow),
  }
}

function mapSchedule(schedule: WirePlan['schedule']): ExecutionPlanSchedule {
  const times = Array.isArray(schedule?.times)
    ? schedule.times.filter((time): time is string => typeof time === 'string')
    : []
  const pausedTimes = Array.isArray(schedule?.pausedTimes)
    ? schedule.pausedTimes.filter((time): time is string => typeof time === 'string')
    : []
  return { enabled: schedule?.enabled === true, times, pausedTimes }
}

function mapWirePlan(plan: WirePlan): ExecutionPlan {
  return {
    id: plan.id,
    name: plan.name,
    profileIds: Array.isArray(plan.profileIds) ? plan.profileIds : [],
    failurePolicy: plan.failurePolicy === 'continue' ? 'continue' : 'stop',
    schedule: mapSchedule(plan.schedule),
    timezoneProfileId: plan.timezoneProfileId ?? null,
  }
}

function buildDocument(profiles: WireProfile[], plans: WirePlan[]): ExecutionProfilesDocument {
  const mappedProfiles = profiles.map(mapWireProfile)
  const mappedPlans = plans.map(mapWirePlan)
  const activeProfileId = profiles.find(profile => profile.active)?.id ?? mappedProfiles[0]?.id ?? ''
  const known = new Set(mappedProfiles.map(profile => profile.id))
  return {
    version: 2,
    revision: Math.max(1, mappedProfiles.length + mappedPlans.length),
    activeProfileId,
    profiles: mappedProfiles,
    plans: mappedPlans.map(plan => ({
      ...plan,
      profileIds: plan.profileIds.filter(profileId => known.has(profileId)),
      timezoneProfileId: plan.timezoneProfileId && known.has(plan.timezoneProfileId) ? plan.timezoneProfileId : null,
    })),
  }
}

async function readProfiles(signal?: AbortSignal): Promise<ApiResponse<{ items?: WireProfile[] }>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/profiles`, { signal })
  return parseJsonResponse<ApiResponse<{ items?: WireProfile[] }>>(response)
}

async function readPlans(signal?: AbortSignal): Promise<ApiResponse<{ items?: WirePlan[] }>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/plans`, { signal })
  return parseJsonResponse<ApiResponse<{ items?: WirePlan[] }>>(response)
}

export async function getExecutionProfiles(signal?: AbortSignal): Promise<ApiResponse<ExecutionProfilesDocument>> {
  try {
    const [profiles, plans] = await Promise.all([readProfiles(signal), readPlans(signal)])
    if (!profiles.success) return profiles as unknown as ApiResponse<ExecutionProfilesDocument>
    if (!plans.success) return plans as unknown as ApiResponse<ExecutionProfilesDocument>
    return {
      success: true,
      data: buildDocument(profiles.data?.items ?? [], plans.data?.items ?? []),
    }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '无法读取执行配置', retryable: true,
    }))
  }
}

export async function saveExecutionProfiles(
  document: ExecutionProfilesDocument,
  _expectedRevision?: number,
): Promise<ApiResponse<ExecutionProfilesDocument>> {
  try {
    const current = await getExecutionProfiles()
    if (!current.success) return current as ApiResponse<ExecutionProfilesDocument>
    const currentDoc = current.data!
    const existingIds = new Set(currentDoc.profiles.map(profile => profile.id))
    const nextIds = new Set(document.profiles.map(profile => profile.id))
    for (const profile of document.profiles) {
      const payload = { name: profile.name, taskFlow: convertLegacyFlowToWire(profile.taskFlow as unknown[]) }
      if (existingIds.has(profile.id)) {
        await fetchWithAuth(`${API_BASE_URL}/profiles/${encodeURIComponent(profile.id)}`, {
          method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload),
        })
      } else {
        const created = await fetchWithAuth(`${API_BASE_URL}/profiles`, {
          method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload),
        })
        const parsed = await parseJsonResponse<ApiResponse<WireProfile>>(created)
        if (!parsed.success) return parsed as unknown as ApiResponse<ExecutionProfilesDocument>
      }
    }
    for (const existing of currentDoc.profiles) {
      if (!nextIds.has(existing.id)) {
        await fetchWithAuth(`${API_BASE_URL}/profiles/${encodeURIComponent(existing.id)}`, { method: 'DELETE' })
      }
    }
    const updated = await getExecutionProfiles()
    return updated
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '保存执行配置失败', retryable: true,
    }))
  }
}

export async function setActiveExecutionProfile(profileId: string, _expectedRevision?: number): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/profiles/${encodeURIComponent(profileId)}/activate`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}',
  })
  const parsed = await parseJsonResponse<ApiResponse<WireProfile>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<ExecutionProfilesDocument>
  return getExecutionProfiles()
}

export async function createExecutionProfile(name: string, _expectedRevision?: number): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/profiles`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }),
  })
  const parsed = await parseJsonResponse<ApiResponse<WireProfile>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<ExecutionProfilesDocument>
  const createdId = parsed.data?.id
  if (createdId) {
    await fetchWithAuth(`${API_BASE_URL}/profiles/${encodeURIComponent(createdId)}/activate`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}',
    })
  }
  const document = await getExecutionProfiles()
  if (document.success && createdId) {
    return { ...document, meta: { ...(document.meta ?? {}), createdProfileId: createdId } }
  }
  return document
}

export interface DeleteExecutionProfileOptions {
  deleteData?: boolean
  confirmDeleteData?: boolean
}

export async function deleteExecutionProfile(
  profileId: string,
  _expectedRevision?: number,
  options: DeleteExecutionProfileOptions = {},
): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const init: RequestInit = { method: 'DELETE' }
  if (options.deleteData || options.confirmDeleteData) {
    const body: Record<string, boolean> = {}
    if (options.deleteData) body.deleteData = true
    if (options.confirmDeleteData) body.confirmDeleteData = true
    init.headers = { 'Content-Type': 'application/json' }
    init.body = JSON.stringify(body)
  }
  const response = await fetchWithAuth(`${API_BASE_URL}/profiles/${encodeURIComponent(profileId)}`, init)
  const parsed = await parseJsonResponse<ApiResponse<unknown>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<ExecutionProfilesDocument>
  const removed = isRecord(parsed.data) && Array.isArray(parsed.data.removedPlans) ? parsed.data.removedPlans : []
  const document = await getExecutionProfiles()
  if (document.success) {
    return { ...document, meta: { ...(document.meta ?? {}), removedPlans: removed } }
  }
  return document
}

export async function updateProfileTaskFlow(
  profileId: string,
  taskFlow: readonly unknown[],
): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/profiles/${encodeURIComponent(profileId)}`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ taskFlow: convertLegacyFlowToWire(taskFlow) }),
  })
  const parsed = await parseJsonResponse<ApiResponse<WireProfile>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<ExecutionProfilesDocument>
  return getExecutionProfiles()
}

export async function renameExecutionProfileApi(profileId: string, name: string): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/profiles/${encodeURIComponent(profileId)}`, {
    method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }),
  })
  const parsed = await parseJsonResponse<ApiResponse<WireProfile>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<ExecutionProfilesDocument>
  return getExecutionProfiles()
}

export async function createPlanApi(payload: {
  name: string
  profileIds: string[]
  failurePolicy: string
  schedule?: ExecutionPlanSchedule
  timezoneProfileId?: string | null
}): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/plans`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
  const parsed = await parseJsonResponse<ApiResponse<WirePlan>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<ExecutionProfilesDocument>
  const document = await getExecutionProfiles()
  if (document.success && document.data) {
    return { ...document, meta: { ...(document.meta ?? {}), createdPlanId: parsed.data?.id } }
  }
  return document
}

export async function updatePlanApi(
  planId: string,
  patch: Record<string, unknown>,
): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/plans/${encodeURIComponent(planId)}`, {
    method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(patch),
  })
  const parsed = await parseJsonResponse<ApiResponse<WirePlan>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<ExecutionProfilesDocument>
  return getExecutionProfiles()
}

export async function deletePlanApi(planId: string): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const response = await fetchWithAuth(`${API_BASE_URL}/plans/${encodeURIComponent(planId)}`, { method: 'DELETE' })
  const parsed = await parseJsonResponse<ApiResponse<unknown>>(response)
  if (!parsed.success) return parsed as unknown as ApiResponse<ExecutionProfilesDocument>
  return getExecutionProfiles()
}

export interface ExecuteExecutionPlanOptions {
  idempotencyKey?: string
  signal?: AbortSignal
}

export async function executeExecutionPlan(
  planId: string,
  options: ExecuteExecutionPlanOptions = {},
): Promise<ApiResponse> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (options.idempotencyKey) headers['Idempotency-Key'] = options.idempotencyKey
  const response = await fetchWithAuth(
    `${API_BASE_URL}/plans/${encodeURIComponent(planId)}/execute`,
    { method: 'POST', headers, signal: options.signal },
  )
  const parsed = await parseJsonResponse<ApiResponse<any>>(response)
  if (!parsed.success) return parsed
  const wire = parsed.data
  if (!isRecord(wire) || typeof wire.id !== 'string') {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '计划执行响应无法识别',
    }))
  }
  const run = mapRunView(wire as any)
  return {
    success: true,
    data: {
      runId: run.runId,
      state: run.state,
      pollUrl: `/api/runs/${run.runId}`,
      stopUrl: `/api/runs/${run.runId}/stop`,
      run,
    },
    meta: parsed.meta,
  }
}


export async function executeProfileTaskFlow(
  profileId: string,
  taskFlow: readonly unknown[],
  options: { idempotencyKey?: string; signal?: AbortSignal } = {},
): Promise<ApiResponse> {
  try {
    const updated = await updateProfileTaskFlow(profileId, taskFlow)
    if (!updated.success) return updated
    const profilesResult = await readProfiles(options.signal)
    if (!profilesResult.success) return profilesResult
    const profile = (profilesResult.data?.items ?? []).find(item => item.id === profileId)
    const plansResult = await readPlans(options.signal)
    if (!plansResult.success) return plansResult
    const existing = (plansResult.data?.items ?? []).find(plan => (
      Array.isArray(plan.profileIds) && plan.profileIds.length === 1 && plan.profileIds[0] === profileId
    ))
    let planId = existing?.id ?? ''
    if (!planId) {
      const created = await fetchWithAuth(`${API_BASE_URL}/plans`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: `${profile?.name || '当前配置'} 自动流程`,
          profileIds: [profileId],
          failurePolicy: 'stop',
          schedule: { enabled: false, times: [], pausedTimes: [] },
          timezoneProfileId: profileId,
        }),
      })
      const createdParsed = await parseJsonResponse<ApiResponse<WirePlan>>(created)
      if (!createdParsed.success) return createdParsed as unknown as ApiResponse
      planId = createdParsed.data?.id ?? ''
    }
    if (!planId) {
      return apiFailureResponse(new ApiRequestError({
        kind: 'api', code: 'validation.invalid_argument', message: '无法创建计划资源',
      }))
    }
    const headers: Record<string, string> = { 'Content-Type': 'application/json' }
    if (options.idempotencyKey) headers['Idempotency-Key'] = options.idempotencyKey
    const response = await fetchWithAuth(`${API_BASE_URL}/plans/${encodeURIComponent(planId)}/execute`, {
      method: 'POST',
      headers,
      signal: options.signal,
    })
    const parsed = await parseJsonResponse<ApiResponse<Record<string, unknown>>>(response)
    if (!parsed.success) return parsed
    const wire = parsed.data
    if (!isRecord(wire) || typeof wire.id !== 'string') {
      return apiFailureResponse(new ApiRequestError({
        kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '任务流程执行响应无法识别',
      }))
    }
    const run = mapRunView(wire as any)
    return {
      success: true,
      data: {
        runId: run.runId,
        state: run.state,
        pollUrl: `/api/runs/${run.runId}`,
        stopUrl: `/api/runs/${run.runId}/stop`,
        run,
      },
      meta: parsed.meta,
    }
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '任务流程执行失败', retryable: true,
    }))
  }
}

export function readExecutionPlanRejection(data: unknown): string | null {
  if (!isRecord(data)) return null
  if (data.success !== false) return null
  const message = typeof data.message === 'string' ? data.message.trim() : ''
  return message || '执行计划未能开始'
}

