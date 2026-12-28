import { useCallback, useEffect, useMemo, useSyncExternalStore } from 'react'
import { useQuery } from '@tanstack/react-query'
import {
  previewConfigQueryOptions,
  settingsPreviewConfigOwner,
  type PreviewConfigOwner,
  type PreviewConfigSaveOutcome,
  type PreviewConfigState,
} from '../model/previewConfig'
import type { PreviewConfigDraft } from '../types'

export interface UseSettingsPreviewConfigResult extends PreviewConfigState {
  readonly loadError: string | null
  readonly update: (patch: Partial<PreviewConfigDraft>) => void
  readonly getState: () => PreviewConfigState
  readonly save: () => Promise<PreviewConfigSaveOutcome>
  readonly reload: () => void
}

const describeLoadError = (error: unknown): string => (
  error instanceof Error && error.message ? error.message : '预览默认配置读取失败，请稍后重试'
)

export function useSettingsPreviewConfig(
  owner: PreviewConfigOwner = settingsPreviewConfigOwner,
): UseSettingsPreviewConfigResult {
  const options = useMemo(() => previewConfigQueryOptions(owner), [owner])
  const query = useQuery(options)
  const { refetch } = query
  const state = useSyncExternalStore(owner.subscribe, owner.getState, owner.getState)

  useEffect(() => {
    if (query.data) owner.adoptServer(query.data)
  }, [owner, query.data])

  const update = useCallback((patch: Partial<PreviewConfigDraft>) => {
    owner.update(patch)
  }, [owner])

  const save = useCallback(() => owner.save(), [owner])

  const reload = useCallback(() => {
    void refetch()
  }, [refetch])

  const loadError = query.isError && !query.data && !state.loaded
    ? describeLoadError(query.error)
    : null

  return {
    ...state,
    loadError,
    update,
    getState: owner.getState,
    save,
    reload,
  }
}
