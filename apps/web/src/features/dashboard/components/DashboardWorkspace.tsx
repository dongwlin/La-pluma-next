import { useCallback } from 'react'
import { useNavigate } from 'react-router'
import { statisticsTabRoute } from '@/features/statistics'
import { appTabRoute } from '@/shared/navigation'
import DashboardConnectionNotice from './DashboardConnectionNotice'
import DashboardFlowSection from './DashboardFlowSection'
import DashboardSummarySection from './DashboardSummarySection'

interface DashboardWorkspaceProps {
  refreshDashboard: () => Promise<void>
}

export default function DashboardWorkspace({ refreshDashboard }: DashboardWorkspaceProps) {
  const navigate = useNavigate()

  const openAutomation = useCallback(() => navigate(appTabRoute('automation')), [navigate])
  const openTraining = useCallback(() => navigate(appTabRoute('training')), [navigate])
  const openStatistics = useCallback(() => navigate(statisticsTabRoute('drops')), [navigate])

  return (
    <>
      <DashboardConnectionNotice refreshDashboard={refreshDashboard} />
      <DashboardFlowSection refreshDashboard={refreshDashboard} onOpenAutomation={openAutomation} />
      <DashboardSummarySection onOpenTraining={openTraining} onOpenStatistics={openStatistics} />
    </>
  )
}
