import { queryOptions } from '@tanstack/react-query'
import { ApiRequestError, unwrapApiResponse } from '@/shared/api'
import { getExecutionProfiles } from '../api'
import { normalizeExecutionProfilesDocument } from './document'
import { executionProfilesQueryKey } from './queryKeys'

const invalidExecutionProfilesError = () => new ApiRequestError({
  kind: 'contract',
  code: 'INVALID_DOMAIN_PAYLOAD',
  message: '执行配置格式不正确',
  retryable: false,
})

export const executionProfilesQueryOptions = () => queryOptions({
  queryKey: executionProfilesQueryKey,
  queryFn: async ({ signal }) => {
    const payload = unwrapApiResponse<unknown>(await getExecutionProfiles(signal))
    const document = normalizeExecutionProfilesDocument(payload)
    if (!document) throw invalidExecutionProfilesError()
    return document
  },
})
