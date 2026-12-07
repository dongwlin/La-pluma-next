import type { AgentRun, RunChainProfileProgress } from '@/features/task-execution'
import type { ExecutionProfile } from '@/features/execution-profiles'

export interface DashboardConcurrentRun {
  readonly runId: string
  readonly profileLabel: string
  readonly stateLabel: string
  readonly detail: string | null
  readonly isCurrentProfile: boolean
}

const readChainProfileNames = (run: AgentRun): string[] => {
  const profiles = run.progress?.profiles
  if (!Array.isArray(profiles)) return []
  return (profiles as RunChainProfileProgress[])
    .filter(profile => typeof profile?.profileName === 'string' && profile.profileName.trim())
    .map(profile => profile.profileName.trim())
}

const readStateLabel = (run: AgentRun): string => {
  if (run.state === 'waiting') return '等待继续'
  if (run.state === 'stopping') return '正在停止'
  if (run.state === 'accepted') return '等待执行'
  return '执行中'
}

const readDetail = (run: AgentRun): string | null => {
  const message = run.progress?.message
  if (typeof message === 'string' && message.trim()) return message.trim()
  const task = run.progress?.currentTask
  return typeof task === 'string' && task.trim() ? task.trim() : null
}

export function buildDashboardConcurrentRuns(
  runs: readonly AgentRun[],
  profiles: readonly ExecutionProfile[],
  currentProfileId: string | null,
): DashboardConcurrentRun[] {
  return runs.map(run => {
    const profile = run.profileId
      ? profiles.find(candidate => candidate.id === run.profileId) ?? null
      : null
    const chainNames = readChainProfileNames(run)
    const profileLabel = profile?.name
      ?? (chainNames.length ? chainNames.join(' → ') : '未绑定配置')
    return {
      runId: run.runId,
      profileLabel,
      stateLabel: readStateLabel(run),
      detail: readDetail(run),
      isCurrentProfile: Boolean(run.profileId && run.profileId === currentProfileId),
    }
  })
}
