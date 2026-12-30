import { useCallback, useEffect } from 'react'
import { useUserConfig } from '@/features/user-config'
import type { ConfigSaveOutcome, ConfigSyncState } from '../model/configDraftOwner'
import {
  emptyNotificationConfig,
  notificationConfigAdapter,
  type NotificationConfig,
} from '../model/notificationConfig'

export interface UseSettingsNotificationConfigResult {
  readonly config: NotificationConfig
  readonly loaded: boolean
  readonly loadError: string | null
  readonly syncState: ConfigSyncState
  readonly error: string | null
  readonly update: (
    updater: (current: NotificationConfig) => NotificationConfig,
    immediate?: boolean,
  ) => void
  readonly getCurrentConfig: () => NotificationConfig | null
  readonly flush: () => void
  readonly save: () => Promise<ConfigSaveOutcome<NotificationConfig>>
  readonly reload: () => void
}

export function useSettingsNotificationConfig(): UseSettingsNotificationConfigResult {
  const {
    draft,
    error,
    syncState: coordinatorSyncState,
    loadState,
    loadError,
    update: updateDraft,
    channel,
    retry,
    reload: reloadConfig,
  } = useUserConfig(notificationConfigAdapter)

  const config = draft ?? emptyNotificationConfig
  const loaded = loadState === 'ready'
  const syncState: ConfigSyncState = coordinatorSyncState === 'failed'
    ? 'failed'
    : coordinatorSyncState === 'queued' || coordinatorSyncState === 'saving'
      ? 'saving'
      : 'idle'

  const update = useCallback((
    updater: (current: NotificationConfig) => NotificationConfig,
    immediate = false,
  ) => {
    const current = channel.getState().draft
    if (!current) return
    updateDraft(updater(current))
    if (immediate) void channel.flush()
  }, [channel, updateDraft])

  const getCurrentConfig = useCallback(() => channel.getState().draft, [channel])

  const flush = useCallback(() => {
    void channel.flush()
  }, [channel])

  const save = useCallback(async (): Promise<ConfigSaveOutcome<NotificationConfig>> => {
    const before = channel.getState()
    const snapshot = before.draft
    if (!snapshot) {
      return { status: 'ignored', config: emptyNotificationConfig, superseded: false }
    }

    const saved = await retry()
    const after = channel.getState()
    const current = after.draft ?? snapshot
    if (saved) return { status: 'saved', config: current, superseded: false }
    if (after.syncState === 'failed' && after.error) {
      return {
        status: 'failed',
        config: current,
        superseded: after.revision !== before.revision,
        message: after.error,
      }
    }
    return { status: 'ignored', config: current, superseded: after.revision !== before.revision }
  }, [channel, retry])

  const reload = useCallback(() => {
    void reloadConfig({ force: true })
  }, [reloadConfig])

  useEffect(() => {
    const handlePageHide = () => {
      void channel.flush()
    }
    window.addEventListener('pagehide', handlePageHide)
    return () => {
      window.removeEventListener('pagehide', handlePageHide)
      void channel.flush()
    }
  }, [channel])

  return {
    config,
    loaded,
    loadError,
    syncState,
    error,
    update,
    getCurrentConfig,
    flush,
    save,
    reload,
  }
}
