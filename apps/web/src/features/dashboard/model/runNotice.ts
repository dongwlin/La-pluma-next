import {
  isTerminalRunState,
  readRunChainResultMessage,
  readRunChainSummary,
  type AgentRun,
} from '@/features/task-execution'
import type { NoticeType } from '@/shared/notifications'

export interface DashboardRunNotice {
  message: string
  type: NoticeType
}

function readResultMessage(run: AgentRun): string | null {
  if (!run.result || typeof run.result !== 'object' || Array.isArray(run.result)) return null
  const message = (run.result as Record<string, unknown>).message
  return typeof message === 'string' && message.trim() ? message.trim() : null
}

function describeChainTerminal(run: AgentRun): DashboardRunNotice {
  const chain = readRunChainSummary(run)
  const planName = chain?.planName ?? '运行计划'
  const detail = readRunChainResultMessage(run)
  const prefix = `计划「${planName}」`

  if (run.state === 'succeeded') {
    return {
      message: detail || `${prefix}执行完成：${chain?.succeededProfiles ?? 0}/${chain?.totalProfiles ?? 0} 个配置完成`,
      type: chain && chain.failedProfiles > 0 ? 'warning' : 'success',
    }
  }
  if (run.state === 'stopped') {
    return { message: detail ? `${prefix}${detail}` : `${prefix}已终止`, type: 'warning' }
  }
  if (run.state === 'failed') {
    return {
      message: `${prefix}执行失败：${detail || run.error?.message || '未能完成'}`,
      type: 'error',
    }
  }
  return {
    message: `${prefix}已中断：${run.error?.message || '服务重启后无法确认执行结果'}`,
    type: 'warning',
  }
}

/** 终态 run 的通知文案；活动或未知身份不产生完成提示。 */
export function describeDashboardRunTerminal(run: AgentRun | null): DashboardRunNotice | null {
  if (!run || !isTerminalRunState(run.state)) return null
  if (run.operationId === 'run_daily_chain') return describeChainTerminal(run)

  switch (run.state) {
    case 'succeeded':
      return { message: readResultMessage(run) || '今日流程执行完成', type: 'success' }
    case 'stopped':
      return { message: readResultMessage(run) || '今日流程已终止', type: 'warning' }
    case 'failed':
      return { message: `今日流程执行失败: ${run.error?.message || '未能完成'}`, type: 'error' }
    default:
      return {
        message: `任务已中断: ${run.error?.message || '服务重启后无法确认执行结果'}`,
        type: 'warning',
      }
  }
}
