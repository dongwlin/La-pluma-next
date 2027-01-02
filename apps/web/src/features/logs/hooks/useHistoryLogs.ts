import { useCallback, useEffect, useState, useSyncExternalStore } from 'react'
import {
  HistoryLogsStore,
  type HistoryFilesOutcome,
  type HistoryLogsState,
} from '../model/historyLogsStore'
import type { LogFileItem, LogVisibility } from '../types'

export interface UseHistoryLogsOptions {
  readonly store?: HistoryLogsStore
  readonly visibility?: LogVisibility
}

export interface UseHistoryLogsResult extends HistoryLogsState {
  readonly selectFile: (file: LogFileItem) => void
  readonly backToRealtime: () => void
  readonly reloadFiles: () => Promise<HistoryFilesOutcome>
  readonly loadMore: () => void
  readonly retry: () => void
  readonly reconcileSelection: () => boolean
}

export function useHistoryLogs({
  store,
  visibility = 'user',
}: UseHistoryLogsOptions = {}): UseHistoryLogsResult {
  const [ownedStore] = useState(() => new HistoryLogsStore())
  const instance = store ?? ownedStore
  const state = useSyncExternalStore(instance.subscribe, instance.getState, instance.getState)

  useEffect(() => {
    instance.setVisibility(visibility)
  }, [instance, visibility])

  useEffect(() => {
    instance.start()
    return () => instance.stop()
  }, [instance])

  const selectFile = useCallback((file: LogFileItem) => instance.selectFile(file), [instance])
  const backToRealtime = useCallback(() => instance.backToRealtime(), [instance])
  const reloadFiles = useCallback(() => instance.reloadFiles(), [instance])
  const loadMore = useCallback(() => instance.loadMore(), [instance])
  const retry = useCallback(() => instance.retry(), [instance])
  const reconcileSelection = useCallback(() => instance.reconcileSelection(), [instance])

  return {
    ...state,
    selectFile,
    backToRealtime,
    reloadFiles,
    loadMore,
    retry,
    reconcileSelection,
  }
}
