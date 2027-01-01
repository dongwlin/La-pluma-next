import { Settings2 } from 'lucide-react'
import {
  useExecutionProfileDialogs,
  type ExecutionProfile,
} from '@/features/execution-profiles'
import { EmptyState } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import { useDashboardSettingsNavigation } from '../hooks/useDashboardSettingsNavigation'
import DashboardReadinessChecklist from './DashboardReadinessChecklist'

const EMPTY_PROFILES: readonly ExecutionProfile[] = []

export default function DashboardNoProfileState() {
  const openSettingsSection = useDashboardSettingsNavigation()
  const { dialogs, openCreate } = useExecutionProfileDialogs({
    profiles: EMPTY_PROFILES,
    activeProfile: null,
  })

  return (
    <>
      <DashboardReadinessChecklist onOpenSettingsSection={openSettingsSection} />
      <Card className="gap-0 p-0!" data-dashboard-empty-state>
        <EmptyState
          icon={<Settings2 size={24} strokeWidth={1.7} aria-hidden="true" />}
          title="未创建执行配置"
          description="创建执行配置并完善设备连接后，即可在总览查看任务流程、画面预览与今日统计。"
          action={(
            <Button type="button" className="min-h-11 sm:min-h-0" onClick={openCreate}>
              新建执行配置
            </Button>
          )}
        />
      </Card>
      {dialogs}
    </>
  )
}
