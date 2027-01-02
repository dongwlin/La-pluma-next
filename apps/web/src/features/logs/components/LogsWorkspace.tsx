import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { isTerminalRunState, useExecutionSnapshot } from '@/features/task-execution'
import { ConfirmAlertDialog } from '@/shared/components'
import { Sheet, SheetContent } from '@/shared/ui/sheet'
import {
  dismissNotice,
  LOGS_NOTICE_ID,
  LOGS_REFRESH_NOTICE_ID,
  notify,
} from '@/shared/notifications'
import { useLogsSession } from '../hooks/useLogsSession'
import { buildLogExportFileName, formatLogExport } from '../model/logExport'
import { filterLogRecords } from '../model/logModel'
import type { LogFileItem, LogLevelFilter, LogViewMode } from '../types'
import HistoryLogPicker from './HistoryLogPicker'
import LogConsole from './LogConsole'
import LogsToolbar from './LogsToolbar'

export default function LogsWorkspace() {
  const [viewMode, setViewMode] = useState<LogViewMode>('readable')
  const [runId, setRunId] = useState('')
  const [levelFilter, setLevelFilter] = useState<LogLevelFilter>('all')
  const [search, setSearch] = useState('')
  const [collapseRepeats, setCollapseRepeats] = useState(true)
  const [clearVersion, setClearVersion] = useState(0)
  const [confirmCleanup, setConfirmCleanup] = useState(false)
  const [historyOpen, setHistoryOpen] = useState(false)
  const refreshErrorRef = useRef<string | null>(null)

  const visibility = viewMode === 'debug' ? 'all' : 'user'
  const session = useLogsSession({
    runId: runId || null,
    visibility,
  })
  const { history, realtime } = session
  const execution = useExecutionSnapshot()

  const viewingHistory = history.viewing
  const sourceLogs = viewingHistory ? history.logs : realtime.logs
  const loading = viewingHistory
    ? history.readPhase === 'loading'
    : !realtime.hasConnected && realtime.error === null && !realtime.paused && realtime.logs.length === 0
  const activeError = viewingHistory ? history.error : realtime.error
  const actionBusy = session.commandPending !== null
  const cleanupReason = viewingHistory
    ? '历史浏览时不能清理日志'
    : actionBusy
      ? '正在清理日志'
      : history.files.length === 0
        ? '没有可清理的日志文件'
        : null

  const knownRunIds = useMemo(() => Array.from(new Set([
    ...(runId ? [runId] : []),
    ...(execution.trackedRun ? [execution.trackedRun.runId] : []),
    ...history.files.map(file => file.runId),
    ...realtime.logs.flatMap(log => log.runId ? [log.runId] : []),
  ])), [execution.trackedRun, history.files, realtime.logs, runId])

  const filteredRecords = useMemo(
    () => filterLogRecords(sourceLogs, { level: levelFilter, search }),
    [levelFilter, search, sourceLogs],
  )

  const terminalRunId = execution.trackedRun && isTerminalRunState(execution.trackedRun.state)
    ? execution.trackedRun.runId
    : null
  const reloadHistoryFiles = history.reloadFiles

  useEffect(() => {
    if (!terminalRunId) return
    void reloadHistoryFiles()
  }, [reloadHistoryFiles, terminalRunId])

  const retryActiveLogs = useCallback(() => {
    if (viewingHistory) {
      if (history.selectedFile) history.retry()
      return
    }
    if (realtime.paused) realtime.resume()
    else realtime.reconnect()
  }, [history, realtime, viewingHistory])

  useEffect(() => {
    const refreshError = !viewingHistory && realtime.logs.length > 0 ? realtime.error : null
    if (!refreshError) {
      if (refreshErrorRef.current !== null) {
        refreshErrorRef.current = null
        dismissNotice(LOGS_REFRESH_NOTICE_ID)
      }
      return
    }
    if (refreshErrorRef.current === refreshError) return
    refreshErrorRef.current = refreshError
    notify(refreshError, 'error', {
      id: LOGS_REFRESH_NOTICE_ID,
      duration: Infinity,
      action: { label: '立即重连', onClick: retryActiveLogs },
    })
  }, [realtime.error, realtime.logs.length, retryActiveLogs, viewingHistory])

  useEffect(() => () => {
    dismissNotice(LOGS_REFRESH_NOTICE_ID)
  }, [])

  const viewHistoryFile = (file: LogFileItem) => {
    session.enterHistory(file)
    setHistoryOpen(false)
  }

  const clearLogs = () => {
    if (viewingHistory) return
    realtime.clear()
    setClearVersion(value => value + 1)
    notify('已清屏，后续到达的日志会继续显示', 'success', { id: LOGS_NOTICE_ID })
  }

  const cleanupHistoryLogs = async () => {
    const outcome = await session.cleanupHistoryLogs()
    if (outcome.status === 'succeeded') {
      notify(outcome.message, 'success', { id: LOGS_NOTICE_ID })
      return true
    }
    if (outcome.status === 'failed') {
      notify(outcome.message, 'error', { id: LOGS_NOTICE_ID })
      throw new Error(outcome.message)
    }
    return false
  }

  const exportLogs = () => {
    const logText = formatLogExport(filteredRecords)
    const blob = new Blob([logText], { type: 'application/x-ndjson;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = buildLogExportFileName(new Date())
    anchor.click()
    URL.revokeObjectURL(url)
    notify(`已导出 ${filteredRecords.length} 条日志（当前筛选）`, 'success', {
      id: LOGS_NOTICE_ID,
    })
  }

  const togglePause = () => {
    if (realtime.paused) realtime.resume()
    else realtime.pause()
  }

  const clearFilters = () => {
    setSearch('')
    setLevelFilter('all')
  }

  return (
    <div className="log-workspace">
      <LogsToolbar
        viewMode={viewMode}
        onViewModeChange={setViewMode}
        runId={runId}
        runIds={knownRunIds}
        onRunIdChange={setRunId}
        levelFilter={levelFilter}
        onLevelFilterChange={setLevelFilter}
        search={search}
        onSearchChange={setSearch}
        collapseRepeats={collapseRepeats}
        onCollapseRepeatsChange={setCollapseRepeats}
        viewingHistory={viewingHistory}
        paused={realtime.paused}
        onTogglePause={togglePause}
        canExport={filteredRecords.length > 0}
        onClear={clearLogs}
        onExport={exportLogs}
      />

      <LogConsole
        viewMode={viewMode}
        viewingHistory={viewingHistory}
        selectedFile={history.selectedFile}
        hasMoreHistory={history.hasMore}
        loadingMoreHistory={history.readPhase === 'loading-more'}
        onLoadMoreHistory={history.loadMore}
        loading={loading}
        error={activeError}
        streamStatus={realtime.status}
        paused={realtime.paused}
        sourceCount={sourceLogs.length}
        filteredRecords={filteredRecords}
        collapseRepeats={collapseRepeats}
        onRetry={retryActiveLogs}
        onBackToRealtime={session.backToRealtime}
        onClearFilters={clearFilters}
        onOpenHistory={() => setHistoryOpen(true)}
        scopeKey={JSON.stringify([
          viewingHistory ? history.selectedFile?.runId : runId,
          viewMode,
          levelFilter,
          search,
          clearVersion,
        ])}
      />

      <Sheet open={historyOpen} onOpenChange={setHistoryOpen}>
        <SheetContent
          side="right"
          showCloseButton={false}
          className="w-full gap-0 p-0 sm:max-w-md"
        >
          <HistoryLogPicker
            files={history.files}
            filesPhase={history.filesPhase}
            filesError={history.filesError}
            selectedFile={history.selectedFile}
            cleanupDisabled={actionBusy || history.files.length === 0 || viewingHistory}
            cleanupReason={cleanupReason}
            onSelect={viewHistoryFile}
            onCleanup={() => setConfirmCleanup(true)}
            onReload={() => void history.reloadFiles()}
          />
        </SheetContent>
      </Sheet>

      <ConfirmAlertDialog
        isOpen={confirmCleanup}
        onClose={() => setConfirmCleanup(false)}
        onConfirm={cleanupHistoryLogs}
        title="清理旧日志文件？"
        message="系统将按服务端保留策略清理过期或超限的日志文件；此操作无法撤销。"
        confirmText="确认清理"
        variant="danger"
      />
    </div>
  )
}
