import { queryOptions } from '@tanstack/react-query'
import { unwrapApiResponse } from '@/shared/api'
import { getMiniGames } from '../api'
import { minigameKeys } from './queryKeys'
import type { MiniGameCatalogPayload } from '../types'

export const miniGamesQueryOptions = (profileId: string | null) => queryOptions({
  queryKey: minigameKeys.query('minigames', profileId ?? 'default'),
  queryFn: async ({ signal }): Promise<MiniGameCatalogPayload> => (
    unwrapApiResponse<MiniGameCatalogPayload>(await getMiniGames(profileId ?? undefined, signal))
  ),
  retry: false,
})
