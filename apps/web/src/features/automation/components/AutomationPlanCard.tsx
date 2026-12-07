import { useCallback, useState } from 'react'
import { motion, useReducedMotion } from 'framer-motion'
import {
  AlertTriangle,
  CheckCircle2,
  Circle,
  CircleMinus,
  GripVertical,
  LoaderCircle,
  MoreVertical,
  Plus,
  X,
} from 'lucide-react'
import { ConfirmAlertDialog, DialogBody, DialogFrame, DialogFrameFooter, EmptyState } from '@/shared/components'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/shared/ui/dropdown-menu'
import { Input } from '@/shared/ui/input'
import { Item, ItemActions } from '@/shared/ui/item'
import { Label } from '@/shared/ui/label'
import { Switch } from '@/shared/ui/switch'
import type {
  ExecutionPlan,
  ExecutionPlanPatch,
  ExecutionProfile,
} from '@/features/execution-profiles'
import { useListSorting } from '../hooks/useListSorting'
import AutomationScheduleTimeField from './AutomationScheduleTimeField'
import AutomationSelectField from './AutomationSelectField'
import {
  MAX_SCHEDULE_ENTRIES,
  activeScheduleTimes,
  appendScheduleEntry,
  createDefaultScheduleEntries,
  removeScheduleEntry,
  setScheduleEntryEnabled,
  setScheduleTimeEntry,
  type ScheduleTimeEntry,
} from '../model/automationSchedule'
import { describeFlowTaskExecutionState } from '../model/flowExecution'
import type {
  AutomationChainProfileSummary,
  AutomationChainProgress,
  AutomationChainSummary,
} from '../model/automationRun'
import type { TaskExecutionResult } from '../utils/automationTaskProgress'

export interface AutomationPlanCardProps {
  plans: readonly ExecutionPlan[]
  profiles: readonly ExecutionProfile[]
  selectedPlanId: string | null
  locked: boolean
  saving: boolean
  chainProgress: AutomationChainProgress | null
  chainSummary: AutomationChainSummary | null
  onSelectPlan: (planId: string) => void
  onCreatePlan: () => Promise<void>
  onDeletePlan: (planId: string) => Promise<boolean>
  onChangePlan: (planId: string, patch: ExecutionPlanPatch) => Promise<void>
  onRunPlan: (planId: string) => Promise<void>
  onStopPlan: () => void
  isStoppingPlan: boolean
  onError: (message: string) => void
}

const planStatusLabels: Record<AutomationChainProfileSummary['status'], string> = {
  pending: '待执行',
  running: '执行中',
  succeeded: '已完成',
  failed: '失败',
  stopped: '已停止',
}

const failurePolicyItems = [
  { value: 'stop', label: '失败即停止' },
  { value: 'continue', label: '失败后继续' },
]

function ChainStatusIcon({ status }: { status: AutomationChainProfileSummary['status'] }) {
  if (status === 'running') {
    return <LoaderCircle className="automation-plan-status-icon animate-spin" size={14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'succeeded') {
    return <CheckCircle2 className="automation-plan-status-icon" size={14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'failed') {
    return <AlertTriangle className="automation-plan-status-icon" size={14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'stopped') {
    return <CircleMinus className="automation-plan-status-icon" size={14} strokeWidth={2} aria-hidden="true" />
  }
  return <Circle className="automation-plan-status-icon" size={12} strokeWidth={2} aria-hidden="true" />
}

interface ChainStep {
  key: string
  name: string
  status: TaskExecutionResult['status']
}

function readSummarySteps(profile: AutomationChainProfileSummary): ChainStep[] {
  const summary = profile.summary
  if (!summary) return []
  if (summary.taskResults && summary.taskResults.length > 0) {
    return summary.taskResults.map(result => ({
      key: result.taskId,
      name: result.task,
      status: result.status,
    }))
  }
  return (summary.actions ?? []).map((action, index) => ({
    key: `${action.task}-${index}`,
    name: action.task,
    status: action.status,
  }))
}

function chainStepRows(profile: AutomationChainProfileSummary): ChainStep[] {
  if (profile.status === 'running' && !profile.summary) return []
  return readSummarySteps(profile)
}

function readProgressSteps(progress: AutomationChainProgress): ChainStep[] {
  return progress.taskResults.map(result => ({
    key: result.taskId,
    name: result.task,
    status: result.status,
  }))
}

function ChainStepList({ steps, isRunning }: { steps: ChainStep[]; isRunning: boolean }) {
  if (steps.length === 0) return null
  return (
    <ul className="automation-plan-steps">
      {steps.map(step => (
        <li key={step.key} data-status={step.status}>
          <span className="automation-plan-step-dot" aria-hidden="true" />
          <span className="automation-plan-step-name">{step.name}</span>
          <span className="automation-plan-step-status">
            {describeFlowTaskExecutionState(step.status, isRunning)}
          </span>
        </li>
      ))}
    </ul>
  )
}

function ChainProfileRow({
  profile,
  steps,
  isRunning,
  isCurrent,
}: {
  profile: AutomationChainProfileSummary
  steps: ChainStep[]
  isRunning: boolean
  isCurrent: boolean
}) {
  const summary = profile.summary
  const failures = summary?.errors?.slice(0, 2) ?? []
  return (
    <li
      className={`automation-plan-chain-item${isCurrent ? ' is-current' : ''}`}
      data-chain-status={profile.status}
    >
      <div className="automation-plan-chain-heading">
        <ChainStatusIcon status={profile.status} />
        <span className="automation-plan-chain-name">{profile.profileName}</span>
        {isCurrent && <span className="automation-plan-chain-current">当前配置</span>}
        <Badge variant="secondary" className="shrink-0">{planStatusLabels[profile.status]}</Badge>
      </div>
      {summary && (
        <p className="automation-plan-chain-counts">
          {summary.successCount} 成功
          {summary.failedCount > 0 ? ` · ${summary.failedCount} 失败` : ''}
          {summary.skippedCount > 0 ? ` · ${summary.skippedCount} 跳过` : ''}
        </p>
      )}
      {!summary && profile.message && (
        <p className="automation-plan-chain-message">{profile.message}</p>
      )}
      <ChainStepList steps={steps} isRunning={isRunning} />
      {failures.map((error, index) => (
        <p key={`${profile.profileId}-error-${index}`} className="automation-plan-chain-error">
          {typeof error === 'string' ? error : `${error.task}：${error.error}`}
        </p>
      ))}
    </li>
  )
}

export default function AutomationPlanCard({
  plans,
  profiles,
  selectedPlanId,
  locked,
  saving,
  chainProgress,
  chainSummary,
  onSelectPlan,
  onCreatePlan,
  onDeletePlan,
  onChangePlan,
  onRunPlan,
  onStopPlan,
  isStoppingPlan,
  onError,
}: AutomationPlanCardProps) {
  const shouldReduceMotion = useReducedMotion()
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [renameOpen, setRenameOpen] = useState(false)
  const [planName, setPlanName] = useState('')
  const [creating, setCreating] = useState(false)
  const [submittingPlanId, setSubmittingPlanId] = useState<string | null>(null)
  const selectedPlan = plans.find(plan => plan.id === selectedPlanId) ?? plans[0] ?? null
  const enabled = !locked && !saving
  const [pendingOrder, setPendingOrder] = useState<{ planId: string; profileIds: readonly string[] } | null>(null)
  const serverProfileIds = selectedPlan?.profileIds ?? []
  const displayedProfileIds = pendingOrder && pendingOrder.planId === selectedPlan?.id
    ? pendingOrder.profileIds
    : serverProfileIds
  const planProfiles = selectedPlan
    ? displayedProfileIds.flatMap(profileId => {
        const profile = profiles.find(entry => entry.id === profileId)
        return profile ? [profile] : []
      })
    : []
  const otherProfiles = selectedPlan
    ? profiles.filter(profile => !displayedProfileIds.includes(profile.id))
    : []
  const commitProfileOrder = useCallback(async (orderedProfiles: ExecutionProfile[]) => {
    if (!selectedPlan) return
    const planId = selectedPlan.id
    const profileIds = orderedProfiles.map(profile => profile.id)
    setPendingOrder({ planId, profileIds })
    await onChangePlan(planId, { profileIds })
    setPendingOrder(current => (current?.planId === planId ? null : current))
  }, [onChangePlan, selectedPlan])
  const profileSorting = useListSorting({
    items: planProfiles,
    disabled: !enabled,
    onCommit: commitProfileOrder,
    describeItem: profile => profile.name,
  })
  const chainForPlan = selectedPlan && chainProgress?.planId === selectedPlan.id ? chainProgress : null
  const summaryForPlan = selectedPlan && chainSummary?.planId === selectedPlan.id ? chainSummary : null
  const runningProfileId = chainForPlan?.currentProfileIndex !== null
    && chainForPlan?.currentProfileIndex !== undefined
    ? chainForPlan.profiles[chainForPlan.currentProfileIndex]?.profileId ?? null
    : null
  const visibleChain: Array<{ profile: AutomationChainProfileSummary; steps: ChainStep[] }> = chainForPlan
    ? chainForPlan.profiles.map(profile => ({
        profile: {
          profileId: profile.profileId,
          profileName: profile.profileName,
          status: profile.status,
          message: profile.message ?? null,
          summary: null,
        },
        steps: profile.profileId === runningProfileId ? readProgressSteps(chainForPlan) : [],
      }))
    : summaryForPlan
      ? summaryForPlan.profiles.map(profile => ({
          profile,
          steps: chainStepRows(profile),
        }))
      : []
  const scheduleEntries: ScheduleTimeEntry[] = selectedPlan
    ? [
        ...selectedPlan.schedule.times.map(time => ({ time, enabled: true })),
        ...selectedPlan.schedule.pausedTimes.map(time => ({ time, enabled: false })),
      ]
    : []

  const updateScheduleEntries = (entries: ScheduleTimeEntry[]) => {
    if (!selectedPlan) return
    void onChangePlan(selectedPlan.id, {
      schedule: {
        enabled: selectedPlan.schedule.enabled,
        times: activeScheduleTimes(entries),
        pausedTimes: entries.filter(entry => !entry.enabled).map(entry => entry.time),
      },
    })
  }

  const setScheduleEnabled = (nextEnabled: boolean) => {
    if (!selectedPlan) return
    const hasActiveTime = scheduleEntries.some(entry => entry.enabled)
    const entries = nextEnabled && !hasActiveTime
      ? [...createDefaultScheduleEntries(), ...scheduleEntries]
      : scheduleEntries
    void onChangePlan(selectedPlan.id, {
      schedule: {
        enabled: nextEnabled,
        times: activeScheduleTimes(entries),
        pausedTimes: entries.filter(entry => !entry.enabled).map(entry => entry.time),
      },
    })
  }

  const addScheduleTime = () => {
    if (!selectedPlan) return
    const nextEntries = appendScheduleEntry(scheduleEntries)
    if (!nextEntries) {
      onError('没有可添加的执行时间')
      return
    }
    updateScheduleEntries(nextEntries)
  }

  const updateScheduleTime = (index: number, time: string) => {
    const updated = setScheduleTimeEntry(scheduleEntries, index, time)
    if (!updated.ok) {
      if (updated.reason === 'duplicate') onError('该执行时间已经存在')
      if (updated.reason === 'invalid') onError('请输入 00:00–23:59 的时间')
      return false
    }
    updateScheduleEntries(updated.entries)
    return true
  }

  const updateScheduleEntryEnabled = (index: number, nextEnabled: boolean) => {
    updateScheduleEntries(setScheduleEntryEnabled(scheduleEntries, index, nextEnabled))
  }

  const toggleProfile = (profileId: string, checked: boolean) => {
    if (!selectedPlan) return
    const profileIds = checked
      ? [...displayedProfileIds, profileId]
      : displayedProfileIds.filter(entry => entry !== profileId)
    void onChangePlan(selectedPlan.id, {
      profileIds,
      timezoneProfileId: profileIds.includes(selectedPlan.timezoneProfileId ?? '')
        ? selectedPlan.timezoneProfileId
        : null,
    })
  }

  const handleCreatePlan = async () => {
    if (creating) return
    setCreating(true)
    try {
      await onCreatePlan()
    } finally {
      setCreating(false)
    }
  }

  const handleRunPlan = async (planId: string) => {
    if (submittingPlanId) return
    setSubmittingPlanId(planId)
    try {
      await onRunPlan(planId)
    } finally {
      setSubmittingPlanId(current => (current === planId ? null : current))
    }
  }

  const handleDeletePlan = async (): Promise<boolean> => {
    if (!selectedPlan) return false
    return onDeletePlan(selectedPlan.id)
  }

  const openRename = () => {
    if (!selectedPlan) return
    setPlanName(selectedPlan.name)
    setRenameOpen(true)
  }

  const handleRename = () => {
    if (!selectedPlan) return
    const trimmed = planName.trim()
    if (!trimmed) {
      onError('计划名称不能为空')
      return
    }
    if (trimmed === selectedPlan.name) {
      setRenameOpen(false)
      return
    }
    void onChangePlan(selectedPlan.id, { name: trimmed })
    setRenameOpen(false)
  }

  const planOptions = plans.map(plan => ({
    value: plan.id,
    label: plan.name,
  }))

  return (
    <Card className="automation-side-card automation-plan-card gap-0 p-0!">
      <div className="automation-side-card-heading">
        <div className="automation-side-card-heading-text">
          <h3><span>运行计划</span></h3>
        </div>
        <div className="automation-side-card-heading-actions">
          {selectedPlan && (
            <div className="automation-plan-picker">
              <AutomationSelectField
                items={planOptions}
                value={selectedPlan.id}
                disabled={!enabled}
                onValueChange={onSelectPlan}
                aria-label="选择运行计划"
              />
            </div>
          )}
          <DropdownMenu modal={false}>
            <DropdownMenuTrigger
              render={
                <Button
                  type="button"
                  size="icon"
                  variant="ghost"
                  aria-label="运行计划操作"
                  title="运行计划操作"
                  disabled={!enabled}
                />
              }
            >
              <MoreVertical size={16} strokeWidth={2} aria-hidden="true" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" sideOffset={6} className="w-40">
              <DropdownMenuItem
                className="min-h-9"
                disabled={creating}
                onClick={() => void handleCreatePlan()}
              >
                新建计划
              </DropdownMenuItem>
              <DropdownMenuItem
                className="min-h-9"
                disabled={!selectedPlan}
                onClick={openRename}
              >
                修改名称
              </DropdownMenuItem>
              <DropdownMenuItem
                variant="destructive"
                className="min-h-9"
                disabled={!selectedPlan}
                onClick={() => setDeleteOpen(true)}
              >
                删除计划
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      {selectedPlan ? (
        <>
          <div className="automation-plan-body">
            <div className="automation-plan-section">
              <div className="automation-plan-section-heading">
                <span>配置顺序</span>
              </div>
              {profiles.length === 0 ? (
                <EmptyState compact title="还没有执行配置" />
              ) : (
                <>
                  <span className="sr-only" aria-live="polite">{profileSorting.announcement}</span>
                  <ul className="automation-plan-profiles">
                    {profileSorting.displayedItems.map((profile, index) => (
                      <motion.li
                        key={profile.id}
                        layout={!shouldReduceMotion}
                        ref={(node) => {
                          profileSorting.registerItem(profile.id, node)
                        }}
                        className={`automation-plan-profile-row${profileSorting.draggedIndex === index ? ' is-dragging' : ''}`}
                      >
                        <button
                          type="button"
                          onPointerDown={(event) => profileSorting.handlePointerDown(event, profile.id)}
                          onKeyDown={(event) => profileSorting.handleKeyDown(event, profile.id)}
                          className="automation-plan-profile-drag touch-none"
                          title={enabled ? '拖动排序，或使用上下方向键调整' : '保存期间不能排序'}
                          aria-label={`调整${profile.name}顺序，当前第 ${index + 1} 位`}
                          disabled={!enabled}
                        >
                          <GripVertical size={16} strokeWidth={1.8} aria-hidden="true" />
                        </button>
                        <span className="automation-plan-profile-name">{profile.name}</span>
                        <Switch
                          size="sm"
                          checked
                          onCheckedChange={() => toggleProfile(profile.id, false)}
                          disabled={!enabled}
                          aria-label={`${profile.name}参与计划`}
                        />
                      </motion.li>
                    ))}
                    {otherProfiles.map(profile => (
                      <li key={profile.id} className="automation-plan-profile-row is-excluded">
                        <span className="automation-plan-profile-drag" aria-hidden="true">
                          <GripVertical size={16} strokeWidth={1.8} />
                        </span>
                        <span className="automation-plan-profile-name">{profile.name}</span>
                        <Switch
                          size="sm"
                          checked={false}
                          onCheckedChange={() => toggleProfile(profile.id, true)}
                          disabled={!enabled}
                          aria-label={`${profile.name}参与计划`}
                        />
                      </li>
                    ))}
                  </ul>
                </>
              )}
            </div>

            <div className="automation-plan-section is-inline-row">
              <span className="automation-plan-section-label">失败策略</span>
              <div className="automation-plan-section-control">
                <AutomationSelectField
                  items={failurePolicyItems}
                  value={selectedPlan.failurePolicy}
                  disabled={!enabled}
                  onValueChange={value => void onChangePlan(selectedPlan.id, {
                    failurePolicy: value === 'continue' ? 'continue' : 'stop',
                  })}
                  aria-label="失败策略"
                />
              </div>
            </div>

            <div className="automation-plan-section">
              <div className="automation-plan-section-heading">
                <span>定时执行</span>
                <Switch
                  checked={selectedPlan.schedule.enabled}
                  onCheckedChange={setScheduleEnabled}
                  disabled={!enabled || planProfiles.length === 0}
                  aria-label="启用计划定时执行"
                  aria-describedby={planProfiles.length === 0 ? 'automation-plan-schedule-requires-profile' : undefined}
                  className="automation-card-switch"
                />
              </div>
              {planProfiles.length === 0 && (
                <p id="automation-plan-schedule-requires-profile" className="automation-plan-schedule-hint">
                  先在“配置顺序”里至少选择一个配置，才能启用定时执行。
                </p>
              )}
              {selectedPlan.schedule.enabled && (
                <div className="automation-schedule-body p-0!">
                  {scheduleEntries.length === 0 ? (
                    <EmptyState compact title="还没有执行时间" />
                  ) : (
                    <div className="automation-schedule-times">
                      {scheduleEntries.map((entry, index) => (
                        <Item
                          key={`plan-schedule-${selectedPlan.id}-${index}`}
                          size="sm"
                          className={`automation-schedule-time-row${entry.enabled ? '' : ' is-off'} min-h-11 flex-nowrap gap-2 rounded-none border-0 px-0 py-0`}
                        >
                          <AutomationScheduleTimeField
                            index={index}
                            time={entry.time}
                            disabled={!enabled}
                            onCommit={time => updateScheduleTime(index, time)}
                          />
                          <ItemActions className="ml-auto">
                            <Switch
                              checked={entry.enabled}
                              onCheckedChange={nextEnabled => updateScheduleEntryEnabled(index, nextEnabled)}
                              disabled={!enabled}
                              aria-label={`${entry.time} 启用`}
                              size="sm"
                            />
                            {scheduleEntries.length > 1 ? (
                              <Button
                                type="button"
                                size="icon"
                                variant="ghost"
                                onClick={() => updateScheduleEntries(removeScheduleEntry(scheduleEntries, index))}
                                disabled={!enabled}
                                className="automation-schedule-row-remove hover:text-destructive"
                                aria-label={`删除 ${entry.time}`}
                                title="删除时间"
                              >
                                <X size={16} strokeWidth={2.2} aria-hidden="true" />
                              </Button>
                            ) : <span className="automation-schedule-row-remove-placeholder" aria-hidden="true" />}
                          </ItemActions>
                        </Item>
                      ))}
                    </div>
                  )}
                  <div className="automation-schedule-timezone">
                    <span>每日 04:00 刷新游戏日</span>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="automation-schedule-add"
                      onClick={addScheduleTime}
                      disabled={!enabled || scheduleEntries.length >= MAX_SCHEDULE_ENTRIES}
                      title={scheduleEntries.length >= MAX_SCHEDULE_ENTRIES ? `最多 ${MAX_SCHEDULE_ENTRIES} 个执行时间` : '新增时间'}
                      aria-label="新增执行时间"
                    >
                      <Plus size={20} aria-hidden="true" />
                    </Button>
                  </div>
                </div>
              )}
            </div>

            {visibleChain.length > 0 && (
              <div className="automation-plan-section">
                <div className="automation-plan-section-heading">
                  <span>链进度</span>
                  {chainForPlan?.currentProfileIndex !== null && chainForPlan?.currentProfileIndex !== undefined && (
                    <span className="automation-plan-section-count">
                      {chainForPlan.currentProfileIndex + 1}/{chainForPlan.profiles.length}
                    </span>
                  )}
                </div>
                <ul className="automation-plan-chain">
                  {visibleChain.map(({ profile, steps }) => (
                    <ChainProfileRow
                      key={profile.profileId}
                      profile={profile}
                      steps={steps}
                      isRunning={Boolean(chainForPlan)}
                      isCurrent={profile.profileId === runningProfileId}
                    />
                  ))}
                </ul>
              </div>
            )}
          </div>

          <div className="automation-side-card-footer automation-plan-footer">
            {chainForPlan ? (
              <Button
                type="button"
                variant={isStoppingPlan ? 'secondary' : 'destructive'}
                onClick={onStopPlan}
                disabled={isStoppingPlan}
                aria-busy={isStoppingPlan || undefined}
                className="flex-1 justify-center whitespace-nowrap"
              >
                {isStoppingPlan
                  ? <><LoaderCircle className="animate-spin" aria-hidden="true" />正在终止</>
                  : '终止链'}
              </Button>
            ) : submittingPlanId ? (
              <Button
                type="button"
                disabled
                aria-busy
                className="flex-1 justify-center whitespace-nowrap"
              >
                <LoaderCircle className="animate-spin" aria-hidden="true" />
                正在启动
              </Button>
            ) : (
              <Button
                type="button"
                onClick={() => void handleRunPlan(selectedPlan.id)}
                disabled={!enabled || planProfiles.length === 0}
                className="flex-1 justify-center whitespace-nowrap"
              >
                运行计划
              </Button>
            )}
          </div>
        </>
      ) : (
        <div className="automation-plan-empty">
          <EmptyState
            compact
            title="还没有运行计划"
            description="新建计划后可以选择按顺序执行的配置"
          />
          <Button
            type="button"
            onClick={() => void handleCreatePlan()}
            disabled={!enabled || creating}
            className="justify-center"
          >
            {creating
              ? <><LoaderCircle className="animate-spin" aria-hidden="true" />正在创建</>
              : <><Plus size={16} aria-hidden="true" />新建计划</>}
          </Button>
        </div>
      )}

      <ConfirmAlertDialog
        isOpen={deleteOpen}
        onClose={() => setDeleteOpen(false)}
        onConfirm={handleDeletePlan}
        title="删除运行计划"
        message={selectedPlan
          ? `删除计划「${selectedPlan.name}」？执行配置与账户数据不受影响。`
          : undefined}
        confirmText="删除计划"
      />

      <DialogFrame
        open={renameOpen}
        onOpenChange={setRenameOpen}
        title="重命名运行计划"
        description="只修改计划展示名称，配置顺序、定时与当前进度不受影响。"
      >
        <DialogBody className="flex flex-col gap-2">
          <Label htmlFor="automation-plan-rename">计划名称</Label>
          <Input
            id="automation-plan-rename"
            value={planName}
            maxLength={64}
            autoFocus
            onChange={(event) => setPlanName(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Enter') return
              event.preventDefault()
              handleRename()
            }}
          />
        </DialogBody>
        <DialogFrameFooter>
          <Button type="button" variant="secondary" size="sm" onClick={() => setRenameOpen(false)}>
            取消
          </Button>
          <Button
            type="button"
            size="sm"
            disabled={!planName.trim()}
            onClick={handleRename}
          >
            保存名称
          </Button>
        </DialogFrameFooter>
      </DialogFrame>
    </Card>
  )
}
