import { useQuery } from '@tanstack/react-query'
import { executionProfilesQueryOptions } from '../model/queries'
import type { ExecutionProfile, ExecutionProfilesDocument } from '../model/types'

export type ExecutionProfilesLoadState = 'loading' | 'ready' | 'failed'

export interface ExecutionProfilesState {
  readonly document: ExecutionProfilesDocument | null
  readonly profiles: readonly ExecutionProfile[]
  readonly activeProfile: ExecutionProfile | null
  readonly activeProfileId: string | null
  readonly loadState: ExecutionProfilesLoadState
  readonly loadError: string | null
  readonly retrying: boolean
  readonly reload: () => void
}

const EMPTY_PROFILES: readonly ExecutionProfile[] = []

export function useExecutionProfiles(): ExecutionProfilesState {
  const query = useQuery(executionProfilesQueryOptions())
  const document = query.data ?? null
  const profiles = document?.profiles ?? EMPTY_PROFILES
  const activeProfile = document
    ? document.profiles.find(profile => profile.id === document.activeProfileId)
      ?? document.profiles[0]
      ?? null
    : null
  const loadState: ExecutionProfilesLoadState = query.isError
    ? 'failed'
    : document
      ? 'ready'
      : 'loading'
  const loadError = query.isError
    ? (query.error instanceof Error && query.error.message
        ? query.error.message
        : '执行配置读取失败，请稍后重试')
    : null

  return {
    document,
    profiles,
    activeProfile,
    activeProfileId: activeProfile?.id ?? null,
    loadState,
    loadError,
    retrying: query.isError && query.isFetching,
    reload: () => {
      void query.refetch()
    },
  }
}

export function useCurrentExecutionProfileId(): string | null {
  return useExecutionProfiles().activeProfileId
}
