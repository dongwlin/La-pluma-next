import { defineQueryKeys } from '@/shared/query'

export const GACHA_DOMAIN = 'gacha' as const

export const gachaKeys = defineQueryKeys(GACHA_DOMAIN)

export type GachaResource = 'device'
