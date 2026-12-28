import { useCallback, useEffect, useRef, useState } from 'react'
import { LoaderCircle } from 'lucide-react'
import { InlineAlert } from '@/shared/components'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Field, FieldContent, FieldDescription, FieldLabel } from '@/shared/ui/field'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/shared/ui/select'
import { notify } from '@/shared/notifications'
import {
  getMaintenanceDiagnostics,
  saveUpdateChannel,
  startCoreUpdateJob,
  startResourceUpdateJob,
} from '../api'
import { resolveCoreChannel } from '../model/updateCommandPolicy'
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

function jobActive(stage: unknown): boolean {
  return typeof stage === 'string' && !['succeeded', 'failed'].includes(stage)
}

export default function ComponentUpdatePanel() {
  const { version: versionInfo, reload: reloadVersion } = useSettingsVersion()
  const [diagnostics, setDiagnostics] = useState<Record<string, unknown> | null>(null)
  const [channelSaving, setChannelSaving] = useState(false)
  const [action, setAction] = useState<'core' | 'resources' | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const pollRef = useRef<number | null>(null)

  const refreshDiagnostics = useCallback(async () => {
    try {
      const result = await getMaintenanceDiagnostics()
      if (result.success && result.data) setDiagnostics(result.data as Record<string, unknown>)
      return result.success ? result.data as Record<string, unknown> : null
    } catch {
      return null
    }
  }, [])

  useEffect(() => {
    void refreshDiagnostics()
    return () => {
      if (pollRef.current !== null) window.clearTimeout(pollRef.current)
    }
  }, [refreshDiagnostics])

  const lastJob = diagnostics && diagnostics.lastJob && typeof diagnostics.lastJob === 'object'
    ? diagnostics.lastJob as Record<string, unknown>
    : null
  const active = diagnostics?.active === true || jobActive(lastJob?.stage)
  const running = active || action !== null

  const pollUntilFinished = useCallback(async (startingAction: 'core' | 'resources') => {
    for (let attempt = 0; attempt < 300; attempt += 1) {
      await new Promise(resolve => { pollRef.current = window.setTimeout(resolve, 2000) })
      const current = await refreshDiagnostics()
      if (!current) continue
      const job = current.lastJob && typeof current.lastJob === 'object' ? current.lastJob as Record<string, unknown> : null
      const stillActive = current.active === true || jobActive(job?.stage)
      if (stillActive) continue
      if (job?.stage === 'failed') {
        const error = job.error && typeof job.error === 'object' ? job.error as Record<string, unknown> : null
        const message = typeof error?.message === 'string' ? error.message : '更新失败'
        setActionError(message)
        notify(`更新失败: ${message}`, 'error')
      } else if (job?.stage === 'succeeded') {
        notify(startingAction === 'core' ? 'MaaCore 已更新，资源已同步' : '游戏资源已更新', 'success')
      }
      setAction(null)
      await reloadVersion()
      return
    }
    setAction(null)
  }, [refreshDiagnostics, reloadVersion])

  const installedCoreChannel = resolveCoreChannel(versionInfo?.core)
  const coreChannel: CoreUpdateChannel = versionInfo?.updateChannels?.core ?? installedCoreChannel
  const resourceActive = diagnostics && diagnostics.resourceActive && typeof diagnostics.resourceActive === 'object'
    ? diagnostics.resourceActive as Record<string, unknown>
    : null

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

  const runUpdate = async (kind: 'core' | 'resources') => {
    if (running) return
    setAction(kind)
    setActionError(null)
    try {
      const result = kind === 'core'
        ? await startCoreUpdateJob(coreChannel !== installedCoreChannel ? { channel: coreChannel } : {})
        : await startResourceUpdateJob({})
      if (!result.success) {
        setAction(null)
        setActionError(result.message || '更新任务提交失败')
        notify(`更新失败: ${result.message || '更新任务提交失败'}`, 'error')
        return
      }
      notify(kind === 'core' ? 'Core 更新任务已受理' : '资源更新任务已受理', 'info')
      await pollUntilFinished(kind)
    } catch (error) {
      setAction(null)
      const message = error instanceof Error ? error.message : '更新任务提交失败'
      setActionError(message)
      notify(message, 'error')
    }
  }

  return (
    <>
      <Field orientation="horizontal" className="min-h-11 gap-3.5">
        <FieldContent className="gap-0.5">
          <FieldLabel htmlFor="settings-core-channel" className="text-sm font-medium text-foreground">MaaCore</FieldLabel>
          {versionInfo && <FieldDescription className="text-sm text-muted-foreground">{versionInfo.core}</FieldDescription>}
        </FieldContent>
        <Select
          items={CORE_CHANNEL_OPTIONS}
          value={coreChannel}
          onValueChange={(value, details) => { if (details.reason !== 'none' && value !== null) void handleChannelChange(value) }}
          disabled={channelSaving || running}
        >
          <SelectTrigger id="settings-core-channel" aria-label="MaaCore 更新渠道" className="min-w-0 flex-1 sm:max-w-72">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {CORE_CHANNEL_OPTIONS.map(item => (
              <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>

      <Field orientation="horizontal" className="min-h-11 gap-3.5">
        <FieldContent className="gap-0.5">
          <FieldLabel className="text-sm font-medium text-foreground">游戏资源</FieldLabel>
          <FieldDescription className="text-sm text-muted-foreground">
            {resourceActive && typeof resourceActive.version === 'string'
              ? `版本 ${resourceActive.version}`
              : versionInfo?.resource?.lastUpdated
                ? formatTime(versionInfo.resource.lastUpdated)
                : '由资源源提供'}
          </FieldDescription>
        </FieldContent>
        <Badge
          variant="ghost"
          className={`shrink-0 ${resourceActive ? 'status-success' : 'status-warning'}`}
        >
          {resourceActive ? '资源已就绪' : '未观测到在线资源版本'}
        </Badge>
      </Field>

      {lastJob && (
        <p role="status" className="text-xs leading-5 text-muted-foreground">
          最近任务：{String(lastJob.kind ?? '')} · 阶段 {String(lastJob.stage ?? '')}
          {typeof lastJob.version === 'string' && lastJob.version ? ` · 版本 ${lastJob.version}` : ''}
          {typeof lastJob.finishedAt === 'string' && lastJob.finishedAt ? ` · ${formatTime(lastJob.finishedAt)}` : ''}
        </p>
      )}
      {actionError && (
        <InlineAlert tone="error" className="text-xs [&_[data-slot=alert-description]]:text-xs">
          {actionError}
        </InlineAlert>
      )}

      <div className="flex min-h-11 flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:justify-end">
        <Button
          onClick={() => void runUpdate('core')}
          disabled={running || channelSaving}
          aria-busy={action === 'core' || undefined}
          variant="outline"
          size="sm"
          className="w-full sm:w-auto"
        >
          {action === 'core'
            ? <><LoaderCircle className="animate-spin" aria-hidden="true" />更新中</>
            : '更新 MaaCore'}
        </Button>
        <Button
          onClick={() => void runUpdate('resources')}
          disabled={running || channelSaving}
          aria-busy={action === 'resources' || undefined}
          variant="outline"
          size="sm"
          className="w-full sm:w-auto"
        >
          {action === 'resources'
            ? <><LoaderCircle className="animate-spin" aria-hidden="true" />更新中</>
            : '更新资源'}
        </Button>
      </div>
      <p className="text-xs leading-5 text-tertiary">
        更新任务会在服务进程内重载 Core 与资源；失败时保留旧版本或进入 Core 不可用降级态。Web 不提供取消在线更新任务。
      </p>
    </>
  )
}
