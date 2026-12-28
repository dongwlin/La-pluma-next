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
import type { ExecutionPlan, ExecutionPlanSchedule, ExecutionProfilesDocument, ExecutionProfile } from '../model/types'
import { mapRunView } from '@/features/task-execution'

type Schemas = components['schemas']
type WireProfile = Schemas['ProfileView']
type WirePlan = Schemas['PlanView']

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

function normalizeStageForWire(value: unknown): unknown {
  if (typeof value === 'string') return value.trim()
  if (!isRecord(value)) return value
  const stage = typeof value.stage === 'string' ? value.stage.trim() : value.stage
  return { ...value, ...(typeof stage === 'string' ? { stage } : {}) }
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
      if (Array.isArray(params.stages)) {
        params.stages = params.stages.map(normalizeStageForWire)
        delete params.stage
        delete params.times
        delete params.smart
        delete params.pinned
        delete params.trainingOperators
      } else if (
        params.smart !== undefined
        || params.pinned !== undefined
        || params.trainingOperators !== undefined
      ) {
        const entry: Record<string, unknown> = {}
        if (typeof params.stage === 'string') entry.stage = params.stage.trim()
        if (params.times !== undefined && params.times !== null) entry.times = params.times
        if (params.smart === true) entry.smart = true
        if (params.pinned === true) entry.pinned = true
        if (Array.isArray(params.trainingOperators)) entry.trainingOperators = params.trainingOperators
        delete params.stage
        delete params.times
        delete params.smart
        delete params.pinned
        delete params.trainingOperators
        params.stages = entry.stage ? [entry] : []
      }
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

function mergeEntryMarkers(stages: unknown[], params: Record<string, unknown>): unknown[] {
  const hasMarkers = typeof params.smart === 'boolean'
    || typeof params.pinned === 'boolean'
    || Array.isArray(params.trainingOperators)
  if (!hasMarkers || stages.length === 0) return stages
  const out = [...stages]
  const first = out[0]
  if (typeof first === 'string') {
    const record: Record<string, unknown> = { stage: first }
    if (params.smart === true) record.smart = true
    if (params.pinned === true) record.pinned = true
    if (Array.isArray(params.trainingOperators)) record.trainingOperators = params.trainingOperators
    out[0] = record
  } else if (isRecord(first)) {
    out[0] = {
      ...first,
      ...(params.smart === true ? { smart: true } : {}),
      ...(params.pinned === true ? { pinned: true } : {}),
      ...(Array.isArray(params.trainingOperators) ? { trainingOperators: params.trainingOperators } : {}),
    }
  }
  return out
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
      const stages: unknown[] = []
      for (const entry of group) {
        const params = isRecord(entry.params) ? entry.params : {}
        let entryStages: unknown[] = []
        if (Array.isArray(params.stages)) {
          entryStages = params.stages.map(stage => (
            isRecord(stage) ? { ...stage } : stage
          ))
          entryStages = mergeEntryMarkers(entryStages, params)
        } else {
          const stage = typeof params.stage === 'string' ? params.stage.trim() : ''
          if (stage) {
            const stageEntry: Record<string, unknown> = { stage, times: params.times === undefined || params.times === null ? '' : String(params.times) }
            if (params.smart === true) stageEntry.smart = true
            if (params.pinned === true) stageEntry.pinned = true
            if (Array.isArray(params.trainingOperators)) stageEntry.trainingOperators = params.trainingOperators
            entryStages = [stageEntry]
          }
        }
        stages.push(...entryStages)
      }
      const combinedParams: Record<string, unknown> = { ...firstParams, stages }
      delete combinedParams.stage
      delete combinedParams.times
      delete combinedParams.smart
      delete combinedParams.pinned
      delete combinedParams.trainingOperators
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
  return out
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

async function readProfiles(signal?: AbortSignal): Promise<ApiResponse<Schemas['ProfileListBody']>> {
  return apiClient.GET('/api/profiles', { signal })
}

async function readPlans(signal?: AbortSignal): Promise<ApiResponse<Schemas['PlanListBody']>> {
  return apiClient.GET('/api/plans', { signal })
}

export async function getExecutionProfiles(signal?: AbortSignal): Promise<ApiResponse<ExecutionProfilesDocument>> {
  try {
    const [profiles, plans] = await Promise.all([readProfiles(signal), readPlans(signal)])
    if (!profiles.success) return apiFailureResult<ExecutionProfilesDocument>(profiles)
    if (!plans.success) return apiFailureResult<ExecutionProfilesDocument>(plans)
    const profileData: Partial<Schemas['ProfileListBody']> = isRecord(profiles.data) ? profiles.data : {}
    const planData: Partial<Schemas['PlanListBody']> = isRecord(plans.data) ? plans.data : {}
    const profileItems = Array.isArray(profileData.items) ? profileData.items : []
    const planItems = Array.isArray(planData.items) ? planData.items : []
    return {
      success: true,
      data: buildDocument(profileItems, planItems),
    }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<ExecutionProfilesDocument>(new ApiRequestError({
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
    if (!current.success) return current
    const currentDoc = current.data!
    const existingIds = new Set(currentDoc.profiles.map(profile => profile.id))
    const nextIds = new Set(document.profiles.map(profile => profile.id))
    for (const profile of document.profiles) {
      const payload = { name: profile.name, taskFlow: convertLegacyFlowToWire(profile.taskFlow) }
      if (existingIds.has(profile.id)) {
        await apiClient.PUT('/api/profiles/{profileId}', {
          params: { path: { profileId: profile.id } },
          body: payload,
        })
      } else {
        const parsed = await apiClient.POST('/api/profiles', { body: payload })
        if (!parsed.success) return apiFailureResult<ExecutionProfilesDocument>(parsed)
      }
    }
    for (const existing of currentDoc.profiles) {
      if (!nextIds.has(existing.id)) {
        await apiClient.DELETE('/api/profiles/{profileId}', {
          params: { path: { profileId: existing.id } },
        })
      }
    }
    const updated = await getExecutionProfiles()
    return updated
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<ExecutionProfilesDocument>(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '保存执行配置失败', retryable: true,
    }))
  }
}

export async function setActiveExecutionProfile(profileId: string, _expectedRevision?: number): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const parsed = await apiClient.POST('/api/profiles/{profileId}/activate', {
    params: { path: { profileId } },
    headers: { 'Content-Type': 'application/json' },
    middleware: [{ onRequest: ({ request }) => new Request(request, { body: '{}' }) }],
  })
  if (!parsed.success) return apiFailureResult<ExecutionProfilesDocument>(parsed)
  return getExecutionProfiles()
}

export async function createExecutionProfile(name: string, _expectedRevision?: number): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const parsed = await apiClient.POST('/api/profiles', { body: { name } })
  if (!parsed.success) return apiFailureResult<ExecutionProfilesDocument>(parsed)
  const createdId = parsed.data?.id
  if (createdId) {
    await apiClient.POST('/api/profiles/{profileId}/activate', {
      params: { path: { profileId: createdId } },
      headers: { 'Content-Type': 'application/json' },
      middleware: [{ onRequest: ({ request }) => new Request(request, { body: '{}' }) }],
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
  let body: Schemas['DeleteProfileBody'] | undefined
  if (options.deleteData || options.confirmDeleteData) {
    body = {}
    if (options.deleteData) body.deleteData = true
    if (options.confirmDeleteData) body.confirmDeleteData = true
  }
  const parsed = await apiClient.DELETE('/api/profiles/{profileId}', {
    params: { path: { profileId } },
    ...(body ? { body } : {}),
  })
  if (!parsed.success) return apiFailureResult<ExecutionProfilesDocument>(parsed)
  const data: Partial<Schemas['DeleteProfileResult']> = isRecord(parsed.data) ? parsed.data : {}
  const removed = Array.isArray(data.removedPlans) ? data.removedPlans : []
  const pendingCleanup = Array.isArray(data.pendingCleanup)
    ? data.pendingCleanup.filter((item): item is string => typeof item === 'string')
    : []
  const document = await getExecutionProfiles()
  if (document.success) {
    return {
      ...document,
      meta: { ...(document.meta ?? {}), removedPlans: removed, pendingCleanup },
    }
  }
  return document
}

export async function updateProfileTaskFlow(
  profileId: string,
  taskFlow: readonly unknown[],
): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const parsed = await apiClient.PUT('/api/profiles/{profileId}', {
    params: { path: { profileId } },
    body: { taskFlow: convertLegacyFlowToWire(taskFlow) },
  })
  if (!parsed.success) return apiFailureResult<ExecutionProfilesDocument>(parsed)
  return getExecutionProfiles()
}

export async function renameExecutionProfileApi(profileId: string, name: string): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const parsed = await apiClient.PUT('/api/profiles/{profileId}', {
    params: { path: { profileId } },
    body: { name },
  })
  if (!parsed.success) return apiFailureResult<ExecutionProfilesDocument>(parsed)
  return getExecutionProfiles()
}

export async function createPlanApi(payload: {
  name: string
  profileIds: string[]
  failurePolicy: string
  schedule?: ExecutionPlanSchedule
  timezoneProfileId?: string | null
}): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const body: Schemas['PlanCreateBody'] = {
    name: payload.name,
    profileIds: payload.profileIds,
    failurePolicy: payload.failurePolicy === 'continue' ? 'continue' : 'stop',
    ...(payload.schedule ? {
      schedule: {
        enabled: payload.schedule.enabled === true,
        times: [...payload.schedule.times],
        pausedTimes: [...payload.schedule.pausedTimes],
      },
    } : {}),
    ...(typeof payload.timezoneProfileId === 'string' ? { timezoneProfileId: payload.timezoneProfileId } : {}),
  }
  const parsed = await apiClient.POST('/api/plans', {
    body,
    ...(payload.timezoneProfileId === null || (payload.failurePolicy !== 'stop' && payload.failurePolicy !== 'continue')
      ? { bodySerializer: () => JSON.stringify(payload) }
      : {}),
  })
  if (!parsed.success) return apiFailureResult<ExecutionProfilesDocument>(parsed)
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
  const body: Schemas['PlanUpdateBody'] = {}
  if (typeof patch.name === 'string') body.name = patch.name
  if (Array.isArray(patch.profileIds)) {
    body.profileIds = patch.profileIds.filter((id): id is string => typeof id === 'string')
  }
  if (patch.failurePolicy === 'continue' || patch.failurePolicy === 'stop') body.failurePolicy = patch.failurePolicy
  if (isRecord(patch.schedule)) {
    const schedule = patch.schedule
    body.schedule = {
      enabled: schedule.enabled === true,
      times: Array.isArray(schedule.times)
        ? schedule.times.filter((time): time is string => typeof time === 'string')
        : [],
      pausedTimes: Array.isArray(schedule.pausedTimes)
        ? schedule.pausedTimes.filter((time): time is string => typeof time === 'string')
        : [],
    }
  }
  if (typeof patch.timezoneProfileId === 'string') body.timezoneProfileId = patch.timezoneProfileId
  const parsed = await apiClient.PUT('/api/plans/{planId}', {
    params: { path: { planId } },
    body,
    ...(patch.timezoneProfileId === null ? { bodySerializer: () => JSON.stringify(patch) } : {}),
  })
  if (!parsed.success) return apiFailureResult<ExecutionProfilesDocument>(parsed)
  return getExecutionProfiles()
}

export async function deletePlanApi(planId: string): Promise<ApiResponse<ExecutionProfilesDocument>> {
  const parsed = await apiClient.DELETE('/api/plans/{planId}', {
    params: { path: { planId } },
  })
  if (!parsed.success) return apiFailureResult<ExecutionProfilesDocument>(parsed)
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
  const parsed = await apiClient.POST('/api/plans/{planId}/execute', {
    params: {
      path: { planId },
      header: { 'Idempotency-Key': options.idempotencyKey || undefined },
    },
    headers: { 'Content-Type': 'application/json' },
    signal: options.signal,
  })
  if (!parsed.success) return parsed
  const wire = parsed.data
  if (!isRecord(wire) || typeof wire.id !== 'string') {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '计划执行响应无法识别',
    }))
  }
  const run = mapRunView(wire)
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
      const createdParsed = await apiClient.POST('/api/plans', {
        body: {
          name: `${profile?.name || '当前配置'} 自动流程`,
          profileIds: [profileId],
          failurePolicy: 'stop',
          schedule: { enabled: false, times: [], pausedTimes: [] },
          timezoneProfileId: profileId,
        },
      })
      if (!createdParsed.success) return apiFailureResult(createdParsed)
      planId = createdParsed.data?.id ?? ''
    }
    if (!planId) {
      return apiFailureResponse(new ApiRequestError({
        kind: 'api', code: 'validation.invalid_argument', message: '无法创建计划资源',
      }))
    }
    const parsed = await apiClient.POST('/api/plans/{planId}/execute', {
      params: {
        path: { planId },
        header: { 'Idempotency-Key': options.idempotencyKey || undefined },
      },
      headers: { 'Content-Type': 'application/json' },
      signal: options.signal,
    })
    if (!parsed.success) return parsed
    const wire = parsed.data
    if (!isRecord(wire) || typeof wire.id !== 'string') {
      return apiFailureResponse(new ApiRequestError({
        kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '任务流程执行响应无法识别',
      }))
    }
    const run = mapRunView(wire)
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
    if (isAbortError(error)) throw error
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

