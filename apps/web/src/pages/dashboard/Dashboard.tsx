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
  const { profiles, loadState, loadError, reload } = useExecutionProfiles()
  const hasLoaded = useDashboardStore(state => state.hasLoaded)
  const { refreshDashboard } = useDashboardSnapshotRefresh()

  if (loadState === 'loading') return <DashboardSkeleton />
  if (loadState === 'ready' && profiles.length > 0 && !hasLoaded) return <DashboardSkeleton />

  return (
    <PageShell pageKind="dashboard" className="dashboard-page">
      {loadState === 'failed' ? (
        <DashboardProfileLoadError loadError={loadError} onRetry={reload} />
      ) : profiles.length === 0 ? (
        <DashboardNoProfileState />
      ) : (
        <DashboardWorkspace refreshDashboard={refreshDashboard} />
      )}
    </PageShell>
  )
}
