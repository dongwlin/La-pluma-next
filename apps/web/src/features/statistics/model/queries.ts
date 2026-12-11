import { queryOptions, type Query } from '@tanstack/react-query'
import { unwrapApiResponse } from '@/shared/api'
import { getDropStatistics, getOpenTodayStages, getTodayDrops } from '../api'
import type { DropStatistics } from '../types'
import { statisticsKeys } from './queryKeys'

export type TodayDropsPayload = unknown[] | Record<string, unknown>

export interface OpenTodayStagesPayload {
  open: unknown[]
  closed: unknown[]
}

const previousProfileData =
  <TData>(profileId: string) =>
    (
      previousData: TData | undefined,
      previousQuery: Query<TData, Error, TData, readonly unknown[]> | undefined,
    ) => (previousQuery?.queryKey[2] === profileId ? previousData : undefined)

export const dropStatisticsQueryOptions = (profileId: string, days: number) => queryOptions<
  DropStatistics,
  Error,
  DropStatistics,
  readonly unknown[]
>({
  queryKey: statisticsKeys.query('drops', profileId, days),
  queryFn: async ({ signal }): Promise<DropStatistics> => (
    unwrapApiResponse<DropStatistics>(await getDropStatistics(profileId, days, signal))
  ),
  placeholderData: previousProfileData<DropStatistics>(profileId),
})

export const todayDropsQueryOptions = (profileId: string) => queryOptions({
  queryKey: statisticsKeys.query('today-drops', profileId),
  queryFn: async ({ signal }): Promise<TodayDropsPayload> => (
    unwrapApiResponse<TodayDropsPayload>(await getTodayDrops(profileId, signal))
  ),
})

export const openTodayStagesQueryOptions = (profileId: string) => queryOptions({
  queryKey: statisticsKeys.query('open-stages', profileId),
  queryFn: async ({ signal }): Promise<OpenTodayStagesPayload> => (
    unwrapApiResponse<OpenTodayStagesPayload>(await getOpenTodayStages(profileId, signal))
  ),
})
