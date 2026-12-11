import { useEffect, useRef, useState } from 'react'
import { motion, useReducedMotion } from 'framer-motion'
import {
  AlertTriangle,
  Check,
  Circle,
  GripVertical,
  ListPlus,
  LoaderCircle,
  Minus,
  X,
} from 'lucide-react'
import { EmptyState } from '@/shared/components'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Checkbox } from '@/shared/ui/checkbox'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
} from '@/shared/ui/dropdown-menu'
import { Switch } from '@/shared/ui/switch'
import { Card } from '@/shared/ui/card'
import AutomationTaskPicker from './AutomationTaskPicker'
import { useTaskRowLongPress } from '../hooks/useTaskRowLongPress'
import {
  describeFlowTaskExecutionState,
  resolveFlowTaskExecutionState,
} from '../model/flowExecution'
import type { AutomationTaskFlowPanelProps } from './automationPanelTypes'

interface RowMenuAnchor {
  x: number
  y: number
}

/** 右键菜单锚点：把指针位置包装成虚拟锚点，菜单在指针处展开。 */
const createRowMenuAnchor = ({ x, y }: RowMenuAnchor) => ({
  getBoundingClientRect: () => new DOMRect(x, y, 0, 0),
})

export default function AutomationTaskFlowPanel({
  tasks,
  activeTaskId,
  execution,
  sorting,
  executionProfileName = null,
  checkedTaskIds,
  selecting,
  onSelectTask,
  onAddTask,
  onRemoveTask,
  onToggleTask,
  onLongPressTask,
  onStartSelection,
  onToggleTaskChecked,
  onExitSelection,
  onDeleteChecked,
}: AutomationTaskFlowPanelProps) {
  const shouldReduceMotion = useReducedMotion() ?? false
  const stopButtonRef = useRef<HTMLButtonElement>(null)
  const focusStopAfterStart = useRef(false)
  const [menuTaskId, setMenuTaskId] = useState<string | null>(null)
  const [menuAnchor, setMenuAnchor] = useState<RowMenuAnchor | null>(null)
  const executionView = {
    isRunning: execution.isRunning,
    taskResults: execution.taskResults,
    currentStep: execution.currentStep,
  }
  const enabledCount = tasks.filter(task => task.enabled).length
  const editingLocked = execution.isRunning || execution.isSubmitting
  const checkedCount = checkedTaskIds.length

  const openRowMenu = (taskId: string, event: React.MouseEvent<HTMLElement>) => {
    if (editingLocked) return
    // 触屏不提供右键菜单：长按已经是进入多选的手势。
    if (window.matchMedia?.('(pointer: coarse)').matches) return
    // 多选态只剩勾选与底部删除，右键菜单不再有意义。
    if (selecting) {
      event.preventDefault()
      return
    }
    event.preventDefault()
    setMenuAnchor({ x: event.clientX, y: event.clientY })
    setMenuTaskId(taskId)
  }

  useEffect(() => {
    if (execution.isSubmitting) focusStopAfterStart.current = true
    if (execution.isRunning && focusStopAfterStart.current) {
      focusStopAfterStart.current = false
      stopButtonRef.current?.focus()
      return
    }
    if (!execution.isSubmitting && !execution.isRunning) focusStopAfterStart.current = false
  }, [execution.isRunning, execution.isSubmitting])

  useEffect(() => {
    if (editingLocked) onExitSelection()
  }, [editingLocked, onExitSelection])

  const menuTaskIndex = menuTaskId === null ? -1 : tasks.findIndex(task => task.id === menuTaskId)

  return (
    <Card className="automation-sequence-panel automation-sequence-surface gap-0 p-0!">
      <div className="automation-flow-header">
        <div className="flex min-w-0 items-center gap-2">
          <h3>
            <span>{selecting ? '选择任务' : '任务流程'}</span>
          </h3>
          <Badge variant="secondary" className="tabular-nums">
            {selecting ? `${checkedCount}/${tasks.length}` : `${enabledCount}/${tasks.length}`}
          </Badge>
          {executionProfileName && (
            <Badge variant="outline" className="max-w-32 truncate" title={executionProfileName}>
              {executionProfileName}
            </Badge>
          )}
        </div>
        {!selecting && (
          <AutomationTaskPicker
            flow={tasks}
            disabled={editingLocked}
            onAddTask={onAddTask}
          />
        )}
        {selecting && (
          <Button
            type="button"
            variant="ghost"
            size="icon"
            onClick={onExitSelection}
            aria-label="退出多选"
            title="退出多选"
            className="shrink-0"
          >
            <X size={16} strokeWidth={2} aria-hidden="true" />
          </Button>
        )}
        <span className="sr-only" aria-live="polite">{sorting.announcement}</span>
      </div>

      {tasks.length === 0 ? (
        <EmptyState
          className="automation-sequence-empty"
          compact
          icon={<ListPlus size={20} strokeWidth={1.8} />}
          title="流程为空"
          description="使用右上角的 + 添加任务"
        />
      ) : (
        <div className="automation-sequence-list">
          {tasks.map((task, index) => {
            const executionState = resolveFlowTaskExecutionState(task, index, executionView)
            const isCurrentStep = executionState === 'running'
            const isCompletedStep = executionState === 'success'
            const isSelectedTask = activeTaskId === task.id
            const isChecked = checkedTaskIds.includes(task.id)

            return (
              <TaskFlowRow
                key={task.id}
                task={task}
                index={index}
                executionState={executionState}
                isCurrentStep={isCurrentStep}
                isCompletedStep={isCompletedStep}
                isSelectedTask={isSelectedTask}
                isChecked={isChecked}
                isCheckedMode={selecting}
                isDragging={sorting.draggedIndex === index}
                isRunning={execution.isRunning}
                editingLocked={editingLocked}
                shouldReduceMotion={shouldReduceMotion}
                longPressDisabled={editingLocked}
                sorting={sorting}
                onSelectTask={onSelectTask}
                onToggleTask={onToggleTask}
                onLongPressTask={onLongPressTask}
                onToggleTaskChecked={onToggleTaskChecked}
                onContextMenu={openRowMenu}
              />
            )
          })}
        </div>
      )}

      <div className="automation-sequence-footer">
        {selecting ? (
          <Button
            type="button"
            variant="destructive"
            onClick={onDeleteChecked}
            disabled={editingLocked || checkedCount === 0}
            className="flex-1 justify-center whitespace-nowrap"
          >
            删除{checkedCount > 0 ? `（${checkedCount}）` : ''}
          </Button>
        ) : execution.isRunning ? (
          <Button
            ref={stopButtonRef}
            onClick={execution.onStop}
            disabled={execution.isStopping}
            aria-busy={execution.isStopping || undefined}
            data-status-key={execution.isStopping ? 'stopping' : 'stop-ready'}
            variant={execution.isStopping ? 'secondary' : 'destructive'}
            className={`automation-stop-button flex-1 justify-center${execution.isStopping ? ' is-stopping' : ''}`}
          >
            {execution.isStopping
              ? <><LoaderCircle className="animate-spin" aria-hidden="true" />正在终止</>
              : '终止'}
          </Button>
        ) : (
          <Button
            onClick={execution.onExecute}
            disabled={!execution.automationAvailable || execution.isSubmitting || enabledCount === 0}
            title={!execution.automationAvailable ? execution.unavailableMessage : undefined}
            aria-busy={execution.isSubmitting || undefined}
            data-status-key={execution.isSubmitting ? 'running' : 'ready'}
            className="automation-run-button flex-1 justify-center whitespace-nowrap"
          >
            {execution.isSubmitting
              ? <><LoaderCircle className="animate-spin" aria-hidden="true" />正在启动</>
              : '开始'}
          </Button>
        )}
      </div>

      <DropdownMenu
        open={menuTaskId !== null}
        onOpenChange={(open) => {
          if (!open) {
            setMenuTaskId(null)
            setMenuAnchor(null)
          }
        }}
      >
        <DropdownMenuContent
          anchor={menuAnchor ? createRowMenuAnchor(menuAnchor) : undefined}
          align="start"
          side="bottom"
          sideOffset={4}
          className="w-auto min-w-36"
        >
          <DropdownMenuItem
            variant="destructive"
            className="min-h-9"
            disabled={menuTaskIndex < 0 || editingLocked}
            onClick={() => {
              if (menuTaskIndex >= 0) onRemoveTask(menuTaskIndex)
              setMenuTaskId(null)
              setMenuAnchor(null)
            }}
          >
            删除
          </DropdownMenuItem>
          <DropdownMenuItem
            className="min-h-9"
            disabled={menuTaskIndex < 0 || editingLocked}
            onClick={() => {
              if (menuTaskIndex >= 0) onStartSelection(menuTaskIndex)
              setMenuTaskId(null)
              setMenuAnchor(null)
            }}
          >
            多选
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </Card>
  )
}

interface TaskFlowRowProps {
  task: AutomationTaskFlowPanelProps['tasks'][number]
  index: number
  executionState: ReturnType<typeof resolveFlowTaskExecutionState>
  isCurrentStep: boolean
  isCompletedStep: boolean
  isSelectedTask: boolean
  isChecked: boolean
  isCheckedMode: boolean
  isDragging: boolean
  isRunning: boolean
  editingLocked: boolean
  shouldReduceMotion: boolean
  longPressDisabled: boolean
  sorting: AutomationTaskFlowPanelProps['sorting']
  onSelectTask: (taskId: string) => void
  onToggleTask: (index: number) => void
  onLongPressTask: (taskId: string) => void
  onToggleTaskChecked: (taskId: string) => void
  onContextMenu: (taskId: string, event: React.MouseEvent<HTMLElement>) => void
}

function TaskFlowRow({
  task,
  index,
  executionState,
  isCurrentStep,
  isCompletedStep,
  isSelectedTask,
  isChecked,
  isCheckedMode,
  isDragging,
  isRunning,
  editingLocked,
  shouldReduceMotion,
  longPressDisabled,
  sorting,
  onSelectTask,
  onToggleTask,
  onLongPressTask,
  onToggleTaskChecked,
  onContextMenu,
}: TaskFlowRowProps) {
  const longPress = useTaskRowLongPress({
    disabled: longPressDisabled,
    onLongPress: () => onLongPressTask(task.id),
  })

  return (
    <motion.div
      layout={!shouldReduceMotion}
      ref={(node) => {
        sorting.registerItem(task.id, node)
      }}
      className={`automation-sequence-item${isSelectedTask && !isCheckedMode ? ' is-selected' : ''}${isChecked ? ' is-checked' : ''}${isCurrentStep ? ' is-current' : ''}${isCompletedStep ? ' is-completed' : ''}${executionState === 'failed' ? ' is-failed' : ''}${executionState === 'skipped' || executionState === 'stopped' ? ' is-skipped' : ''}${!task.enabled ? ' is-disabled' : ''}${isDragging ? ' is-dragging' : ''}`}
      data-selected={isSelectedTask ? 'true' : 'false'}
      data-checked={isChecked ? 'true' : 'false'}
      data-execution-state={isCompletedStep ? 'completed' : executionState === 'pending' && isRunning ? 'idle' : executionState}
      onPointerDown={longPress.onPointerDown}
      onPointerMove={longPress.onPointerMove}
      onPointerUp={longPress.onPointerUp}
      onPointerCancel={longPress.onPointerCancel}
      onContextMenu={(event) => onContextMenu(task.id, event)}
    >
      {isRunning ? (
        <span className="automation-sequence-status" aria-hidden="true">
          {isCurrentStep
            ? <LoaderCircle className="automation-sequence-status-icon automation-sequence-progress" size={15} strokeWidth={2.3} />
            : isCompletedStep
              ? <Check className="automation-sequence-status-icon" size={15} strokeWidth={2.6} />
              : executionState === 'failed'
                ? <AlertTriangle className="automation-sequence-status-icon" size={14} strokeWidth={2} />
                : executionState === 'skipped' || executionState === 'stopped'
                  ? <Minus className="automation-sequence-status-icon" size={15} strokeWidth={2.6} />
                  : <Circle className="automation-sequence-status-icon" size={13} strokeWidth={2} />}
        </span>
      ) : (
        <button
          type="button"
          onPointerDown={(event) => sorting.onPointerDown(event, task.id)}
          onKeyDown={(event) => sorting.onKeyDown(event, task.id)}
          className="automation-sequence-drag touch-none"
          title={editingLocked ? '执行或启动期间不能排序' : '拖动排序，或使用上下方向键调整'}
          aria-label={`调整${task.name}顺序，当前第 ${index + 1} 位`}
          disabled={editingLocked}
        >
          <GripVertical size={16} strokeWidth={1.8} />
        </button>
      )}
      <Button
        type="button"
        variant="ghost"
        onClick={() => (isCheckedMode ? onToggleTaskChecked(task.id) : onSelectTask(task.id))}
        aria-controls={isCheckedMode ? undefined : 'automation-task-editor'}
        aria-pressed={isCheckedMode ? isChecked : isSelectedTask}
        aria-current={isCurrentStep ? 'step' : undefined}
        disabled={editingLocked && !isCheckedMode}
        className="automation-sequence-select h-auto w-full justify-start px-0 text-left font-normal disabled:opacity-100"
      >
        <span className="automation-sequence-copy">
          <strong data-automation-sequence-name>{task.name}</strong>
        </span>
        {isRunning && (
          <span className="sr-only" data-automation-sequence-state-label>
            {describeFlowTaskExecutionState(executionState, isRunning)}
          </span>
        )}
      </Button>
      <span className="automation-sequence-enabled">
        {isCheckedMode ? (
          <Checkbox
            checked={isChecked}
            onCheckedChange={() => onToggleTaskChecked(task.id)}
            disabled={editingLocked}
            aria-label={`选择${task.name}`}
          />
        ) : (
          <Switch
            size="sm"
            checked={task.enabled}
            onCheckedChange={() => onToggleTask(index)}
            disabled={editingLocked}
            aria-label={`${task.name}启用状态`}
          />
        )}
      </span>
    </motion.div>
  )
}
