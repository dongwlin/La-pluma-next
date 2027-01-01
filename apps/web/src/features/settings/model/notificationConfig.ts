import { getErrorMessage, isAbortError } from '@/shared/api'
import {
  USER_CONFIG_KEYS,
  USER_CONFIG_PENDING_KEYS,
  type ConfigCommitResult,
  type ConfigLoadResult,
  type ConfigPersistenceAdapter,
} from '@/features/user-config'
import { getNotificationConfig, saveNotificationConfig } from '../api'

export const NOTIFICATION_CONFIG_KEY = USER_CONFIG_KEYS.notifications
export const NOTIFICATION_CONFIG_PENDING_KEY = USER_CONFIG_PENDING_KEYS[USER_CONFIG_KEYS.notifications]
export const NOTIFICATION_CONFIG_DRAFT_KEY = 'notificationConfigDraft'
export const NOTIFICATION_CONFIG_COMMIT_DELAY_MS = 300

const FALLBACK_ERROR_MESSAGE = '暂时无法连接服务器'

export interface FeishuConfig {
  enabled: boolean
  appId: string
  appSecret: string
  chatId: string
  openId: string
  msgType: 'text' | 'interactive' | 'image'
  [key: string]: unknown
}

export interface TelegramConfig {
  enabled: boolean
  botToken: string
  chatId: string
  [key: string]: unknown
}

export interface WebhookConfig {
  enabled: boolean
  url: string
  method: 'POST' | 'PUT'
  secret: string
  headers: Record<string, string>
  [key: string]: unknown
}

export type BarkLevel = '' | 'active' | 'timeSensitive' | 'passive'

export interface BarkConfig {
  enabled: boolean
  serverUrl: string
  deviceKey: string
  group: string
  sound: string
  level: BarkLevel
  [key: string]: unknown
}

export interface NotificationConfig {
  enabled: boolean
  channels: {
    feishu: FeishuConfig
    telegram: TelegramConfig
    webhook: WebhookConfig
    bark: BarkConfig
  }
  [key: string]: unknown
}

const DEFAULT_BARK_SERVER_URL = 'https://api.day.app'
const DEFAULT_BARK_GROUP = 'La Pluma Next'

export const emptyNotificationConfig: NotificationConfig = {
  enabled: false,
  channels: {
    feishu: {
      enabled: false,
      appId: '',
      appSecret: '',
      chatId: '',
      openId: '',
      msgType: 'text',
    },
    telegram: {
      enabled: false,
      botToken: '',
      chatId: '',
    },
    webhook: {
      enabled: false,
      url: '',
      method: 'POST',
      secret: '',
      headers: {},
    },
    bark: {
      enabled: false,
      serverUrl: DEFAULT_BARK_SERVER_URL,
      deviceKey: '',
      group: DEFAULT_BARK_GROUP,
      sound: '',
      level: '',
    },
  },
}

const isRecord = (value: unknown): value is Record<string, unknown> => (
  typeof value === 'object' && value !== null && !Array.isArray(value)
)

const readString = (value: unknown): string => (typeof value === 'string' ? value : '')

const readMsgType = (value: unknown): FeishuConfig['msgType'] => (
  value === 'interactive' || value === 'image' ? value : 'text'
)

const readWebhookMethod = (value: unknown): WebhookConfig['method'] => (
  typeof value === 'string' && value.trim().toUpperCase() === 'PUT' ? 'PUT' : 'POST'
)

const readBarkLevel = (value: unknown): BarkConfig['level'] => (
  value === 'active' || value === 'timeSensitive' || value === 'passive' ? value : ''
)

const readBarkServerUrl = (value: unknown): string => (
  typeof value === 'string' ? value.trim().replace(/\/+$/, '') : DEFAULT_BARK_SERVER_URL
)

const readBarkGroup = (value: unknown): string => (
  typeof value === 'string' ? value.trim() : DEFAULT_BARK_GROUP
)

const readHeaders = (value: unknown): Record<string, string> => {
  if (!isRecord(value)) return {}
  const headers: Record<string, string> = {}
  for (const [key, headerValue] of Object.entries(value)) {
    if (typeof headerValue !== 'string') continue
    const normalizedKey = key.trim()
    if (!normalizedKey) continue
    headers[normalizedKey] = headerValue
  }
  return headers
}

export const cloneNotificationConfig = (
  config: NotificationConfig = emptyNotificationConfig,
): NotificationConfig => ({
  ...config,
  enabled: Boolean(config.enabled),
  channels: {
    ...config.channels,
    feishu: {
      ...config.channels?.feishu,
      enabled: Boolean(config.channels?.feishu?.enabled),
      appId: config.channels?.feishu?.appId || '',
      appSecret: config.channels?.feishu?.appSecret || '',
      chatId: config.channels?.feishu?.chatId || '',
      openId: config.channels?.feishu?.openId || '',
      msgType: readMsgType(config.channels?.feishu?.msgType),
    },
    telegram: {
      ...config.channels?.telegram,
      enabled: Boolean(config.channels?.telegram?.enabled),
      botToken: config.channels?.telegram?.botToken || '',
      chatId: config.channels?.telegram?.chatId || '',
    },
    webhook: {
      ...config.channels?.webhook,
      enabled: Boolean(config.channels?.webhook?.enabled),
      url: config.channels?.webhook?.url || '',
      method: readWebhookMethod(config.channels?.webhook?.method),
      secret: config.channels?.webhook?.secret || '',
      headers: readHeaders(config.channels?.webhook?.headers),
    },
    bark: {
      ...config.channels?.bark,
      enabled: Boolean(config.channels?.bark?.enabled),
      serverUrl: typeof config.channels?.bark?.serverUrl === 'string'
        ? config.channels.bark.serverUrl
        : DEFAULT_BARK_SERVER_URL,
      deviceKey: config.channels?.bark?.deviceKey || '',
      group: typeof config.channels?.bark?.group === 'string'
        ? config.channels.bark.group
        : DEFAULT_BARK_GROUP,
      sound: config.channels?.bark?.sound || '',
      level: readBarkLevel(config.channels?.bark?.level),
    },
  },
})

export function normalizeNotificationConfig(value: unknown): NotificationConfig | null {
  if (value === null || value === undefined) return cloneNotificationConfig()
  if (!isRecord(value)) return null
  const channels = isRecord(value.channels) ? value.channels : {}
  const feishu = isRecord(channels.feishu) ? channels.feishu : {}
  const telegram = isRecord(channels.telegram) ? channels.telegram : {}
  const webhook = isRecord(channels.webhook) ? channels.webhook : {}
  const bark = isRecord(channels.bark) ? channels.bark : {}
  return {
    ...value,
    enabled: Boolean(value.enabled),
    channels: {
      ...channels,
      feishu: {
        ...feishu,
        enabled: Boolean(feishu.enabled),
        appId: readString(feishu.appId),
        appSecret: readString(feishu.appSecret),
        chatId: readString(feishu.chatId),
        openId: readString(feishu.openId),
        msgType: readMsgType(feishu.msgType),
      },
      telegram: {
        ...telegram,
        enabled: Boolean(telegram.enabled),
        botToken: readString(telegram.botToken),
        chatId: readString(telegram.chatId),
      },
      webhook: {
        ...webhook,
        enabled: Boolean(webhook.enabled),
        url: readString(webhook.url),
        method: readWebhookMethod(webhook.method),
        secret: readString(webhook.secret),
        headers: readHeaders(webhook.headers),
      },
      bark: {
        ...bark,
        enabled: Boolean(bark.enabled),
        serverUrl: readBarkServerUrl(bark.serverUrl),
        deviceKey: readString(bark.deviceKey),
        group: readBarkGroup(bark.group),
        sound: readString(bark.sound).trim(),
        level: readBarkLevel(bark.level),
      },
    },
  }
}

function readStorage(): Storage | null {
  if (typeof localStorage === 'undefined') return null
  try {
    return localStorage
  } catch {
    return null
  }
}

function readLocalDraft(): NotificationConfig | null {
  const storage = readStorage()
  if (!storage) return null
  let stored: string | null
  try {
    stored = storage.getItem(NOTIFICATION_CONFIG_DRAFT_KEY)
  } catch {
    return null
  }
  if (stored === null) return null
  let parsed: unknown
  try {
    parsed = JSON.parse(stored)
  } catch {
    parsed = null
  }
  const config = isRecord(parsed) ? normalizeNotificationConfig(parsed) : null
  if (config) return config
  try {
    storage.removeItem(NOTIFICATION_CONFIG_DRAFT_KEY)
  } catch {
    return null
  }
  return null
}

function writeLocalDraft(draft: NotificationConfig): void {
  const storage = readStorage()
  if (!storage) return
  try {
    storage.setItem(NOTIFICATION_CONFIG_DRAFT_KEY, JSON.stringify(cloneNotificationConfig(draft)))
  } catch {
    return
  }
}

const describeError = (error: unknown): string => (
  error instanceof Error && error.message ? error.message : FALLBACK_ERROR_MESSAGE
)

export const notificationConfigAdapter: ConfigPersistenceAdapter<
  NotificationConfig,
  NotificationConfig
> = {
  key: NOTIFICATION_CONFIG_KEY,
  pendingKey: NOTIFICATION_CONFIG_PENDING_KEY,
  commitDelayMs: NOTIFICATION_CONFIG_COMMIT_DELAY_MS,

  encodeDraft(draft) {
    return cloneNotificationConfig(draft)
  },

  decodeDraft: normalizeNotificationConfig,

  readLocalDraft,

  writeLocalDraft,

  async commit(wire): Promise<ConfigCommitResult> {
    try {
      const result = await saveNotificationConfig(wire)
      if (!result.success) return { ok: false, message: getErrorMessage(result) }
      return { ok: true }
    } catch (error) {
      return { ok: false, message: describeError(error) }
    }
  },

  async fetch({ signal }): Promise<ConfigLoadResult> {
    try {
      const result = await getNotificationConfig(signal)
      if (!result.success) return { ok: false, message: getErrorMessage(result) }
      return { ok: true, payload: result.data }
    } catch (error) {
      if (isAbortError(error)) throw error
      return { ok: false, message: describeError(error) }
    }
  },
}
