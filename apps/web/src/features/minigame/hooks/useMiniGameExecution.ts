import { useCallback, useEffect, useRef, useState } from 'react'
import { getErrorMessage } from '@/shared/api'
import { EXECUTION_NOTICE_ID, type Notify } from '@/shared/notifications'
import {
  executionController as defaultExecutionController,
  isActiveRunState,
  isTerminalRunState,
  isTrackedProfileMatch,
  readSubmittedRunId,
  submitRunStep,
  useExecutionSnapshot,
  type AgentRun,
  type ExecutionController,
} from '@/features/task-execution'
import { describeMiniGameTerminalRun, projectMiniGameStopState } from '../model/runTarget'

export const MINIGAME_EXECUTION_SCOPE = 'minigame'
export const MINIGAME_STOP_CONFIRM_TIMEOUT_MS = 15_000

export interface MiniGameExecutionRequest {
  type: string
  params: Record<string, unknown>
  taskName: string
}

export interface MiniGameExecution {
  isRunning: boolean
  isStopping: boolean
  isSubmitting: boolean
  trackedRun: AgentRun | null
  trackedRunLabel: string | null
  lastRun: AgentRun | null
  hasSnapshot: boolean
  resolvingIdentity: boolean
  execute: (request: MiniGameExecutionRequest) => Promise<boolean>
  stop: () => Promise<void>
}

interface UseMiniGameExecutionOptions {
  notify: Notify
  profileId: string | null
  controller?: ExecutionController
}

export function useMiniGameExecution({
  notify,
  profileId,
  controller = defaultExecutionController,
}: UseMiniGameExecutionOptions): MiniGameExecution {
  const execution = useExecutionSnapshot(controller)
  const owned = execution.trackedScope === MINIGAME_EXECUTION_SCOPE && isTrackedProfileMatch(execution, profileId)
  const ownedRunId = owned ? execution.trackedRunId : null
  const trackedRun = owned ? execution.trackedRun : null
  const activeRun = trackedRun && isActiveRunState(trackedRun.state) ? trackedRun : null
  const lastRun = execution.snapshot?.lastRun ?? null
  const hasSnapshot = execution.snapshot !== null
  const unresolved = owned && Boolean(ownedRunId) && execution.identity === 'tracked' && !trackedRun
  const isRunning = Boolean(activeRun) || unresolved
  const isSubmitting = execution.submission === 'pending'

  const [pendingStop, setPendingStop] = useState(false)
  const [stopAcknowledged, setStopAcknowledged] = useState(false)
  const stopRequestRef = useRef(false)
  const lastOwnedRunIdRef = useRef<string | null>(null)
  const observedActiveRunRef = useRef<string | null>(null)
  const announcedRunRef = useRef<string | null>(null)
  const runLabelsRef = useRef(new Map<string, string>())
  const trackedRunLabel = trackedRun ? runLabelsRef.current.get(trackedRun.runId) ?? null : null
  const { isStopping } = projectMiniGameStopState({
    run: trackedRun, hasActiveRun: isRunning, pendingStop, stopAcknowledged,
  })

  useEffect(() => {
    if (lastOwnedRunIdRef.current === ownedRunId) return
    lastOwnedRunIdRef.current = ownedRunId
    setPendingStop(false)
    setStopAcknowledged(false)
    stopRequestRef.current = false
  }, [ownedRunId])

  useEffect(() => {
    if (!ownedRunId) return
    if (activeRun) {
      observedActiveRunRef.current = activeRun.runId
      return
    }
    if (!trackedRun || !isTerminalRunState(trackedRun.state)) return
    if (observedActiveRunRef.current !== trackedRun.runId || announcedRunRef.current === trackedRun.runId) return
    observedActiveRunRef.current = null
    announcedRunRef.current = trackedRun.runId
    const terminal = describeMiniGameTerminalRun(trackedRun, runLabelsRef.current.get(trackedRun.runId))
    notify(terminal.message, terminal.type, { id: EXECUTION_NOTICE_ID })
  }, [activeRun, notify, ownedRunId, trackedRun])

  useEffect(() => {
    if (!stopAcknowledged || !isRunning || trackedRun?.state === 'stopping') return
    const timer = window.setTimeout(() => {
      setStopAcknowledged(false)
      notify('终止失败: 终止请求已发送，但尚未确认任务停止', 'error', { id: EXECUTION_NOTICE_ID })
    }, MINIGAME_STOP_CONFIRM_TIMEOUT_MS)
    return () => window.clearTimeout(timer)
  }, [isRunning, notify, stopAcknowledged, trackedRun?.state])

  const execute = useCallback(async ({ type, params, taskName }: MiniGameExecutionRequest) => {
    if (isRunning || controller.getState().submission === 'pending') return false
    try {
      const result = await controller.submitExecution(
        'run_task',
        ({ idempotencyKey }) => submitRunStep(
          { name: taskName, type, params },
          { idempotencyKey, ...(profileId ? { profileId } : {}) },
        ),
        { scope: MINIGAME_EXECUTION_SCOPE, profileId },
      )
      if (!result.success) {
        notify(`执行失败: ${getErrorMessage(result)}`, 'error', { id: EXECUTION_NOTICE_ID })
        return false
      }
      const runId = readSubmittedRunId(result.data)
      if (runId) {
        runLabelsRef.current.set(runId, taskName)
        observedActiveRunRef.current = runId
        return true
      }
      notify('服务端未返回运行身份，无法确认本次执行状态', 'warning', { id: EXECUTION_NOTICE_ID })
      return false
    } catch (error) {
      notify(`无法确认执行状态: ${(error as Error).message}`, 'warning', { id: EXECUTION_NOTICE_ID })
      return false
    }
  }, [controller, isRunning, notify, profileId])

  const stop = useCallback(async () => {
    if (stopRequestRef.current || !owned) return
    const trackedRunId = controller.getState().trackedRunId
    if (!trackedRunId) return
    observedActiveRunRef.current = trackedRunId
    stopRequestRef.current = true
    setPendingStop(true)
    try {
      const result = await controller.stopTrackedRun({ mode: 'now' })
      if (!result) {
        notify('未找到可终止的牛杂运行', 'warning', { id: EXECUTION_NOTICE_ID })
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
      notify(`终止失败: ${(error as Error).message}`, 'error', { id: EXECUTION_NOTICE_ID })
      setStopAcknowledged(false)
    } finally {
      stopRequestRef.current = false
      setPendingStop(false)
    }
  }, [controller, notify, owned, setPendingStop, setStopAcknowledged])

  return {
    isRunning, isStopping, isSubmitting, trackedRun, trackedRunLabel,
    lastRun, hasSnapshot, resolvingIdentity: unresolved, execute, stop,
  }
}
