import { useCallback, useRef, useState } from 'react'
import { EXECUTION_NOTICE_ID, notify } from '@/shared/notifications'
import {
  getExecutionProfiles,
  readExecutionProfilesDocument,
  useCurrentExecutionProfileId,
} from '@/features/execution-profiles'
import { useDashboardExecution } from './useDashboardExecution'
import { useDashboardServiceStatus } from './useDashboardServiceStatus'

export interface DashboardFlowActionsOptions {
  refreshDashboard: () => Promise<void>
  onMissingFlow: () => void
}

export function useDashboardFlowActions({ refreshDashboard, onMissingFlow }: DashboardFlowActionsOptions) {
  const { serviceStatus, isAvailable } = useDashboardServiceStatus()
  const connectionChecking = serviceStatus === 'unknown' || serviceStatus === 'checking'
  const profileId = useCurrentExecutionProfileId()
  const {
    status,
    isBusy,
    ownedRun,
    activeRuns,
    observationError,
    startFlow,
  } = useDashboardExecution({ notify, profileId })

  const [quickStartLoading, setQuickStartLoading] = useState(false)
  // 点击可能在重渲染前重复触发：执行意图只允许一个在途，避免第二个提交或提前解锁。
  const quickStartInFlightRef = useRef(false)

  const unavailableMessage = serviceStatus === 'offline'
    ? '当前网络已断开，恢复连接后再试。'
    : '后端服务暂不可用，请重试连接。'

  const runTodayFlow = useCallback(async () => {
    if (quickStartInFlightRef.current) return
    if (!isAvailable) {
      notify(unavailableMessage, 'warning', { id: EXECUTION_NOTICE_ID })
      return
    }
    quickStartInFlightRef.current = true
    setQuickStartLoading(true)
    try {
      const profilesResult = await getExecutionProfiles()
      if (!profilesResult.success) {
        notify(profilesResult.errorInfo?.message || '执行配置暂时不可用', 'warning', { id: EXECUTION_NOTICE_ID })
        return
      }
      const document = readExecutionProfilesDocument(profilesResult.data)
      const runnablePlans = document?.plans.filter(entry => entry.profileIds.length > 0) ?? []
      const plan = runnablePlans.find(entry => entry.profileIds.includes(document?.activeProfileId ?? ''))
        ?? runnablePlans[0]
      if (!plan) {
        notify('还没有配置运行计划，先去日常页创建计划。', 'warning', { id: EXECUTION_NOTICE_ID })
        onMissingFlow()
        return
      }

      const outcome = await startFlow(plan.id)
      notify(
        outcome.ok ? `${outcome.message}：${plan.name}` : `${plan.name}：${outcome.message}`,
        outcome.type,
        { id: EXECUTION_NOTICE_ID },
      )
      if (outcome.ok) await refreshDashboard()
    } catch (error) {
      notify((error as Error)?.message || '计划启动失败', 'error', { id: EXECUTION_NOTICE_ID })
    } finally {
      quickStartInFlightRef.current = false
      setQuickStartLoading(false)
    }
  }, [isAvailable, onMissingFlow, refreshDashboard, startFlow, unavailableMessage])

  return {
    status,
    isBusy,
    ownedRun,
    activeRuns,
    observationError,
    isAvailable,
    connectionChecking,
    quickStartLoading,
    runTodayFlow,
  }
}
