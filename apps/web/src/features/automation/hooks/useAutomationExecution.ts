import { useCallback, useEffect, useRef, useState } from 'react'
import { getErrorMessage } from '@/shared/api'
import {
  EXECUTION_NOTICE_ID,
  type NoticeType,
  type Notify,
} from '@/shared/notifications'
import {
  executionController as defaultExecutionController,
  isActiveRunState,
  isTerminalRunState,
  isTrackedProfileMatch,
  readSubmittedRun,
  readSubmittedRunId,
  useExecutionSnapshot,
  type AgentRun,
  type ExecutionController,
} from '@/features/task-execution'
import { executeExecutionPlan, executeProfileTaskFlow, readExecutionPlanRejection } from '@/features/execution-profiles'
import type { TaskFlowItem, TaskFlowWireItem } from '../types'
import {
  describeAutomationRunTerminal,
  readAutomationChainProgress,
  readAutomationChainSummary,
  readAutomationExecutionSummary,
  readAutomationFlowProgress,
  readAutomationScheduleSummary,
  type AutomationChainProgress,
  type AutomationChainSummary,
  type AutomationExecutionSummary,
  type AutomationFlowProgress,
} from '../model/automationRun'
import {
  migrateLegacyFlowCheckpoint,
  type LegacyFlowCheckpointStorage,
} from '../model/flowCheckpoint'
import { resolveTaskFlowName } from '../model/taskFlowCommands'

export const AUTOMATION_EXECUTION_SCOPE = 'automation'

/**
 * 今日流程的服务端操作标识。本页任务流面板的运行按钮提交该操作；同一操作的活动
 * run 可被本页接管（进度、逐项状态与停止）。
 */
export const AUTOMATION_FLOW_OPERATION_ID = 'run_daily_flow'

export const AUTOMATION_CHAIN_OPERATION_ID = 'run_daily_chain'

/** 停止请求成功但 run 长期没有离开 running 时，解锁按钮允许重试。 */
export const AUTOMATION_STOP_CONFIRM_TIMEOUT_MS = 15_000

export interface AutomationExecution {
  /** 本页接管且仍处于活动状态的 run，或身份已持久化但快照尚未解析出来。 */
  isRunning: boolean
  /** 停止确认中：服务端已进入 stopping，或停止请求已成功等待终态。 */
  isStopping: boolean
  /** 启动请求在途；按钮保持禁用，重复点击不会产生第二个提交。 */
  isSubmitting: boolean
  run: AgentRun | null
  progress: AutomationFlowProgress | null
  /** 活动链的逐配置进度；计划执行时提供。 */
  chainProgress: AutomationChainProgress | null
  summary: AutomationExecutionSummary | null
  /** 链终态摘要；每个配置带自己的执行摘要。 */
  chainSummary: AutomationChainSummary | null
  /** 服务端流程投影的最近执行结果，仅用于空闲时展示，不代表本页身份。 */
  scheduleSummary: AutomationExecutionSummary | null
  submitFlow: (flow: TaskFlowItem[]) => Promise<boolean>
  submitPlan: (planId: string) => Promise<boolean>
  stop: () => Promise<void>
}

interface UseAutomationExecutionOptions {
  notify: Notify
  profileId?: string | null
  controller?: ExecutionController
  storage?: LegacyFlowCheckpointStorage | null
}

function cleanFlow(flow: TaskFlowItem[]): TaskFlowWireItem[] {
  return flow.map(task => ({
    id: task.id,
    name: resolveTaskFlowName(task),
    commandId: task.commandId,
    taskType: task.taskType,
    params: task.params,
    enabled: task.enabled,
    ...(task.required !== undefined ? { required: task.required } : {}),
    ...(task.daysOfWeek ? { daysOfWeek: task.daysOfWeek } : {}),
    ...(task.dailyOnce === true ? { dailyOnce: true } : {}),
  }))
}

function readErrorMessage(error: unknown): string {
  return error instanceof Error ? error.message : '未知错误'
}

function legacyCheckpointMessage(
  result: ReturnType<typeof migrateLegacyFlowCheckpoint>,
): { message: string; type: NoticeType } | null {
  if (result.status === 'adopted') {
    if (result.run && isTerminalRunState(result.run.state)) {
      const notice = describeAutomationRunTerminal(
        result.run,
        readAutomationExecutionSummary(result.run),
      )
      return { message: notice.message, type: notice.type }
    }
    return { message: '已恢复上次任务流程，继续观察运行进度', type: 'info' }
  }
  if (result.status === 'invalid') {
    if (result.reason === 'expired') {
      return { message: '上次任务流程断点已过期，未重新提交，请重新开始', type: 'warning' }
    }
    if (result.reason === 'unsupported') {
      return { message: '上次任务流程断点版本不受支持，已清理，请重新开始', type: 'warning' }
    }
    return { message: '上次任务流程断点无法识别，已清理，请重新开始', type: 'warning' }
  }
  if (result.status === 'conflict') {
    if (result.reason === 'unmanaged-flow') {
      return { message: '流程正被未纳管的调用方占用，已清理上次任务流程断点，未重新提交', type: 'warning' }
    }
    return { message: '检测到其他执行或本页已有运行身份，已清理上次任务流程断点', type: 'warning' }
  }
  if (result.status === 'unmatched') {
    return { message: '上次任务流程已结束或无法确认，断点已清理，未重新提交', type: 'warning' }
  }
  return null
}

export function useAutomationExecution({
  notify,
  profileId = null,
  controller = defaultExecutionController,
  storage,
}: UseAutomationExecutionOptions): AutomationExecution {
  const execution = useExecutionSnapshot(controller)
  // `run_daily_flow` 属于当前配置：切换配置后不再展示、锁定或停止上一配置的 run。
  // `run_daily_chain` 属于本页的计划卡，按 `plan.profileIds` 串行跨越多个配置，
  // 提交时的活动配置不是它的归属，因此只按 scope 与操作标识认领。
  const owned = execution.trackedScope === AUTOMATION_EXECUTION_SCOPE
    && (
      execution.trackedOperationId === AUTOMATION_CHAIN_OPERATION_ID
      || (
        execution.trackedOperationId === AUTOMATION_FLOW_OPERATION_ID
        && isTrackedProfileMatch(execution, profileId)
      )
    )
  const ownedRunId = owned ? execution.trackedRunId : null
  const trackedRun = owned ? execution.trackedRun : null
  const activeRun = trackedRun && isActiveRunState(trackedRun.state) ? trackedRun : null
  // 身份已持久化但快照还没返回：保守地按运行中处理，刷新后不能因此重复提交。
  const unresolved = owned && Boolean(ownedRunId) && execution.identity === 'tracked' && !trackedRun
  const isRunning = Boolean(activeRun) || unresolved
  const isSubmitting = execution.submission === 'pending'
  const progress = activeRun ? readAutomationFlowProgress(activeRun, execution.snapshot) : null
  const chainProgress = activeRun ? readAutomationChainProgress(activeRun) : null
  const summary = readAutomationExecutionSummary(trackedRun)
  const chainSummary = readAutomationChainSummary(trackedRun)
  const scheduleSummary = chainSummary ? null : readAutomationScheduleSummary(execution.snapshot, profileId)
  const adoptableChainRun = activeRun
    ? null
    : [
        execution.snapshot?.run ?? null,
        ...(execution.snapshot?.activeRuns ?? []),
      ].find(run => run?.operationId === AUTOMATION_CHAIN_OPERATION_ID && isActiveRunState(run.state)) ?? null

  const [stopRequestPending, setStopRequestPending] = useState(false)
  const [stopAcknowledged, setStopAcknowledged] = useState(false)
  const stopRequestRef = useRef(false)
  const lastOwnedRunIdRef = useRef<string | null>(null)
  const observedActiveRunRef = useRef<string | null>(null)
  const announcedRunRef = useRef<string | null>(null)
  const checkpointHandledRef = useRef(false)

  // 新 run 身份出现或解除时，停止确认状态属于上一个 run，不能沿用到新一次执行。
  useEffect(() => {
    if (lastOwnedRunIdRef.current === ownedRunId) return
    lastOwnedRunIdRef.current = ownedRunId
    setStopRequestPending(false)
    setStopAcknowledged(false)
    stopRequestRef.current = false
  }, [ownedRunId])

  // 计划执行端点可能在整条链结束后才响应；刷新页面也会丢失本机身份。
  // 只要快照里存在活动的 run_daily_chain，就接管观察与停止，不重新提交。
  useEffect(() => {
    if (!adoptableChainRun) return
    if (execution.trackedRunId === adoptableChainRun.runId) return
    controller.observeRun(
      adoptableChainRun.runId,
      AUTOMATION_CHAIN_OPERATION_ID,
      AUTOMATION_EXECUTION_SCOPE,
    )
  }, [adoptableChainRun, controller, execution.trackedRunId])

  const announceTerminal = useCallback((run: AgentRun) => {
    announcedRunRef.current = run.runId
    const notice = describeAutomationRunTerminal(run, readAutomationExecutionSummary(run))
    notify(notice.message, notice.type, { id: EXECUTION_NOTICE_ID })
  }, [notify])

  useEffect(() => {
    if (!ownedRunId) return
    if (activeRun) {
      observedActiveRunRef.current = activeRun.runId
      return
    }
    if (!trackedRun || !isTerminalRunState(trackedRun.state)) return
    // 只宣告本次页面实际观察过活动的 run；刷新后直接看到终态时不重复提示。
    if (observedActiveRunRef.current !== trackedRun.runId) return
    if (announcedRunRef.current === trackedRun.runId) return

    observedActiveRunRef.current = null
    announceTerminal(trackedRun)
  }, [activeRun, announceTerminal, ownedRunId, trackedRun])

  // 旧断点只处理一次：快照到手后才能判断它对应哪个 Run。
  useEffect(() => {
    if (checkpointHandledRef.current) return
    if (!execution.snapshot) return
    checkpointHandledRef.current = true

    const result = migrateLegacyFlowCheckpoint({
      storage: storage === undefined
        ? (typeof localStorage === 'undefined' ? null : localStorage)
        : storage,
      snapshot: execution.snapshot,
      trackedRunId: execution.trackedRunId,
    })

    if (result.status === 'adopted' && result.run) {
      controller.observeRun(
        result.run.runId,
        AUTOMATION_FLOW_OPERATION_ID,
        execution.trackedScope ?? AUTOMATION_EXECUTION_SCOPE,
      )
    }
    const notice = legacyCheckpointMessage(result)
    if (notice) {
      if (result.status === 'adopted' && result.run && isTerminalRunState(result.run.state)) {
        notify(notice.message, notice.type, { id: EXECUTION_NOTICE_ID })
      } else {
        notify(notice.message, notice.type)
      }
    }
  }, [controller, execution.snapshot, execution.trackedRunId, execution.trackedScope, notify, storage])

  useEffect(() => {
    if (!stopAcknowledged || !isRunning) return
    // 服务端已经进入 stopping 时继续等待终态；只有仍显示 running 或状态未知才解锁。
    if (trackedRun?.state === 'stopping') return

    const timer = window.setTimeout(() => {
      setStopAcknowledged(false)
      notify('终止失败: 终止请求已发送，但尚未确认任务停止', 'error', { id: EXECUTION_NOTICE_ID })
    }, AUTOMATION_STOP_CONFIRM_TIMEOUT_MS)

    return () => window.clearTimeout(timer)
  }, [isRunning, notify, stopAcknowledged, trackedRun?.state])

  const submitFlow = useCallback(async (flow: TaskFlowItem[]) => {
    if (isRunning || controller.getState().submission === 'pending') return false
    if (!profileId) {
      notify('请先创建并选择执行配置', 'error', { id: EXECUTION_NOTICE_ID })
      return false
    }

    try {
      const result = await controller.submitExecution(
        AUTOMATION_FLOW_OPERATION_ID,
        ({ idempotencyKey, signal }) => executeProfileTaskFlow(profileId, cleanFlow(flow), {
          idempotencyKey,
          signal,
        }),
        { scope: AUTOMATION_EXECUTION_SCOPE, profileId },
      )

      if (!result.success) {
        notify(`任务流程执行失败: ${getErrorMessage(result)}`, 'error', { id: EXECUTION_NOTICE_ID })
        return false
      }

      const runId = readSubmittedRunId(result.data)
      const submittedRun = runId ? readSubmittedRun(result.data, runId) : null
      if (runId) observedActiveRunRef.current = runId
      if (submittedRun && isTerminalRunState(submittedRun.state)) announceTerminal(submittedRun)
      if (!runId) {
        // 旧服务端不会返回身份：此时无法观察或停止，不能伪造运行状态。
        notify('服务端未返回运行身份，无法确认本次执行状态', 'warning', { id: EXECUTION_NOTICE_ID })
        return false
      }
      return true
    } catch (error) {
      // 传输失败时服务端可能已经接受执行，不能宣称失败或自动重提。
      notify(`无法确认执行状态: ${readErrorMessage(error)}`, 'warning', { id: EXECUTION_NOTICE_ID })
      return false
    }
  }, [announceTerminal, controller, isRunning, notify, profileId])

  const submitPlan = useCallback(async (planId: string) => {
    if (isRunning || controller.getState().submission === 'pending') return false

    try {
      const result = await controller.submitExecution(
        AUTOMATION_CHAIN_OPERATION_ID,
        ({ idempotencyKey, signal }) => executeExecutionPlan(planId, { idempotencyKey, signal }),
        // 链的配置来自计划的 `profileIds`，与当前活动配置无关：不带 profile 身份，
        // 切换活动配置后仍由计划卡继续观察与停止。
        { scope: AUTOMATION_EXECUTION_SCOPE },
      )

      if (!result.success) {
        notify(`执行计划启动失败: ${getErrorMessage(result)}`, 'error', { id: EXECUTION_NOTICE_ID })
        return false
      }
      // 端点在被其它计划占用时仍返回 200，拒绝结论在 data.success。
      const rejection = readExecutionPlanRejection(result.data)
      if (rejection) {
        notify(`执行计划启动失败: ${rejection}`, 'warning', { id: EXECUTION_NOTICE_ID })
        return false
      }

      const runId = readSubmittedRunId(result.data)
      const submittedRun = runId ? readSubmittedRun(result.data, runId) : null
      if (runId) observedActiveRunRef.current = runId
      if (submittedRun && isTerminalRunState(submittedRun.state)) announceTerminal(submittedRun)
      if (!runId) {
        notify('服务端未返回运行身份，无法确认本次执行状态', 'warning', { id: EXECUTION_NOTICE_ID })
        return false
      }
      return true
    } catch (error) {
      notify(`无法确认执行状态: ${readErrorMessage(error)}`, 'warning', { id: EXECUTION_NOTICE_ID })
      return false
    }
  }, [announceTerminal, controller, isRunning, notify])

  const stop = useCallback(async () => {
    // 只停止本页认领的 run：身份可能已被另一页面或后来提交的 run 覆盖。
    if (!owned) return
    if (stopRequestRef.current) return
    const trackedRunId = ownedRunId
    if (!trackedRunId) return

    observedActiveRunRef.current = trackedRunId
    stopRequestRef.current = true
    setStopRequestPending(true)

    try {
      const result = await controller.stopTrackedRun()
      if (!result) {
        notify('未找到可终止的任务流程', 'warning', { id: EXECUTION_NOTICE_ID })
        setStopAcknowledged(false)
        return
      }
      if (!result.success) {
        notify(`终止失败: ${getErrorMessage(result)}`, 'error', { id: EXECUTION_NOTICE_ID })
        setStopAcknowledged(false)
        return
      }
      setStopAcknowledged(!result.data?.alreadyTerminal)
    } catch (error) {
      notify(`终止失败: ${readErrorMessage(error)}`, 'error', { id: EXECUTION_NOTICE_ID })
      setStopAcknowledged(false)
    } finally {
      stopRequestRef.current = false
      setStopRequestPending(false)
    }
  }, [controller, notify, owned, ownedRunId])

  const isStopping = isRunning
    && (trackedRun?.state === 'stopping' || stopRequestPending || stopAcknowledged)

  return {
    isRunning,
    isStopping,
    isSubmitting,
    run: trackedRun,
    progress,
    chainProgress,
    summary,
    chainSummary,
    scheduleSummary,
    submitFlow,
    submitPlan,
    stop,
  }
}
