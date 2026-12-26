import { useCallback, useEffect, useMemo, useSyncExternalStore } from 'react'
import { useQuery } from '@tanstack/react-query'
import { invalidateDailyOperatorQuote } from '@/features/operator-quotes'
import type { OperatorDirectoryEntry } from '../api'
import {
  operatorIdentityQueryOptions,
  settingsOperatorIdentityOwner,
  type OperatorIdentityOwner,
  type OperatorIdentitySaveOutcome,
  type OperatorIdentityState,
} from '../model/operatorIdentity'
import type { OperatorIdentityDraft } from '../types'

export interface UseSettingsOperatorIdentityResult extends OperatorIdentityState {
  readonly operators: OperatorDirectoryEntry[]
  readonly loadError: string | null
  readonly update: (patch: Partial<OperatorIdentityDraft>) => void
  readonly getState: () => OperatorIdentityState
  readonly save: () => Promise<OperatorIdentitySaveOutcome>
  readonly reload: () => void
}

const describeLoadError = (error: unknown): string => (
  error instanceof Error && error.message ? error.message : '个人名片读取失败，请稍后重试'
)

export function useSettingsOperatorIdentity(
  owner: OperatorIdentityOwner = settingsOperatorIdentityOwner,
): UseSettingsOperatorIdentityResult {
  const options = useMemo(() => operatorIdentityQueryOptions(owner), [owner])
  const query = useQuery(options)
  const { refetch } = query
  const state = useSyncExternalStore(owner.subscribe, owner.getState, owner.getState)

  useEffect(() => {
    if (query.data) owner.adoptServer(query.data)
  }, [owner, query.data])

  const update = useCallback((patch: Partial<OperatorIdentityDraft>) => {
    owner.update(patch)
  }, [owner])

  const save = useCallback(async () => {
    const outcome = await owner.save()
    if (outcome.status === 'saved') invalidateDailyOperatorQuote()
    return outcome
  }, [owner])

  const reload = useCallback(() => {
    void refetch()
  }, [refetch])

  const loadError = query.isError && !query.data && !state.loaded
    ? describeLoadError(query.error)
    : null

  return {
    ...state,
    operators: query.data?.operators ?? [],
    loadError,
    update,
    getState: owner.getState,
    save,
    reload,
  }
}
