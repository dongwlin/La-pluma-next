import { queryOptions } from '@tanstack/react-query'
import {
  ApiRequestError,
  unwrapApiResponse,
  type ApiResponse,
} from '@/shared/api'
import { getPreviewSettings, savePreviewSettings } from '../api'
import type { PreviewConfigDraft } from '../types'
import { ConfigDraftOwner } from './configDraftOwner'
import type { ConfigDraftState, ConfigSaveOutcome, ConfigSnapshot } from './configDraftOwner'
import { DEFAULT_PREVIEW_CONFIG, normalizePreviewConfigDraft } from './configNormalization'
import { settingsKeys } from './queryKeys'

export type PreviewConfigState = ConfigDraftState<PreviewConfigDraft>

export type PreviewConfigSaveOutcome = ConfigSaveOutcome<PreviewConfigDraft>

export type PreviewConfigSnapshot = ConfigSnapshot<PreviewConfigDraft>

export interface PreviewConfigOwnerOptions {
  readonly write?: (config: PreviewConfigDraft) => Promise<ApiResponse<unknown>>
}

export class PreviewConfigOwner extends ConfigDraftOwner<PreviewConfigDraft> {
  constructor(options: PreviewConfigOwnerOptions = {}) {
    super({
      write: (_profileName, config) => (
        options.write
          ? options.write(config)
          : savePreviewSettings(config.defaultMode, config.snapshotIntervalSeconds)
      ),
      normalize: normalizePreviewConfigDraft,
      defaultValue: () => ({ ...DEFAULT_PREVIEW_CONFIG }),
      failureMessage: '保存预览默认配置失败',
    })
  }
}

export const settingsPreviewConfigOwner = new PreviewConfigOwner()

export const previewConfigQueryOptions = (
  owner: PreviewConfigOwner = settingsPreviewConfigOwner,
) => queryOptions({
  queryKey: settingsKeys.query('preview'),
  queryFn: async ({ signal }): Promise<PreviewConfigSnapshot> => {
    const readToken = owner.beginRead()
    const config = normalizePreviewConfigDraft(unwrapApiResponse(await getPreviewSettings(signal)))
    if (!config) {
      throw new ApiRequestError({
        kind: 'contract',
        code: 'INVALID_DOMAIN_PAYLOAD',
        message: '预览默认配置格式不正确',
      })
    }
    return { config, readToken }
  },
})
