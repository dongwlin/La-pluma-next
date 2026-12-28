import { queryOptions } from '@tanstack/react-query'
import {
  ApiRequestError,
  isRecord,
  unwrapApiResponse,
} from '@/shared/api'
import { getVersion } from '../api'
import { settingsKeys } from './queryKeys'
import {
  CLI_UPDATE_CHANNELS,
  CORE_UPDATE_CHANNELS,
} from '../types'
import type {
  CliUpdateChannel,
  CoreUpdateChannel,
  UpdateChannels,
} from '../types'

export interface MaaResourceInfo {
  lastUpdated: string | null
  modifiedAt: string | null
  ageDays: number | null
  status: 'current' | 'stale' | 'unknown'
  message: string
}

export interface MaaVersionInfo {
  cli: string
  core: string
  raw: string
  resource?: MaaResourceInfo
  resourceActive?: { version: string }
  updateChannels?: UpdateChannels
}

const RESOURCE_STATUSES = ['current', 'stale', 'unknown'] as const

const describeContractFailure = (message: string): ApiRequestError => new ApiRequestError({
  kind: 'contract',
  code: 'INVALID_DOMAIN_PAYLOAD',
  message,
})

const normalizeResourceInfo = (value: unknown): MaaResourceInfo | undefined => {
  if (!isRecord(value)) return undefined

  const status = typeof value.status === 'string'
    && (RESOURCE_STATUSES as readonly string[]).includes(value.status)
    ? value.status as MaaResourceInfo['status']
    : 'unknown'

  return {
    lastUpdated: typeof value.lastUpdated === 'string' ? value.lastUpdated : null,
    modifiedAt: typeof value.modifiedAt === 'string' ? value.modifiedAt : null,
    ageDays: typeof value.ageDays === 'number' ? value.ageDays : null,
    status,
    message: typeof value.message === 'string' ? value.message : '',
  }
}

const normalizeResourceActive = (value: unknown): { version: string } | undefined => {
  if (!isRecord(value) || typeof value.version !== 'string' || !value.version.trim()) return undefined
  return { version: value.version }
}

const normalizeUpdateChannels = (value: unknown): UpdateChannels | undefined => {
  if (!isRecord(value)) return undefined
  const core = typeof value.core === 'string'
    && (CORE_UPDATE_CHANNELS as readonly string[]).includes(value.core)
    ? value.core as CoreUpdateChannel
    : null
  const cli = typeof value.cli === 'string'
    && (CLI_UPDATE_CHANNELS as readonly string[]).includes(value.cli)
    ? value.cli as CliUpdateChannel
    : null
  if (!core || !cli) return undefined
  return { core, cli }
}

/** 只接受页面展示所需的已知字段；坏载荷返回 null 交给 Query 作为 contract 失败。 */
export const normalizeMaaVersionInfo = (value: unknown): MaaVersionInfo | null => {
  if (!isRecord(value)) return null
  if (typeof value.cli !== 'string' || typeof value.core !== 'string' || typeof value.raw !== 'string') {
    return null
  }

  const resource = normalizeResourceInfo(value.resource)
  const resourceActive = normalizeResourceActive(value.resourceActive)
  const updateChannels = normalizeUpdateChannels(value.updateChannels)
  return {
    cli: value.cli,
    core: value.core,
    raw: value.raw,
    ...(resource ? { resource } : {}),
    ...(resourceActive ? { resourceActive } : {}),
    ...(updateChannels ? { updateChannels } : {}),
  }
}

export const versionQueryOptions = () => queryOptions({
  queryKey: settingsKeys.query('version'),
  queryFn: async ({ signal }): Promise<MaaVersionInfo> => {
    const info = normalizeMaaVersionInfo(unwrapApiResponse(await getVersion(signal)))
    if (!info) throw describeContractFailure('版本信息格式不正确')
    return info
  },
})
