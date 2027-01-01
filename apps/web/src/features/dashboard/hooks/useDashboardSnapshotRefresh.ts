import { useCallback, useEffect, useLayoutEffect, useRef } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { usePageVisible } from '@/shared/hooks/usePageVisible'
import { useOnlineStatus } from '@/shared/hooks/useOnlineStatus'
import { useExecutionProfiles } from '@/features/execution-profiles'
import { useResourceInvalidation } from '@/features/resource-invalidation'
import { SETTINGS_REFERENCE_DATA_SCOPES } from '@/features/settings'
import { DASHBOARD_REFRESH_INTERVAL_MS } from '../constants'
import { dashboardKeys } from '../model/queryKeys'
import { dashboardSnapshotRefresher } from '../model/snapshotRefresher'
import { useDashboardStore } from '../store/dashboardStore'

const DASHBOARD_RESOURCE_SCOPES = ['dashboard-snapshot'] as const

export function useDashboardSnapshotRefresh() {
  const client = useQueryClient()
  const { activeProfileId, loadState: profileLoadState } = useExecutionProfiles()
  const profileId = profileLoadState === 'ready' ? activeProfileId : null
  const isOnline = useOnlineStatus()
  const visible = usePageVisible()
  const wasOnlineRef = useRef(isOnline)
  const wasVisibleRef = useRef(visible)
  const observedProfileRef = useRef<string | null>(null)
  const invalidateReadiness = useCallback(() => {
    void client.invalidateQueries({ queryKey: dashboardKeys.resource('readiness') })
  }, [client])

  useLayoutEffect(() => {
    if (!profileId || observedProfileRef.current === profileId) return
    observedProfileRef.current = profileId
    useDashboardStore.getState().adoptProfile(profileId)
    invalidateReadiness()
    if (visible) void dashboardSnapshotRefresher.refresh({ client, profileId, force: true })
  }, [client, invalidateReadiness, profileId, visible])

  const refreshDashboard = useCallback(
    () => {
      invalidateReadiness()
      if (!profileId) return Promise.resolve()
      return dashboardSnapshotRefresher.refresh({ client, profileId, force: true })
    },
    [client, invalidateReadiness, profileId],
  )

  useResourceInvalidation(DASHBOARD_RESOURCE_SCOPES, () => {
    // 文档隐藏时不发起读取；恢复可见时下面的 Effect 会补一次刷新。
    if (!visible || !profileId) return
    invalidateReadiness()
    void dashboardSnapshotRefresher.refresh({ client, profileId, force: true })
  })

  useResourceInvalidation(SETTINGS_REFERENCE_DATA_SCOPES, () => {
    invalidateReadiness()
  })

  useEffect(() => {
    if (!visible || !profileId) {
      wasVisibleRef.current = false
      return
    }
    const resumed = wasVisibleRef.current === false
    wasVisibleRef.current = true
    let disposed = false
    let timer: number | null = null

    const scheduleNextRefresh = () => {
      if (disposed) return
      const lastAttempt = useDashboardStore.getState().lastRefreshAttemptAt
      const elapsed = lastAttempt === null ? DASHBOARD_REFRESH_INTERVAL_MS : Date.now() - lastAttempt
      const delay = Math.max(1000, DASHBOARD_REFRESH_INTERVAL_MS - elapsed)
      timer = window.setTimeout(() => {
        void dashboardSnapshotRefresher.refresh({ client, profileId }).finally(scheduleNextRefresh)
      }, delay)
    }
    const refreshThenSchedule = () => {
      void dashboardSnapshotRefresher.refresh({ client, profileId }).finally(scheduleNextRefresh)
    }
    const cache = useDashboardStore.getState()
    const cacheIsStale = cache.lastRefreshAttemptAt === null
      || Date.now() - cache.lastRefreshAttemptAt >= DASHBOARD_REFRESH_INTERVAL_MS
    // v1 缓存没有活动状态字段：挂载时立即补一次刷新，避免卡片长期停在刷新中。
    const activityStatusMissing = cache.activitySummary.status === undefined

    // 从隐藏恢复时立即刷新，补上隐藏期间错过的周期与失效事件。
    if (resumed || !cache.hasLoaded || cacheIsStale || activityStatusMissing) refreshThenSchedule()
    else scheduleNextRefresh()

    return () => {
      disposed = true
      if (timer !== null) window.clearTimeout(timer)
    }
  }, [client, profileId, visible])

  useEffect(() => {
    if (visible && profileId && isOnline && !wasOnlineRef.current) {
      void dashboardSnapshotRefresher.refresh({ client, profileId, force: true })
    }
    wasOnlineRef.current = isOnline
  }, [client, isOnline, profileId, visible])

  return { refreshDashboard }
}
