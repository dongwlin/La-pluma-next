import { queryOptions } from '@tanstack/react-query'
import {
  ApiRequestError,
  unwrapApiResponse,
  type ApiResponse,
} from '@/shared/api'
import { getOperatorIdentitySnapshot, saveOperatorIdentity } from '../api'
import type { OperatorDirectoryEntry } from '../api'
import type { OperatorIdentityDraft } from '../types'
import { ConfigDraftOwner } from './configDraftOwner'
import type { ConfigDraftState, ConfigSaveOutcome, ConfigSnapshot } from './configDraftOwner'
import { DEFAULT_OPERATOR_IDENTITY, normalizeOperatorIdentityDraft } from './configNormalization'
import { settingsKeys } from './queryKeys'

export type OperatorIdentityState = ConfigDraftState<OperatorIdentityDraft>

export type OperatorIdentitySaveOutcome = ConfigSaveOutcome<OperatorIdentityDraft>

export interface OperatorIdentitySnapshot extends ConfigSnapshot<OperatorIdentityDraft> {
  readonly operators: OperatorDirectoryEntry[]
}

export interface OperatorIdentityOwnerOptions {
  readonly write?: (identity: OperatorIdentityDraft) => Promise<ApiResponse<unknown>>
}

export class OperatorIdentityOwner extends ConfigDraftOwner<OperatorIdentityDraft> {
  constructor(options: OperatorIdentityOwnerOptions = {}) {
    super({
      write: (_profileName, config) => options.write ? options.write(config) : saveOperatorIdentity(config),
      normalize: normalizeOperatorIdentityDraft,
      defaultValue: () => ({ ...DEFAULT_OPERATOR_IDENTITY }),
      failureMessage: '保存个人名片失败',
    })
  }
}

export const settingsOperatorIdentityOwner = new OperatorIdentityOwner()

export const operatorIdentityQueryOptions = (
  owner: OperatorIdentityOwner = settingsOperatorIdentityOwner,
) => queryOptions({
  queryKey: settingsKeys.query('identity'),
  queryFn: async ({ signal }): Promise<OperatorIdentitySnapshot> => {
    const readToken = owner.beginRead()
    const snapshot = unwrapApiResponse(await getOperatorIdentitySnapshot(signal))
    const config = normalizeOperatorIdentityDraft(snapshot)
    if (!config) {
      throw new ApiRequestError({
        kind: 'contract',
        code: 'INVALID_DOMAIN_PAYLOAD',
        message: '个人名片格式不正确',
      })
    }
    return { config, operators: snapshot.operators, readToken }
  },
})
