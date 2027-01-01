import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, ChevronRight, LoaderCircle, RefreshCw, TriangleAlert } from 'lucide-react'
import { publishResourceInvalidation } from '@/features/resource-invalidation'
import { SETTINGS_REFERENCE_DATA_SCOPES, type SettingsSectionId } from '@/features/settings'
import { DASHBOARD_READINESS_NOTICE_ID, notify } from '@/shared/notifications'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import { refreshDashboardReferenceData } from '../api/readiness'
import { useDashboardServiceStatus } from '../hooks/useDashboardServiceStatus'
import { dashboardReadinessQueryOptions } from '../model/queries'
import { dashboardKeys } from '../model/queryKeys'
import {
  buildDashboardReadinessChecklistView,
  type DashboardReadinessAction,
  type DashboardReadinessItem,
  type DashboardReadinessStatus,
} from '../model/readiness'
import {
  isDashboardReadinessOnboardingComplete,
  markDashboardReadinessOnboardingComplete,
} from '../model/readinessOnboarding'

const STATUS_PRESENTATION: Record<
  DashboardReadinessStatus,
  { readonly badgeClass: string; readonly iconClass: string; readonly Icon: typeof CheckCircle2; readonly spin?: boolean }
> = {
  ready: {
    badgeClass: 'bg-success/10 text-success-text',
    iconClass: 'status-success',
    Icon: CheckCircle2,
  },
  working: {
    badgeClass: 'bg-primary-soft text-primary-strong',
    iconClass: 'brand-chip',
    Icon: LoaderCircle,
    spin: true,
  },
  pending: {
    badgeClass: 'bg-warning/10 text-warning-text',
    iconClass: 'status-warning',
    Icon: TriangleAlert,
  },
}

interface ReadinessActionButtonProps {
  readonly action: DashboardReadinessAction
  readonly item: DashboardReadinessItem
  readonly referenceRefreshing: boolean
  readonly onOpenSettingsSection: (section: SettingsSectionId) => void
  readonly onRefreshReference: () => void
}

function ReadinessActionButton({
  action,
  item,
  referenceRefreshing,
  onOpenSettingsSection,
  onRefreshReference,
}: ReadinessActionButtonProps) {
  if (action.kind === 'navigate') {
    return (
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="min-h-11 sm:min-h-0"
        onClick={() => onOpenSettingsSection(action.section)}
      >
        {action.label}
        <ChevronRight aria-hidden="true" />
      </Button>
    )
  }
  const busy = referenceRefreshing || item.status === 'working'
  return (
    <Button
      type="button"
      variant="secondary"
      size="sm"
      className="min-h-11 sm:min-h-0"
      disabled={busy}
      aria-busy={busy || undefined}
      onClick={onRefreshReference}
    >
      {busy
        ? <><LoaderCircle className="animate-spin" aria-hidden="true" />刷新中</>
        : <><RefreshCw aria-hidden="true" />{action.label}</>}
    </Button>
  )
}

interface DashboardReadinessChecklistProps {
  readonly onOpenSettingsSection: (section: SettingsSectionId) => void
}

export default function DashboardReadinessChecklist({
  onOpenSettingsSection,
}: DashboardReadinessChecklistProps) {
  const { isAvailable } = useDashboardServiceStatus()
  const queryClient = useQueryClient()
  const [onboardingCompleted, setOnboardingCompleted] = useState(() => (
    isDashboardReadinessOnboardingComplete()
  ))
  const [referenceRefreshing, setReferenceRefreshing] = useState(false)
  const { data, isError, isFetching, refetch } = useQuery({
    ...dashboardReadinessQueryOptions(),
    enabled: isAvailable && !onboardingCompleted,
  })
  const view = data
    ? buildDashboardReadinessChecklistView({
        diagnostics: data.diagnostics,
        device: data.device,
        referenceRefreshing,
      })
    : null
  const complete = view?.complete === true

  useEffect(() => {
    if (!complete || onboardingCompleted) return
    markDashboardReadinessOnboardingComplete()
    setOnboardingCompleted(true)
  }, [complete, onboardingCompleted])

  const skipOnboarding = () => {
    markDashboardReadinessOnboardingComplete()
    setOnboardingCompleted(true)
  }

  const refreshReference = async () => {
    if (referenceRefreshing) return
    const previousReferenceData = data?.diagnostics.referenceData
    setReferenceRefreshing(true)
    try {
      const result = await refreshDashboardReferenceData()
      if (!result.success || !result.data) {
        notify(`参考数据刷新失败：${result.message || '未知错误'}`, 'error', {
          id: DASHBOARD_READINESS_NOTICE_ID,
        })
        return
      }
      const next = result.data
      await queryClient.invalidateQueries({ queryKey: dashboardKeys.resource('readiness') })
      const gameDataRefreshed = next.gamedata.status === 'ready'
        && next.gamedata.updatedAt !== previousReferenceData?.gamedata.updatedAt
      const penguinRefreshed = next.penguin.status === 'ready'
        && next.penguin.updatedAt !== previousReferenceData?.penguin.updatedAt
      if (gameDataRefreshed || penguinRefreshed) {
        publishResourceInvalidation({
          resources: SETTINGS_REFERENCE_DATA_SCOPES,
          cause: 'reference-data',
        })
      }
      if (next.status === 'ready') {
        notify('参考数据已刷新', 'success', { id: DASHBOARD_READINESS_NOTICE_ID })
      } else if (next.status === 'refreshing') {
        notify('参考数据正在后台刷新', 'info', { id: DASHBOARD_READINESS_NOTICE_ID })
      } else {
        notify(`参考数据刷新失败：${next.lastError || '部分数据源不可用'}`, 'error', {
          id: DASHBOARD_READINESS_NOTICE_ID,
        })
      }
    } catch (error) {
      notify(`参考数据刷新失败：${error instanceof Error ? error.message : '未知错误'}`, 'error', {
        id: DASHBOARD_READINESS_NOTICE_ID,
      })
    } finally {
      setReferenceRefreshing(false)
    }
  }

  if (onboardingCompleted || !isAvailable) return null
  if (!view) {
    if (!isError) return null
    return (
      <Card
        className="dashboard-readiness gap-0 p-0!"
        data-dashboard-readiness
        data-dashboard-readiness-error
        aria-label="环境就绪清单"
      >
        <div className="flex min-w-0 items-center justify-between gap-3 px-3.5 py-3 sm:px-4">
          <div className="min-w-0">
            <h2 className="text-base font-semibold text-foreground">环境准备</h2>
            <p className="mt-0.5 text-xs leading-5 text-muted-foreground">读取环境就绪状态失败</p>
          </div>
          <div className="flex items-center gap-1.5">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="min-h-11 sm:min-h-0"
              onClick={skipOnboarding}
            >
              跳过
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              className="min-h-11 sm:min-h-0"
              disabled={isFetching}
              aria-busy={isFetching || undefined}
              onClick={() => { void refetch() }}
            >
              {isFetching
                ? <><LoaderCircle className="animate-spin" aria-hidden="true" />重试中</>
                : <><RefreshCw aria-hidden="true" />重试</>}
            </Button>
          </div>
        </div>
      </Card>
    )
  }
  if (view.complete) return null

  return (
    <Card className="dashboard-readiness gap-0 p-0!" data-dashboard-readiness aria-label="环境就绪清单">
      <div className="dashboard-readiness-header">
        <h2 className="text-base font-semibold text-foreground tabular-nums">{view.progressLabel}</h2>
        <div className="flex items-center gap-1.5">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="min-h-11 sm:min-h-0"
            onClick={skipOnboarding}
          >
            跳过
          </Button>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            className="min-h-11 sm:min-h-0"
            disabled={isFetching}
            aria-busy={isFetching || undefined}
            onClick={() => { void refetch() }}
          >
            {isFetching
              ? <><LoaderCircle className="animate-spin" aria-hidden="true" />检查中</>
              : <><RefreshCw aria-hidden="true" />重新检查</>}
          </Button>
        </div>
      </div>
      <div className="dashboard-readiness-list">
        {view.items.map((item) => {
          const presentation = STATUS_PRESENTATION[item.status]
          const StatusIcon = presentation.Icon
          return (
            <div
              key={item.id}
              className="dashboard-readiness-item"
              data-readiness-check={item.id}
              data-readiness-status={item.status}
            >
              <span className={`dashboard-readiness-icon ${presentation.iconClass}`} aria-hidden="true">
                <StatusIcon
                  className={presentation.spin ? 'animate-spin' : undefined}
                  size={16}
                  strokeWidth={2}
                />
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex min-w-0 flex-wrap items-center gap-2">
                  <span className="text-sm font-semibold text-foreground">{item.title}</span>
                  <Badge variant="secondary" className={presentation.badgeClass}>
                    {item.statusLabel}
                  </Badge>
                </div>
                <p className="mt-1 wrap-break-word text-xs leading-5 text-muted-foreground">
                  {item.detail}
                </p>
                {item.actions.length > 0 && (
                  <div className="mt-2 flex flex-wrap items-center gap-2">
                    {item.actions.map(action => (
                      <ReadinessActionButton
                        key={`${item.id}-${action.kind}-${action.label}`}
                        action={action}
                        item={item}
                        referenceRefreshing={referenceRefreshing}
                        onOpenSettingsSection={onOpenSettingsSection}
                        onRefreshReference={() => { void refreshReference() }}
                      />
                    ))}
                  </div>
                )}
              </div>
            </div>
          )
        })}
      </div>
    </Card>
  )
}
