import type { AgentRun } from '@/features/task-execution'
import { useCurrentExecutionProfileId, useExecutionProfiles } from '@/features/execution-profiles'
import { buildDashboardConcurrentRuns } from '../model/concurrentRuns'

interface DashboardConcurrentRunsProps {
  runs: readonly AgentRun[]
}

export default function DashboardConcurrentRuns({ runs }: DashboardConcurrentRunsProps) {
  const { profiles } = useExecutionProfiles()
  const currentProfileId = useCurrentExecutionProfileId()
  const entries = buildDashboardConcurrentRuns(runs, profiles, currentProfileId)
  if (entries.length === 0) return null

  return (
    <div className="flex flex-wrap gap-1.5" data-dashboard-concurrent-runs>
      {entries.map(entry => (
        <span
          key={entry.runId}
          className={entry.isCurrentProfile
            ? 'brand-chip rounded-lg px-2.5 py-1 text-xs font-medium'
            : 'rounded-lg px-2.5 py-1 surface-soft text-muted-foreground text-xs'}
        >
          {entry.profileLabel} · {entry.stateLabel}
          {entry.detail ? ` · ${entry.detail}` : ''}
        </span>
      ))}
    </div>
  )
}
