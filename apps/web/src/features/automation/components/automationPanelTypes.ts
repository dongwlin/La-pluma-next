import type { KeyboardEvent, PointerEvent } from 'react'
import type { AutomationAvailableTask, TaskFlowItem } from '../types'
import type { TaskExecutionResult } from '../utils/automationTaskProgress'

/** 只读执行投影：来源是 task-execution 控制器，不包含任何可写字段。 */
export interface AutomationFlowExecutionProjection {
  isRunning: boolean
  isStopping: boolean
  isSubmitting: boolean
  automationAvailable: boolean
  unavailableMessage: string
  taskResults: TaskExecutionResult[]
  currentStep: number
  onExecute: () => void
  onStop: () => void
}

export interface AutomationFlowSortingProjection {
  draggedIndex: number | null
  announcement: string
  disabled: boolean
  registerItem: (itemId: string, node: HTMLElement | null) => void
  onPointerDown: (event: PointerEvent<HTMLButtonElement>, itemId: string) => void
  onKeyDown: (event: KeyboardEvent<HTMLButtonElement>, itemId: string) => void
}

export interface AutomationTaskFlowPanelProps {
  tasks: TaskFlowItem[]
  activeTaskId: string | null
  execution: AutomationFlowExecutionProjection
  sorting: AutomationFlowSortingProjection
  /** 链式执行时当前配置的展示名；普通流程为空。 */
  executionProfileName?: string | null
  onSelectTask: (taskId: string) => void
  onAddTask: (task: AutomationAvailableTask) => void
  onRemoveTask: (index: number) => void
  onToggleTask: (index: number) => void
}
