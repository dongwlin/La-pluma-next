import type { QueryClient } from '@tanstack/react-query'
import { getErrorMessage } from '@/shared/api'
import { publishResourceInvalidation } from '@/features/resource-invalidation'
import {
  createExecutionProfile,
  createPlanApi,
  deleteExecutionProfile,
  deletePlanApi,
  renameExecutionProfileApi,
  updatePlanApi,
  updateProfileTaskFlow,
  setActiveExecutionProfile,
} from '../api'
import { normalizeExecutionProfilesDocument } from './document'
import { executionProfilesQueryKey } from './queryKeys'
import type { ExecutionPlan, ExecutionProfilesDocument } from './types'

export type ExecutionProfileCommandResult =
  | {
      readonly ok: true
      readonly profileId: string
      readonly activated: boolean
      readonly removedPlanCount?: number
      readonly pendingCleanupCount?: number
    }
  | { readonly ok: false; readonly message: string; readonly revisionConflict?: boolean }

export type ExecutionProfileTaskFlowResult =
  | { readonly ok: true }
  | { readonly ok: false; readonly message: string }

export interface DeleteExecutionProfileCommandOptions {
  readonly deleteData?: boolean
  readonly confirmDeleteData?: boolean
}

const describeError = (error: unknown): string => (
  error instanceof Error && error.message ? error.message : '暂时无法连接服务器'
)

function applyResponse(client: QueryClient, response: { success: boolean; data?: unknown }): ExecutionProfilesDocument | null {
  if (!response.success) return null
  const document = normalizeExecutionProfilesDocument(response.data)
  if (document) client.setQueryData(executionProfilesQueryKey, document)
  return document
}

function messageOf(response: { success: boolean; data?: unknown; message?: string; error?: string; errorInfo?: { message?: string } }): string {
  return getErrorMessage(response as never)
}

function readMetaNumber(response: { meta?: Record<string, unknown> }, key: string): number {
  const value = response.meta?.[key]
  return Array.isArray(value) ? value.length : 0
}

export async function switchExecutionProfile(
  client: QueryClient,
  profileId: string,
): Promise<ExecutionProfileCommandResult> {
  try {
    const response = await setActiveExecutionProfile(profileId)
    if (!response.success) return { ok: false, message: messageOf(response) }
    applyResponse(client, response)
    publishResourceInvalidation({
      resources: ['profile'],
      cause: 'profile-switch',
      detail: { profileId },
    })
    return { ok: true, profileId, activated: true }
  } catch (error) {
    return { ok: false, message: describeError(error) }
  }
}

export async function createExecutionProfileForName(
  client: QueryClient,
  name: string,
): Promise<ExecutionProfileCommandResult> {
  const trimmed = name.trim()
  if (!trimmed) return { ok: false, message: '配置名称不能为空' }
  try {
    const response = await createExecutionProfile(trimmed)
    if (!response.success) return { ok: false, message: messageOf(response) }
    applyResponse(client, response)
    const createdId = typeof response.meta?.createdProfileId === 'string'
      ? response.meta.createdProfileId
      : response.data?.activeProfileId ?? ''
    if (!createdId) return { ok: false, message: '执行配置响应格式不正确' }
    publishResourceInvalidation({
      resources: ['profile'],
      cause: 'profile-switch',
      detail: { profileId: createdId },
    })
    return { ok: true, profileId: createdId, activated: true }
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
  try {
    const response = await renameExecutionProfileApi(profileId, trimmed)
    if (!response.success) return { ok: false, message: messageOf(response) }
    applyResponse(client, response)
    return { ok: true, profileId, activated: false }
  } catch (error) {
    return { ok: false, message: describeError(error) }
  }
}

export async function deleteExecutionProfileForId(
  client: QueryClient,
  profileId: string,
  options: DeleteExecutionProfileCommandOptions = {},
): Promise<ExecutionProfileCommandResult> {
  try {
    const response = await deleteExecutionProfile(profileId, undefined, options)
    if (!response.success) return { ok: false, message: messageOf(response) }
    applyResponse(client, response)
    publishResourceInvalidation({
      resources: ['profile'],
      cause: 'profile-delete',
      detail: { profileId },
    })
    const removedPlanCount = readMetaNumber(response, 'removedPlans')
    const pendingCleanupCount = readMetaNumber(response, 'pendingCleanup')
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

export async function commitExecutionProfileTaskFlow(
  client: QueryClient,
  profileId: string,
  taskFlow: readonly unknown[],
): Promise<ExecutionProfileTaskFlowResult> {
  try {
    const response = await updateProfileTaskFlow(profileId, taskFlow)
    if (!response.success) return { ok: false, message: messageOf(response) }
    applyResponse(client, response)
    return { ok: true }
  } catch (error) {
    return { ok: false, message: describeError(error) }
  }
}

export type ExecutionPlanCommandResult =
  | { readonly ok: true; readonly planId: string; readonly warning?: string }
  | { readonly ok: false; readonly message: string }

export type ExecutionPlanPatch = Partial<Omit<ExecutionPlan, 'id'>>

export interface ExecutionPlanDraft extends ExecutionPlanPatch {
  readonly name: string
}

function planBody(patch: ExecutionPlanPatch | ExecutionPlanDraft): Record<string, unknown> {
  const body: Record<string, unknown> = {}
  if (typeof patch.name === 'string') body.name = patch.name.trim()
  if (patch.profileIds) body.profileIds = [...new Set(patch.profileIds)]
  if (patch.failurePolicy) body.failurePolicy = patch.failurePolicy === 'continue' ? 'continue' : 'stop'
  if (patch.schedule) {
    body.schedule = {
      enabled: patch.schedule.enabled === true,
      times: [...patch.schedule.times],
      pausedTimes: [...patch.schedule.pausedTimes],
    }
  }
  if ('timezoneProfileId' in patch) body.timezoneProfileId = patch.timezoneProfileId ?? null
  return body
}

export async function createExecutionPlan(
  client: QueryClient,
  draft: ExecutionPlanDraft,
): Promise<ExecutionPlanCommandResult> {
  const name = draft.name.trim()
  if (!name) return { ok: false, message: '计划名称不能为空' }
  try {
    const response = await createPlanApi({
      name,
      profileIds: [...(draft.profileIds ?? [])],
      failurePolicy: draft.failurePolicy === 'continue' ? 'continue' : 'stop',
      schedule: {
        enabled: draft.schedule?.enabled === true,
        times: [...(draft.schedule?.times ?? [])],
        pausedTimes: [...(draft.schedule?.pausedTimes ?? [])],
      },
      timezoneProfileId: draft.timezoneProfileId ?? null,
    })
    if (!response.success) return { ok: false, message: messageOf(response) }
    applyResponse(client, response)
    const planId = typeof response.meta?.createdPlanId === 'string' ? response.meta.createdPlanId : response.data?.plans[response.data.plans.length - 1]?.id
    if (!planId) return { ok: false, message: '执行计划响应格式不正确' }
    return { ok: true, planId }
  } catch (error) {
    return { ok: false, message: describeError(error) }
  }
}

export async function updateExecutionPlan(
  client: QueryClient,
  planId: string,
  patch: ExecutionPlanPatch,
): Promise<ExecutionPlanCommandResult> {
  try {
    const body = planBody(patch)
    const response = await updatePlanApi(planId, body)
    if (!response.success) return { ok: false, message: messageOf(response) }
    applyResponse(client, response)
    return { ok: true, planId }
  } catch (error) {
    return { ok: false, message: describeError(error) }
  }
}

export async function deleteExecutionPlan(
  client: QueryClient,
  planId: string,
): Promise<ExecutionPlanCommandResult> {
  try {
    const response = await deletePlanApi(planId)
    if (!response.success) return { ok: false, message: messageOf(response) }
    applyResponse(client, response)
    return { ok: true, planId }
  } catch (error) {
    return { ok: false, message: describeError(error) }
  }
}

