import { useCallback, useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { Download, LoaderCircle, RefreshCw, Square } from 'lucide-react'
import { Button } from '@/shared/ui/button'
import { Field, FieldLabel } from '@/shared/ui/field'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/shared/ui/tooltip'
import { notify, SETTINGS_UPDATE_NOTICE_ID } from '@/shared/notifications'
import { LPN_VERSION } from '@/shared/lib/appVersion'
import { publishResourceInvalidation } from '@/features/resource-invalidation'
import {
  cancelMaintenanceUpdate,
  checkMaintenanceUpdate,
  getMaintenanceDiagnostics,
  refreshReferenceData,
  saveUpdateChannel,
  startCoreUpdateJob,
  startResourceUpdateJob,
} from '../api'
import { ConfigFieldSelect } from './ConfigFieldControls'
import {
  resolveCoreChannel,
  SETTINGS_REFERENCE_DATA_SCOPES,
} from '../model/updateCommandPolicy'
import {
  formatCoreDisplayVersion,
  formatMaintenanceUpdateTooltip,
  isMaintenanceTerminalStage,
  maintenanceTargetOfKind,
  normalizeMaintenanceJob,
  type MaintenanceDiagnostics,
  type MaintenanceJob,
  type MaintenanceUpdateTarget,
  type ReferenceDataState,
} from '../model/maintenanceUpdates'
import {
  CORE_UPDATE_CHANNEL_LABELS,
  CORE_UPDATE_CHANNELS,
} from '../types'
import type { CoreUpdateChannel } from '../types'
import { useSettingsVersion } from '../hooks/useSettingsVersion'

const CORE_CHANNEL_OPTIONS = CORE_UPDATE_CHANNELS.map(value => ({
  value,
  label: CORE_UPDATE_CHANNEL_LABELS[value],
}))

const formatTime = (value: string | null | undefined) => (
  value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '未知'
)

const describeReferenceData = (
  data: ReferenceDataState | null | undefined,
): { readonly text: string; readonly warning: boolean } => {
  if (!data || data.status === 'missing') {
    return data?.lastError
      ? { text: '上次获取失败', warning: true }
      : { text: '未获取', warning: false }
  }
  if (data.status === 'ready') {
    return { text: data.updatedAt ? formatTime(data.updatedAt) : '已缓存', warning: false }
  }
  const updatedAt = data.updatedAt ? formatTime(data.updatedAt) : ''
  if (data.status === 'refreshing') {
    return {
      text: updatedAt ? `刷新中 · ${updatedAt}` : '刷新中…',
      warning: false,
    }
  }
  const label = data.lastError ? '上次刷新失败' : '已过期'
  return {
    text: updatedAt ? `${label} · ${updatedAt}` : label,
    warning: true,
  }
}

interface RowUpdateCheck {
  readonly available: boolean
  readonly latestVersion?: string
}

type RowUpdateChecks = Partial<Record<MaintenanceUpdateTarget, RowUpdateCheck>>

interface ActiveUpdate {
  readonly target: MaintenanceUpdateTarget
  readonly jobId: string | null
  readonly progressPercent?: number
  readonly canceling: boolean
}

function ProgressRing({ percent }: { percent: number }) {
  const clamped = Math.max(0, Math.min(100, percent))
  const radius = 7.5
  const circumference = 2 * Math.PI * radius
  const offset = circumference * (1 - clamped / 100)

  return (
    <svg viewBox="0 0 18 18" className="size-4.5 -rotate-90" aria-hidden="true">
      <circle cx="9" cy="9" r={radius} fill="none" strokeWidth="2" className="stroke-border" />
      <circle
        cx="9"
        cy="9"
        r={radius}
        fill="none"
        strokeWidth="2"
        strokeLinecap="round"
        strokeDasharray={circumference}
        strokeDashoffset={offset}
        className="stroke-primary"
      />
    </svg>
  )
}

interface UpdateSlotProps {
  readonly available: boolean
  readonly label: string
  readonly updating: boolean
  readonly progressPercent?: number
  readonly canCancel: boolean
  readonly canceling: boolean
  readonly disabled: boolean
  readonly onUpdate: () => void
  readonly onCancel: () => void
}

function UpdateSlot({
  available,
  label,
  updating,
  progressPercent,
  canCancel,
  canceling,
  disabled,
  onUpdate,
  onCancel,
}: UpdateSlotProps) {
  if (updating) {
    const interactive = canCancel && !canceling
    const statusLabel = canceling
      ? '正在取消更新…'
      : !canCancel
        ? progressPercent !== undefined ? `更新中 ${progressPercent}%` : '更新中…'
        : progressPercent !== undefined
          ? `更新中 ${progressPercent}%，点击取消更新`
          : '更新中，点击取消更新'
    const buttonClassName = interactive
      ? 'group/update-slot relative inline-flex size-[26px] shrink-0 items-center justify-center rounded-md p-1 text-primary transition-colors outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50'
      : 'relative inline-flex size-[26px] shrink-0 items-center justify-center rounded-md p-1 text-primary transition-colors outline-none disabled:opacity-50'
    const ringClassName = interactive
      ? 'absolute inset-0 flex items-center justify-center transition-opacity group-hover/update-slot:opacity-0 group-focus-visible/update-slot:opacity-0'
      : 'absolute inset-0 flex items-center justify-center'

    return (
      <Tooltip>
        <TooltipTrigger
          render={(
            <button
              type="button"
              onClick={onCancel}
              disabled={!interactive}
              aria-label={statusLabel}
              aria-busy={canceling || undefined}
              className={buttonClassName}
            >
              <span className={ringClassName} aria-hidden="true">
                {progressPercent !== undefined
                  ? <ProgressRing percent={progressPercent} />
                  : <LoaderCircle className="size-4.5 animate-spin" />}
              </span>
              {interactive && (
                <span
                  className="absolute inset-0 flex items-center justify-center opacity-0 transition-opacity group-hover/update-slot:opacity-100 group-focus-visible/update-slot:opacity-100"
                  aria-hidden="true"
                >
                  <Square className="size-4.5" fill="currentColor" />
                </span>
              )}
            </button>
          )}
        />
        <TooltipContent>{statusLabel}</TooltipContent>
      </Tooltip>
    )
  }

  if (!available) {
    return <span className="size-[26px] shrink-0" aria-hidden="true" />
  }

  return (
    <Tooltip>
      <TooltipTrigger
        render={(
          <button
            type="button"
            onClick={onUpdate}
            disabled={disabled}
            aria-label={label}
            className="inline-flex size-[26px] shrink-0 items-center justify-center rounded-md p-1 text-primary transition-colors outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50"
          >
            <Download className="size-4.5" aria-hidden="true" />
          </button>
        )}
      />
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  )
}

function UpdateSettingRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Field orientation="horizontal" className="min-h-11 gap-3.5">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <FieldLabel className="text-sm font-medium whitespace-nowrap text-foreground">{label}</FieldLabel>
      </div>
      <div className="flex min-w-48 flex-1 items-center justify-end gap-2 sm:max-w-72">
        {children}
      </div>
    </Field>
  )
}

export default function ComponentUpdatePanel() {
  const { version: versionInfo, reload: reloadVersion } = useSettingsVersion()
  const [diagnostics, setDiagnostics] = useState<MaintenanceDiagnostics | null>(null)
  const [channelSaving, setChannelSaving] = useState(false)
  const [checking, setChecking] = useState(false)
  const [refreshingReference, setRefreshingReference] = useState(false)
  const [checks, setChecks] = useState<RowUpdateChecks>({})
  const [activeUpdate, setActiveUpdate] = useState<ActiveUpdate | null>(null)
  const [coreVersionOverride, setCoreVersionOverride] = useState<string | null>(null)
  const [resourceVersionOverride, setResourceVersionOverride] = useState<string | null>(null)
  const activeUpdateRef = useRef<ActiveUpdate | null>(null)
  const finishedJobIdRef = useRef<string | null>(null)
  const versionRefreshTokenRef = useRef(0)

  useEffect(() => {
    activeUpdateRef.current = activeUpdate
  }, [activeUpdate])

  const refreshDiagnostics = useCallback(async () => {
    try {
      const result = await getMaintenanceDiagnostics()
      if (!result.success || !result.data) return null
      setDiagnostics(result.data)
      return result.data
    } catch {
      return null
    }
  }, [])

  const handleJobFinished = useCallback(async (
    target: MaintenanceUpdateTarget,
    job: MaintenanceJob,
    current: MaintenanceDiagnostics,
  ) => {
    if (finishedJobIdRef.current === job.id) return
    finishedJobIdRef.current = job.id
    setActiveUpdate(previous => {
      if (!previous) return previous
      if (previous.jobId === job.id) return null
      if (previous.jobId === null && previous.target === target) return null
      return previous
    })

    if (job.stage === 'succeeded') {
      if (target === 'core') {
        const nextCore = formatCoreDisplayVersion(
          job.version || job.runtimeVersion || current.coreActive?.version,
        )
        if (nextCore) setCoreVersionOverride(nextCore)
        const nextResource = current.resourceActive?.version
        if (nextResource) setResourceVersionOverride(nextResource)
        setChecks(previous => ({
          ...previous,
          core: { available: false },
          resource: { available: false },
        }))
        notify('MaaCore 已更新，资源已同步', 'success', { id: SETTINGS_UPDATE_NOTICE_ID })
      } else {
        const nextResource = job.version || current.resourceActive?.version
        if (nextResource) setResourceVersionOverride(nextResource)
        setChecks(previous => ({
          ...previous,
          resource: { available: false },
        }))
        notify('游戏资源已更新', 'success', { id: SETTINGS_UPDATE_NOTICE_ID })
      }

      const refreshToken = versionRefreshTokenRef.current + 1
      versionRefreshTokenRef.current = refreshToken
      void reloadVersion()
      void refreshDiagnostics().then(refreshed => {
        if (!refreshed || versionRefreshTokenRef.current !== refreshToken) return
        if (target === 'core') {
          const refreshedCore = refreshed.coreActive?.version
          if (refreshedCore) setCoreVersionOverride(formatCoreDisplayVersion(refreshedCore))
          const refreshedResource = refreshed.resourceActive?.version
          if (refreshedResource) {
            setResourceVersionOverride(refreshedResource)
          }
        } else {
          const refreshedResource = refreshed.resourceActive?.version
          if (refreshedResource) {
            setResourceVersionOverride(refreshedResource)
          }
        }
      })
      return
    }

    if (job.stage === 'failed') {
      notify(`更新失败: ${job.error?.message || '未知错误'}`, 'error', { id: SETTINGS_UPDATE_NOTICE_ID })
      return
    }

    if (job.stage === 'canceled') {
      notify('更新已取消', 'info', { id: SETTINGS_UPDATE_NOTICE_ID })
    }
  }, [refreshDiagnostics, reloadVersion])

  useEffect(() => {
    let cancelled = false
    void (async () => {
      const current = await refreshDiagnostics()
      if (cancelled || !current || !current.active || !current.lastJob) return
      const job = current.lastJob
      if (isMaintenanceTerminalStage(job.stage)) return
      const target = maintenanceTargetOfKind(job.kind)
      if (!target) return
      setActiveUpdate(previous => {
        if (previous) {
          if (previous.jobId === job.id) {
            return { ...previous, progressPercent: job.progressPercent }
          }
          return previous
        }
        return {
          target,
          jobId: job.id,
          progressPercent: job.progressPercent,
          canceling: false,
        }
      })
    })()
    return () => {
      cancelled = true
    }
  }, [refreshDiagnostics])

  useEffect(() => {
    const jobId = activeUpdate?.jobId
    const target = activeUpdate?.target
    if (!jobId || !target) return
    let stopped = false
    let timer: number | null = null

    const poll = async () => {
      const current = await refreshDiagnostics()
      if (stopped) return
      if (current) {
        const job = current.lastJob
        if (job && job.id === jobId) {
          if (isMaintenanceTerminalStage(job.stage)) {
            await handleJobFinished(target, job, current)
            return
          }
          setActiveUpdate(previous => (
            previous && previous.jobId === jobId
              ? { ...previous, progressPercent: job.progressPercent }
              : previous
          ))
          timer = window.setTimeout(() => { void poll() }, 2000)
          return
        }
        if (!current.active && job && job.id !== jobId && isMaintenanceTerminalStage(job.stage)) {
          setActiveUpdate(previous => (
            previous && previous.jobId === jobId ? null : previous
          ))
          return
        }
      }
      timer = window.setTimeout(() => { void poll() }, 2000)
    }

    timer = window.setTimeout(() => { void poll() }, 2000)
    return () => {
      stopped = true
      if (timer !== null) window.clearTimeout(timer)
    }
  }, [activeUpdate?.jobId, activeUpdate?.target, refreshDiagnostics, handleJobFinished])

  const installedCoreChannel = resolveCoreChannel(versionInfo?.core)
  const coreChannel: CoreUpdateChannel = versionInfo?.updateChannels?.core ?? installedCoreChannel
  const resourceActiveVersion = diagnostics?.resourceActive?.version ?? versionInfo?.resourceActive?.version
  const coreVersionText = coreVersionOverride || versionInfo?.core || '—'
  const resourceVersionText = resourceVersionOverride
    ?? resourceActiveVersion
    ?? (versionInfo?.resource?.lastUpdated
      ? formatTime(versionInfo.resource.lastUpdated)
      : '由资源源提供')

  const busy = checking || activeUpdate !== null || channelSaving
  const updatingTarget = activeUpdate?.target ?? null
  const referenceStatus = describeReferenceData(diagnostics?.referenceData)

  const handleRefreshReferenceData = async () => {
    if (refreshingReference) return
    setRefreshingReference(true)
    try {
      const result = await refreshReferenceData()
      if (!result.success || !result.data) {
        notify(`参考数据刷新失败: ${result.message || '未知错误'}`, 'error', { id: SETTINGS_UPDATE_NOTICE_ID })
        return
      }
      const next = result.data
      setDiagnostics(previous => (
        previous
          ? { ...previous, referenceData: next }
          : { active: false, lastJob: null, coreActive: null, resourceActive: null, referenceData: next }
      ))
      if (next.status === 'ready') {
        notify('参考数据已刷新', 'success', { id: SETTINGS_UPDATE_NOTICE_ID })
      } else {
        notify(
          `参考数据刷新失败: ${next.lastError || '部分数据源不可用'}`,
          'error',
          { id: SETTINGS_UPDATE_NOTICE_ID },
        )
      }
      if (next.updatedAt || next.gamedata.updatedAt || next.penguin.updatedAt) {
        publishResourceInvalidation({
          resources: SETTINGS_REFERENCE_DATA_SCOPES,
          cause: 'reference-data',
        })
      }
    } catch (error) {
      notify(
        `参考数据刷新失败: ${error instanceof Error ? error.message : '未知错误'}`,
        'error',
        { id: SETTINGS_UPDATE_NOTICE_ID },
      )
    } finally {
      setRefreshingReference(false)
    }
  }

  const handleChannelChange = async (next: string) => {
    if (next !== 'stable' && next !== 'beta' && next !== 'alpha') return
    setChannelSaving(true)
    try {
      const result = await saveUpdateChannel('core', next)
      if (!result.success) {
        notify(`更新渠道保存失败: ${result.message || '未知错误'}`, 'error')
        return
      }
      notify('更新渠道已保存', 'success')
      await reloadVersion()
    } finally {
      setChannelSaving(false)
    }
  }

  const handleCheckUpdates = async () => {
    if (busy) return
    setChecking(true)
    try {
      const result = await checkMaintenanceUpdate()
      if (!result.success || !result.data) {
        notify(`检查更新失败: ${result.message || '未知错误'}`, 'error', { id: SETTINGS_UPDATE_NOTICE_ID })
        return
      }
      const { core, resource } = result.data
      setChecks({
        core: core.error
          ? undefined
          : { available: core.available, ...(core.latestVersion ? { latestVersion: core.latestVersion } : {}) },
        resource: resource.error
          ? undefined
          : { available: resource.available, ...(resource.latestVersion ? { latestVersion: resource.latestVersion } : {}) },
      })
      const errors: string[] = []
      if (core.error) errors.push(`MaaCore：${core.error}`)
      if (resource.error) errors.push(`游戏资源：${resource.error}`)
      if (errors.length > 0) {
        notify(`检查更新失败：${errors.join('；')}`, 'error', { id: SETTINGS_UPDATE_NOTICE_ID })
        return
      }
      const available: string[] = []
      if (core.available) {
        available.push(core.latestVersion ? `MaaCore ${formatCoreDisplayVersion(core.latestVersion)}` : 'MaaCore')
      }
      if (resource.available) {
        available.push(resource.latestVersion ? `游戏资源 ${resource.latestVersion}` : '游戏资源')
      }
      if (available.length > 0) {
        notify(`发现可用更新：${available.join('、')}`, 'success', { id: SETTINGS_UPDATE_NOTICE_ID })
      } else {
        notify('已是最新版本', 'success', { id: SETTINGS_UPDATE_NOTICE_ID })
      }
    } catch (error) {
      notify(
        `检查更新失败: ${error instanceof Error ? error.message : '未知错误'}`,
        'error',
        { id: SETTINGS_UPDATE_NOTICE_ID },
      )
    } finally {
      setChecking(false)
    }
  }

  const handleStartUpdate = async (target: MaintenanceUpdateTarget) => {
    if (busy) return
    finishedJobIdRef.current = null
    versionRefreshTokenRef.current += 1
    setActiveUpdate({ target, jobId: null, canceling: false })
    try {
      const result = target === 'core'
        ? await startCoreUpdateJob(coreChannel !== installedCoreChannel ? { channel: coreChannel } : {})
        : await startResourceUpdateJob({})
      if (!result.success) {
        setActiveUpdate(previous => (
          previous && previous.target === target && previous.jobId === null ? null : previous
        ))
        notify(`更新失败: ${result.message || '更新任务提交失败'}`, 'error', { id: SETTINGS_UPDATE_NOTICE_ID })
        return
      }
      const job = normalizeMaintenanceJob(result.data)
      if (!job) {
        setActiveUpdate(previous => (
          previous && previous.target === target && previous.jobId === null ? null : previous
        ))
        notify('更新失败: 更新任务响应格式不正确', 'error', { id: SETTINGS_UPDATE_NOTICE_ID })
        return
      }
      if (isMaintenanceTerminalStage(job.stage)) {
        const current = await refreshDiagnostics()
        await handleJobFinished(target, job, current ?? {
          active: false,
          lastJob: job,
          coreActive: null,
          resourceActive: null,
          referenceData: null,
        })
        return
      }
      setActiveUpdate(previous => (
        previous && previous.target === target && previous.jobId === null
          ? { target, jobId: job.id, progressPercent: job.progressPercent, canceling: false }
          : previous
      ))
    } catch (error) {
      setActiveUpdate(previous => (
        previous && previous.target === target && previous.jobId === null ? null : previous
      ))
      notify(
        `更新失败: ${error instanceof Error ? error.message : '更新任务提交失败'}`,
        'error',
        { id: SETTINGS_UPDATE_NOTICE_ID },
      )
    }
  }

  const handleCancelUpdate = async () => {
    const current = activeUpdateRef.current
    if (!current || !current.jobId || current.canceling) return
    const jobId = current.jobId
    setActiveUpdate(previous => (
      previous && previous.jobId === jobId ? { ...previous, canceling: true } : previous
    ))
    try {
      const result = await cancelMaintenanceUpdate(jobId)
      if (finishedJobIdRef.current === jobId || activeUpdateRef.current?.jobId !== jobId) return
      if (result.success) {
        notify('已请求取消更新，等待停止…', 'info', { id: SETTINGS_UPDATE_NOTICE_ID })
        return
      }
      const code = result.errorInfo?.code
      if (code === 'maintenance.no_active_job' || code === 'maintenance.job_mismatch') {
        const diag = await refreshDiagnostics()
        if (finishedJobIdRef.current === jobId || activeUpdateRef.current?.jobId !== jobId) return
        if (!diag) {
          setActiveUpdate(previous => (
            previous && previous.jobId === jobId ? { ...previous, canceling: false } : previous
          ))
          return
        }
        const job = diag.lastJob
        if (job && job.id === jobId && isMaintenanceTerminalStage(job.stage)) {
          await handleJobFinished(current.target, job, diag)
          return
        }
        if (job && job.id === jobId) {
          setActiveUpdate(previous => (
            previous && previous.jobId === jobId
              ? { ...previous, canceling: false, progressPercent: job.progressPercent }
              : previous
          ))
          return
        }
        setActiveUpdate(previous => (
          previous && previous.jobId === jobId ? null : previous
        ))
        if (!diag.active) void reloadVersion()
        return
      }
      setActiveUpdate(previous => (
        previous && previous.jobId === jobId ? { ...previous, canceling: false } : previous
      ))
      notify(`取消更新失败: ${result.message || '未知错误'}`, 'error', { id: SETTINGS_UPDATE_NOTICE_ID })
    } catch (error) {
      if (finishedJobIdRef.current === jobId || activeUpdateRef.current?.jobId !== jobId) return
      setActiveUpdate(previous => (
        previous && previous.jobId === jobId ? { ...previous, canceling: false } : previous
      ))
      notify(
        `取消更新失败: ${error instanceof Error ? error.message : '未知错误'}`,
        'error',
        { id: SETTINGS_UPDATE_NOTICE_ID },
      )
    }
  }

  return (
    <>
      <UpdateSettingRow label="检查更新">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => { void handleCheckUpdates() }}
          disabled={busy}
          aria-busy={checking || undefined}
        >
          {checking ? '检查中…' : '↻ 立即检查'}
        </Button>
      </UpdateSettingRow>

      <ConfigFieldSelect
        id="settings-core-channel"
        label="MaaCore"
        ariaLabel="MaaCore 更新渠道"
        items={CORE_CHANNEL_OPTIONS}
        value={coreChannel}
        onValueChange={(value) => { void handleChannelChange(value) }}
        disabled={busy}
      />

      <UpdateSettingRow label="MaaCore">
        <UpdateSlot
          available={checks.core?.available === true}
          label={formatMaintenanceUpdateTooltip('core', checks.core?.latestVersion)}
          updating={updatingTarget === 'core'}
          progressPercent={updatingTarget === 'core' ? activeUpdate?.progressPercent : undefined}
          canCancel={updatingTarget === 'core' && Boolean(activeUpdate?.jobId)}
          canceling={updatingTarget === 'core' && activeUpdate?.canceling === true}
          disabled={busy}
          onUpdate={() => { void handleStartUpdate('core') }}
          onCancel={() => { void handleCancelUpdate() }}
        />
        <span className="min-w-0 truncate text-sm text-foreground">{coreVersionText}</span>
      </UpdateSettingRow>

      <UpdateSettingRow label="游戏资源">
        <UpdateSlot
          available={checks.resource?.available === true}
          label={formatMaintenanceUpdateTooltip('resource', checks.resource?.latestVersion)}
          updating={updatingTarget === 'resource'}
          progressPercent={updatingTarget === 'resource' ? activeUpdate?.progressPercent : undefined}
          canCancel={updatingTarget === 'resource' && Boolean(activeUpdate?.jobId)}
          canceling={updatingTarget === 'resource' && activeUpdate?.canceling === true}
          disabled={busy}
          onUpdate={() => { void handleStartUpdate('resource') }}
          onCancel={() => { void handleCancelUpdate() }}
        />
        <span className="min-w-0 truncate text-sm text-foreground">{resourceVersionText}</span>
      </UpdateSettingRow>

      <UpdateSettingRow label="参考数据">
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => { void handleRefreshReferenceData() }}
          disabled={refreshingReference}
          aria-busy={refreshingReference || undefined}
        >
          {refreshingReference
            ? <><LoaderCircle className="animate-spin" aria-hidden="true" />刷新中…</>
            : <><RefreshCw aria-hidden="true" />刷新</>}
        </Button>
        <span className={`min-w-0 truncate text-sm ${referenceStatus.warning ? 'text-warning-text' : 'text-foreground'}`}>
          {referenceStatus.text}
        </span>
      </UpdateSettingRow>

      <UpdateSettingRow label="LPN 版本">
        <span className="min-w-0 truncate text-sm text-foreground">{LPN_VERSION}</span>
      </UpdateSettingRow>
    </>
  )
}
