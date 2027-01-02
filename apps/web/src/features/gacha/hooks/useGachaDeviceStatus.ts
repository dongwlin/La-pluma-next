import { useQuery } from '@tanstack/react-query'
import { gachaDeviceStatusQueryOptions } from '../model/queries'
import type { GachaDeviceStatus } from '../types'

export function useGachaDeviceStatus(enabled: boolean) {
  const query = useQuery({ ...gachaDeviceStatusQueryOptions(), enabled })
  const errorMessage = query.isError
    ? (query.error instanceof Error && query.error.message ? query.error.message : '设备状态读取失败')
    : query.data?.error ?? null
  return {
    device: (query.data ?? null) as GachaDeviceStatus | null,
    loading: query.isPending || query.isFetching,
    error: errorMessage,
  }
}
