import {
  API_BASE_URL,
  apiFailureResponse,
  ApiRequestError,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  type ApiResponse,
} from '@/shared/api'
import type {
  MaterialNode,
  TrainingFlowSync,
  TrainingPlan,
  TrainingQueueMutationData,
  TrainingQueueSnapshot,
  TrainingSettings,
} from '../types'

interface OperatorFilters {
  rarity?: number
  profession?: string
  owned?: boolean
  needsElite2?: boolean
  status?: 'trainable' | 'owned' | 'all'
}

export interface TrainingPlanOptions {
  mode: 'current' | 'all'
  profileId?: string
}

interface TrainingQueueData {
  operatorId: string
  currentElite?: number
  targetElite?: number
  priority?: number
  position?: number
}

export interface ApplyTrainingPlanData {
  plan: TrainingPlan
  settings?: TrainingSettings
  taskType?: 'combat'
  profileId?: string
}

type WireMaterial = {
  id?: string
  name?: string
  iconId?: string
  have?: number
  needed?: number
  stillNeeded?: number
  count?: number
  children?: unknown
}

function mapMaterial(value: unknown): MaterialNode | null {
  if (!isRecord(value)) return null
  const material = value as WireMaterial
  const needed = typeof material.needed === 'number' ? material.needed : typeof material.count === 'number' ? material.count : 0
  return {
    id: typeof material.id === 'string' ? material.id : '',
    name: typeof material.name === 'string' ? material.name : '',
    ...(typeof material.iconId === 'string' ? { iconId: material.iconId } : {}),
    count: typeof material.count === 'number' ? material.count : needed,
    have: typeof material.have === 'number' ? material.have : 0,
    needed,
    stillNeeded: typeof material.stillNeeded === 'number' ? material.stillNeeded : Math.max(0, needed - (typeof material.have === 'number' ? material.have : 0)),
    ...(Array.isArray(material.children)
      ? { children: material.children.map(mapMaterial).filter((item): item is MaterialNode => item !== null) }
      : {}),
  }
}

function mapFlowSync(value: unknown): TrainingFlowSync {
  const sync = isRecord(value) ? value : {}
  const status = sync.status === 'synced' || sync.status === 'failed' ? sync.status : 'not_applied'
  return {
    status,
    flowName: typeof sync.flowName === 'string' && sync.flowName ? sync.flowName : '自动任务',
    ...(typeof sync.taskName === 'string' && sync.taskName ? { taskName: sync.taskName } : {}),
    ...(typeof sync.error === 'string' && sync.error ? { error: sync.error } : {}),
    ...(typeof sync.syncedRevision === 'string' && sync.syncedRevision ? { syncedRevision: sync.syncedRevision } : {}),
  }
}

function mapSettings(value: unknown, fallback?: TrainingSettings): TrainingSettings {
  const settings = isRecord(value) ? value : {}
  return {
    useMedicine: typeof settings.useMedicine === 'number' ? settings.useMedicine : fallback?.useMedicine ?? 0,
    useStone: typeof settings.useStone === 'number' ? settings.useStone : fallback?.useStone ?? 0,
    autoSwitch: typeof settings.autoSwitch === 'boolean' ? settings.autoSwitch : fallback?.autoSwitch ?? false,
    notifyOnComplete: typeof settings.notifyOnComplete === 'boolean' ? settings.notifyOnComplete : fallback?.notifyOnComplete ?? false,
  }
}

function mapQueueSnapshot(value: unknown): TrainingQueueSnapshot | null {
  if (!isRecord(value)) return null
  const queue = Array.isArray(value.queue)
    ? value.queue.flatMap(entry => {
        if (!isRecord(entry) || typeof entry.operatorId !== 'string') return []
        const operator = isRecord(entry.operator) ? entry.operator : {}
        const materials = Array.isArray(entry.materials)
          ? entry.materials.map(mapMaterial).filter((item): item is MaterialNode => item !== null)
          : []
        return [{
          operatorId: entry.operatorId,
          operator: {
            name: typeof operator.name === 'string' ? operator.name : entry.operatorId,
            rarity: typeof operator.rarity === 'number' ? operator.rarity : 0,
            profession: typeof operator.profession === 'string' ? operator.profession : '',
          },
          currentElite: typeof entry.currentElite === 'number' ? entry.currentElite : 0,
          targetElite: typeof entry.targetElite === 'number' ? entry.targetElite : 2,
          materials,
          ...(isRecord(entry.lmd) ? { lmd: entry.lmd as { needed: number; have: number; stillNeeded: number } } : {}),
          progress: typeof entry.progress === 'number' ? entry.progress : 0,
          isComplete: entry.isComplete === true,
          ...(typeof entry.status === 'string' ? { status: entry.status } : {}),
        }]
      })
    : []
  const flowSync = mapFlowSync(value.flowSync)
  return {
    queue,
    settings: mapSettings(value.settings),
    ...(typeof value.revision === 'string' ? { revision: value.revision } : {}),
    ...(typeof value.lastUpdated === 'string' ? { lastUpdated: value.lastUpdated } : {}),
    ...(typeof value.gameDate === 'string' ? { gameDate: value.gameDate } : {}),
    ...(typeof value.clientType === 'string' ? { clientType: value.clientType } : {}),
    flowSync,
  }
}

async function fetchJson<T>(url: string, init: RequestInit = {}): Promise<ApiResponse<T>> {
  try {
    const response = await fetchWithAuth(url, init)
    return await parseJsonResponse<ApiResponse<T>>(response)
  } catch (error) {
    if (error instanceof Error && error.name === 'AbortError') throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '暂时无法连接服务器', retryable: true,
    })) as ApiResponse<T>
  }
}

function withProfile(path: string, profileId?: string): string {
  return profileId ? `${path}${path.includes('?') ? '&' : '?'}profileId=${encodeURIComponent(profileId)}` : path
}

async function readQueueWire(profileId?: string, signal?: AbortSignal): Promise<ApiResponse<Record<string, unknown>>> {
  return fetchJson<Record<string, unknown>>(withProfile(`${API_BASE_URL}/training/queue`, profileId), { signal })
}

function rawQueueFromWire(snapshot: Record<string, unknown>): Record<string, unknown>[] {
  if (!Array.isArray(snapshot.queue)) return []
  return snapshot.queue.flatMap(entry => {
    if (!isRecord(entry) || typeof entry.operatorId !== 'string') return []
    return [{
      operatorId: entry.operatorId,
      currentElite: typeof entry.currentElite === 'number' ? entry.currentElite : 0,
      targetElite: typeof entry.targetElite === 'number' ? entry.targetElite : 2,
      ...(typeof entry.priority === 'number' ? { priority: entry.priority } : {}),
      ...(typeof entry.status === 'string' ? { status: entry.status } : {}),
      ...(typeof entry.addedAt === 'string' ? { addedAt: entry.addedAt } : {}),
    }]
  })
}

export async function getOperatorList(
  filters: OperatorFilters = {},
  profileId?: string,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  const params = new URLSearchParams()
  if (filters.rarity) params.append('rarity', filters.rarity.toString())
  if (filters.profession) params.append('profession', filters.profession)
  if (filters.owned !== undefined) params.append('owned', filters.owned.toString())
  if (filters.needsElite2) params.append('needsElite2', 'true')
  if (filters.status) params.append('status', filters.status)
  if (profileId) params.set('profileId', profileId)
  const result = await fetchJson<Record<string, unknown>>(`${API_BASE_URL}/training/operators?${params}`, { signal })
  if (!result.success) return result
  const data = isRecord(result.data) ? result.data : {}
  return {
    success: true,
    data: {
      operators: Array.isArray(data.operators) ? data.operators : [],
      recognition: isRecord(data.recognition) ? data.recognition : undefined,
      count: data.count,
      profileId: data.profileId,
    },
    meta: result.meta,
  }
}

export async function getTrainingQueue(
  profileId?: string,
  signal?: AbortSignal,
): Promise<ApiResponse<TrainingQueueSnapshot>> {
  const result = await readQueueWire(profileId, signal)
  if (!result.success) return result as unknown as ApiResponse<TrainingQueueSnapshot>
  const mapped = mapQueueSnapshot(result.data)
  if (!mapped) {
    return apiFailureResponse(new ApiRequestError({
      kind: 'contract', code: 'INVALID_DOMAIN_PAYLOAD', message: '养成队列数据格式不正确',
    })) as unknown as ApiResponse<TrainingQueueSnapshot>
  }
  return { success: true, data: mapped, meta: result.meta }
}

function mutationData(snapshot: Record<string, unknown>): TrainingQueueMutationData {
  return {
    queueUpdated: true,
    ...(typeof snapshot.revision === 'string' ? { queueRevision: snapshot.revision } : {}),
    flowSync: mapFlowSync(snapshot.flowSync),
  }
}

async function putQueue(
  profileId: string | undefined,
  queue: Record<string, unknown>[],
  revision?: string,
): Promise<ApiResponse<TrainingQueueMutationData>> {
  const body: Record<string, unknown> = { queue }
  if (profileId) body.profileId = profileId
  if (revision) body.revision = revision
  const result = await fetchJson<Record<string, unknown>>(
    withProfile(`${API_BASE_URL}/training/queue`, profileId),
    { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) },
  )
  if (!result.success) return result as unknown as ApiResponse<TrainingQueueMutationData>
  return { success: true, data: mutationData(isRecord(result.data) ? result.data : {}), meta: result.meta }
}

export async function addToTrainingQueue(
  data: TrainingQueueData,
  profileId?: string,
): Promise<ApiResponse<TrainingQueueMutationData>> {
  const current = await readQueueWire(profileId)
  if (!current.success) return current as unknown as ApiResponse<TrainingQueueMutationData>
  const snapshot = isRecord(current.data) ? current.data : {}
  const raw = rawQueueFromWire(snapshot)
  if (raw.some(item => item.operatorId === data.operatorId)) {
    return { success: true, data: mutationData(snapshot), meta: current.meta }
  }
  const entry: Record<string, unknown> = {
    operatorId: data.operatorId,
    currentElite: data.currentElite ?? 0,
    targetElite: data.targetElite ?? 2,
    ...(data.priority !== undefined ? { priority: data.priority } : {}),
  }
  const position = data.position !== undefined && data.position >= 0 ? data.position : raw.length
  raw.splice(Math.min(position, raw.length), 0, entry)
  return putQueue(profileId, raw, typeof snapshot.revision === 'string' ? snapshot.revision : undefined)
}

export async function removeFromTrainingQueue(
  operatorId: string,
  profileId?: string,
): Promise<ApiResponse<TrainingQueueMutationData>> {
  const current = await readQueueWire(profileId)
  if (!current.success) return current as unknown as ApiResponse<TrainingQueueMutationData>
  const snapshot = isRecord(current.data) ? current.data : {}
  const raw = rawQueueFromWire(snapshot).filter(item => item.operatorId !== operatorId)
  return putQueue(profileId, raw, typeof snapshot.revision === 'string' ? snapshot.revision : undefined)
}

export async function updateTrainingQueueOrder(
  operatorIds: string[],
  profileId?: string,
): Promise<ApiResponse<TrainingQueueMutationData>> {
  const current = await readQueueWire(profileId)
  if (!current.success) return current as unknown as ApiResponse<TrainingQueueMutationData>
  const snapshot = isRecord(current.data) ? current.data : {}
  const raw = rawQueueFromWire(snapshot)
  const byId = new Map(raw.map(item => [item.operatorId as string, item]))
  const ordered: Record<string, unknown>[] = []
  for (const id of operatorIds) {
    const item = byId.get(id)
    if (item) {
      ordered.push(item)
      byId.delete(id)
    }
  }
  ordered.push(...byId.values())
  return putQueue(profileId, ordered, typeof snapshot.revision === 'string' ? snapshot.revision : undefined)
}

export async function retryTrainingSync(profileId?: string): Promise<ApiResponse> {
  const current = await readQueueWire(profileId)
  if (!current.success) return current
  const snapshot = isRecord(current.data) ? current.data : {}
  return { success: true, data: { flowSync: mapFlowSync(snapshot.flowSync) }, meta: current.meta }
}

export async function updateTrainingSettings(
  settings: Partial<TrainingSettings>,
  profileId?: string,
): Promise<ApiResponse> {
  const body: Record<string, unknown> = { settings }
  if (profileId) body.profileId = profileId
  const result = await fetchJson<Record<string, unknown>>(
    withProfile(`${API_BASE_URL}/training/queue`, profileId),
    { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) },
  )
  if (!result.success) return result
  return { success: true, data: mutationData(isRecord(result.data) ? result.data : {}), meta: result.meta }
}

function mapPlanMaterial(value: unknown): Record<string, unknown> | null {
  if (!isRecord(value)) return null
  return {
    id: typeof value.id === 'string' ? value.id : '',
    name: typeof value.name === 'string' ? value.name : '',
    count: typeof value.count === 'number' ? value.count : typeof value.needed === 'number' ? value.needed : 0,
  }
}

function mapStage(value: unknown): Record<string, unknown> | null {
  if (!isRecord(value) || typeof value.stage !== 'string') return null
  return {
    ...value,
    stage: value.stage,
    stageName: typeof value.stage === 'string' ? value.stage : undefined,
    materials: Array.isArray(value.materials)
      ? value.materials.map(mapPlanMaterial).filter(Boolean)
      : [],
  }
}

export async function generateTrainingPlan(options: TrainingPlanOptions): Promise<ApiResponse> {
  const body: Record<string, unknown> = { mode: options.mode }
  if (options.profileId) body.profileId = options.profileId
  const result = await fetchJson<Record<string, unknown>>(`${API_BASE_URL}/training/plan`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!result.success) return result
  const data = isRecord(result.data) ? result.data : {}
  const stages = Array.isArray(data.stages) ? data.stages.map(mapStage).filter(Boolean) : []
  const openStages = Array.isArray(data.openStages) ? data.openStages.map(mapStage).filter(Boolean) : []
  const closedStages = Array.isArray(data.closedStages) ? data.closedStages.map(mapStage).filter(Boolean) : []
  const operators = Array.isArray(data.operators)
    ? data.operators.filter(isRecord).map(operator => ({
        id: typeof operator.id === 'string' ? operator.id : '',
        name: typeof operator.name === 'string' ? operator.name : '',
        rarity: typeof operator.rarity === 'number' ? operator.rarity : 0,
        currentElite: typeof operator.currentElite === 'number' ? operator.currentElite : 0,
        targetElite: typeof operator.targetElite === 'number' ? operator.targetElite : 2,
      }))
    : []
  const summaryRaw = isRecord(data.summary) ? data.summary : {}
  const totalTimes = stages.reduce((sum, stage) => sum + (typeof stage?.totalTimes === 'number' ? stage.totalTimes : 0), 0)
  const summary = {
    ...summaryRaw,
    totalStages: stages.length,
    totalTimes,
    totalSanity: typeof data.totalSanity === 'number' ? data.totalSanity : 0,
  }
  const plan: Record<string, unknown> = {
    ...data,
    mode: data.mode === 'all' ? 'all' : 'current',
    operators,
    stages,
    openStages,
    closedStages,
    materials: Array.isArray(data.materials)
      ? data.materials.map(mapMaterial).filter(Boolean)
      : [],
    materialHierarchy: Array.isArray(data.materialHierarchy)
      ? data.materialHierarchy.map(mapMaterial).filter(Boolean)
      : [],
    totalSanity: typeof data.totalSanity === 'number' ? data.totalSanity : 0,
    estimatedTime: typeof data.estimatedTime === 'number' ? data.estimatedTime : 0,
    warnings: Array.isArray(data.warnings) ? data.warnings : [],
    summary,
    focusOperator: operators[0] ? { id: operators[0].id, name: operators[0].name, rarity: operators[0].rarity } : null,
  }
  return { success: true, data: plan as unknown as TrainingPlan, meta: result.meta }
}

export async function applyTrainingPlan(data: ApplyTrainingPlanData): Promise<ApiResponse> {
  const body: Record<string, unknown> = {
    plan: data.plan as unknown as Record<string, unknown>,
    ...(data.settings ? { settings: data.settings as unknown as Record<string, unknown> } : {}),
    ...(data.profileId ? { profileId: data.profileId } : {}),
  }
  return fetchJson(`${API_BASE_URL}/training/apply`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
}

export async function fetchOperatorMaterials(signal?: AbortSignal): Promise<ApiResponse> {
  const result = await fetchJson(`${API_BASE_URL}/training/operators?status=all`, { signal })
  if (!result.success) return result
  return { success: true, data: result.data, message: '材料数据已由服务端参考数据提供' }
}

export type { TrainingQueueSnapshot }
