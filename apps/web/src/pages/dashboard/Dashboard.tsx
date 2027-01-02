import { PageShell } from '@/shared/components'
import {
  DashboardNoProfileState,
  DashboardProfileLoadError,
  DashboardSkeleton,
  DashboardWorkspace,
  useDashboardSnapshotRefresh,
  useDashboardStore,
} from '@/features/dashboard'
import { useExecutionProfiles } from '@/features/execution-profiles'

export default function Dashboard() {
  const { profiles, loadState, loadError, retrying, reload } = useExecutionProfiles()
  const hasLoaded = useDashboardStore(state => state.hasLoaded)
  const { refreshDashboard } = useDashboardSnapshotRefresh()
  const hasProfiles = profiles.length > 0

  if (loadState === 'loading') return <DashboardSkeleton />
  if (hasProfiles && !hasLoaded) return <DashboardSkeleton />

  return (
    <PageShell pageKind="dashboard" className="dashboard-page">
      {!hasProfiles && loadState === 'failed' ? (
        <DashboardProfileLoadError loadError={loadError} retrying={retrying} onRetry={reload} />
      ) : !hasProfiles ? (
        <DashboardNoProfileState />
      ) : (
        <DashboardWorkspace refreshDashboard={refreshDashboard} />
      )}
    </PageShell>
  )
}
