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
import {
  continueRun,
  skipRun,
  submitRunSteps,
  type AgentRequestOptions,
  type RunStepInput,
} from '@/features/task-execution'
import type { CopilotDifficulty, CopilotRaid } from '../types'
import type { CopilotSearchRequest } from '../model/copilotDiscovery'
import { rememberCopilotRunMeta } from '../model/runMetadata'

type Schemas = components['schemas']

const importCache = new Map<string, string>()

function failure(message: string, code = 'INVALID_DOMAIN_PAYLOAD'): ApiResponse {
  return apiFailureResponse(new ApiRequestError({ kind: 'api', code, message }))
}

async function fetchJson<T>(request: Promise<ApiResponse<T>>): Promise<ApiResponse<T>> {
  try {
    return await request
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<T>(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '无法连接后端服务', retryable: true,
    }))
  }
}

export interface CopilotFileUploadPayload {
  path: string
  name?: string
  bytes?: number
  stage?: string
  stageId?: string
}

export async function uploadCopilotFile(
  file: File,
): Promise<ApiResponse<CopilotFileUploadPayload>> {
  let content: string
  try {
    content = await file.text()
  } catch (error) {
    return apiFailureResponse<CopilotFileUploadPayload>(new ApiRequestError({
      kind: 'transport', code: 'FILE_READ_FAILED',
      message: error instanceof Error && error.message ? error.message : '无法读取作业文件',
    }))
  }
  const result = await fetchJson(apiClient.POST('/api/copilots/import', {
    body: { name: file.name, content },
  }))
  if (!result.success) return apiFailureResult<CopilotFileUploadPayload>(result)
  const data: Partial<Schemas['CopilotImportView']> = isRecord(result.data) ? result.data : {}
  if (typeof data.path !== 'string' || !data.path.trim()) {
    return apiFailureResponse<CopilotFileUploadPayload>(new ApiRequestError({
      kind: 'api', code: 'INVALID_DOMAIN_PAYLOAD', message: '作业文件上传响应格式不正确',
    }))
  }
  return {
    success: true,
    data: {
      path: data.path,
      name: typeof data.name === 'string' ? data.name : file.name,
      bytes: typeof data.bytes === 'number' ? data.bytes : content.length,
      ...(typeof data.stage === 'string' ? { stage: data.stage } : {}),
      ...(typeof data.stageId === 'string' ? { stageId: data.stageId } : {}),
    },
    meta: result.meta,
  }
}

const copilotSearchQuery = (request: CopilotSearchRequest) => {
  const operators = [
    ...request.includedOperators,
    ...request.excludedOperators.map(operator => `~${operator}`),
  ]
  return {
    document: request.keyword,
    level: request.level,
    ...(operators.length ? { operator: operators.join(',') } : {}),
    orderBy: request.orderBy,
    page: request.page,
    limit: request.limit,
  }
}

export async function searchCopilot(
  request: CopilotSearchRequest,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  const result = await fetchJson(apiClient.GET('/api/copilots', {
    params: { query: copilotSearchQuery(request) },
    signal,
  }))
  if (!result.success) return result
  return { success: true, data: result.data, meta: result.meta }
}

export async function getCopilotStages(signal?: AbortSignal): Promise<ApiResponse> {
  return fetchJson(apiClient.GET('/api/copilots/stages', { signal }))
}

export async function searchParadoxCopilot(operatorName: string, signal?: AbortSignal): Promise<ApiResponse> {
  const result = await fetchJson(apiClient.GET('/api/copilots', {
    params: { query: { query: operatorName, limit: 30 } },
    signal,
  }))
  if (!result.success) return result
  const data: Partial<Schemas['CopilotSearchResult']> = isRecord(result.data) ? result.data : {}
  return {
    success: true,
    data: {
      operator: operatorName,
      copilots: Array.isArray(data.copilots) ? data.copilots : [],
      ...(isRecord(data.recommended) ? { recommended: data.recommended } : {}),
    },
    meta: result.meta,
  }
}

export async function getCopilotInfo(copilotId: string, signal?: AbortSignal): Promise<ApiResponse> {
  const result = await fetchJson(apiClient.GET('/api/copilots/{id}', {
    params: { path: { id: copilotId } },
    signal,
  }))
  if (!result.success) {
    if (result.errorInfo?.code === 'copilot.not_found') {
      return { success: true, data: { status_code: 404, data: null } }
    }
    return result
  }
  const detail: Partial<Schemas['CopilotDetailView']> = isRecord(result.data) ? result.data : {}
  return {
    success: true,
    data: {
      status_code: typeof detail.statusCode === 'number' ? detail.statusCode : 200,
      stage: detail.stage,
      stageId: detail.stageId,
      data: {
        content: detail.content,
        ...detail,
      },
    },
    meta: result.meta,
  }
}

export async function getCopilotSet(copilotId: string, signal?: AbortSignal): Promise<ApiResponse> {
  const result = await fetchJson(apiClient.GET('/api/copilot-sets/{id}', {
    params: { path: { id: copilotId } },
    signal,
  }))
  if (!result.success) return result
  const data: Partial<Schemas['CopilotSetView']> = isRecord(result.data) ? result.data : {}
  const items = Array.isArray(data.items) ? data.items : []
  const ids = items.flatMap(item => isRecord(item) && typeof item.id === 'number' ? [item.id] : [])
  return {
    success: true,
    data: { status_code: 200, data: { copilot_ids: ids } },
    meta: result.meta,
  }
}

export async function getCopilotSetPlan(
  copilotId: string,
  raid: CopilotRaid = 'normal',
  profileId?: string,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  const query: { raid: string; profileId?: string } = { raid }
  if (profileId) query.profileId = profileId
  const result = await fetchJson(apiClient.GET('/api/copilot-sets/{id}', {
    params: { path: { id: copilotId }, query },
    signal,
  }))
  if (!result.success) return result
  const data: Partial<Schemas['CopilotSetView']> = isRecord(result.data) ? result.data : {}
  const items = Array.isArray(data.items)
    ? data.items.flatMap(item => {
        if (!isRecord(item)) return []
        const details = Array.isArray(item.operatorDetails) ? item.operatorDetails : []
        const groups = Array.isArray(item.groupNames)
          ? item.groupNames.filter((name): name is string => typeof name === 'string').map(name => ({ name }))
          : []
        return [{
          ...item,
          operators: details.length ? details : undefined,
          groups: groups.length ? groups : undefined,
        }]
      })
    : []
  const entries = Array.isArray(data.entries) ? data.entries : []
  return {
    success: true,
    data: { ...data, items, entries },
    meta: result.meta,
  }
}

function parseCopilotUriId(value: string): { id: string; isSet: boolean } | null {
  const match = String(value).trim().replace(/^(?:prts|maa):\/\//i, '').match(/^(s?)(\d+)$/i)
  return match ? { id: match[2]!, isSet: match[1]!.toLowerCase() === 's' } : null
}

async function importCopilotContent(id: string, nameHint?: string): Promise<string> {
  const cacheKey = String(id).replace(/^s/i, '')
  const cached = importCache.get(cacheKey)
  if (cached) return cached
  const detail = await fetchJson(apiClient.GET('/api/copilots/{id}', {
    params: { path: { id } },
  }))
  if (!detail.success) throw new Error(detail.message || '读取作业详情失败')
  const data: Partial<Schemas['CopilotDetailView']> = isRecord(detail.data) ? detail.data : {}
  if (!isRecord(data.content)) throw new Error('作业内容为空，无法导入')
  const imported = await fetchJson(apiClient.POST('/api/copilots/import', {
    body: {
      name: nameHint || `prts-${id}.json`,
      content: JSON.stringify(data.content),
    },
  }))
  if (!imported.success) throw new Error(imported.message || '作业文件导入失败')
  const path = isRecord(imported.data) && typeof imported.data.path === 'string' ? imported.data.path : ''
  if (!path) throw new Error('作业文件导入响应无效')
  importCache.set(cacheKey, path)
  return path
}

async function resolveCombatPositionals(positionals: string[]): Promise<string[]> {
  const paths: string[] = []
  for (const positional of positionals) {
    const parsed = parseCopilotUriId(positional)
    if (parsed) {
      paths.push(await importCopilotContent(parsed.id, `prts-${parsed.id}.json`))
    } else {
      paths.push(positional)
    }
  }
  return paths
}

function parseCombatFlags(args: string[]): { positionals: string[]; flags: Map<string, string | true> } {
  const positionals: string[] = []
  const flags = new Map<string, string | true>()
  for (let index = 0; index < args.length; index += 1) {
    const arg = args[index]!
    if (arg.startsWith('--')) {
      const next = args[index + 1]
      if (next && !next.startsWith('--')) {
        flags.set(arg, next)
        index += 1
      } else {
        flags.set(arg, true)
      }
    } else {
      positionals.push(arg)
    }
  }
  return { positionals, flags }
}

function parseIntegerFlag(value: string | true | undefined): number | undefined {
  if (typeof value !== 'string') return undefined
  const parsed = Number.parseInt(value, 10)
  return Number.isFinite(parsed) ? parsed : undefined
}

function buildSingleTaskStep(
  command: string,
  args: string[],
  taskName: string,
  paths: string[],
): RunStepInput {
  const taskId = command.toLowerCase()
  const { flags } = parseCombatFlags(args)
  const params: Record<string, unknown> = {}
  const raidFlag = flags.get('--raid')
  const raid = typeof raidFlag === 'string' && raidFlag !== 'normal' && raidFlag !== 'auto'
  const loopTimes = parseIntegerFlag(flags.get('--loop-times'))
  const formationIndex = parseIntegerFlag(flags.get('--formation-index'))
  const supportUsage = parseIntegerFlag(flags.get('--support-unit-usage'))
  if (taskId === 'copilot' || taskId === 'ssscopilot') {
    if (loopTimes !== undefined) params.loop_times = loopTimes
    if (taskId === 'copilot') {
      if (flags.has('--formation')) params.formation = true
      if (flags.has('--ignore-requirements')) params.ignore_requirements = true
      if (flags.has('--add-trust')) params.add_trust = true
      if (flags.has('--use-sanity-potion')) params.use_sanity_potion = true
      if (formationIndex !== undefined) params.formation_index = formationIndex
      if (supportUsage !== undefined) params.support_unit_usage = supportUsage
      if (typeof flags.get('--support-unit-name') === 'string') {
        params.support_unit_name = flags.get('--support-unit-name')
      }
    }
  }
  if (taskId === 'paradoxcopilot') {
    const strategy = flags.get('--execution-strategy')
    params.execution_strategy = strategy === 'stop' ? 'stop' : 'continue'
  }
  if (taskId === 'paradoxcopilot' && paths.length > 1) {
    params.list = paths
  } else if (paths.length > 1) {
    params.copilot_list = paths.map((filename, index) => ({
      filename,
      id: index,
      ...(raid ? { is_raid: true } : {}),
    }))
  } else if (paths[0]) {
    if (raid && (taskId === 'copilot' || taskId === 'ssscopilot')) {
      params.copilot_list = [{ filename: paths[0], id: 0, is_raid: true }]
    } else {
      params.filename = paths[0]
    }
  }
  return { name: taskName, type: taskId === 'copilot' ? 'Copilot' : taskId === 'ssscopilot' ? 'SSSCopilot' : 'ParadoxCopilot', params }
}

export async function executePredefinedTaskArgs(
  taskType: string,
  args: string[] = [],
  _taskConfig: unknown = null,
  signal: AbortSignal | null = null,
  taskName: string | null = null,
  _taskTypeLabel: string | null = null,
  _waitForCompletion: boolean = false,
  options: AgentRequestOptions = {},
): Promise<ApiResponse> {
  const taskId = taskType.toLowerCase()
  if (!['copilot', 'ssscopilot', 'paradoxcopilot'].includes(taskId)) {
    return failure('无法识别的任务类型', 'validation.invalid_argument')
  }
  try {
    const { positionals } = parseCombatFlags(args.map(arg => String(arg)))
    const paths = await resolveCombatPositionals(positionals)
    if (paths.length === 0) return failure('请输入至少一个作业链接或文件', 'validation.invalid_argument')
    const step = buildSingleTaskStep(taskId, args.map(arg => String(arg)), taskName || taskId, paths)
    return submitRunSteps([step], {
      idempotencyKey: options.idempotencyKey,
      profileId: options.profileId,
      signal: signal ?? undefined,
    })
  } catch (error) {
    return failure(error instanceof Error ? error.message : '作业执行提交失败')
  }
}

export type CopilotSetRunMode = 'continuous' | 'manual'

export interface CopilotSetExecutePayload {
  raid: CopilotRaid
  selectedIndexes: number[]
  options?: Record<string, unknown>
  mode?: CopilotSetRunMode
  profileId?: string
  waitForCompletion?: boolean
}

function optionsToParams(options: Record<string, unknown> | undefined): Record<string, unknown> {
  const source = isRecord(options) ? options : {}
  const params: Record<string, unknown> = {}
  if (source.ignoreRequirements !== undefined) params.ignore_requirements = source.ignoreRequirements === true
  if (source.loopTimes !== undefined && source.loopTimes !== '') {
    const value = Number(source.loopTimes)
    if (Number.isFinite(value)) params.loop_times = Math.max(1, Math.trunc(value))
  }
  if (source.useSanityPotion !== undefined) params.use_sanity_potion = source.useSanityPotion === true
  if (source.addTrust !== undefined) params.add_trust = source.addTrust === true
  if (source.formationIndex !== undefined && source.formationIndex !== '') {
    const value = Number(source.formationIndex)
    if (Number.isFinite(value)) params.formation_index = Math.trunc(value)
  }
  if (source.supportUsage !== undefined && source.supportUsage !== '') {
    const value = Number(source.supportUsage)
    if (Number.isFinite(value)) params.support_unit_usage = Math.trunc(value)
  }
  if (typeof source.supportName === 'string' && source.supportName.trim()) {
    params.support_unit_name = source.supportName.trim()
  }
  if (source.formationMode === 'on') params.formation = true
  if (source.formationMode === 'off') params.formation = false
  return params
}

function buildEntryStep(
  filename: string,
  name: string,
  raidMode: string | null | undefined,
  options: Record<string, unknown> | undefined,
): RunStepInput {
  const params = optionsToParams(options)
  if (raidMode === 'raid') {
    params.copilot_list = [{ filename, id: 0, is_raid: true }]
  } else {
    params.filename = filename
  }
  return { name, type: 'Copilot', params }
}

export async function executeCopilotSetPlan(
  copilotId: string,
  payload: CopilotSetExecutePayload,
  options: AgentRequestOptions = {},
): Promise<ApiResponse> {
  try {
    const query: { raid: string; profileId?: string } = { raid: payload.raid }
    if (payload.profileId) query.profileId = payload.profileId
    const setResult = await fetchJson(apiClient.GET('/api/copilot-sets/{id}', {
      params: { path: { id: copilotId }, query },
    }))
    if (!setResult.success) return setResult
    const set: Partial<Schemas['CopilotSetView']> = isRecord(setResult.data) ? setResult.data : {}
    const entries = Array.isArray(set.entries) ? set.entries : []
    const selected = new Set(payload.selectedIndexes)
    const targetEntries = entries.filter(entry => (
      isRecord(entry)
      && typeof entry.itemIndex === 'number'
      && selected.has(entry.itemIndex)
      && entry.completed !== true
    ))
    if (targetEntries.length === 0) return failure('没有可执行的作业条目', 'validation.invalid_argument')
    const steps: RunStepInput[] = []
    const progressEntries: Array<{ stepIndex: number; entryKey: string }> = []
    for (const entry of targetEntries) {
      if (!isRecord(entry) || typeof entry.copilotId !== 'number') continue
      const filename = await importCopilotContent(String(entry.copilotId), `prts-${entry.copilotId}.json`)
      const name = typeof entry.displayStage === 'string' && entry.displayStage.trim()
        ? entry.displayStage
        : `作业 #${entry.copilotId}`
      const mode = typeof entry.mode === 'string' && entry.mode ? entry.mode : 'normal'
      const stepIndex = steps.length
      steps.push(buildEntryStep(filename, name, typeof entry.mode === 'string' ? entry.mode : null, payload.options))
      const entryKey = typeof entry.key === 'string' && entry.key
        ? entry.key
        : `${entry.itemIndex}:${entry.copilotId}:${mode}`
      progressEntries.push({ stepIndex, entryKey })
    }
    if (steps.length === 0) return failure('没有可执行的作业条目', 'validation.invalid_argument')
    const response = await submitRunSteps(steps, {
      idempotencyKey: options.idempotencyKey,
      profileId: payload.profileId,
      pauseAfterEach: payload.mode === 'manual',
      copilotProgress: { setId: String(copilotId), entries: progressEntries },
    })
    const runId = response.success && typeof response.data?.runId === 'string' ? response.data.runId : ''
    if (runId) {
      rememberCopilotRunMeta(runId, {
        kind: 'set',
        setId: String(copilotId),
        name: typeof set.name === 'string' ? set.name : '',
        mode: payload.mode === 'manual' ? 'manual' : 'continuous',
        raid: payload.raid,
        failurePolicy: 'stop',
        entries: targetEntries.flatMap(entry => isRecord(entry) ? [{
          key: typeof entry.key === 'string' ? entry.key : null,
          itemIndex: typeof entry.itemIndex === 'number' ? entry.itemIndex : null,
          copilotId: typeof entry.copilotId === 'number' ? entry.copilotId : null,
          stage: typeof entry.displayStage === 'string' ? entry.displayStage : null,
          mode: typeof entry.mode === 'string' ? entry.mode : null,
        }] : []),
      })
    }
    return response
  } catch (error) {
    return failure(error instanceof Error ? error.message : '作业集执行提交失败')
  }
}

export async function continueCopilotSet(
  runId: string,
  _options: { waitForCompletion?: boolean } = {},
): Promise<ApiResponse> {
  const result = await continueRun(runId)
  if (!result.success) {
    if (result.errorInfo?.code === 'run.state_conflict') {
      return { success: true, data: { runId, alreadyTerminal: true } }
    }
    return result
  }
  return { success: true, data: { runId, alreadyTerminal: false } }
}

export async function resetCopilotSetProgress(
  copilotId: string,
  profileId?: string,
): Promise<ApiResponse> {
  const result = await fetchJson(apiClient.POST('/api/copilot-sets/{id}/reset-progress', {
    params: {
      path: { id: copilotId },
      ...(profileId ? { query: { profileId } } : {}),
    },
  }))
  return result
}

export type CopilotQueueRunMode = CopilotSetRunMode

export type CopilotQueueFailurePolicy = 'stop' | 'continue'

export type CopilotQueueEntryMode = Exclude<CopilotDifficulty, 'both'>

interface CopilotQueueRunEntryBase {
  clientId: string
  mode?: CopilotRaid
}

export interface CopilotQueuePrtsEntry extends CopilotQueueRunEntryBase {
  source: 'prts'
  copilotId: number
}

export interface CopilotQueueFileEntry extends CopilotQueueRunEntryBase {
  source: 'file'
  filename: string
}

export type CopilotQueueRunEntry = CopilotQueuePrtsEntry | CopilotQueueFileEntry

export interface CopilotQueueExecutePayload {
  queueId?: string
  name?: string
  mode?: CopilotQueueRunMode
  failurePolicy?: CopilotQueueFailurePolicy
  entries: CopilotQueueRunEntry[]
  options?: Record<string, unknown>
  profileId?: string
  waitForCompletion?: boolean
}

export async function executeCopilotQueue(
  payload: CopilotQueueExecutePayload,
  options: AgentRequestOptions = {},
): Promise<ApiResponse> {
  try {
    if (!payload.entries.length) return failure('作业队列为空', 'validation.invalid_argument')
    const steps: RunStepInput[] = []
    const metaEntries: Array<Record<string, unknown>> = []
    for (const entry of payload.entries) {
      let filename: string
      let name: string
      let stage: string | null = null
      if (entry.source === 'prts') {
        filename = await importCopilotContent(String(entry.copilotId), `prts-${entry.copilotId}.json`)
        name = `作业 #${entry.copilotId}`
      } else {
        filename = entry.filename
        name = entry.filename.split(/[\\/]/).pop() || '作业文件'
      }
      if (entry.source === 'prts') {
        try {
          const detail = await fetchJson(apiClient.GET('/api/copilots/{id}', {
            params: { path: { id: String(entry.copilotId) } },
          }))
          if (detail.success && isRecord(detail.data) && typeof detail.data.stage === 'string') stage = detail.data.stage
        } catch {
          // 元数据缺少关卡不影响执行
        }
      }
      steps.push(buildEntryStep(filename, name, entry.mode === 'raid' ? 'raid' : 'normal', payload.options))
      metaEntries.push({
        clientId: entry.clientId,
        itemIndex: metaEntries.length,
        copilotId: entry.source === 'prts' ? entry.copilotId : null,
        stage,
        mode: entry.mode === 'raid' ? 'raid' : 'normal',
      })
    }
    const response = await submitRunSteps(steps, {
      idempotencyKey: options.idempotencyKey,
      profileId: payload.profileId,
      pauseAfterEach: payload.mode === 'manual',
      onFailure: payload.failurePolicy === 'stop' ? 'stop' : 'continue',
    })
    const runId = response.success && typeof response.data?.runId === 'string' ? response.data.runId : ''
    if (runId) {
      rememberCopilotRunMeta(runId, {
        kind: 'queue',
        queueId: payload.queueId ?? null,
        name: payload.name ?? null,
        mode: payload.mode === 'manual' ? 'manual' : 'continuous',
        failurePolicy: payload.failurePolicy === 'stop' ? 'stop' : 'continue',
        entries: metaEntries as never,
      })
    }
    return response
  } catch (error) {
    return failure(error instanceof Error ? error.message : '作业队列执行提交失败')
  }
}

export async function continueCopilotQueue(
  runId: string,
  _waitForCompletion = true,
): Promise<ApiResponse> {
  const result = await continueRun(runId)
  if (!result.success) {
    if (result.errorInfo?.code === 'run.state_conflict') {
      return { success: true, data: { runId, alreadyTerminal: true } }
    }
    return result
  }
  return { success: true, data: { runId, alreadyTerminal: false } }
}

export async function skipCopilotQueueEntry(runId: string): Promise<ApiResponse> {
  const result = await skipRun(runId)
  if (!result.success) return result
  const state = result.data?.state ?? 'unknown'
  const finished = state === 'succeeded' || state === 'failed' || state === 'stopped' || state === 'interrupted'
  return { success: true, data: { skipped: true, finished }, meta: result.meta }
}
