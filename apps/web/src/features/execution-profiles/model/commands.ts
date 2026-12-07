import type { QueryClient } from '@tanstack/react-query'
import { getErrorMessage } from '@/shared/api'
import { publishResourceInvalidation } from '@/features/resource-invalidation'
import {
  createExecutionProfile,
  saveExecutionProfiles,
  setActiveExecutionProfile,
} from '../api'
import { readExecutionProfilesDocument } from './document'
import { executionProfilesQueryOptions } from './queries'
import { executionProfilesQueryKey } from './queryKeys'
import type { ExecutionProfilesDocument } from './types'

export type ExecutionProfileCommandResult =
  | { readonly ok: true; readonly profileId: string; readonly activated: boolean }
  | { readonly ok: false; readonly message: string }

export type ExecutionProfileTaskFlowResult =
  | { readonly ok: true }
  | { readonly ok: false; readonly message: string }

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
  if (!response.success) return { ok: false, message: getErrorMessage(response) }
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

export async function switchExecutionProfile(
  client: QueryClient,
  profileId: string,
): Promise<ExecutionProfileCommandResult> {
  try {
    const document = await loadCurrentDocument(client)
    return await activateProfile(client, profileId, document)
  } catch (error) {
    return { ok: false, message: describeError(error) }
  }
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
