import { queryOptions } from '@tanstack/react-query'
import { unwrapApiResponse } from '@/shared/api'
import { getGachaDeviceStatus } from '../api'
import { gachaKeys } from './queryKeys'
import type { GachaDeviceStatus } from '../types'

export const gachaDeviceStatusQueryOptions = () => queryOptions({
  queryKey: gachaKeys.resource('device'),
  queryFn: async ({ signal }): Promise<GachaDeviceStatus> => (
    unwrapApiResponse<GachaDeviceStatus>(await getGachaDeviceStatus(signal))
  ),
  staleTime: 5_000,
  refetchInterval: 15_000,
  retry: false,
})
