import { defineQueryKeys } from '@/shared/query'

export const EXECUTION_PROFILES_DOMAIN = 'execution-profiles' as const

export const executionProfilesKeys = defineQueryKeys(EXECUTION_PROFILES_DOMAIN)

export type ExecutionProfilesResource = 'document'

export const executionProfilesQueryKey = executionProfilesKeys.resource('document')
