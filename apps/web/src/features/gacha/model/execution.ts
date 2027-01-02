import type { NoticeType } from '@/shared/notifications'
import type { AgentRun } from '@/features/task-execution'

export function describeGachaTerminalRun(run: AgentRun, label: string | undefined): { message: string; type: NoticeType } {
  if (run.state === 'succeeded') return { message: label ? `${label} 执行成功` : '抽卡任务执行成功', type: 'success' }
  if (run.state === 'stopped') return { message: '抽卡任务已终止', type: 'warning' }
  if (run.state === 'failed') return { message: `执行失败: ${run.error?.message || '任务未能完成'}`, type: 'error' }
  return { message: `任务已中断: ${run.error?.message || '服务重启后无法确认执行结果'}`, type: 'warning' }
}

export function projectGachaStopState({
  run, hasActiveRun, pendingStop, stopAcknowledged,
}: {
  run: AgentRun | null
  hasActiveRun: boolean
  pendingStop: boolean
  stopAcknowledged: boolean
}): { isStopping: boolean } {
  return { isStopping: hasActiveRun && (run?.state === 'stopping' || pendingStop || stopAcknowledged) }
}
