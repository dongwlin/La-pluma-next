import { useCallback, useEffect, useLayoutEffect, useMemo, useReducer, useRef } from 'react'
import { AlertCircle, ArrowDown, ArrowLeft, FileText, History, LoaderCircle, Search } from 'lucide-react'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Card, CardAction, CardContent, CardHeader, CardTitle } from '@/shared/ui/card'
import { FieldHint, Loading } from '@/shared/components'
import { HISTORY_PAGE_LIMIT } from '../model/historyLogsStore'
import { formatLogFileSize } from '../model/logFileSize'
import { countAppendedRows, initialLogFollowState, reduceLogFollow } from '../model/logFollow'
import {
  buildTimelineSections,
  collapseConsecutiveRecords,
  getRecordKey,
} from '../model/logModel'
import { REALTIME_LOG_LIMIT } from '../model/realtimeLogSession'
import type { LogFileItem, LogRecord, LogStreamStatus, LogViewMode } from '../types'
import DebugLogStream from './DebugLogStream'
import ReadableLogTimeline from './ReadableLogTimeline'

const FOLLOW_BOTTOM_THRESHOLD_PX = 32

const STREAM_STATUS_META: Record<LogStreamStatus, { readonly label: string; readonly className: string }> = {
  idle: { label: '未连接', className: 'log-conn-badge is-muted' },
  connecting: { label: '连接中', className: 'log-conn-badge is-info' },
  connected: { label: '已连接', className: 'log-conn-badge is-success' },
  reconnecting: { label: '重连中', className: 'log-conn-badge is-warn' },
  paused: { label: '已暂停', className: 'log-conn-badge is-muted' },
  error: { label: '错误', className: 'log-conn-badge is-error' },
}

interface LogConsoleProps {
  readonly viewMode: LogViewMode
  readonly viewingHistory: boolean
  readonly selectedFile: LogFileItem | null
  readonly hasMoreHistory: boolean
  readonly loadingMoreHistory: boolean
  readonly onLoadMoreHistory: () => void
  readonly loading: boolean
  readonly error: string | null
  readonly streamStatus: LogStreamStatus
  readonly paused: boolean
  readonly sourceCount: number
  readonly filteredRecords: readonly LogRecord[]
  readonly collapseRepeats: boolean
  readonly onRetry: () => void
  readonly onBackToRealtime: () => void
  readonly onClearFilters: () => void
  readonly onOpenHistory: () => void
  readonly scopeKey: string
}

export default function LogConsole({
  viewMode,
  viewingHistory,
  selectedFile,
  hasMoreHistory,
  loadingMoreHistory,
  onLoadMoreHistory,
  loading,
  error,
  streamStatus,
  paused,
  sourceCount,
  filteredRecords,
  collapseRepeats,
  onRetry,
  onBackToRealtime,
  onClearFilters,
  onOpenHistory,
  scopeKey,
}: LogConsoleProps) {
  const containerRef = useRef<HTMLDivElement>(null)
  const contentRef = useRef<HTMLDivElement>(null)
  const smoothScrollRef = useRef(false)
  const smoothTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const [follow, dispatchFollow] = useReducer(reduceLogFollow, initialLogFollowState)
  const followEligible = !viewingHistory
  const liveRegionMuted = paused || viewingHistory || (followEligible && follow.paused)

  const timelineSections = useMemo(
    () => (viewMode === 'readable' ? buildTimelineSections(filteredRecords, collapseRepeats) : []),
    [collapseRepeats, filteredRecords, viewMode],
  )

  const debugItems = useMemo(
    () => (viewMode === 'debug'
      ? (collapseRepeats
          ? collapseConsecutiveRecords(filteredRecords)
          : filteredRecords.map((record, index) => ({
              key: getRecordKey(record, index),
              record,
              count: 1,
              members: [record],
            })))
      : []),
    [collapseRepeats, filteredRecords, viewMode],
  )

  useEffect(() => () => {
    if (smoothTimerRef.current !== null) clearTimeout(smoothTimerRef.current)
  }, [])

  useEffect(() => {
    dispatchFollow({ type: 'reset' })
  }, [followEligible])

  const handleScroll = useCallback(() => {
    const node = containerRef.current
    if (!node) return
    const distance = node.scrollHeight - node.scrollTop - node.clientHeight
    if (distance <= FOLLOW_BOTTOM_THRESHOLD_PX) {
      smoothScrollRef.current = false
      if (smoothTimerRef.current !== null) {
        clearTimeout(smoothTimerRef.current)
        smoothTimerRef.current = null
      }
      dispatchFollow({ type: 'reach-bottom' })
      return
    }
    if (!smoothScrollRef.current) {
      dispatchFollow({ type: 'leave-bottom' })
    }
  }, [])

  useEffect(() => {
    if (!followEligible) return
    const node = containerRef.current
    if (!node) return
    node.addEventListener('scroll', handleScroll, { passive: true })
    return () => node.removeEventListener('scroll', handleScroll)
  }, [followEligible, handleScroll])

  const previousRecordsRef = useRef(filteredRecords)
  const previousScopeRef = useRef(scopeKey)
  useEffect(() => {
    const previous = previousRecordsRef.current
    previousRecordsRef.current = filteredRecords
    if (previousScopeRef.current !== scopeKey) {
      previousScopeRef.current = scopeKey
      dispatchFollow({ type: 'reset' })
      return
    }
    dispatchFollow({ type: 'append', count: countAppendedRows(previous, filteredRecords) })
  }, [filteredRecords, scopeKey])

  useLayoutEffect(() => {
    if (!followEligible || follow.paused) return
    const node = containerRef.current
    if (node) node.scrollTop = node.scrollHeight
  }, [followEligible, follow.paused, filteredRecords, viewMode, collapseRepeats, loading])

  useEffect(() => {
    if (!followEligible || follow.paused) return
    const content = contentRef.current
    const container = containerRef.current
    if (!content || !container || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(() => {
      if (!smoothScrollRef.current) {
        container.scrollTop = container.scrollHeight
      }
    })
    observer.observe(content)
    return () => observer.disconnect()
  }, [followEligible, follow.paused, loading])

  const scrollToBottom = useCallback(() => {
    const node = containerRef.current
    if (!node) return
    smoothScrollRef.current = true
    if (smoothTimerRef.current !== null) clearTimeout(smoothTimerRef.current)
    smoothTimerRef.current = setTimeout(() => {
      smoothScrollRef.current = false
      smoothTimerRef.current = null
    }, 600)
    dispatchFollow({ type: 'reach-bottom' })
    node.scrollTo({ top: node.scrollHeight, behavior: 'smooth' })
  }, [])

  const statusMeta = STREAM_STATUS_META[streamStatus]
  const headingTitle = viewingHistory ? '历史日志' : '实时日志'
  const countLabel = loading
    ? '读取中'
    : sourceCount !== filteredRecords.length
      ? `${filteredRecords.length} / ${sourceCount} 条`
      : `${filteredRecords.length} 条`
  const filteredEmpty = sourceCount > 0 && filteredRecords.length === 0
  const coverageHint = viewingHistory
    ? `历史文件通过 /api/logs 结构化读取（单页最多 ${HISTORY_PAGE_LIMIT} 条），与实时模式共用渲染与导出格式。`
    : `实时流基于 SSE 推送，本地窗口最多保留最新 ${REALTIME_LOG_LIMIT} 条；清屏仅影响当前视图。`

  return (
    <Card className="log-card log-console-card min-w-0 gap-0 p-0!">
      <CardHeader className="border-b py-3">
        <div className="log-console-title-row">
          <CardTitle role="heading" aria-level={2}>{headingTitle}</CardTitle>
          {!viewingHistory && (
            <Badge variant="secondary" className={statusMeta.className} data-stream-status={streamStatus}>
              <span className="log-conn-dot" aria-hidden="true" />
              {statusMeta.label}
            </Badge>
          )}
        </div>
        <CardAction>
          <div className="log-console-heading-actions">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={onOpenHistory}
              aria-label="历史日志文件"
              title="历史日志文件"
            >
              <History className="h-4 w-4" aria-hidden="true" />
              <span className="hidden sm:inline">历史日志</span>
            </Button>
            <FieldHint id="log-console-coverage" label="日志覆盖范围" hint={coverageHint} />
            <Badge variant="secondary" className="bg-primary-soft font-semibold tabular-nums text-primary-strong">
              {countLabel}
            </Badge>
            {viewingHistory && (
              <Button onClick={onBackToRealtime} variant="outline" size="sm">
                <ArrowLeft className="h-4 w-4" aria-hidden="true" />
                返回实时
              </Button>
            )}
          </div>
        </CardAction>
      </CardHeader>
      <CardContent className="log-console-content">
        {viewingHistory && selectedFile && (
          <div className="log-history-banner">
            <FileText className="h-4 w-4 shrink-0 text-tertiary" aria-hidden="true" />
            <span className="min-w-0 flex-1 truncate font-medium text-foreground" title={selectedFile.filename}>
              {selectedFile.filename}
            </span>
            <span className="hidden shrink-0 text-muted-foreground tabular-nums sm:inline">
              {formatLogFileSize(selectedFile.sizeBytes)}
            </span>
            {selectedFile.updatedAt && (
              <span className="hidden shrink-0 text-muted-foreground md:inline">
                {new Date(selectedFile.updatedAt).toLocaleString('zh-CN')}
              </span>
            )}
            {hasMoreHistory && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={onLoadMoreHistory}
                disabled={loadingMoreHistory}
              >
                {loadingMoreHistory && <LoaderCircle className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />}
                加载更早日志
              </Button>
            )}
          </div>
        )}

        <div className="log-console-shell">
          <div
            id="log-console-panel"
            ref={containerRef}
            className="log-console"
            role="log"
            aria-label="日志内容"
            aria-busy={loading || undefined}
            aria-live={liveRegionMuted ? 'off' : 'polite'}
            aria-relevant="additions text"
          >
            <div ref={contentRef} className="log-console-inner">
              {loading ? (
                <div className="log-console-state">
                  <Loading text="正在读取日志..." />
                </div>
              ) : (
                <>
                  {error && sourceCount === 0 && (
                    <div className="log-console-state is-error flex-wrap" role="alert">
                      <AlertCircle className="h-5 w-5" aria-hidden="true" />
                      <span>{error}</span>
                      <Button type="button" variant="outline" size="sm" onClick={onRetry}>
                        重新连接
                      </Button>
                    </div>
                  )}
                  {!error && sourceCount === 0 && (
                    <div className="log-console-state">
                      <FileText className="h-5 w-5" aria-hidden="true" />
                      <span>
                        {viewingHistory
                          ? '这个历史文件没有符合当前视图的记录'
                          : paused
                            ? '日志流已暂停，点击继续后自动追平'
                            : '暂无实时日志，等待任务执行'}
                      </span>
                    </div>
                  )}
                  {!error && filteredEmpty && (
                    <div className="log-console-state flex-wrap">
                      <Search className="h-5 w-5" aria-hidden="true" />
                      <span>没有符合当前筛选条件的日志</span>
                      <Button type="button" variant="outline" size="sm" onClick={onClearFilters}>
                        清除筛选
                      </Button>
                    </div>
                  )}
                  {filteredRecords.length > 0 && (
                    viewMode === 'readable' ? (
                      <ReadableLogTimeline sections={timelineSections} />
                    ) : (
                      <DebugLogStream items={debugItems} scrollRef={containerRef} />
                    )
                  )}
                </>
              )}
            </div>
          </div>

          {followEligible && follow.paused && (
            <Button
              type="button"
              size="sm"
              className="log-scroll-bottom-btn"
              onClick={scrollToBottom}
            >
              <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
              {follow.pendingCount > 0
                ? `有 ${follow.pendingCount} 条新日志 · 回到底部`
                : '回到底部'}
            </Button>
          )}
        </div>
      </CardContent>
    </Card>
  )
}
