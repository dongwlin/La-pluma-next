import type { TaskFlowItem } from '../types'
import { resolveTaskCommandId, resolveTaskFlowName } from '../model/taskFlowCommands'

export type TaskExecutionState = 'pending' | 'running' | 'success' | 'failed' | 'skipped' | 'stopped'

export interface TaskExecutionResult {
  taskId: string
  task: string
  status: TaskExecutionState
}

type ProgressAction = {
  task: string
  taskId?: string
  status: 'success' | 'failed' | 'skipped'
}

interface ProgressSummary {
  taskResults?: TaskExecutionResult[]
  actions?: ProgressAction[]
  errors?: Array<string | { task: string; error: string }>
}

function actionResultStatus(actions: readonly ProgressAction[]): TaskExecutionState | null {
  if (actions.some(action => action.status === 'failed')) return 'failed'
  if (actions.some(action => action.status === 'success')) return 'success'
  if (actions.some(action => action.status === 'skipped')) return 'skipped'
  return null
}

export function taskResultsFromSummary(summary: ProgressSummary, tasks: TaskFlowItem[]): TaskExecutionResult[] {
  if (Array.isArray(summary.taskResults)) return summary.taskResults
  const actions = summary.actions ?? []
  const keyedActions = actions.filter(action => typeof action.taskId === 'string' && action.taskId.length > 0)
  const legacyActions = actions.filter(action => typeof action.taskId !== 'string' || action.taskId.length === 0)
  const nameCounts = new Map<string, number>()
  for (const task of tasks) {
    const name = resolveTaskFlowName(task)
    nameCounts.set(name, (nameCounts.get(name) ?? 0) + 1)
  }

  return tasks.filter(task => task.enabled).flatMap(task => {
    const name = resolveTaskFlowName(task)
    if (keyedActions.length > 0) {
      const matched = keyedActions.filter(action => action.taskId === task.id)
      if (matched.length === 0) return []
      const status = actionResultStatus(matched)
      return status ? [{ taskId: task.id, task: name, status }] : []
    }
    if (nameCounts.get(name) !== 1) return []
    const matched = legacyActions.filter(action => action.task === name
      || (resolveTaskCommandId(task) === 'fight' && action.task.startsWith(`${name} (`)))
    const failed = summary.errors?.some(error => typeof error !== 'string' && error.task === name)
      || matched.some(action => action.status === 'failed')
    const status = failed ? 'failed' : matched.some(action => action.status === 'success') ? 'success'
      : matched.some(action => action.status === 'skipped') ? 'skipped' : null
    return status ? [{ taskId: task.id, task: name, status }] : []
  })
}

/** 服务端按 enabled 任务给步骤序号；优先用任务 ID 映射回真实流程位置。 */
export function resolveExecutionStep(
  flow: TaskFlowItem[],
  progress: { currentStep: number | null; currentTaskId: string | null },
): number {
  if (progress.currentTaskId) {
    const matched = flow.findIndex(task => task.id === progress.currentTaskId)
    if (matched >= 0) return matched
  }
  const enabledTask = flow.filter(task => task.enabled)[progress.currentStep ?? -1]
  return enabledTask ? flow.findIndex(task => task.id === enabledTask.id) : -1
}
