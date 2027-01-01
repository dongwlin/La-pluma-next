import { useCallback } from 'react'
import { useNavigate } from 'react-router'
import { statisticsTabRoute } from '@/features/statistics'
import { settingsSectionNavigationState, type SettingsSectionId } from '@/features/settings'
import { appTabRoute } from '@/shared/navigation'
import DashboardConnectionNotice from './DashboardConnectionNotice'
import DashboardFlowSection from './DashboardFlowSection'
import DashboardReadinessChecklist from './DashboardReadinessChecklist'
import DashboardSummarySection from './DashboardSummarySection'

interface DashboardWorkspaceProps {
  refreshDashboard: () => Promise<void>
}

export default function DashboardWorkspace({ refreshDashboard }: DashboardWorkspaceProps) {
  const navigate = useNavigate()

  const openAutomation = useCallback(() => navigate(appTabRoute('automation')), [navigate])
  const openTraining = useCallback(() => navigate(appTabRoute('training')), [navigate])
  const openStatistics = useCallback(() => navigate(statisticsTabRoute('drops')), [navigate])
  const openSettingsSection = useCallback((section: SettingsSectionId) => {
    navigate(appTabRoute('config'), { state: settingsSectionNavigationState(section) })
  }, [navigate])

  return (
    <>
      <DashboardConnectionNotice refreshDashboard={refreshDashboard} />
      <DashboardReadinessChecklist onOpenSettingsSection={openSettingsSection} />
      <DashboardFlowSection refreshDashboard={refreshDashboard} onOpenAutomation={openAutomation} />
      <DashboardSummarySection onOpenTraining={openTraining} onOpenStatistics={openStatistics} />
    </>
  )
}
