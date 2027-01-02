import { defineQueryKeys } from '@/shared/query'

export const MINIGAME_DOMAIN = 'minigame' as const

export const minigameKeys = defineQueryKeys(MINIGAME_DOMAIN)

export type MinigameResource = 'minigames'
