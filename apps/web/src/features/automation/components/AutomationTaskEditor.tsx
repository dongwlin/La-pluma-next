import { useEffect, useState, type RefObject } from 'react'
import { MoreVertical, SlidersHorizontal } from 'lucide-react'
import { DialogBody, DialogFrame, DialogFrameFooter, EmptyState } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import { Checkbox } from '@/shared/ui/checkbox'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/shared/ui/dropdown-menu'
import { Input } from '@/shared/ui/input'
import { Label } from '@/shared/ui/label'
import { ToggleGroup, ToggleGroupItem } from '@/shared/ui/toggle-group'
import AutomationTaskField from './AutomationTaskField'
import FightAdvancedSettings from './FightAdvancedSettings'
import InfrastAdvancedSettings from './InfrastAdvancedSettings'
import RecruitAdvancedSettings from './RecruitAdvancedSettings'
import StartupConnectionTest from './StartupConnectionTest'
import { normalizeTaskFlowName, resolveTaskFlowName } from '../model/taskFlowCommands'
import type { ConnectionTestStatus, TaskFlowItem, TaskParamKey, TaskParamValue } from '../types'

interface AutomationTaskEditorProps {
  task: TaskFlowItem | null
  taskIndex: number
  isEditingLocked: boolean
  connectionStatus: Record<string, ConnectionTestStatus>
  testingConnectionTaskId: string | null
  containerRef: RefObject<HTMLDivElement | null>
  onUpdateTaskMeta: (taskIndex: number, patch: { name?: string; daysOfWeek?: number[]; dailyOnce?: boolean; required?: boolean }) => void
  onUpdateParam: (taskIndex: number, key: TaskParamKey, value: TaskParamValue) => void
  onTestConnection: (taskId: string) => void
  onSuccess: (message: string) => void
  onError: (message: string) => void
}

type TaskConfigDialog = 'name' | 'repeat' | 'failure'

function normalizeWeekdays(values: readonly string[]): number[] {
  return values
    .map(Number)
    .filter(day => Number.isInteger(day) && day >= 1 && day <= 7)
    .sort((a, b) => a - b)
}

export default function AutomationTaskEditor({
  task,
  taskIndex,
  isEditingLocked,
  connectionStatus,
  testingConnectionTaskId,
  containerRef,
  onUpdateTaskMeta,
  onUpdateParam,
  onTestConnection,
  onSuccess,
  onError,
}: AutomationTaskEditorProps) {
  const usesWideFieldLabels = task?.commandId === 'recruit'
  const taskDisplayName = task ? resolveTaskFlowName(task) : ''
  const defaultTaskName = task ? normalizeTaskFlowName(task, '') : ''
  const taskId = task?.id ?? null
  const [activeDialog, setActiveDialog] = useState<TaskConfigDialog | null>(null)
  const [nameDraft, setNameDraft] = useState('')
  const [repeatDays, setRepeatDays] = useState<string[]>([])
  const [dailyOnceDraft, setDailyOnceDraft] = useState(false)
  const [requiredDraft, setRequiredDraft] = useState(true)

  useEffect(() => {
    setActiveDialog(null)
  }, [isEditingLocked, taskId])

  const closeDialog = () => setActiveDialog(null)

  const openDialog = (dialog: TaskConfigDialog) => {
    if (!task || isEditingLocked) return
    if (dialog === 'name') setNameDraft(taskDisplayName)
    if (dialog === 'repeat') {
      setRepeatDays((task.daysOfWeek ?? []).map(String))
      setDailyOnceDraft(task.dailyOnce === true)
    }
    if (dialog === 'failure') setRequiredDraft(task.required !== false)
    setActiveDialog(dialog)
  }

  const saveName = () => {
    if (!task || isEditingLocked) return
    const normalized = normalizeTaskFlowName(task, nameDraft)
    if (normalized !== task.name) onUpdateTaskMeta(taskIndex, { name: normalized })
    closeDialog()
  }

  const saveRepeat = () => {
    if (!task || isEditingLocked) return
    const days = normalizeWeekdays(repeatDays)
    onUpdateTaskMeta(taskIndex, {
      daysOfWeek: days.length === 0 || days.length === 7 ? undefined : days,
      dailyOnce: dailyOnceDraft,
    })
    closeDialog()
  }

  const saveFailure = () => {
    if (!task || isEditingLocked) return
    onUpdateTaskMeta(taskIndex, { required: requiredDraft ? undefined : false })
    closeDialog()
  }

  const handleDialogOpenChange = (open: boolean) => {
    if (!open) closeDialog()
  }

  return (
    <div ref={containerRef} id="automation-task-editor" className="automation-editor-column" tabIndex={-1} data-monitor-area="editor">
      <Card className="automation-editor-panel gap-0 p-0!">
        <div className="automation-editor-heading">
          <h3><span>任务配置</span></h3>
          {task && (
            <DropdownMenu modal={false}>
              <DropdownMenuTrigger
                render={
                  <Button
                    type="button"
                    size="icon"
                    variant="ghost"
                    aria-label="任务配置操作"
                    title="任务配置操作"
                    disabled={isEditingLocked}
                  />
                }
              >
                <MoreVertical size={16} strokeWidth={2} aria-hidden="true" />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" sideOffset={6} className="w-40">
                <DropdownMenuItem
                  className="min-h-9"
                  disabled={isEditingLocked}
                  onClick={() => openDialog('name')}
                >
                  修改名称
                </DropdownMenuItem>
                <DropdownMenuItem
                  className="min-h-9"
                  disabled={isEditingLocked}
                  onClick={() => openDialog('repeat')}
                >
                  重复设置
                </DropdownMenuItem>
                <DropdownMenuItem
                  className="min-h-9"
                  disabled={isEditingLocked}
                  onClick={() => openDialog('failure')}
                >
                  失败策略
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
        {!task ? (
          <EmptyState
            className="automation-editor-empty"
            compact
            icon={<SlidersHorizontal size={22} strokeWidth={1.7} />}
            title="暂无可配置任务"
            description="先从任务流程中添加一个任务"
          />
        ) : (
          <div className="automation-editor-content">
            <div
              key={task.id}
              className={`automation-task-editor${!task.enabled ? ' is-disabled' : ''}`}
            >
              {task.paramFields && task.paramFields.length > 0 && (
                <div className={`automation-param-fields${usesWideFieldLabels ? ' has-wide-field-labels' : ''}`}>
                  {task.paramFields.map(field => (
                    <AutomationTaskField
                      key={field.key}
                      task={task}
                      field={field}
                      taskIndex={taskIndex}
                      isEditingLocked={isEditingLocked}
                      onUpdateParam={onUpdateParam}
                      onSuccess={onSuccess}
                      onError={onError}
                    />
                  ))}
                </div>
              )}

              {task.commandId === 'fight' && (
                <FightAdvancedSettings
                  task={task}
                  taskIndex={taskIndex}
                  disabled={isEditingLocked || !task.enabled}
                  onUpdateParam={onUpdateParam}
                />
              )}

              {task.commandId === 'infrast' && (
                <InfrastAdvancedSettings
                  task={task}
                  taskIndex={taskIndex}
                  disabled={isEditingLocked || !task.enabled}
                  onUpdateParam={onUpdateParam}
                />
              )}

              {task.commandId === 'recruit' && (
                <RecruitAdvancedSettings
                  task={task}
                  taskIndex={taskIndex}
                  disabled={isEditingLocked || !task.enabled}
                  onUpdateParam={onUpdateParam}
                />
              )}

              {task.commandId === 'startup' && (
                <StartupConnectionTest
                  taskId={task.id}
                  enabled={task.enabled}
                  isEditingLocked={isEditingLocked}
                  testingTaskId={testingConnectionTaskId}
                  feedback={connectionStatus[task.id]}
                  onTestConnection={onTestConnection}
                />
              )}
            </div>
          </div>
        )}
        {task && (
          <>
            <DialogFrame
              open={activeDialog === 'name'}
              onOpenChange={handleDialogOpenChange}
              title="修改名称"
            >
              <DialogBody className="flex flex-col gap-2">
                <Label htmlFor={`automation-task-name-${task.id}`}>任务名称</Label>
                <Input
                  id={`automation-task-name-${task.id}`}
                  type="text"
                  autoComplete="off"
                  value={nameDraft}
                  placeholder={defaultTaskName}
                  disabled={isEditingLocked}
                  autoFocus
                  onChange={event => setNameDraft(event.target.value)}
                  onKeyDown={(event) => {
                    if (event.key !== 'Enter') return
                    event.preventDefault()
                    saveName()
                  }}
                />
              </DialogBody>
              <DialogFrameFooter>
                <Button type="button" variant="secondary" size="sm" onClick={closeDialog}>
                  取消
                </Button>
                <Button type="button" size="sm" disabled={isEditingLocked} onClick={saveName}>
                  保存
                </Button>
              </DialogFrameFooter>
            </DialogFrame>

            <DialogFrame
              open={activeDialog === 'repeat'}
              onOpenChange={handleDialogOpenChange}
              title="重复设置"
            >
              <DialogBody className="flex flex-col gap-3">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-xs font-medium text-muted-foreground">每周执行日</span>
                  <ToggleGroup
                    multiple
                    value={repeatDays}
                    onValueChange={next => setRepeatDays(normalizeWeekdays(next).map(String))}
                    disabled={isEditingLocked}
                    aria-label={`${taskDisplayName}每周执行日`}
                  >
                    {[1, 2, 3, 4, 5, 6, 7].map(day => (
                      <ToggleGroupItem key={day} value={String(day)} aria-label={`周${'一二三四五六日'[day - 1]}`} disabled={isEditingLocked} className="min-h-8 min-w-8 text-xs">
                        {'一二三四五六日'[day - 1]}
                      </ToggleGroupItem>
                    ))}
                  </ToggleGroup>
                  <span className="text-xs text-tertiary">不选表示每天</span>
                </div>
                <label className="flex w-fit items-center gap-2 text-sm">
                  <Checkbox
                    checked={dailyOnceDraft}
                    disabled={isEditingLocked}
                    onCheckedChange={checked => setDailyOnceDraft(checked === true)}
                  />
                  每日仅执行一次
                </label>
              </DialogBody>
              <DialogFrameFooter>
                <Button type="button" variant="secondary" size="sm" onClick={closeDialog}>
                  取消
                </Button>
                <Button type="button" size="sm" disabled={isEditingLocked} onClick={saveRepeat}>
                  保存
                </Button>
              </DialogFrameFooter>
            </DialogFrame>

            <DialogFrame
              open={activeDialog === 'failure'}
              onOpenChange={handleDialogOpenChange}
              title="失败策略"
            >
              <DialogBody>
                <label className="flex w-fit items-center gap-2 text-sm">
                  <Checkbox
                    checked={requiredDraft}
                    disabled={isEditingLocked}
                    onCheckedChange={checked => setRequiredDraft(checked === true)}
                  />
                  必要任务（失败停止流程）
                </label>
              </DialogBody>
              <DialogFrameFooter>
                <Button type="button" variant="secondary" size="sm" onClick={closeDialog}>
                  取消
                </Button>
                <Button type="button" size="sm" disabled={isEditingLocked} onClick={saveFailure}>
                  保存
                </Button>
              </DialogFrameFooter>
            </DialogFrame>
          </>
        )}
      </Card>
    </div>
  )
}
