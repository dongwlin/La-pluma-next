import { queryOptions, type QueryClient } from '@tanstack/react-query'
import { ApiRequestError, unwrapApiResponse } from '@/shared/api'
import { activityQueryOptions, scheduleExecutionQueryOptions } from '@/features/automation'
import {
  openTodayStagesQueryOptions,
  todayDropsQueryOptions,
} from '@/features/statistics'
import { trainingQueueQueryOptions } from '@/features/training'
import {
  getDashboardReadinessDevice,
  getDashboardReadinessDiagnostics,
} from '../api/readiness'
import {
  DASHBOARD_READINESS_POLL_INTERVAL_MS,
  DASHBOARD_READINESS_STALE_TIME_MS,
} from '../constants'
import { dashboardKeys } from './queryKeys'
import type {
  DashboardReadinessDevice,
  DashboardReadinessDiagnostics,
} from './readiness'
import { normalizeDashboardSnapshot, type DashboardBusinessSnapshot } from './snapshot'

const SNAPSHOT_READ_OPTIONS = {
  staleTime: 0,
  retry: false,
} as const

const unwrapSettled = <T,>(result: PromiseSettledResult<T>): T => {
  if (result.status === 'fulfilled') return result.value
  throw result.reason
}

const invalidSnapshotError = () => new ApiRequestError({
  kind: 'contract',
  code: 'INVALID_DOMAIN_PAYLOAD',
  message: '总览快照数据格式不正确',
  retryable: false,
})

/**
 * 并发读取五路业务资源并归一。任一路失败或形状不符都抛出错误，
 * 调用方不得提交部分结果。
 */
export async function readDashboardSnapshot(
  client: QueryClient,
  profileId: string,
): Promise<DashboardBusinessSnapshot> {
  const results = await Promise.allSettled([
    client.fetchQuery({ ...activityQueryOptions(profileId), ...SNAPSHOT_READ_OPTIONS }),
    client.fetchQuery({ ...scheduleExecutionQueryOptions(), ...SNAPSHOT_READ_OPTIONS }),
    client.fetchQuery({ ...trainingQueueQueryOptions(profileId), ...SNAPSHOT_READ_OPTIONS }),
    client.fetchQuery({ ...todayDropsQueryOptions(profileId), ...SNAPSHOT_READ_OPTIONS }),
    client.fetchQuery({ ...openTodayStagesQueryOptions(profileId), ...SNAPSHOT_READ_OPTIONS }),
  ])

  const [activity, scheduleExecution, trainingQueue, todayDrops, openTodayStages] = results
  const snapshot = normalizeDashboardSnapshot({
    activity: unwrapSettled(activity),
    scheduleExecution: unwrapSettled(scheduleExecution),
    trainingQueue: unwrapSettled(trainingQueue),
    todayDrops: unwrapSettled(todayDrops),
    openTodayStages: unwrapSettled(openTodayStages),
  }, profileId)

  if (!snapshot) throw invalidSnapshotError()
  return snapshot
}

/**
 * 协调读取入口。`gcTime: 0` 表示快照不留在 Query 缓存中等待复用：
 * 查询只保证同一时刻最多一次协调读取，成功后立即由 `dashboardStore`
 * 原子提交；`dashboardStore` 仍是唯一展示与持久化来源。
 */
export const dashboardSnapshotQueryOptions = (profileId: string) => queryOptions({
  queryKey: dashboardKeys.query('snapshot', profileId),
  queryFn: ({ client }) => readDashboardSnapshot(client, profileId),
  staleTime: 0,
  gcTime: 0,
  retry: false,
})

export interface DashboardReadinessSnapshot {
  readonly diagnostics: DashboardReadinessDiagnostics
  readonly device: DashboardReadinessDevice
}

export const dashboardReadinessQueryOptions = () => queryOptions({
  queryKey: dashboardKeys.resource('readiness'),
  queryFn: async ({ signal }): Promise<DashboardReadinessSnapshot> => {
    const [diagnostics, device] = await Promise.all([
      getDashboardReadinessDiagnostics(signal),
      getDashboardReadinessDevice(signal),
    ])
    return {
      diagnostics: unwrapApiResponse(diagnostics),
      device: unwrapApiResponse(device),
    }
  },
  staleTime: DASHBOARD_READINESS_STALE_TIME_MS,
  retry: false,
  refetchInterval: (query) => {
    const snapshot = query.state.data
    if (!snapshot) return false
    if (snapshot.diagnostics.active) return DASHBOARD_READINESS_POLL_INTERVAL_MS
    return snapshot.diagnostics.referenceData?.status === 'refreshing'
      ? DASHBOARD_READINESS_POLL_INTERVAL_MS
      : false
  },
})
