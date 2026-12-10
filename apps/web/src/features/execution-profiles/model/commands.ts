import type { QueryClient } from '@tanstack/react-query'
import { getErrorMessage, isRecord } from '@/shared/api'
import { publishResourceInvalidation } from '@/features/resource-invalidation'
import {
  createExecutionProfile,
  deleteExecutionProfile,
  saveExecutionProfiles,
  setActiveExecutionProfile,
} from '../api'
import { readExecutionProfilesDocument } from './document'
import { executionProfilesQueryOptions } from './queries'
import { executionProfilesQueryKey } from './queryKeys'
import type { ExecutionPlan, ExecutionProfilesDocument } from './types'

export type ExecutionProfileCommandResult =
  | {
      readonly ok: true
      readonly profileId: string
      readonly activated: boolean
      /** 删除配置时被连带删除的计划数量；调用方应提示用户。 */
      readonly removedPlanCount?: number
      /** 文档已删除但磁盘清理失败的项数；调用方应提示用户手动清理。 */
      readonly pendingCleanupCount?: number
    }
  | { readonly ok: false; readonly message: string; readonly revisionConflict?: boolean }

export type ExecutionProfileTaskFlowResult =
  | { readonly ok: true }
  | { readonly ok: false; readonly message: string }

function readRemovedPlanCount(data: unknown): number {
  if (!isRecord(data) || !Array.isArray(data.removedPlans)) return 0
  return data.removedPlans.length
}

function readPendingCleanupCount(data: unknown): number {
  if (!isRecord(data) || !Array.isArray(data.pendingCleanup)) return 0
  return data.pendingCleanup.length
}

export interface DeleteExecutionProfileCommandOptions {
  /** 同时删除 TOML 与 data/profiles/<uuid>/；必须配合 confirmDeleteData。 */
  readonly deleteData?: boolean
  readonly confirmDeleteData?: boolean
}

const describeError = (error: unknown): string => (
  error instanceof Error && error.message ? error.message : '暂时无法连接服务器'
)

async function loadCurrentDocument(client: QueryClient): Promise<ExecutionProfilesDocument> {
  return client.fetchQuery({ ...executionProfilesQueryOptions(), staleTime: 0 })
}

function readDocument(response: { success: boolean; data?: unknown }): ExecutionProfilesDocument | null {
  return response.success ? readExecutionProfilesDocument(response.data) : null
}

async function activateProfile(
  client: QueryClient,
  profileId: string,
  document: ExecutionProfilesDocument,
): Promise<ExecutionProfileCommandResult> {
  if (document.activeProfileId === profileId) {
    client.setQueryData(executionProfilesQueryKey, document)
    return { ok: true, profileId, activated: true }
  }
  const response = await setActiveExecutionProfile(profileId, document.revision)
  if (!response.success) {
    return {
      ok: false,
      message: getErrorMessage(response),
      ...(response.errorInfo?.code === 'AGENT_EXECUTION_PROFILES_REVISION_CONFLICT'
        ? { revisionConflict: true }
        : {}),
    }
  }
  const next = readDocument(response) ?? {
    ...document,
    activeProfileId: profileId,
    revision: document.revision + 1,
  }
  client.setQueryData(executionProfilesQueryKey, next)
  publishResourceInvalidation({
    resources: ['profile'],
    cause: 'profile-switch',
    detail: { profileId },
  })
  return { ok: true, profileId, activated: true }
}

/**
 * 切换活动配置。计划自动保存等写入会推进 revision，切换请求可能因此过期；
 * 与改名/删除一致地重读一次再重试，避免「执行配置已被修改」的误报。
 */
export async function switchExecutionProfile(
  client: QueryClient,
  profileId: string,
): Promise<ExecutionProfileCommandResult> {
  for (let attempt = 0; attempt < 2; attempt += 1) {
    let document: ExecutionProfilesDocument
    try {
      document = await loadCurrentDocument(client)
    } catch (error) {
      return { ok: false, message: describeError(error) }
    }
    if (!document.profiles.some(profile => profile.id === profileId)) {
      return { ok: false, message: '执行配置不存在' }
    }
    try {
      const result = await activateProfile(client, profileId, document)
      if (result.ok) return result
      if (result.revisionConflict && attempt === 0) continue
      return { ok: false, message: result.message }
    } catch (error) {
      return { ok: false, message: describeError(error) }
    }
  }
  return { ok: false, message: '执行配置已被修改，请稍后重试' }
}

export async function createExecutionProfileForName(
  client: QueryClient,
  name: string,
): Promise<ExecutionProfileCommandResult> {
  try {
    const document = await loadCurrentDocument(client)
    const response = await createExecutionProfile(name, document.revision)
    if (!response.success) return { ok: false, message: getErrorMessage(response) }
    const created = readDocument(response)
    if (!created) return { ok: false, message: '执行配置响应格式不正确' }
    const createdProfile = created.profiles.find(profile => (
      !document.profiles.some(existing => existing.id === profile.id)
    ))
    if (!createdProfile) {
      client.setQueryData(executionProfilesQueryKey, created)
      return { ok: false, message: '执行配置响应格式不正确' }
    }
    client.setQueryData(executionProfilesQueryKey, created)
    return await activateProfile(client, createdProfile.id, created)
  } catch (error) {
    return { ok: false, message: describeError(error) }
  }
}

export async function renameExecutionProfile(
  client: QueryClient,
  profileId: string,
  name: string,
): Promise<ExecutionProfileCommandResult> {
  const trimmed = name.trim()
  if (!trimmed) return { ok: false, message: '配置名称不能为空' }
  for (let attempt = 0; attempt < 2; attempt += 1) {
    let current: ExecutionProfilesDocument
    try {
      current = await loadCurrentDocument(client)
    } catch (error) {
      return { ok: false, message: describeError(error) }
    }

    const existing = current.profiles.find(profile => profile.id === profileId)
    if (!existing) return { ok: false, message: '执行配置不存在' }
    if (existing.name === trimmed) {
      client.setQueryData(executionProfilesQueryKey, current)
      return { ok: true, profileId, activated: false }
    }

    const next: ExecutionProfilesDocument = {
      ...current,
      profiles: current.profiles.map(profile => (
        profile.id === profileId ? { ...profile, name: trimmed } : profile
      )),
    }

    try {
      const response = await saveExecutionProfiles(next, current.revision)
      if (!response.success) {
        const revisionConflict = response.errorInfo?.code === 'AGENT_EXECUTION_PROFILES_REVISION_CONFLICT'
        if (revisionConflict && attempt === 0) continue
        return { ok: false, message: getErrorMessage(response) }
      }
      const saved = readDocument(response)
      if (saved) client.setQueryData(executionProfilesQueryKey, saved)
      return { ok: true, profileId, activated: false }
    } catch (error) {
      return { ok: false, message: describeError(error) }
    }
  }
  return { ok: false, message: '执行配置已被修改，请稍后重试' }
}

export async function deleteExecutionProfileForId(
  client: QueryClient,
  profileId: string,
  options: DeleteExecutionProfileCommandOptions = {},
): Promise<ExecutionProfileCommandResult> {
  for (let attempt = 0; attempt < 2; attempt += 1) {
    let current: ExecutionProfilesDocument
    try {
      current = await loadCurrentDocument(client)
    } catch (error) {
      return { ok: false, message: describeError(error) }
    }

    if (!current.profiles.some(profile => profile.id === profileId)) {
      return { ok: false, message: '执行配置不存在' }
    }
    if (current.profiles.length <= 1) {
      return { ok: false, message: '至少需要保留一个执行配置' }
    }

    try {
      const response = await deleteExecutionProfile(profileId, current.revision, options)
      if (!response.success) {
        const revisionConflict = response.errorInfo?.code === 'AGENT_EXECUTION_PROFILES_REVISION_CONFLICT'
        if (revisionConflict && attempt === 0) continue
        return { ok: false, message: getErrorMessage(response) }
      }
      const saved = readDocument(response)
      if (saved) client.setQueryData(executionProfilesQueryKey, saved)
      publishResourceInvalidation({
        resources: ['profile'],
        cause: 'profile-delete',
        detail: { profileId },
      })
      const removedPlanCount = readRemovedPlanCount(response.data)
      const pendingCleanupCount = readPendingCleanupCount(response.data)
      return {
        ok: true,
        profileId,
        activated: false,
        ...(removedPlanCount > 0 ? { removedPlanCount } : {}),
        ...(pendingCleanupCount > 0 ? { pendingCleanupCount } : {}),
      }
    } catch (error) {
      return { ok: false, message: describeError(error) }
    }
  }
  return { ok: false, message: '执行配置已被修改，请稍后重试' }
}

export async function commitExecutionProfileTaskFlow(
  client: QueryClient,
  profileId: string,
  taskFlow: readonly unknown[],
): Promise<ExecutionProfileTaskFlowResult> {
  for (let attempt = 0; attempt < 2; attempt += 1) {
    let current: ExecutionProfilesDocument
    try {
      current = await loadCurrentDocument(client)
    } catch (error) {
      return { ok: false, message: describeError(error) }
    }

    if (!current.profiles.some(profile => profile.id === profileId)) {
      return { ok: false, message: '执行配置不存在' }
    }

    const next: ExecutionProfilesDocument = {
      ...current,
      profiles: current.profiles.map(profile => (
        profile.id === profileId ? { ...profile, taskFlow } : profile
      )),
    }

    try {
      const response = await saveExecutionProfiles(next, current.revision)
      if (!response.success) {
        const revisionConflict = response.errorInfo?.code === 'AGENT_EXECUTION_PROFILES_REVISION_CONFLICT'
        if (revisionConflict && attempt === 0) continue
        return { ok: false, message: getErrorMessage(response) }
      }
      const saved = readDocument(response)
      if (saved) client.setQueryData(executionProfilesQueryKey, saved)
      return { ok: true }
    } catch (error) {
      return { ok: false, message: describeError(error) }
    }
  }
  return { ok: false, message: '执行配置已被修改，请稍后重试' }
}

export type ExecutionPlanCommandResult =
  | { readonly ok: true; readonly planId: string; readonly warning?: string }
  | { readonly ok: false; readonly message: string }

export type ExecutionPlanPatch = Partial<Omit<ExecutionPlan, 'id'>>

export interface ExecutionPlanDraft extends ExecutionPlanPatch {
  readonly name: string
}

const PLAN_SAVE_RETRY_LIMIT = 3
const SCHEDULE_TIME_PATTERN = /^(?:[01]\d|2[0-3]):[0-5]\d$/

/**
 * 计划 id 必须是 UUID v4；`crypto.randomUUID` 只在安全上下文可用，
 * 局域网 HTTP 访问时退回 `getRandomValues`（非安全上下文仍可用）。
 */
function createPlanId(): string {
  const cryptoApi = typeof globalThis.crypto === 'undefined' ? null : globalThis.crypto
  if (cryptoApi && typeof cryptoApi.randomUUID === 'function') return cryptoApi.randomUUID()
  const bytes = new Uint8Array(16)
  if (cryptoApi && typeof cryptoApi.getRandomValues === 'function') {
    cryptoApi.getRandomValues(bytes)
  } else {
    for (let index = 0; index < bytes.length; index += 1) {
      bytes[index] = Math.floor(Math.random() * 256)
    }
  }
  const versionByte = bytes[6] ?? 0
  const variantByte = bytes[8] ?? 0
  bytes[6] = (versionByte & 0x0f) | 0x40
  bytes[8] = (variantByte & 0x3f) | 0x80
  const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

let documentMutationTail: Promise<unknown> = Promise.resolve()

function enqueueDocumentMutation<T>(run: () => Promise<T>): Promise<T> {
  const attempt = documentMutationTail.then(run, run)
  documentMutationTail = attempt.then(() => undefined, () => undefined)
  return attempt
}

function normalizePlanTimes(times: readonly string[] | undefined): string[] {
  if (!times) return []
  return [...new Set(times.filter(time => SCHEDULE_TIME_PATTERN.test(time)))]
}

function normalizePlanSchedule(schedule: ExecutionPlan['schedule'] | undefined): ExecutionPlan['schedule'] {
  const times = normalizePlanTimes(schedule?.times)
  return {
    enabled: schedule?.enabled === true,
    times,
    pausedTimes: normalizePlanTimes(schedule?.pausedTimes).filter(time => !times.includes(time)),
  }
}

function normalizePlanProfiles(
  profileIds: readonly string[] | undefined,
  document: ExecutionProfilesDocument,
): string[] {
  const known = new Set(document.profiles.map(profile => profile.id))
  return [...new Set((profileIds ?? []).filter(profileId => known.has(profileId)))]
}

function normalizePlan(
  plan: ExecutionPlan,
  document: ExecutionProfilesDocument,
): ExecutionPlan {
  const profileIds = normalizePlanProfiles(plan.profileIds, document)
  return {
    ...plan,
    profileIds,
    schedule: normalizePlanSchedule(plan.schedule),
    timezoneProfileId: plan.timezoneProfileId && profileIds.includes(plan.timezoneProfileId)
      ? plan.timezoneProfileId
      : null,
  }
}

function readPlanRegistrationWarning(response: { success: boolean; data?: unknown }): string | undefined {
  if (!response.success || !isRecord(response.data)) return undefined
  const registration = response.data.planRegistration
  if (!isRecord(registration) || !Array.isArray(registration.plans)) return undefined
  const entries = registration.plans.filter((entry): entry is Record<string, unknown> => isRecord(entry))
  const planNameOf = (entry: Record<string, unknown>): string => (
    typeof entry.planName === 'string' && entry.planName.trim() ? entry.planName.trim() : '未命名计划'
  )
  const messageOf = (entry: Record<string, unknown>, fallback: string): string => (
    typeof entry.message === 'string' && entry.message.trim() ? entry.message.trim() : fallback
  )

  // 时区降级不会让注册失败，但会让触发时间整体偏移，同样必须提示。
  const fallbackPlans = entries
    .filter(entry => entry.clientTypeFallback === true)
    .map(entry => `${planNameOf(entry)}：${messageOf(entry, '按默认时区注册')}`)
  const fallbackWarning = fallbackPlans.length > 0
    ? `计划已保存，但以下计划未能读取连接配置，按默认时区注册（触发时间可能偏移）：${fallbackPlans.join('；')}`
    : undefined

  if (registration.success !== false) return fallbackWarning
  const failed = entries.filter(entry => entry.registered !== true && entry.message !== '计划定时未启用')
  if (failed.length === 0) return fallbackWarning
  const details = failed.map(entry => `${planNameOf(entry)}：${messageOf(entry, '定时注册失败')}`).join('；')
  const failureWarning = `计划已保存，但定时注册失败（${details}）`
  return fallbackWarning ? `${failureWarning}；${fallbackWarning}` : failureWarning
}

interface PlanMutationOutcome {
  readonly document: ExecutionProfilesDocument
  readonly planId: string
}

async function savePlanMutation(
  client: QueryClient,
  planId: string,
  mutate: (document: ExecutionProfilesDocument) => PlanMutationOutcome | null,
): Promise<ExecutionPlanCommandResult> {
  return enqueueDocumentMutation(async () => {
    for (let attempt = 0; attempt < PLAN_SAVE_RETRY_LIMIT; attempt += 1) {
      let current: ExecutionProfilesDocument
      try {
        current = await loadCurrentDocument(client)
      } catch (error) {
        return { ok: false, message: describeError(error) }
      }
      const outcome = mutate(current)
      if (!outcome) return { ok: false, message: '执行计划不存在' }
      try {
        const response = await saveExecutionProfiles(outcome.document, current.revision)
        if (!response.success) {
          const revisionConflict = response.errorInfo?.code === 'AGENT_EXECUTION_PROFILES_REVISION_CONFLICT'
          if (revisionConflict && attempt < PLAN_SAVE_RETRY_LIMIT - 1) continue
          return { ok: false, message: getErrorMessage(response) }
        }
        const saved = readDocument(response)
        if (saved) client.setQueryData(executionProfilesQueryKey, saved)
        const warning = readPlanRegistrationWarning(response)
        return { ok: true, planId, ...(warning ? { warning } : {}) }
      } catch (error) {
        return { ok: false, message: describeError(error) }
      }
    }
    return { ok: false, message: '执行配置已被修改，请稍后重试' }
  })
}

export async function createExecutionPlan(
  client: QueryClient,
  draft: ExecutionPlanDraft,
): Promise<ExecutionPlanCommandResult> {
  const name = draft.name.trim()
  if (!name) return { ok: false, message: '计划名称不能为空' }
  const planId = createPlanId()
  return savePlanMutation(client, planId, document => {
    const plan = normalizePlan({
      id: planId,
      name,
      profileIds: [...(draft.profileIds ?? [])],
      failurePolicy: draft.failurePolicy === 'continue' ? 'continue' : 'stop',
      schedule: normalizePlanSchedule(draft.schedule),
      timezoneProfileId: draft.timezoneProfileId ?? null,
    }, document)
    return {
      planId,
      document: { ...document, plans: [...document.plans, plan] },
    }
  })
}

export async function updateExecutionPlan(
  client: QueryClient,
  planId: string,
  patch: ExecutionPlanPatch,
): Promise<ExecutionPlanCommandResult> {
  return savePlanMutation(client, planId, document => {
    const existing = document.plans.find(plan => plan.id === planId)
    if (!existing) return null
    const merged = normalizePlan({
      ...existing,
      ...patch,
      name: typeof patch.name === 'string' && patch.name.trim() ? patch.name.trim() : existing.name,
      schedule: normalizePlanSchedule(patch.schedule ?? existing.schedule),
    }, document)
    return {
      planId,
      document: {
        ...document,
        plans: document.plans.map(plan => (plan.id === planId ? merged : plan)),
      },
    }
  })
}

export async function deleteExecutionPlan(
  client: QueryClient,
  planId: string,
): Promise<ExecutionPlanCommandResult> {
  return savePlanMutation(client, planId, document => {
    if (!document.plans.some(plan => plan.id === planId)) return null
    return {
      planId,
      document: {
        ...document,
        plans: document.plans.filter(plan => plan.id !== planId),
      },
    }
  })
}
