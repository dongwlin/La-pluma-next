import { useCallback, useEffect, useRef } from 'react'
import { getErrorMessage } from '@/shared/api'
import { executeExecutionPlan, readExecutionPlanRejection } from '@/features/execution-profiles'
import {
  executionController as defaultExecutionController,
  isActiveRunState,
  isTerminalRunState,
  isTrackedProfileMatch,
  readSubmittedRun,
  readSubmittedRunId,
  summarizeRunStatus,
  useExecutionSnapshot,
  type AgentRun,
  type ExecutionController,
  type GlobalRunStatus,
} from '@/features/task-execution'
import { EXECUTION_NOTICE_ID, type Notify, type NoticeType } from '@/shared/notifications'
import { describeDashboardRunTerminal } from '../model/runNotice'

export const DASHBOARD_EXECUTION_SCOPE = 'dashboard'

const DASHBOARD_CHAIN_OPERATION_ID = 'run_daily_chain'

const EMPTY_ACTIVE_RUNS: readonly AgentRun[] = []

export interface DashboardFlowStartOutcome {
  /** 服务端是否接受了本次提交；传输失败时不能当作失败或完成。 */
  ok: boolean
  message: string
  type: NoticeType
}

export interface DashboardExecution {
  /** 唯一快照的运行状态投影，与执行控制器同源。 */
  status: GlobalRunStatus
  /** 当前配置已有活动 run，或设备被未纳管执行/未知占用；其它配置的 run 不在此列。 */
  isBusy: boolean
  /** 本页发起且属于当前配置的 run（scope=dashboard）；其它域、其它配置或外部占用为 null。 */
  ownedRun: AgentRun | null
  /** 快照中的全部活动 run；用于展示多设备/多配置并发状态。 */
  activeRuns: readonly AgentRun[]
  /** 观察最后失败的原因，仅用于“无法确认”时的说明。 */
  observationError: string | null
  startFlow: (planId: string) => Promise<DashboardFlowStartOutcome>
}

interface UseDashboardExecutionOptions {
  notify: Notify
  /** 当前执行配置；本页只把该配置发起的 run 视为自己的执行。 */
  profileId: string | null
  controller?: ExecutionController
}

export function useDashboardExecution({
  notify,
  profileId,
  controller = defaultExecutionController,
}: UseDashboardExecutionOptions): DashboardExecution {
  const execution = useExecutionSnapshot(controller)
  const status = summarizeRunStatus(execution)
  // 链按 plan.profileIds 串行跨越多个配置，提交时的活动配置不是它的归属；
  // 只按 scope 与操作标识认领，切换配置后仍由本页继续观察与提示终态。
  const isChain = execution.trackedOperationId === DASHBOARD_CHAIN_OPERATION_ID
  const owned = execution.trackedScope === DASHBOARD_EXECUTION_SCOPE
    && (isChain || isTrackedProfileMatch(execution, profileId))
  const ownedRun = owned ? execution.trackedRun : null
  const ownedActive = Boolean(
    execution.trackedRun && isActiveRunState(execution.trackedRun.state)
      && (isChain || isTrackedProfileMatch(execution, profileId)),
  )
  // 其它配置的 run 不再拦下当前配置的启动：设备冲突由服务端按设备租约拒绝。
  const isBusy = ownedActive || status.phase === 'occupied' || status.phase === 'unknown'
  const activeRuns = execution.snapshot?.activeRuns ?? EMPTY_ACTIVE_RUNS

  const observedActiveRunRef = useRef<string | null>(null)
  const announcedRunRef = useRef<string | null>(null)

  // 计划端点同步等待整条链结束，刷新页面会丢失本机身份。本页没有活动 run 时，
  // 只要快照里还有活动的 run_daily_chain 就接管观察与停止，不重新提交。
  const adoptableChainRun = ownedActive
    ? null
    : [
        execution.snapshot?.run ?? null,
        ...(execution.snapshot?.activeRuns ?? []),
      ].find(run => run?.operationId === DASHBOARD_CHAIN_OPERATION_ID && isActiveRunState(run.state)) ?? null

  useEffect(() => {
    if (!adoptableChainRun) return
    if (execution.trackedRunId === adoptableChainRun.runId) return
    controller.observeRun(
      adoptableChainRun.runId,
      DASHBOARD_CHAIN_OPERATION_ID,
      DASHBOARD_EXECUTION_SCOPE,
    )
  }, [adoptableChainRun, controller, execution.trackedRunId])

  useEffect(() => {
    if (!ownedRun) {
      observedActiveRunRef.current = null
      return
    }
    if (isActiveRunState(ownedRun.state)) {
      observedActiveRunRef.current = ownedRun.runId
      return
    }
    // 只宣告本页实际观察过活动的 run；刷新后直接看到终态时不重复提示。
    if (!isTerminalRunState(ownedRun.state)) return
    if (observedActiveRunRef.current !== ownedRun.runId) return
    if (announcedRunRef.current === ownedRun.runId) return

    observedActiveRunRef.current = null
    announcedRunRef.current = ownedRun.runId
    const notice = describeDashboardRunTerminal(ownedRun)
    if (notice) notify(notice.message, notice.type, { id: EXECUTION_NOTICE_ID })
  }, [notify, ownedRun])

  const startFlow = useCallback(async (planId: string): Promise<DashboardFlowStartOutcome> => {
    if (controller.getState().submission === 'pending') {
      return { ok: false, message: '正在提交上一次执行，请稍候。', type: 'info' }
    }
    if (isBusy) {
      return { ok: false, message: '设备正在执行其它任务，请等待结束或先停止。', type: 'warning' }
    }

    try {
      const result = await controller.submitExecution(
        'run_daily_chain',
        ({ idempotencyKey, signal }) => executeExecutionPlan(planId, { idempotencyKey, signal }),
        // 链的配置来自计划的 profileIds，与当前活动配置无关：不带 profile 身份。
        { scope: DASHBOARD_EXECUTION_SCOPE },
      )

      if (!result.success) {
        return {
          ok: false,
          message: `运行计划启动失败: ${getErrorMessage(result)}`,
          type: 'error',
        }
      }
      // 计划端点即使执行被拒绝也返回 200，真实结论在 data.success；
      // 不看这一层会把「已有计划正在执行」误报成已开始。
      const rejection = readExecutionPlanRejection(result.data)
      if (rejection) return { ok: false, message: rejection, type: 'warning' }

      const runId = readSubmittedRunId(result.data)
      if (!runId) {
        // 旧服务端不会返回身份：此时无法观察或停止，不能伪造运行状态。
        return {
          ok: false,
          message: '服务端未返回运行身份，无法确认本次执行状态',
          type: 'warning',
        }
      }

      observedActiveRunRef.current = runId
      const submittedRun = readSubmittedRun(result.data, runId)
      const notice = describeDashboardRunTerminal(submittedRun)
      if (notice) {
        observedActiveRunRef.current = null
        announcedRunRef.current = submittedRun?.runId ?? null
        notify(notice.message, notice.type, { id: EXECUTION_NOTICE_ID })
      }
      return { ok: true, message: '计划已开始执行', type: 'success' }
    } catch (error) {
      // 传输失败时服务端可能已经接受执行，不能宣称失败或自动重提。
      return {
        ok: false,
        message: `无法确认执行状态: ${(error as Error).message}`,
        type: 'warning',
      }
    }
  }, [controller, isBusy, notify])

  return {
    status,
    isBusy,
    ownedRun,
    activeRuns,
    observationError: execution.lastError,
    startFlow,
  }
}
