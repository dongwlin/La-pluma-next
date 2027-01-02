import type { NoticeType } from '@/shared/notifications'
import type { AgentRun } from '@/features/task-execution'
import type { MiniGameEntry } from '../types'

interface RawStepDefinition {
  readonly type: string
  readonly params?: unknown
}

const isRecord = (value: unknown): value is Record<string, unknown> => (
  Boolean(value) && typeof value === 'object' && !Array.isArray(value)
)

function readRawSteps(run: AgentRun | null): RawStepDefinition[] {
  if (!run || !isRecord(run.rawPlan)) return []
  const steps = run.rawPlan.steps
  if (!Array.isArray(steps)) return []
  return steps.flatMap(item => {
    if (!isRecord(item) || typeof item.type !== 'string') return []
    return [{ type: item.type, params: item.params }]
  })
}

function readTaskNames(params: unknown): string[] {
  if (!isRecord(params)) return []
  const raw = params.task_names ?? params.taskNames
  if (!Array.isArray(raw)) return []
  return raw.flatMap(item => typeof item === 'string' && item.trim() ? [item.trim()] : [])
}

function resolveMiniGameEntryId(taskName: string, entries: readonly MiniGameEntry[]): string | null {
  if (!taskName) return null
  if (taskName.startsWith('MiniGame@SecretFront')) return 'MiniGame@SecretFront'
  if (taskName === 'YellowTicket@Store@Begin' || taskName === 'YellowTicketModuleDataBlock@Store@Begin') {
    return 'YellowTicket@Store@Begin'
  }
  return entries.find(entry => entry.value === taskName)?.id ?? null
}

export function readMiniGameEntryIdFromRun(run: AgentRun | null, entries: readonly MiniGameEntry[]): string | null {
  const steps = readRawSteps(run)
  const step = steps.find(item => item.type === 'Reclamation')
    ?? steps.find(item => item.type === 'StrongholdProtocol')
    ?? steps.find(item => item.type === 'MiniGame')
  if (!step) return null
  if (step.type === 'Reclamation') return 'Reclamation'
  if (step.type === 'StrongholdProtocol') return 'StrongholdProtocol@Farm@Begin'
  for (const taskName of readTaskNames(step.params)) {
    const entryId = resolveMiniGameEntryId(taskName, entries)
    if (entryId) return entryId
  }
  return null
}

export function isMiniGameRun(run: AgentRun | null): boolean {
  if (!run) return false
  const type = run.progress?.currentType ?? readRawSteps(run)[0]?.type ?? null
  return type === 'MiniGame' || type === 'StrongholdProtocol' || type === 'Reclamation'
}

export function describeMiniGameTerminalRun(run: AgentRun, label: string | undefined): { message: string; type: NoticeType } {
  if (run.state === 'succeeded') return { message: label ? `${label} 执行成功` : '牛杂任务执行成功', type: 'success' }
  if (run.state === 'stopped') return { message: '牛杂任务已终止', type: 'warning' }
  if (run.state === 'failed') return { message: `执行失败: ${run.error?.message || '任务未能完成'}`, type: 'error' }
  return { message: `任务已中断: ${run.error?.message || '服务重启后无法确认执行结果'}`, type: 'warning' }
}

export function projectMiniGameStopState({
  run, hasActiveRun, pendingStop, stopAcknowledged,
}: {
  run: AgentRun | null
  hasActiveRun: boolean
  pendingStop: boolean
  stopAcknowledged: boolean
}): { isStopping: boolean } {
  return { isStopping: hasActiveRun && (run?.state === 'stopping' || pendingStop || stopAcknowledged) }
}
