import type { AgentRun, RunState } from '@/features/task-execution'
import { isActiveRunState, isTerminalRunState } from '@/features/task-execution'
import type {
  CopilotQueueEntryMode,
  CopilotQueueFailurePolicy,
  CopilotQueueRunMode,
} from '../api'
import type { CopilotRaid } from '../types'
import { foldCopilotItemStatuses, type TerminalNotice } from './copilotSetRun'
import { readCopilotRunMeta, type CopilotRunMeta } from './runMetadata'

export type CopilotQueueItemStatus = 'pending' | 'running' | 'success' | 'failed' | 'skipped' | 'stopped'

export interface CopilotQueueEntryState {
  status: CopilotQueueItemStatus
  error?: string
}

export interface CopilotQueueTaskResult {
  clientId: string
  itemIndex: number | null
  stage: string | null
  stageId: string | null
  apCost: number | null
  mode: CopilotQueueEntryMode | null
  status: CopilotQueueItemStatus
  error?: string
}

export interface CopilotQueueFailure {
  clientId: string | null
  stage: string | null
  mode?: CopilotQueueEntryMode
  error: string
}

export interface CopilotQueueNextEntry {
  clientId: string
  itemIndex: number | null
  stage: string | null
  mode: CopilotQueueEntryMode | null
}

export interface CopilotQueueRunProjection {
  runId: string
  state: RunState
  isActive: boolean
  isTerminal: boolean
  queueId: string | null
  name: string | null
  mode: CopilotQueueRunMode | null
  failurePolicy: CopilotQueueFailurePolicy | null
  phase: string | null
  isWaiting: boolean
  waitingForNext: boolean
  currentClientId: string | null
  currentItemIndex: number | null
  nextEntry: CopilotQueueNextEntry | null
  taskResults: CopilotQueueTaskResult[]
  statuses: ReadonlyMap<string, CopilotQueueEntryState>
  totalCount: number
  successCount: number
  failedCount: number
  skippedCount: number
  stoppedCount: number
  pendingCount: number
  failures: CopilotQueueFailure[]
  summaryErrors: CopilotQueueFailure[]
}

function asRecord(value: unknown): Record<string, unknown> | null {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, unknown>
    : null
}

function asNumber(value: unknown): number | null {
  return typeof value === 'number' && Number.isFinite(value) ? value : null
}

function asCount(value: unknown): number | null {
  const numeric = asNumber(value)
  return numeric === null ? null : Math.max(0, Math.trunc(numeric))
}

function asText(value: unknown): string | null {
  return typeof value === 'string' && value.trim() ? value : null
}

function normalizeStatus(value: unknown): CopilotQueueItemStatus {
  return value === 'running'
    || value === 'success'
    || value === 'failed'
    || value === 'skipped'
    || value === 'stopped'
    ? value
    : 'pending'
}

function normalizeEntryMode(value: unknown): CopilotQueueEntryMode | null {
  return value === 'normal' || value === 'raid' ? value : null
}

function normalizeRunMode(value: unknown): CopilotQueueRunMode | null {
  if (value === 'manual') return 'manual'
  if (value === 'continuous' || value === 'app' || value === 'cli') return 'continuous'
  return null
}

function normalizeFailurePolicy(value: unknown): CopilotQueueFailurePolicy | null {
  return value === 'stop' || value === 'continue' ? value : null
}

function readTaskResult(value: unknown): CopilotQueueTaskResult | null {
  const entry = asRecord(value)
  if (!entry) return null
  const clientId = asText(entry.clientId)
  if (!clientId) return null
  return {
    clientId,
    itemIndex: asNumber(entry.itemIndex),
    stage: asText(entry.displayStage) ?? asText(entry.stage),
    stageId: asText(entry.stageId),
    apCost: asNumber(entry.apCost),
    mode: normalizeEntryMode(entry.mode),
    status: normalizeStatus(entry.status),
    ...(asText(entry.error) ? { error: asText(entry.error) as string } : {}),
  }
}

function readTaskResults(value: unknown): CopilotQueueTaskResult[] | null {
  if (!Array.isArray(value)) return null
  const results: CopilotQueueTaskResult[] = []
  for (const raw of value) {
    const entry = readTaskResult(raw)
    if (entry) results.push(entry)
  }
  return results
}

function readFailures(value: unknown): CopilotQueueFailure[] {
  if (!Array.isArray(value)) return []
  const failures: CopilotQueueFailure[] = []
  for (const raw of value) {
    const entry = asRecord(raw)
    if (!entry) continue
    const mode = normalizeEntryMode(entry.mode)
    failures.push({
      clientId: asText(entry.clientId),
      stage: asText(entry.stage),
      ...(mode ? { mode } : {}),
      error: asText(entry.error) ?? '未知错误',
    })
  }
  return failures
}

function readNextEntry(value: unknown): CopilotQueueNextEntry | null {
  const entry = asRecord(value)
  if (!entry) return null
  const clientId = asText(entry.clientId)
  if (!clientId) return null
  return {
    clientId,
    itemIndex: asNumber(entry.itemIndex),
    stage: asText(entry.stage),
    mode: normalizeEntryMode(entry.mode),
  }
}

function traceCounts(results: readonly CopilotQueueTaskResult[], status: CopilotQueueItemStatus): number {
  return results.filter(entry => entry.status === status).length
}

function readCount(
  primary: Record<string, unknown> | null,
  fallback: Record<string, unknown> | null,
  key: string,
  results: readonly CopilotQueueTaskResult[],
  status: CopilotQueueItemStatus,
): number {
  return asCount(primary?.[key])
    ?? asCount(fallback?.[key])
    ?? traceCounts(results, status)
}


function mapNewQueueStatus(status: unknown): CopilotQueueItemStatus {
  switch (status) {
    case 'observed':
    case 'unverified':
      return 'success'
    case 'loaded':
      return 'running'
    case 'failed':
      return 'failed'
    case 'stopped':
      return 'stopped'
    case 'not_started':
      return 'pending'
    default:
      return 'pending'
  }
}

function readNewQueueProjection(run: AgentRun, meta: CopilotRunMeta & { kind: 'queue' }): CopilotQueueRunProjection {
  const progress = asRecord(run.progress)
  const result = asRecord(run.result)
  const summary = asRecord(result?.summary)
  const copilot = asRecord(progress?.copilot)
  const items = Array.isArray(copilot?.items)
    ? copilot!.items.filter((item): item is Record<string, unknown> => asRecord(item) !== null)
    : []
  const stepResults = Array.isArray(progress?.taskResults) ? progress!.taskResults : []
  const metaEntries = Array.isArray(meta.entries) ? meta.entries : []
  const taskResults: CopilotQueueTaskResult[] = metaEntries.flatMap((metaEntry, position) => {
    const clientId = metaEntry.clientId ?? metaEntry.key ?? null
    if (!clientId) return []
    const item = items.find(entry => (asNumber(entry.stepIndex) ?? position) === position) ?? null
    const stepResult = asRecord(stepResults[position]) ?? null
    const status = item
      ? mapNewQueueStatus(item.status)
      : mapStepTaskStatusForQueue(stepResult?.status)
    return [{
      clientId,
      itemIndex: metaEntry.itemIndex ?? position,
      stage: asText(item?.stage) ?? metaEntry.stage ?? null,
      stageId: null,
      apCost: null,
      mode: normalizeEntryMode(metaEntry.mode),
      status,
      ...(asText(item?.error) ? { error: asText(item?.error) as string } : {}),
    }]
  })
  const statuses = new Map<string, CopilotQueueEntryState>()
  const failures: CopilotQueueFailure[] = []
  for (const entry of taskResults) {
    const existing = statuses.get(entry.clientId)
    const error = entry.error
    if (entry.status === 'failed') failures.push({ clientId: entry.clientId, stage: entry.stage, error: error ?? '未知错误' })
    if (!existing) {
      statuses.set(entry.clientId, { status: entry.status, ...(error ? { error } : {}) })
    } else {
      const folded = foldCopilotItemStatuses([existing.status, entry.status])
      statuses.set(entry.clientId, {
        status: folded,
        ...(error || existing.error ? { error: [existing.error, error].filter(Boolean).join('\n') } : {}),
      })
    }
  }
  const currentRaw = copilot && asNumber(copilot.currentItem)
  const currentRawRecord = currentRaw !== null && items[currentRaw] ? items[currentRaw] : null
  const currentStep = currentRawRecord ? asNumber(currentRawRecord.stepIndex) : null
  const runningResult = taskResults.find(entry => entry.status === 'running') ?? null
  const currentResult = currentStep !== null
    ? taskResults.find((_, position) => position === currentStep) ?? null
    : runningResult
  const isWaiting = run.state === 'waiting'
  const nextResult = isWaiting ? taskResults.find(entry => entry.status === 'pending') ?? null : null
  const count = (status: CopilotQueueItemStatus) => taskResults.filter(entry => entry.status === status).length
  return {
    runId: run.runId,
    state: run.state,
    isActive: isActiveRunState(run.state),
    isTerminal: isTerminalRunState(run.state),
    queueId: meta.queueId ?? null,
    name: meta.name ?? null,
    mode: normalizeRunMode(meta.mode),
    failurePolicy: normalizeFailurePolicy(meta.failurePolicy),
    phase: isWaiting ? 'waiting_for_next' : 'running',
    isWaiting,
    waitingForNext: isWaiting || nextResult !== null,
    currentClientId: currentResult?.clientId ?? runningResult?.clientId ?? null,
    currentItemIndex: currentResult?.itemIndex ?? runningResult?.itemIndex ?? null,
    nextEntry: nextResult
      ? {
          clientId: nextResult.clientId,
          itemIndex: nextResult.itemIndex,
          stage: nextResult.stage,
          mode: nextResult.mode,
        }
      : null,
    taskResults,
    statuses,
    totalCount: taskResults.length,
    successCount: count('success'),
    failedCount: count('failed'),
    skippedCount: count('skipped'),
    stoppedCount: count('stopped'),
    pendingCount: count('pending'),
    failures,
    summaryErrors: readFailures(summary?.errors),
  }
}

function mapStepTaskStatusForQueue(status: unknown): CopilotQueueItemStatus {
  switch (status) {
    case 'success': return 'success'
    case 'failed': return 'failed'
    case 'skipped': return 'skipped'
    case 'stopped': return 'stopped'
    case 'running': return 'running'
    default: return 'pending'
  }
}

export function readCopilotQueueRunProjection(run: AgentRun | null): CopilotQueueRunProjection | null {
  if (!run) return null
  const meta = readCopilotRunMeta(run.runId)
  if (meta && meta.kind === 'queue') return readNewQueueProjection(run, meta as CopilotRunMeta & { kind: 'queue' })
  if (run.operationId !== 'run_copilot_queue') return null

  const progress = asRecord(run.progress)
  const result = asRecord(run.result)
  const summary = asRecord(result?.summary)
  const isTerminal = isTerminalRunState(run.state)
  const primary = isTerminal ? summary : progress
  const fallback = isTerminal ? progress : summary
  const taskResults = (isTerminal
    ? readTaskResults(summary?.taskResults) ?? readTaskResults(progress?.taskResults)
    : readTaskResults(progress?.taskResults) ?? readTaskResults(summary?.taskResults)) ?? []

  const summaryErrors = readFailures(summary?.errors)
  const resultsByClientId = new Map<string, CopilotQueueTaskResult[]>()
  for (const entry of taskResults) {
    const results = resultsByClientId.get(entry.clientId)
    if (results) results.push(entry)
    else resultsByClientId.set(entry.clientId, [entry])
  }
  const statuses = new Map<string, CopilotQueueEntryState>()
  const failures: CopilotQueueFailure[] = []
  for (const [clientId, results] of resultsByClientId) {
    const errors: string[] = []
    for (const entry of results) {
      let error = entry.error
      if (entry.status === 'failed') {
        error ??= summaryErrors.find(failure => failure.clientId === clientId
          && (failure.mode === entry.mode || (!failure.mode && results.length === 1)))?.error
        failures.push({ clientId, stage: entry.stage, error: error ?? '未知错误' })
      }
      if (error) {
        const modeLabel = entry.mode === 'raid' ? '突袭' : '普通'
        errors.push(results.length > 1 && entry.mode ? `${modeLabel}：${error}` : error)
      }
    }
    statuses.set(clientId, {
      status: foldCopilotItemStatuses(results.map(entry => entry.status)),
      ...(errors.length ? { error: errors.join('\n') } : {}),
    })
  }

  const runningEntry = taskResults.find(entry => entry.status === 'running') ?? null
  const currentClientId = asText(progress?.currentClientId) ?? runningEntry?.clientId ?? null
  const currentEntry = currentClientId
    ? taskResults.find(entry => entry.clientId === currentClientId) ?? null
    : null
  const nextEntry = readNextEntry(progress?.nextEntry)
  const isWaiting = run.state === 'waiting'
  return {
    runId: run.runId,
    state: run.state,
    isActive: isActiveRunState(run.state),
    isTerminal,
    queueId: asText(progress?.queueId) ?? asText(summary?.queueId),
    name: asText(progress?.name) ?? asText(summary?.name),
    mode: normalizeRunMode(primary?.mode) ?? normalizeRunMode(fallback?.mode),
    failurePolicy: normalizeFailurePolicy(primary?.failurePolicy)
      ?? normalizeFailurePolicy(fallback?.failurePolicy),
    phase: asText(progress?.phase),
    isWaiting,
    waitingForNext: isWaiting || nextEntry !== null,
    currentClientId,
    currentItemIndex: currentEntry?.itemIndex ?? runningEntry?.itemIndex ?? null,
    nextEntry,
    taskResults,
    statuses,
    totalCount: asCount(primary?.totalEntries)
      ?? asCount(primary?.totalSteps)
      ?? asCount(fallback?.totalEntries)
      ?? asCount(fallback?.totalSteps)
      ?? taskResults.length,
    successCount: readCount(primary, fallback, 'successCount', taskResults, 'success'),
    failedCount: readCount(primary, fallback, 'failedCount', taskResults, 'failed'),
    skippedCount: readCount(primary, fallback, 'skippedCount', taskResults, 'skipped'),
    stoppedCount: readCount(primary, fallback, 'stoppedCount', taskResults, 'stopped'),
    pendingCount: readCount(primary, fallback, 'pendingCount', taskResults, 'pending'),
    failures,
    summaryErrors,
  }
}

export function getCopilotQueueRetryModes(
  projection: CopilotQueueRunProjection | null,
): ReadonlyMap<string, CopilotRaid | null> {
  const modes = new Map<string, CopilotRaid | null>()
  if (!projection?.isTerminal) return modes
  for (const entry of projection.taskResults) {
    if (entry.status !== 'failed') continue
    const previous = modes.get(entry.clientId)
    const mode = previous && entry.mode && previous !== entry.mode ? 'both' : previous ?? entry.mode
    modes.set(entry.clientId, mode)
  }
  return modes
}

export function describeCopilotQueueRunTerminal(
  run: AgentRun,
  projection: CopilotQueueRunProjection,
): TerminalNotice {
  const total = Math.max(projection.totalCount, projection.successCount + projection.failedCount)
  const progress = `${projection.successCount}/${total} 成功`
  const failed = projection.failedCount ? `，${projection.failedCount} 项失败` : ''
  const skipped = projection.skippedCount ? `，跳过 ${projection.skippedCount} 项` : ''

  if (run.state === 'succeeded') {
    if (projection.failedCount > 0) {
      return { message: `作业队列执行完成：${progress}${failed}${skipped}`, type: 'warning' }
    }
    return { message: `作业队列执行完成 (${progress})${skipped}`, type: 'success' }
  }
  if (run.state === 'stopped') {
    return {
      message: projection.successCount || projection.failedCount
        ? `作业队列已终止：${progress}${failed}${skipped}`
        : '作业队列已终止',
      type: 'warning',
    }
  }
  if (run.state === 'failed') {
    return { message: `作业队列执行失败: ${run.error?.message || '任务未能完成'}`, type: 'error' }
  }
  return {
    message: `作业队列已中断: ${run.error?.message || '服务重启后无法确认执行结果'}`,
    type: 'warning',
  }
}
