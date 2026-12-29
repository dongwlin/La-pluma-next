import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { getErrorMessage, isRecord } from '@/shared/api'
import { BREAKPOINTS } from '@/shared/lib/breakpoints'
import { useReducedMotion } from 'framer-motion'
import { ConfigLoadCard } from '@/shared/components'
import { DeviceMonitorLayout } from '@/features/device-mirror'
import { dismissNotice, notify } from '@/shared/notifications'
import { useAutomationAvailability } from '@/features/runtime-status'
import { useUserConfig } from '@/features/user-config'
import {
  nextDefaultName,
  useExecutionPlanActions,
  useExecutionProfiles,
  type ExecutionPlanPatch,
} from '@/features/execution-profiles'
import { useResourceInvalidation, type ResourceInvalidation } from '@/features/resource-invalidation'
import { testConnection as testAdbConnection } from '@/features/settings'
import AutomationPlanCard from './AutomationPlanCard'
import AutomationTaskEditor from './AutomationTaskEditor'
import AutomationRunOutcomeCard from './AutomationRunOutcomeCard'
import AutomationTaskFlowPanel from './AutomationTaskFlowPanel'
import NotificationSettings from './NotificationSettings'
import { AVAILABLE_TASKS } from './automationTaskCatalog'
import { useAutomationExecution } from '../hooks/useAutomationExecution'
import { useListSorting } from '../hooks/useListSorting'
import {
  createAutomationConfigAdapter,
  createDefaultAutomationDraft,
  toPersistedTaskFlow,
  type AutomationTaskFlowItem,
} from '../model/automationConfig'
import {
  addTaskToFlow as appendTaskToFlow,
  findTaskFlowValidationFailure,
  normalizeTaskFlowName,
  removeTaskFlowItem,
  resolveTaskFlowName,
  toggleTaskFlowItemEnabled,
  updateTaskFlowParams,
} from '../model/taskFlowCommands'
import {
  selectFlowCurrentStep,
  selectFlowDisplaySummary,
  selectFlowTaskResults,
} from '../model/flowExecution'
import type {
  AutomationAvailableTask,
  ConnectionTestStatus,
  TaskFlowItem,
  TaskParamKey,
  TaskParamValue,
} from '../types'

/** 养成为任务流程或定时配置发布失效；页面据此强制重读同一协调器通道。 */
const AUTOMATION_RESOURCE_SCOPES = ['automation-config', 'automation-schedule'] as const
const AUTOMATION_CONFIG_NOTICE_ID = 'automation-config-save'
const AUTOMATION_CONNECTION_NOTICE_ID = 'automation-connection-test'
const AUTOMATION_DELETED_TASK_NOTICE_ID = 'automation-deleted-task'
const EMPTY_PLANS = [] as const

const isConnectionTestStatus = (value: unknown): value is ConnectionTestStatus => (
  isRecord(value) && typeof value.success === 'boolean' && typeof value.message === 'string'
)

export default function AutomationWorkspace() {
  const shouldReduceMotion = useReducedMotion()
  const { isAvailable: automationAvailable, unavailableMessage } = useAutomationAvailability()
  const {
    document: profilesDocument,
    profiles,
    activeProfileId,
    loadState: profilesLoadState,
    loadError: profilesLoadError,
    reload: reloadProfiles,
  } = useExecutionProfiles()
  const planActions = useExecutionPlanActions()
  const [selectedPlanId, setSelectedPlanId] = useState<string | null>(null)
  const plans = profilesDocument?.plans ?? EMPTY_PLANS
  useEffect(() => {
    if (!selectedPlanId) return
    if (!plans.some(plan => plan.id === selectedPlanId)) setSelectedPlanId(null)
  }, [plans, selectedPlanId])
  const automationConfigAdapter = useMemo(
    () => createAutomationConfigAdapter(activeProfileId ?? ''),
    [activeProfileId],
  )
  const {
    isRunning,
    isStopping,
    isSubmitting,
    run,
    progress: executionProgress,
    chainProgress: executionChainProgress,
    summary: executionSummary,
    chainSummary: executionChainSummary,
    scheduleSummary: executionScheduleSummary,
    submitFlow,
    submitPlan,
    stop: stopTaskFlow,
  } = useAutomationExecution({ notify, profileId: activeProfileId })

  const showSuccess = (msg: string) => {
    notify(msg, 'success')
  }
  const showError = (msg: string) => {
    notify(msg, 'error')
  }

  const {
    draft: configDraft,
    syncState: configSyncState,
    error: configSyncError,
    loadState: configLoadState,
    loadError: configLoadError,
    update: updateConfig,
    channel: configChannel,
    retry: retryConfigSave,
    reload: reloadConfig,
  } = useUserConfig(automationConfigAdapter, { autoHydrate: Boolean(activeProfileId) })

  const chainProfileIndex = executionChainProgress?.currentProfileIndex ?? null
  const chainProfile = executionChainProgress && chainProfileIndex !== null
    ? profiles.find(profile => (
        profile.id === executionChainProgress.profiles[chainProfileIndex]?.profileId
      )) ?? null
    : null
  const activeProfile = profiles.find(profile => profile.id === activeProfileId) ?? null
  const executionProfileName = executionChainProgress
    ? chainProfile?.name ?? null
    : isRunning
      ? activeProfile?.name ?? null
      : null
  const activeFlow: readonly AutomationTaskFlowItem[] | undefined = chainProfile
    ? chainProfile.taskFlow as readonly AutomationTaskFlowItem[]
    : configDraft?.taskFlow
  const taskFlow = useMemo<TaskFlowItem[]>(() => (
    (activeFlow ?? []).flatMap(rawItem => {
      if (!isRecord(rawItem) || typeof rawItem.id !== 'string') return []
      const item = rawItem as unknown as AutomationTaskFlowItem
      const commandId = item.commandId || item.id.split('-')[0]
      const originalTask = AVAILABLE_TASKS.find(task => task.id === item.commandId || task.id === commandId)
      return [{
        ...item,
        name: resolveTaskFlowName(item),
        paramFields: originalTask?.paramFields ?? [],
      }]
    })
  ), [activeFlow])
  const isRetryingConfigSave = configSyncState === 'saving'
  const isFlowEditingLocked = isSubmitting || isRunning

  const currentDraft = () => configChannel.getState().draft ?? createDefaultAutomationDraft()

  const handleRetryConfigSave = async () => {
    if (isRetryingConfigSave) return
    await retryConfigSave()
  }
  const retryConfigSaveRef = useRef(handleRetryConfigSave)
  retryConfigSaveRef.current = handleRetryConfigSave

  useEffect(() => {
    if (!configSyncError) {
      dismissNotice(AUTOMATION_CONFIG_NOTICE_ID)
      return
    }
    notify(configSyncError, 'error', {
      id: AUTOMATION_CONFIG_NOTICE_ID,
      action: {
        label: '重新同步',
        onClick: () => {
          void retryConfigSaveRef.current()
        },
      },
    })
  }, [configSyncError])

  const [selectedTaskId, setSelectedTaskId] = useState<string | null>(null)
  const [selectingTasks, setSelectingTasks] = useState(false)
  const [checkedTaskIds, setCheckedTaskIds] = useState<readonly string[]>([])
  const [connectionStatus, setConnectionStatus] = useState<Record<string, ConnectionTestStatus>>({})
  const [testingConnectionTaskId, setTestingConnectionTaskId] = useState<string | null>(null)
  const connectionTestInFlightRef = useRef(false)
  const connectionTestAbortRef = useRef<AbortController | null>(null)
  const connectionTestMountedRef = useRef(true)
  const editorColumnRef = useRef<HTMLDivElement>(null)
  const isFlowEditingLockedRef = useRef(isFlowEditingLocked)
  isFlowEditingLockedRef.current = isFlowEditingLocked

  // 拖拽期间只渲染本地预览，松手时才把最终顺序作为一次编辑写入协调器。
  const commitTaskFlowOrder = useCallback((nextFlow: TaskFlowItem[]) => {
    if (isFlowEditingLockedRef.current) return
    const current = configChannel.getState().draft ?? createDefaultAutomationDraft()
    updateConfig({ ...current, taskFlow: toPersistedTaskFlow(nextFlow) })
  }, [configChannel, updateConfig])
  const sorting = useListSorting({
    items: taskFlow,
    disabled: isFlowEditingLocked,
    onCommit: commitTaskFlowOrder,
    describeItem: task => resolveTaskFlowName(task),
  })
  const displayedTaskFlow = sorting.displayedItems

  const activeTaskId = selectedTaskId && displayedTaskFlow.some(task => task.id === selectedTaskId)
    ? selectedTaskId
    : displayedTaskFlow[0]?.id ?? null
  const displaySummary = selectFlowDisplaySummary({
    summary: executionSummary,
    scheduleSummary: executionScheduleSummary,
    isRunning,
    isSubmitting,
  })
  const taskResults = selectFlowTaskResults(displayedTaskFlow, {
    isRunning,
    isSubmitting,
    progress: executionProgress,
    displaySummary,
  })
  const currentStep = selectFlowCurrentStep(displayedTaskFlow, executionProgress, isRunning)
  const activeTaskIndex = displayedTaskFlow.findIndex(task => task.id === activeTaskId)
  const activeTask = activeTaskIndex >= 0 ? displayedTaskFlow[activeTaskIndex] ?? null : null

  const selectTaskForEditing = (taskId: string) => {
    setSelectedTaskId(taskId)
    if (!window.matchMedia?.(`(width < ${BREAKPOINTS.workbench}px)`).matches) return

    window.requestAnimationFrame(() => {
      editorColumnRef.current?.scrollIntoView({
        behavior: shouldReduceMotion ? 'auto' : 'smooth',
        block: 'start',
      })
    })
  }

  useEffect(() => {
    connectionTestMountedRef.current = true
    setTestingConnectionTaskId(null)
    return () => {
      connectionTestMountedRef.current = false
      const connectionController = connectionTestAbortRef.current
      connectionController?.abort()
      if (connectionTestAbortRef.current === connectionController) {
        connectionTestAbortRef.current = null
        connectionTestInFlightRef.current = false
      }
    }
  }, [])

  const addTaskToFlow = (task: AutomationAvailableTask) => {
    if (isFlowEditingLocked) return
    const current = currentDraft()
    const added = appendTaskToFlow(current.taskFlow, task)

    updateConfig({ ...current, taskFlow: added.flow })
    setSelectedTaskId(added.task.id)
  }

  const removeTaskFromFlow = (index: number) => {
    if (isFlowEditingLocked) return
    const current = currentDraft()
    const removedTask = current.taskFlow[index]
    if (!removedTask) return
    const newFlow = removeTaskFlowItem(current.taskFlow, index)
    if (removedTask.id === activeTaskId) {
      setSelectedTaskId(newFlow[Math.min(index, newFlow.length - 1)]?.id ?? null)
    }
    const removedDisplayTask = taskFlow[index]
    if (removedDisplayTask) {
      notify(`已删除“${resolveTaskFlowName(removedDisplayTask)}”`, 'info', { id: AUTOMATION_DELETED_TASK_NOTICE_ID })
    }
    updateConfig({ ...current, taskFlow: newFlow })
  }

  const removeTasksFromFlow = (indexes: readonly number[]) => {
    if (isFlowEditingLocked || indexes.length === 0) return
    const current = currentDraft()
    const removedIds = new Set(
      indexes.map(index => current.taskFlow[index]?.id).filter((id): id is string => Boolean(id)),
    )
    if (removedIds.size === 0) return
    const nextFlow = current.taskFlow.filter((_, index) => !indexes.includes(index))
    if (removedIds.has(activeTaskId ?? '')) {
      const firstRemovedIndex = Math.min(...indexes)
      setSelectedTaskId(nextFlow[Math.min(firstRemovedIndex, nextFlow.length - 1)]?.id ?? null)
    }
    notify(`已删除 ${removedIds.size} 个任务`, 'info', { id: AUTOMATION_DELETED_TASK_NOTICE_ID })
    updateConfig({ ...current, taskFlow: nextFlow })
  }

  const toggleTaskEnabled = (index: number) => {
    if (isFlowEditingLocked) return
    const current = currentDraft()
    if (!current.taskFlow[index]) return
    updateConfig({ ...current, taskFlow: toggleTaskFlowItemEnabled(current.taskFlow, index) })
  }

  const exitTaskSelection = useCallback(() => {
    setSelectingTasks(false)
    setCheckedTaskIds(current => (current.length === 0 ? current : []))
  }, [])

  useEffect(() => {
    if (isFlowEditingLocked) exitTaskSelection()
  }, [exitTaskSelection, isFlowEditingLocked])

  const startTaskSelection = (taskIndex: number) => {
    if (isFlowEditingLocked) return
    const task = taskFlow[taskIndex]
    setSelectingTasks(true)
    setCheckedTaskIds(task ? [task.id] : [])
  }

  // 多选态里再次长按只切换该行的勾选，不退出多选。
  const longPressTask = (taskId: string) => {
    if (isFlowEditingLocked) return
    if (selectingTasks) {
      toggleTaskChecked(taskId)
      return
    }
    setSelectingTasks(true)
    setCheckedTaskIds([taskId])
  }

  const toggleTaskChecked = (taskId: string) => {
    setCheckedTaskIds(current => (
      current.includes(taskId)
        ? current.filter(id => id !== taskId)
        : [...current, taskId]
    ))
  }

  const deleteCheckedTasks = () => {
    if (isFlowEditingLocked) return
    const current = currentDraft()
    const indexes = current.taskFlow
      .map((task, index) => (checkedTaskIds.includes(task.id) ? index : -1))
      .filter(index => index >= 0)
    if (indexes.length === 0) return
    removeTasksFromFlow(indexes)
    exitTaskSelection()
  }

  const updateTaskMeta = (
    index: number,
    patch: { name?: string; daysOfWeek?: number[]; dailyOnce?: boolean; required?: boolean },
  ) => {
    if (isFlowEditingLocked) return
    const current = currentDraft()
    if (!current.taskFlow[index]) return
    updateConfig({
      ...current,
      taskFlow: current.taskFlow.map((task, taskIndex) => {
        if (taskIndex !== index) return task
        const next = { ...task, ...patch }
        if ('name' in patch) next.name = normalizeTaskFlowName(task, patch.name)
        if ('daysOfWeek' in patch && patch.daysOfWeek === undefined) delete next.daysOfWeek
        if ('required' in patch && patch.required === undefined) delete next.required
        if ('dailyOnce' in patch && patch.dailyOnce !== true) delete next.dailyOnce
        return next
      }),
    })
  }

  const updateTaskParam = (index: number, key: TaskParamKey, value: TaskParamValue) => {
    if (isFlowEditingLocked) return
    const current = currentDraft()
    if (!current.taskFlow[index]) return

    updateConfig({
      ...current,
      taskFlow: updateTaskFlowParams(current.taskFlow, index, key, value),
    })
  }

  const testConnection = async (taskId: string) => {
    if (connectionTestInFlightRef.current) return

    const controller = new AbortController()
    const startedAt = Date.now()
    const waitForStableFeedback = async () => {
      const remaining = 450 - (Date.now() - startedAt)
      if (remaining > 0) await new Promise(resolve => setTimeout(resolve, remaining))
    }
    connectionTestInFlightRef.current = true
    connectionTestAbortRef.current = controller
    setTestingConnectionTaskId(taskId)
    setConnectionStatus(prev => {
      const next = { ...prev }
      delete next[taskId]
      return next
    })

    try {
      const result = await testAdbConnection(undefined, undefined, controller.signal)
      await waitForStableFeedback()
      if (controller.signal.aborted) return
      const payload = isConnectionTestStatus(result.data) ? result.data : undefined
      const success = Boolean(result.success && payload?.success)
      const message = payload?.message || getErrorMessage(result)
      setConnectionStatus(prev => ({
        ...prev,
        [taskId]: {
          success,
          message,
        },
      }))
      notify(message, success ? 'success' : 'error', { id: AUTOMATION_CONNECTION_NOTICE_ID })
    } catch (error: unknown) {
      if (error instanceof Error && error.name === 'AbortError') return
      await waitForStableFeedback()
      if (controller.signal.aborted) return
      const errorMessage = error instanceof Error ? error.message : '未知错误'
      setConnectionStatus(prev => ({
        ...prev,
        [taskId]: {
          success: false,
          message: errorMessage,
        }
      }))
      notify(errorMessage, 'error', { id: AUTOMATION_CONNECTION_NOTICE_ID })
    } finally {
      if (connectionTestAbortRef.current === controller) {
        connectionTestInFlightRef.current = false
        connectionTestAbortRef.current = null
        if (connectionTestMountedRef.current) setTestingConnectionTaskId(null)
      }
    }
  }

  const executeTaskFlow = async () => {
    if (!activeProfileId) {
      void showError('请先创建并选择执行配置')
      return
    }
    if (!automationAvailable) {
      void showError(unavailableMessage)
      return
    }

    const invalidTask = findTaskFlowValidationFailure(displayedTaskFlow)
    if (invalidTask) {
      setSelectedTaskId(invalidTask.taskId)
      void showError(invalidTask.message)
      return
    }

    await submitFlow(displayedTaskFlow)
  }

  const applyPlanChange = async (planId: string, patch: ExecutionPlanPatch) => {
    const result = await planActions.updatePlan(planId, patch)
    if (!result.ok) showError(result.message)
    else if (result.warning) notify(result.warning, 'warning')
  }

  const createPlan = async () => {
    const result = await planActions.createPlan({
      name: nextDefaultName('默认计划', plans.map(plan => plan.name)),
      profileIds: activeProfileId ? [activeProfileId] : [],
      failurePolicy: 'stop',
      schedule: { enabled: false, times: [], pausedTimes: [] },
      timezoneProfileId: activeProfileId ?? null,
    })
    if (!result.ok) {
      showError(result.message)
      return
    }
    setSelectedPlanId(result.planId)
    showSuccess('计划已创建')
  }

  const deletePlan = async (planId: string): Promise<boolean> => {
    const result = await planActions.deletePlan(planId)
    if (!result.ok) {
      showError(result.message)
      return false
    }
    if (selectedPlanId === planId) setSelectedPlanId(null)
    showSuccess('计划已删除')
    return true
  }

  const runPlan = async (planId: string) => {
    if (!automationAvailable) {
      showError(unavailableMessage)
      return
    }
    await submitPlan(planId)
  }

  // 养成计划或队列同步成功后，经资源失效端口通知本页。应用计划前 training 已
  // 通过同一配置协调协议排空本页的在途保存；这里再等到通道空闲后强制重读，
  // 以免外部写入早于本页仍在途的旧保存。仍有 pending 失败草稿时保留本地并提示。
  const handleAutomationInvalidation = async (invalidation: ResourceInvalidation) => {
    const state = configChannel.getState()
    if (state.pending) await configChannel.flush()
    const outcome = await reloadConfig({ force: true })
    const detail = isRecord(invalidation.detail) ? invalidation.detail : null
    const stageCount = typeof detail?.stageCount === 'number' && Number.isFinite(detail.stageCount)
      ? detail.stageCount
      : null
    if (outcome.reason === 'loaded') {
      notify(
        stageCount === null ? '智能养成计划已更新' : `智能养成计划已更新：${stageCount} 个关卡`,
        'success',
      )
    } else if (outcome.reason === 'local-draft' || outcome.reason === 'stale') {
      notify('检测到本设备有未同步的流程编辑，已保留本地草稿；养成计划更新未覆盖本地配置', 'warning')
    } else if (outcome.reason === 'failed') {
      notify('自动化配置刷新失败，请稍后重试', 'warning')
    }
  }

  // Effect 内订阅；Activity 隐藏时注销，恢复时由 hook 补发一次 activity-resume。
  useResourceInvalidation(AUTOMATION_RESOURCE_SCOPES, invalidation => {
    void handleAutomationInvalidation(invalidation)
  })

  useEffect(() => {
    const handleVisibilityChange = async () => {
      if (!document.hidden) {
        await reloadConfig()
      }
    }

    document.addEventListener('visibilitychange', handleVisibilityChange)

    return () => {
      document.removeEventListener('visibilitychange', handleVisibilityChange)
    }
  }, [reloadConfig])

  if (!activeProfileId) {
    return (
      <DeviceMonitorLayout variant="standard">
        <ConfigLoadCard
          failed={profilesLoadState === 'failed'}
          title="自动化配置"
          loadingMessage="正在读取执行配置…"
          failedMessage="执行配置暂时不可用"
          error={profilesLoadError ?? (profilesLoadState === 'ready' ? '尚未创建执行配置，请先在顶部新建配置' : null)}
          onRetry={reloadProfiles}
        />
      </DeviceMonitorLayout>
    )
  }

  if (configLoadState !== 'ready') {
    return (
      <DeviceMonitorLayout variant="standard">
        <ConfigLoadCard
          failed={configLoadState === 'failed'}
          title="自动化配置"
          loadingMessage="正在读取自动化配置…"
          failedMessage="自动化配置暂时不可用"
          error={configLoadError}
          onRetry={() => void reloadConfig({ force: true })}
        />
      </DeviceMonitorLayout>
    )
  }

  return (
    <DeviceMonitorLayout
        variant="workbench"
        sequence={(
          <div className="automation-sequence-column" data-monitor-area="sequence">
            <AutomationTaskFlowPanel
              tasks={displayedTaskFlow}
              activeTaskId={activeTaskId}
              execution={{
                isRunning,
                isStopping,
                isSubmitting,
                automationAvailable,
                unavailableMessage,
                taskResults,
                currentStep,
                onExecute: executeTaskFlow,
                onStop: stopTaskFlow,
              }}
              sorting={{
                draggedIndex: sorting.draggedIndex,
                announcement: sorting.announcement,
                disabled: isFlowEditingLocked,
                registerItem: sorting.registerItem,
                onPointerDown: sorting.handlePointerDown,
                onKeyDown: sorting.handleKeyDown,
              }}
              executionProfileName={executionProfileName}
              selecting={selectingTasks}
              checkedTaskIds={checkedTaskIds}
              onSelectTask={selectTaskForEditing}
              onAddTask={addTaskToFlow}
              onRemoveTask={removeTaskFromFlow}
              onToggleTask={toggleTaskEnabled}
              onLongPressTask={longPressTask}
              onStartSelection={startTaskSelection}
              onToggleTaskChecked={toggleTaskChecked}
              onExitSelection={exitTaskSelection}
              onDeleteChecked={deleteCheckedTasks}
            />
            <AutomationRunOutcomeCard
              summary={displaySummary}
              runId={run?.runId ?? null}
              chainSummary={executionChainSummary}
            />
          </div>
        )}
        editor={(
          <AutomationTaskEditor
            task={activeTask}
            taskIndex={activeTaskIndex}
            isEditingLocked={isFlowEditingLocked}
            connectionStatus={connectionStatus}
            testingConnectionTaskId={testingConnectionTaskId}
            containerRef={editorColumnRef}
            onUpdateTaskMeta={updateTaskMeta}
            onUpdateParam={updateTaskParam}
            onTestConnection={testConnection}
            onSuccess={showSuccess}
            onError={showError}
          />
        )}
        support={(
          <>
            <AutomationPlanCard
              plans={plans}
              profiles={profiles}
              selectedPlanId={selectedPlanId}
              locked={isFlowEditingLocked}
              saving={planActions.busy}
              chainProgress={executionChainProgress}
              onSelectPlan={setSelectedPlanId}
              onCreatePlan={createPlan}
              onDeletePlan={deletePlan}
              onChangePlan={applyPlanChange}
              onRunPlan={runPlan}
              onStopPlan={stopTaskFlow}
              isStoppingPlan={isStopping}
              onError={showError}
            />
            <NotificationSettings />
          </>
        )}
    />
  )
}
