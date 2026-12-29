import { getErrorMessage, isAbortError, isRecord } from '@/shared/api'
import { getQueryClient } from '@/shared/query'
import {
  EXECUTION_PROFILES_LOCAL_STORAGE_KEY,
  commitExecutionProfileTaskFlow,
  executionProfileTaskFlowConfigKey,
  executionProfileTaskFlowPendingKey,
  getExecutionProfiles,
  normalizeExecutionProfilesDocument,
  type ExecutionProfileTaskFlowResult,
} from '@/features/execution-profiles'
import type {
  ConfigCommitResult,
  ConfigLoadResult,
  ConfigPersistenceAdapter,
} from '@/features/user-config'
import type { TaskFlowItem } from '../types'
import { findAutomationTaskDefaults } from './automationTaskDefaults'
import { placeClosedownLast } from './taskFlowSort'
import { normalizeInfrastTaskParams } from './infrastScheduleEditing'
import { normalizeStageTimes } from './stageEditing'
import { normalizeTaskFlowName } from './taskFlowCommands'

export const LEGACY_AUTOMATION_TASK_FLOW_KEY = 'maa-task-flow'
export const LEGACY_AUTOMATION_SCHEDULE_KEY = 'maa-schedule'
export const LEGACY_AUTOMATION_PENDING_KEY = 'automationConfigSyncPending'
export const AUTOMATION_CONFIG_COMMIT_DELAY_MS = 300
export const AUTOMATION_LOCAL_WRITE_DELAY_MS = 250

const LOCAL_DRAFTS_VERSION = 2
const FALLBACK_ERROR_MESSAGE = '暂时无法连接服务器'

export interface AutomationConfigDraft {
  taskFlow: AutomationTaskFlowItem[]
}

export type AutomationTaskFlowItem = Omit<TaskFlowItem, 'paramFields'>

interface LocalDraftEntry {
  taskFlow: AutomationTaskFlowItem[]
}

interface LocalDraftStore {
  version: typeof LOCAL_DRAFTS_VERSION
  drafts: Record<string, LocalDraftEntry>
}

export function createDefaultAutomationDraft(): AutomationConfigDraft {
  return { taskFlow: [] }
}

export function migrateTaskParams<T extends Record<string, unknown>>(task: T): T {
  const commandId = typeof task.commandId === 'string'
    ? task.commandId
    : String(task.id || '').split('-')[0]
  if (!isRecord(task.params)) return task

  const params: Record<string, unknown> = { ...task.params }
  if (commandId === 'startup' || commandId === 'closedown') {
    delete params.adbPath
    delete params.address
  }
  if (commandId === 'startup') {
    params.start_game_enabled ??= true
  } else if (commandId === 'fight') {
    if (params.medicineExpireDays === undefined) {
      const legacyBottleCount = Number(params.expiringMedicine)
      params.medicineExpireDays = Number.isFinite(legacyBottleCount) && legacyBottleCount > 0 ? 2 : 0
    }
    delete params.expiringMedicine
    params.medicineExpireDays ??= 0
    if (Array.isArray(params.stages)) {
      params.stages = params.stages.map(stage => (
        isRecord(stage) ? { ...stage, times: normalizeStageTimes(String(stage.times ?? '')) } : stage
      ))
    } else if (params.times !== undefined) {
      params.stages = [{ stage: String(params.stage ?? ''), times: normalizeStageTimes(String(params.times ?? '')) }]
    }
    params.drops ??= ''
    params.clientType ??= ''
    params.DrGrandet ??= false
    params.report_to_penguin ??= false
    params.penguin_id ??= ''
    params.report_to_yituliu ??= false
    params.yituliu_id ??= ''
  } else if (commandId === 'closedown') {
    delete params.recognizeDepotBeforeClose
    delete params.recognizeOperBoxBeforeClose
  } else if (commandId === 'recruit') {
    if (params.preserve_tags === undefined && params.skip_robot === true) {
      params.preserve_tags = '支援机械'
    }
    params.force_refresh ??= true
    params.first_tags ??= ''
    params.extra_tags_mode ??= 0
    params.level3_recruitment_permit_reserve ??= 0
    params.recruitment_time ??= { '3': 540, '4': 540 }
    delete params.skip_robot
  } else if (commandId === 'infrast') {
    Object.assign(params, normalizeInfrastTaskParams(params))
    params.continue_training ??= false
    params.dorm_notstationed_enabled ??= false
    params.dorm_trust_enabled ??= false
    params.reception_message_board ??= true
    params.reception_clue_exchange ??= true
    params.reception_send_clue ??= true
  } else if (commandId === 'award') {
    params.signinevent ??= false
  } else if (commandId === 'mall') {
    params.visit_friends ??= true
    params.shopping ??= true
    params.buy_first ??= ''
    params.blacklist ??= ''
    params.force_shopping_if_credit_full ??= false
    params.only_buy_discount ??= false
    params.reserve_max_credit ??= false
    params.credit_fight ??= false
    params.formation_index ??= 0
  }
  return { ...task, params }
}

export function synchronizeConnectionParams<T extends Record<string, unknown>>(tasks: T[]): T[] {
  const startupTask = tasks.find(task => (
    (typeof task.commandId === 'string' ? task.commandId : String(task.id || '').split('-')[0]) === 'startup'
  ))
  const startupParams = startupTask && isRecord(startupTask.params) ? startupTask.params : null
  if (!startupParams) return tasks

  return tasks.map(task => {
    const commandId = typeof task.commandId === 'string'
      ? task.commandId
      : String(task.id || '').split('-')[0]
    if (commandId !== 'closedown') return task
    const currentParams = isRecord(task.params) ? task.params : {}
    return {
      ...task,
      params: {
        ...currentParams,
        clientType: startupParams.clientType || currentParams.clientType || 'Official',
      },
    }
  })
}

function stripTaskFlowUiFields(task: TaskFlowItem | AutomationTaskFlowItem): AutomationTaskFlowItem {
  const { paramFields: _paramFields, ...rest } = task as TaskFlowItem
  return rest
}

export function toPersistedTaskFlowItem(task: TaskFlowItem | AutomationTaskFlowItem): AutomationTaskFlowItem {
  return stripTaskFlowUiFields(task)
}

export function toPersistedTaskFlow(
  flow: Array<TaskFlowItem | AutomationTaskFlowItem>,
): AutomationTaskFlowItem[] {
  return flow.map(toPersistedTaskFlowItem)
}

function normalizeTaskFlowItem(item: Record<string, unknown>): AutomationTaskFlowItem {
  const id = item.id as string
  const commandId = typeof item.commandId === 'string' && item.commandId.length > 0
    ? item.commandId
    : id.split('-')[0] || ''
  const definition = findAutomationTaskDefaults(commandId)
  const {
    paramFields: _paramFields,
    defaultParams,
    ...rest
  } = item
  const params = isRecord(item.params) ? item.params : {}
  const migrated = migrateTaskParams({ ...rest, commandId, params })
  const migratedParams = isRecord(migrated.params) ? migrated.params : {}
  const normalized: Record<string, unknown> = {
    ...migrated,
    commandId,
    enabled: typeof item.enabled === 'boolean' ? item.enabled : true,
    name: normalizeTaskFlowName(
      { id, commandId },
      typeof item.name === 'string' ? item.name : undefined,
    ),
    description: typeof item.description === 'string'
      ? item.description
      : definition?.description ?? '',
    params: definition ? { ...definition.defaultParams, ...migratedParams } : migratedParams,
  }
  if (isRecord(defaultParams)) normalized.defaultParams = defaultParams
  if (typeof item.taskType === 'string') normalized.taskType = item.taskType
  else if (definition?.taskType) normalized.taskType = definition.taskType
  else delete normalized.taskType
  return normalized as AutomationTaskFlowItem
}

function parseTaskFlow(value: unknown): AutomationTaskFlowItem[] | null {
  if (!Array.isArray(value)) return null

  const tasks: AutomationTaskFlowItem[] = []
  for (const item of value) {
    if (!isRecord(item)) return null
    if (typeof item.id !== 'string' || item.id.length === 0) return null
    tasks.push(normalizeTaskFlowItem(item))
  }

  return placeClosedownLast(synchronizeConnectionParams(tasks))
}

function readStorage(): Storage | null {
  if (typeof localStorage === 'undefined') return null
  try {
    return localStorage
  } catch {
    return null
  }
}

function readLegacyTaskFlow(storage: Storage): AutomationTaskFlowItem[] | null {
  const stored = storage.getItem(LEGACY_AUTOMATION_TASK_FLOW_KEY)
  if (stored === null) return null
  try {
    return parseTaskFlow(JSON.parse(stored))
  } catch {
    return null
  }
}

function createEmptyLocalStore(): LocalDraftStore {
  return { version: LOCAL_DRAFTS_VERSION, drafts: {} }
}

function normalizeLocalDraftEntry(value: unknown): LocalDraftEntry | null {
  if (!isRecord(value)) return null
  const taskFlow = parseTaskFlow(value.taskFlow)
  return taskFlow === null ? null : { taskFlow }
}

function normalizeLocalStore(value: unknown): LocalDraftStore | null {
  if (!isRecord(value) || value.version !== LOCAL_DRAFTS_VERSION || !isRecord(value.drafts)) {
    return null
  }
  const drafts: Record<string, LocalDraftEntry> = {}
  for (const [profileId, entry] of Object.entries(value.drafts)) {
    const normalized = normalizeLocalDraftEntry(entry)
    if (normalized) drafts[profileId] = normalized
  }
  return { version: LOCAL_DRAFTS_VERSION, drafts }
}

function migrateLegacyLocalStore(storage: Storage, profileId: string): boolean {
  const legacyTaskFlow = readLegacyTaskFlow(storage)
  if (legacyTaskFlow === null) return false
  try {
    const store = createEmptyLocalStore()
    store.drafts[profileId] = { taskFlow: legacyTaskFlow }
    storage.setItem(EXECUTION_PROFILES_LOCAL_STORAGE_KEY, JSON.stringify(store))
    if (storage.getItem(LEGACY_AUTOMATION_PENDING_KEY) !== null) {
      storage.setItem(
        executionProfileTaskFlowPendingKey(profileId),
        `${Date.now()}-legacy-${profileId}`,
      )
    }
    storage.removeItem(LEGACY_AUTOMATION_TASK_FLOW_KEY)
    // 旧 `maa-schedule` 还承载本机暂停的时间点，新模型把它放在计划级的
    // pausedTimes；本迁移没有可安全落点，保留旧 key 以便后续按计划归属迁移，
    // 不能随任务流一起删除。
    storage.removeItem(LEGACY_AUTOMATION_PENDING_KEY)
    return true
  } catch {
    // 迁移在渲染期同步执行：quota 超限或隐私模式抛错时只放弃本次迁移，
    // 不能让整个页面渲染失败。
    return false
  }
}

const migratedProfiles = new Set<string>()

function ensureLegacyDraftMigrated(profileId: string): void {
  if (!profileId || migratedProfiles.has(profileId)) return
  const storage = readStorage()
  if (!storage) return
  if (storage.getItem(EXECUTION_PROFILES_LOCAL_STORAGE_KEY) !== null) return
  // 只有迁移成功才标记完成：失败后保留重试机会，否则旧数据永远不会被迁移。
  if (migrateLegacyLocalStore(storage, profileId)) migratedProfiles.add(profileId)
}

type LocalStoreRead =
  | { status: 'ok'; store: LocalDraftStore }
  | { status: 'unreadable' }

/**
 * 读整份草稿存储。无法识别的值（JSON 损坏、版本不符、`drafts` 形状异常）不能
 * 当成空 store：那样下一次写入会把其它配置无法识别的草稿整体覆盖掉。此类读
 * 返回 `unreadable`，调用方既不展示也不回写，保留原值等待人工或后续版本处理。
 */
function readLocalStore(storage: Storage, profileId: string): LocalStoreRead {
  ensureLegacyDraftMigrated(profileId)
  const stored = storage.getItem(EXECUTION_PROFILES_LOCAL_STORAGE_KEY)
  if (stored === null) return { status: 'ok', store: createEmptyLocalStore() }
  try {
    const store = normalizeLocalStore(JSON.parse(stored))
    if (store) return { status: 'ok', store }
  } catch {
    return { status: 'unreadable' }
  }
  return { status: 'unreadable' }
}

function writeLocalStore(storage: Storage, store: LocalDraftStore): void {
  storage.setItem(EXECUTION_PROFILES_LOCAL_STORAGE_KEY, JSON.stringify(store))
}

function describeError(error: unknown): string {
  return error instanceof Error && error.message ? error.message : FALLBACK_ERROR_MESSAGE
}

export function createAutomationConfigAdapter(
  profileId: string,
): ConfigPersistenceAdapter<AutomationConfigDraft, AutomationTaskFlowItem[]> {
  ensureLegacyDraftMigrated(profileId)
  return {
    key: executionProfileTaskFlowConfigKey(profileId),
    pendingKey: executionProfileTaskFlowPendingKey(profileId),
    commitDelayMs: AUTOMATION_CONFIG_COMMIT_DELAY_MS,
    localWriteDelayMs: AUTOMATION_LOCAL_WRITE_DELAY_MS,

    encodeDraft(draft) {
      return toPersistedTaskFlow(draft.taskFlow)
    },

    fingerprint(draft) {
      return JSON.stringify(toPersistedTaskFlow(draft.taskFlow))
    },

    decodeDraft(payload) {
      const taskFlow = parseTaskFlow(payload)
      return taskFlow === null ? null : { taskFlow }
    },

    readLocalDraft() {
      const storage = readStorage()
      if (!storage) return null
      const read = readLocalStore(storage, profileId)
      if (read.status === 'unreadable') return null
      const entry = read.store.drafts[profileId]
      if (!entry) return null
      return { taskFlow: entry.taskFlow }
    },

    writeLocalDraft(draft) {
      const storage = readStorage()
      if (!storage) return
      const read = readLocalStore(storage, profileId)
      // 无法识别时放弃本次回写：用空 store 覆盖会丢掉其它配置的草稿。
      if (read.status === 'unreadable') return
      read.store.drafts[profileId] = { taskFlow: toPersistedTaskFlow(draft.taskFlow) }
      writeLocalStore(storage, read.store)
    },

    async commit(wire): Promise<ConfigCommitResult> {
      const result: ExecutionProfileTaskFlowResult = await commitExecutionProfileTaskFlow(
        getQueryClient(),
        profileId,
        wire,
      )
      return result.ok ? { ok: true } : { ok: false, message: result.message }
    },

    async fetch({ signal }): Promise<ConfigLoadResult> {
      try {
        const result = await getExecutionProfiles(signal)
        if (!result.success) return { ok: false, message: getErrorMessage(result) }
        const document = normalizeExecutionProfilesDocument(result.data)
        if (!document) return { ok: false, message: '执行配置格式不正确' }
        const profile = document.profiles.find(entry => entry.id === profileId)
        if (!profile) return { ok: false, message: '当前执行配置不存在' }
        return { ok: true, payload: profile.taskFlow }
      } catch (error) {
        if (isAbortError(error)) throw error
        return { ok: false, message: describeError(error) }
      }
    },
  }
}
