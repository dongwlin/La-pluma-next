import { useEffect, useMemo, useRef } from 'react'
import { Badge } from '@/shared/ui/badge'
import { Card } from '@/shared/ui/card'
import { EmptyState, InlineAlert, Loading } from '@/shared/components'
import { formatLogTime, useRealtimeLogs } from '@/features/logs'
import type { LogLevel } from '@/features/logs'
import {
  isActiveRunState,
  isTerminalRunState,
  type AgentRun,
} from '@/features/task-execution'
import { isMiniGameRun } from '../model/runTarget'

interface MiniGameProgressPanelProps {
  run: AgentRun | null
  lastRun: AgentRun | null
  hasSnapshot: boolean
  resolvingIdentity: boolean
  taskName: string | null
  onStop: () => void
  isStopping: boolean
}

const STATE_LABELS: Record<string, string> = {
  accepted: '已受理',
  waiting: '等待中',
  running: '运行中',
  stopping: '正在停止',
  succeeded: '已完成',
  failed: '失败',
  stopped: '已停止',
  interrupted: '已中断',
}

const LEVEL_CLASS: Record<LogLevel, string> = {
  error: 'status-danger',
  warn: 'status-warning',
  info: 'brand-chip',
  debug: 'surface-soft text-muted-foreground',
}

const LEVEL_LABEL: Record<LogLevel, string> = {
  error: 'ERROR',
  warn: 'WARN',
  info: 'INFO',
  debug: 'DEBUG',
}

const STEP_TYPE_LABELS: Record<string, string> = {
  MiniGame: '牛杂',
  StrongholdProtocol: '卫戍协议',
  Reclamation: '生息演算',
}

const isRecord = (value: unknown): value is Record<string, unknown> => (
  Boolean(value) && typeof value === 'object' && !Array.isArray(value)
)

function readSummaryMessage(run: AgentRun | null): string | null {
  if (!run || !isRecord(run.result)) return null
  const summary = run.result.summary
  if (!isRecord(summary) || typeof summary.message !== 'string') return null
  const text = summary.message.trim()
  return text || null
}

function readProgressMessage(run: AgentRun | null): string | null {
  const message = run?.progress?.message
  return typeof message === 'string' && message.trim() ? message.trim() : null
}

function describeRunState(run: AgentRun): string {
  if (run.state === 'accepted' || run.state === 'waiting') return '正在启动'
  if (run.state === 'stopping') return '正在停止'
  if (run.state === 'running') return '执行进行中'
  if (run.state === 'succeeded') return '上次执行已完成'
  if (run.state === 'failed') return '执行失败'
  if (run.state === 'stopped') return '任务已停止'
  return '任务已中断'
}

function progressBadgeTone(tone: 'success' | 'warning' | 'danger' | 'running' | 'neutral'): string {
  if (tone === 'success') return 'status-success'
  if (tone === 'warning') return 'status-warning'
  if (tone === 'danger') return 'status-danger'
  if (tone === 'running') return 'brand-chip'
  return 'surface-soft text-muted-foreground'
}

function badgeForRun(run: AgentRun | null): { label: string; tone: 'success' | 'warning' | 'danger' | 'running' | 'neutral' } | null {
  if (!run) return null
  if (isActiveRunState(run.state)) {
    if (run.state === 'accepted' || run.state === 'waiting') return { label: '启动中', tone: 'running' }
    if (run.state === 'stopping') return { label: '正在停止', tone: 'warning' }
    return { label: '运行中', tone: 'running' }
  }
  if (run.state === 'failed') return { label: '失败', tone: 'danger' }
  if (run.state === 'stopped' || run.state === 'interrupted') return { label: STATE_LABELS[run.state] ?? '已结束', tone: 'warning' }
  return { label: '已完成', tone: 'success' }
}

export default function MiniGameProgressPanel({
  run,
  lastRun,
  hasSnapshot,
  resolvingIdentity,
  taskName,
  onStop,
  isStopping,
}: MiniGameProgressPanelProps) {
  const active = Boolean(run && isActiveRunState(run.state))
  const shownRun = run ?? (lastRun && isMiniGameRun(lastRun) ? lastRun : null)
  const runId = shownRun?.runId ?? null
  const realtime = useRealtimeLogs({ enabled: active, runId, visibility: 'user' })
  const logRef = useRef<HTMLDivElement | null>(null)
  const logs = useMemo(() => realtime.logs.slice(-120), [realtime.logs])

  useEffect(() => {
    if (!active) return
    const node = logRef.current
    if (node) node.scrollTop = node.scrollHeight
  }, [active, logs.length])

  const badge = badgeForRun(shownRun)
  const progress = shownRun?.progress
  const currentType = typeof progress?.currentType === 'string' ? progress.currentType : null
  const currentStep = typeof progress?.currentStep === 'number' ? progress.currentStep : null
  const totalSteps = typeof progress?.totalSteps === 'number' ? progress.totalSteps : null
  const summaryMessage = isTerminalRunState(shownRun?.state ?? '') ? readSummaryMessage(shownRun) : null
  const errorMessage = shownRun?.state === 'failed' || shownRun?.state === 'interrupted'
    ? shownRun.error?.message ?? null
    : null

  return (
    <Card className="minigame-panel minigame-progress-panel gap-0 p-0!" role="region" aria-label="执行进度">
      <div className="minigame-panel-heading">
        <h2>执行进度</h2>
        {badge && (
          <div className="flex shrink-0 items-center">
            <Badge variant="ghost" className={`${progressBadgeTone(badge.tone)} pointer-events-none`}>
              {badge.label}
            </Badge>
          </div>
        )}
      </div>
      <div className="minigame-panel-body minigame-progress-body">
        {!shownRun && resolvingIdentity && (
          <Loading size="sm" text="正在确认执行状态…" />
        )}

        {!shownRun && !resolvingIdentity && hasSnapshot && (
          <EmptyState compact title="还没有开始执行" />
        )}

        {shownRun && (
          <>
            <div className="minigame-progress-headline">
              <p className="minigame-progress-status" role="status">{describeRunState(shownRun)}</p>
              {active && (
                <button
                  type="button"
                  className="minigame-stop-inline min-h-11"
                  disabled={isStopping}
                  aria-busy={isStopping || undefined}
                  onClick={onStop}
                >
                  {isStopping ? '正在停止…' : '停止当前执行'}
                </button>
              )}
            </div>
            {taskName && active && (
              <p className="minigame-progress-note">任务：{taskName}</p>
            )}
            {currentType && (
              <div className="minigame-progress-meta">
                <Badge variant="secondary">
                  {STEP_TYPE_LABELS[currentType] ?? currentType}
                </Badge>
                {currentStep !== null && totalSteps !== null && (
                  <span>步骤 {Math.min(currentStep, totalSteps)} / {totalSteps}</span>
                )}
              </div>
            )}
            {readProgressMessage(shownRun) && (
              <p className="minigame-progress-note">{readProgressMessage(shownRun)}</p>
            )}
            {summaryMessage && <p className="minigame-progress-note">{summaryMessage}</p>}
            {errorMessage && (
              <InlineAlert tone="error" title="执行错误">{errorMessage}</InlineAlert>
            )}
          </>
        )}

        {shownRun && (
          <div className="minigame-log-block">
            <div className="minigame-log-heading">
              <h3>实时日志</h3>
              {realtime.error && <span className="minigame-log-error">{realtime.error}</span>}
            </div>
            <div
              ref={logRef}
              className="minigame-log-list"
              role="log"
              aria-label="实时日志"
              aria-live={active ? 'polite' : 'off'}
            >
              {logs.length === 0 ? (
                <p className="minigame-log-empty">
                  {active ? '等待实时日志…' : '本次执行没有可用的实时日志'}
                </p>
              ) : logs.map((log, index) => (
                <div key={log.seq > 0 ? `${log.runId ?? ''}:${log.seq}` : `${log.ts}-${index}`} className="minigame-log-row">
                  <time>{formatLogTime(log.ts)}</time>
                  <Badge variant="ghost" className={`minigame-log-level ${LEVEL_CLASS[log.level]}`}>
                    {LEVEL_LABEL[log.level]}
                  </Badge>
                  <span className="minigame-log-message">{log.summary}</span>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </Card>
  )
}

