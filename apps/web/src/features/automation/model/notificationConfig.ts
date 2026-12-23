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

export interface NotificationConfig {
  enabled: boolean
  channels: {
    feishu: FeishuConfig
    telegram: TelegramConfig
  }
  [key: string]: unknown
}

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
  },
}

const isRecord = (value: unknown): value is Record<string, unknown> => (
  typeof value === 'object' && value !== null && !Array.isArray(value)
)

const readString = (value: unknown): string => (typeof value === 'string' ? value : '')

const readMsgType = (value: unknown): FeishuConfig['msgType'] => (
  value === 'interactive' || value === 'image' ? value : 'text'
)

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
  },
})

export function normalizeNotificationConfig(value: unknown): NotificationConfig | null {
  if (value === null || value === undefined) return cloneNotificationConfig()
  if (!isRecord(value)) return null
  const channels = isRecord(value.channels) ? value.channels : {}
  const feishu = isRecord(channels.feishu) ? channels.feishu : {}
  const telegram = isRecord(channels.telegram) ? channels.telegram : {}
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
    },
  }
}
