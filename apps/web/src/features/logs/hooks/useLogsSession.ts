import { useCallback, useEffect, useRef, useState } from 'react'
import {
  cleanupHistoryLogsCommand,
  type LogCommandOutcome,
} from '../model/logCommands'
import type { LogFileItem, LogVisibility } from '../types'
import { useHistoryLogs, type UseHistoryLogsResult } from './useHistoryLogs'
import { useRealtimeLogs, type UseRealtimeLogsResult } from './useRealtimeLogs'

export type LogsCommandKind = 'cleanup-history'

export interface UseLogsSessionOptions {
  readonly runId?: string | null
  readonly visibility?: LogVisibility
}

export interface UseLogsSessionResult {
  readonly realtime: UseRealtimeLogsResult
  readonly history: UseHistoryLogsResult
  readonly commandPending: LogsCommandKind | null
  readonly enterHistory: (file: LogFileItem) => void
  readonly backToRealtime: () => void
  readonly cleanupHistoryLogs: () => Promise<LogCommandOutcome>
}

export function useLogsSession({
  runId = null,
  visibility = 'user',
}: UseLogsSessionOptions = {}): UseLogsSessionResult {
  const history = useHistoryLogs({ visibility })
  const realtime = useRealtimeLogs({
    enabled: !history.viewing,
    runId,
    visibility,
  })
  const [commandPending, setCommandPending] = useState<LogsCommandKind | null>(null)
  const commandRef = useRef<LogsCommandKind | null>(null)
  const commandAbortRef = useRef<AbortController | null>(null)

  useEffect(() => () => {
    commandAbortRef.current?.abort()
    commandAbortRef.current = null
  }, [])

  const { selectFile, backToRealtime: leaveHistory, reloadFiles, reconcileSelection } = history
  const { stop, reset, resume } = realtime

  const enterHistory = useCallback((file: LogFileItem) => {
    stop()
    reset()
    selectFile(file)
  }, [reset, selectFile, stop])

  const backToRealtime = useCallback(() => {
    resume()
    leaveHistory()
  }, [leaveHistory, resume])

  const cleanupHistoryLogs = useCallback(async (): Promise<LogCommandOutcome> => {
    if (commandRef.current !== null) return { status: 'ignored' }
    commandRef.current = 'cleanup-history'
    const controller = new AbortController()
    commandAbortRef.current = controller
    setCommandPending('cleanup-history')
    try {
      return await cleanupHistoryLogsCommand(
        { reloadFiles, reconcileSelection },
        controller.signal,
      )
    } finally {
      if (commandAbortRef.current === controller) commandAbortRef.current = null
      commandRef.current = null
      setCommandPending(null)
    }
  }, [reconcileSelection, reloadFiles])

  return {
    realtime,
    history,
    commandPending,
    enterHistory,
    backToRealtime,
    cleanupHistoryLogs,
  }
}
