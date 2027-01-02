import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { miniGamesQueryOptions } from '../model/queries'
import { mergeMiniGameEntries } from '../model/miniGameCatalog'

export function useMiniGameCatalog(profileId: string | null) {
  const query = useQuery(miniGamesQueryOptions(profileId))
  const entries = useMemo(
    () => mergeMiniGameEntries(query.data?.entries ?? []),
    [query.data?.entries],
  )
  const clientType = query.data?.clientType ?? 'Official'
  const failureMessage = query.isError
    ? (query.error instanceof Error && query.error.message
        ? query.error.message
        : '小游戏条目读取失败')
    : query.data?.failure?.message ?? null

  return {
    entries,
    clientType,
    failureMessage,
    loading: query.isPending || (query.isFetching && query.isError),
    retry: () => {
      void query.refetch()
    },
  }
}
