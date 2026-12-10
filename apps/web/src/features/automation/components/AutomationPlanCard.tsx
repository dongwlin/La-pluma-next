import { useCallback, useRef, useState } from 'react'
import { motion, useReducedMotion } from 'framer-motion'
import {
  Circle,
  GripVertical,
  LoaderCircle,
  MoreVertical,
  Plus,
  X,
} from 'lucide-react'
import { ConfirmAlertDialog, DialogBody, DialogFrame, DialogFrameFooter, EmptyState } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/shared/ui/dropdown-menu'
import { Input } from '@/shared/ui/input'
import { Label } from '@/shared/ui/label'
import { Switch } from '@/shared/ui/switch'
import type {
  ExecutionPlan,
  ExecutionPlanPatch,
  ExecutionProfile,
} from '@/features/execution-profiles'
import { useListSorting } from '../hooks/useListSorting'
import { chainProfileStatusLabels } from '../model/chainProfileStatus'
import AutomationChainStatusIcon from './AutomationChainStatusIcon'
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
import type { AutomationChainProgress } from '../model/automationRun'

export interface AutomationPlanCardProps {
  plans: readonly ExecutionPlan[]
  profiles: readonly ExecutionProfile[]
  selectedPlanId: string | null
  locked: boolean
  saving: boolean
  chainProgress: AutomationChainProgress | null
  onSelectPlan: (planId: string) => void
  onCreatePlan: () => Promise<void>
  onDeletePlan: (planId: string) => Promise<boolean>
  onChangePlan: (planId: string, patch: ExecutionPlanPatch) => Promise<void>
  onRunPlan: (planId: string) => Promise<void>
  onStopPlan: () => void
  isStoppingPlan: boolean
  onError: (message: string) => void
}

const failurePolicyItems = [
  { value: 'stop', label: '失败即停止' },
  { value: 'continue', label: '失败后继续' },
]

/**
 * 补齐默认候选项：已存在的时间点不重复加入（暂停项也算已存在），并且不超过
 * 界面上限。否则打开定时的操作会溢出上限，或在暂停项与默认项之间产生重复芯片。
 */
function mergeDefaultScheduleEntries(entries: readonly ScheduleTimeEntry[]): ScheduleTimeEntry[] {
  const occupied = new Set(entries.map(entry => entry.time))
  const merged = [...entries]
  for (const candidate of createDefaultScheduleEntries()) {
    if (merged.length >= MAX_SCHEDULE_ENTRIES) break
    if (occupied.has(candidate.time)) continue
    occupied.add(candidate.time)
    merged.push(candidate)
  }
  return merged
}

export default function AutomationPlanCard({
  plans,
  profiles,
  selectedPlanId,
  locked,
  saving,
  chainProgress,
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
  const [pendingOrder, setPendingOrder] = useState<{
    planId: string
    profileIds: readonly string[]
    sequence: number
  } | null>(null)
  const orderSequenceRef = useRef(0)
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
    // 同一计划可能连续提交两次排序；只有本次提交仍是最后一次时才清除乐观顺序，
    // 否则较早的完成会把较新的待确认顺序提前丢掉。
    const sequence = ++orderSequenceRef.current
    setPendingOrder({ planId, profileIds, sequence })
    await onChangePlan(planId, { profileIds })
    setPendingOrder(current => (current?.sequence === sequence ? null : current))
  }, [onChangePlan, selectedPlan])
  const profileSorting = useListSorting({
    items: planProfiles,
    disabled: !enabled,
    onCommit: commitProfileOrder,
    describeItem: profile => profile.name,
  })
  const chainForPlan = selectedPlan && chainProgress?.planId === selectedPlan.id ? chainProgress : null
  const chainProfiles = chainForPlan?.profiles ?? []
  const chainProfileStatus = (profileId: string) => (
    chainForPlan ? chainProfiles.find(profile => profile.profileId === profileId) ?? null : null
  )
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
      ? mergeDefaultScheduleEntries(scheduleEntries)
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
                <span>配置队列</span>
              </div>
              {profiles.length === 0 ? (
                <EmptyState compact title="还没有执行配置" />
              ) : (
                <>
                  <span className="sr-only" aria-live="polite">{profileSorting.announcement}</span>
                  <ul className="automation-plan-profiles">
                    {profileSorting.displayedItems.map((profile, index) => {
                      const progress = chainProfileStatus(profile.id)
                      return (
                        <motion.li
                          key={profile.id}
                          layout={!shouldReduceMotion}
                          ref={(node) => {
                            profileSorting.registerItem(profile.id, node)
                          }}
                          className={[
                            'automation-plan-profile-row',
                            profileSorting.draggedIndex === index ? 'is-dragging' : '',
                            progress ? 'is-chain-active' : '',
                          ].filter(Boolean).join(' ')}
                          data-chain-status={progress?.status}
                        >
                          {progress ? (
                            <span className="automation-plan-profile-chain" aria-hidden="true">
                              <AutomationChainStatusIcon status={progress.status} />
                            </span>
                          ) : (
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
                          )}
                          <span className="automation-plan-profile-name">{profile.name}</span>
                          {progress && <span className="sr-only">{chainProfileStatusLabels[progress.status]}</span>}
                          <Switch
                            size="sm"
                            checked
                            onCheckedChange={() => toggleProfile(profile.id, false)}
                            disabled={!enabled}
                            aria-label={`${profile.name}参与计划`}
                          />
                        </motion.li>
                      )
                    })}
                    {otherProfiles.map(profile => (
                      <li
                        key={profile.id}
                        className={`automation-plan-profile-row is-excluded${chainForPlan ? ' is-chain-inactive' : ''}`}
                      >
                        <span className="automation-plan-profile-drag" aria-hidden="true">
                          {chainForPlan
                            ? <Circle size={12} strokeWidth={2} />
                            : <GripVertical size={16} strokeWidth={1.8} />}
                        </span>
                        <span className="automation-plan-profile-name">{profile.name}</span>
                        {chainForPlan ? (
                          <span className="sr-only">未参与计划</span>
                        ) : (
                          <Switch
                            size="sm"
                            checked={false}
                            onCheckedChange={() => toggleProfile(profile.id, true)}
                            disabled={!enabled}
                            aria-label={`${profile.name}参与计划`}
                          />
                        )}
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
                  先在“配置队列”里至少选择一个配置，才能启用定时执行。
                </p>
              )}
              {selectedPlan.schedule.enabled && (
                <div className="automation-schedule-chips">
                  {scheduleEntries.length === 0 ? (
                    <EmptyState compact title="还没有执行时间" />
                  ) : (
                    scheduleEntries.map((entry, index) => (
                      <div
                        key={`plan-schedule-${selectedPlan.id}-${index}`}
                        className={`automation-schedule-chip${entry.enabled ? '' : ' is-off'}`}
                      >
                        <AutomationScheduleTimeField
                          index={index}
                          time={entry.time}
                          disabled={!enabled}
                          onCommit={time => updateScheduleTime(index, time)}
                        />
                        <Switch
                          checked={entry.enabled}
                          onCheckedChange={nextEnabled => updateScheduleEntryEnabled(index, nextEnabled)}
                          disabled={!enabled}
                          aria-label={`${entry.time} 启用`}
                          size="sm"
                        />
                        {scheduleEntries.length > 1 && (
                          <Button
                            type="button"
                            size="icon"
                            variant="ghost"
                            onClick={() => updateScheduleEntries(removeScheduleEntry(scheduleEntries, index))}
                            disabled={!enabled}
                            className="automation-schedule-chip-remove hover:text-destructive"
                            aria-label={`删除 ${entry.time}`}
                            title="删除时间"
                          >
                            <X size={13} strokeWidth={2.4} aria-hidden="true" />
                          </Button>
                        )}
                      </div>
                    ))
                  )}
                  <Button
                    type="button"
                    size="icon"
                    variant="outline"
                    className="automation-schedule-chip-add"
                    onClick={addScheduleTime}
                    disabled={!enabled || scheduleEntries.length >= MAX_SCHEDULE_ENTRIES}
                    title={scheduleEntries.length >= MAX_SCHEDULE_ENTRIES ? `最多 ${MAX_SCHEDULE_ENTRIES} 个执行时间` : '新增时间'}
                    aria-label="新增执行时间"
                  >
                    <Plus aria-hidden="true" />
                  </Button>
                </div>
              )}
            </div>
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
                  : '终止'}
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
                开始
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
        description="只修改计划展示名称，配置队列、定时与当前进度不受影响。"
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
