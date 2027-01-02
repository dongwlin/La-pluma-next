import { useCallback, useEffect, useState, useSyncExternalStore } from 'react'
import {
  RealtimeLogSession,
  type RealtimeLogState,
} from '../model/realtimeLogSession'
import type { LogVisibility } from '../types'

export interface UseRealtimeLogsOptions {
  readonly enabled?: boolean
  readonly runId?: string | null
  readonly visibility?: LogVisibility
  readonly session?: RealtimeLogSession
}

export interface UseRealtimeLogsResult extends RealtimeLogState {
  readonly start: () => void
  readonly stop: () => void
  readonly reconnect: () => void
  readonly pause: () => void
  readonly resume: () => void
  readonly clear: () => void
  readonly reset: () => void
}

export function useRealtimeLogs({
  enabled = true,
  runId = null,
  visibility = 'user',
  session,
}: UseRealtimeLogsOptions = {}): UseRealtimeLogsResult {
  const [ownedSession] = useState(() => new RealtimeLogSession({ runId, visibility }))
  const instance = session ?? ownedSession
  const state = useSyncExternalStore(instance.subscribe, instance.getState, instance.getState)

  useEffect(() => {
    instance.setParams({ runId, visibility })
  }, [instance, runId, visibility])

  useEffect(() => {
    const syncDocumentVisibility = () => {
      instance.setDocumentVisible(document.visibilityState !== 'hidden')
    }
    syncDocumentVisibility()
    document.addEventListener('visibilitychange', syncDocumentVisibility)
    return () => document.removeEventListener('visibilitychange', syncDocumentVisibility)
  }, [instance])

  useEffect(() => {
    if (!enabled) return
    instance.start()
    return () => instance.stop()
  }, [enabled, instance])

  const start = useCallback(() => instance.start(), [instance])
  const stop = useCallback(() => instance.stop(), [instance])
  const reconnect = useCallback(() => instance.reconnect(), [instance])
  const pause = useCallback(() => instance.pause(), [instance])
  const resume = useCallback(() => instance.resume(), [instance])
  const clear = useCallback(() => instance.clear(), [instance])
  const reset = useCallback(() => instance.reset(), [instance])

  return {
    ...state,
    start,
    stop,
    reconnect,
    pause,
    resume,
    clear,
    reset,
  }
}
