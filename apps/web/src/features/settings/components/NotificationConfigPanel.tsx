import { type ReactNode, useCallback, useEffect, useRef, useState } from 'react'
import { LoaderCircle, Send } from 'lucide-react'
import { cn } from 'cn'
import type { ApiResponse } from '@/shared/api'
import { Loading } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { Switch } from '@/shared/ui/switch'
import {
  dismissNotice,
  notify,
  SETTINGS_CONFIG_NOTIFICATION_NOTICE_ID,
  SETTINGS_NOTIFICATION_TEST_NOTICE_ID,
} from '@/shared/notifications'
import { testNotificationChannel } from '../api'
import { useConfigDraftPanel } from '../hooks/useConfigDraftPanel'
import { useSettingsNotificationConfig } from '../hooks/useSettingsNotificationConfig'
import type {
  BarkConfig,
  FeishuConfig,
  NotificationConfig,
  WebhookConfig,
} from '../model/notificationConfig'
import ConfigEditorCard from './ConfigEditorCard'
import { ConfigFieldInput, ConfigFieldSelect } from './ConfigFieldControls'
import NotificationHeadersField from './NotificationHeadersField'
import SwitchSettingRow from './SwitchSettingRow'

const getResponseMessage = (data: Partial<ApiResponse>, fallback: string) =>
  data.message || data.errorInfo?.message || data.error || fallback

const getErrorMessage = (error: unknown, fallback: string) =>
  error instanceof Error && error.message ? error.message : fallback

const MSG_TYPE_OPTIONS = [
  { value: 'text', label: '文本' },
  { value: 'interactive', label: '卡片（interactive）' },
  { value: 'image', label: '图片（image）' },
] as const

const WEBHOOK_METHOD_OPTIONS = [
  { value: 'POST', label: 'POST' },
  { value: 'PUT', label: 'PUT' },
] as const

const BARK_LEVEL_OPTIONS = [
  { value: '', label: '默认' },
  { value: 'active', label: '活跃' },
  { value: 'timeSensitive', label: '时效性' },
  { value: 'passive', label: '静默' },
] as const

type NotificationChannelName = 'feishu' | 'telegram' | 'webhook' | 'bark'

const isFeishuMessageType = (value: string): value is FeishuConfig['msgType'] => (
  value === 'text' || value === 'interactive' || value === 'image'
)

const isWebhookMethod = (value: string): value is WebhookConfig['method'] => (
  value === 'POST' || value === 'PUT'
)

const isBarkLevel = (value: string): value is BarkConfig['level'] => (
  value === '' || value === 'active' || value === 'timeSensitive' || value === 'passive'
)

interface ChannelHeadingProps {
  readonly id: string
  readonly title: string
  readonly switchLabel: string
  readonly enabled: boolean
  readonly disabled: boolean
  readonly onToggle: (enabled: boolean) => void
  readonly action?: ReactNode
}

function ChannelHeading({
  id,
  title,
  switchLabel,
  enabled,
  disabled,
  onToggle,
  action,
}: ChannelHeadingProps) {
  return (
    <div className="flex min-h-11 flex-wrap items-center justify-between gap-3.5">
      <div className="min-w-0">
        <h3 id={`${id}-heading`} className="text-sm leading-snug font-medium text-foreground">{title}</h3>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        {action}
        <Switch
          id={id}
          aria-label={switchLabel}
          checked={enabled}
          onCheckedChange={onToggle}
          disabled={disabled}
        />
      </div>
    </div>
  )
}

export default function NotificationConfigPanel() {
  const {
    config,
    loaded,
    loadError,
    syncState,
    error,
    update,
    getCurrentConfig,
    flush,
    save: saveDraft,
    reload,
  } = useSettingsNotificationConfig()
  const {
    feedback,
    save: saveNotificationConfig,
  } = useConfigDraftPanel({
    label: '通知配置',
    noticeId: SETTINGS_CONFIG_NOTIFICATION_NOTICE_ID,
    loadError,
    syncState,
    error,
    save: saveDraft,
  })
  const [testingChannel, setTestingChannel] = useState<NotificationChannelName | null>(null)
  const mountedRef = useRef(true)
  const testAbortRef = useRef<AbortController | null>(null)
  const retrySaveRef = useRef<() => void>(() => {})

  useEffect(() => {
    mountedRef.current = true
    setTestingChannel(null)
    return () => {
      mountedRef.current = false
      testAbortRef.current?.abort()
      testAbortRef.current = null
    }
  }, [])

  useEffect(() => {
    retrySaveRef.current = () => {
      void saveNotificationConfig()
    }
  }, [saveNotificationConfig])

  useEffect(() => {
    if (syncState !== 'failed' || !error) {
      dismissNotice(SETTINGS_CONFIG_NOTIFICATION_NOTICE_ID)
      return
    }
    notify(`通知配置保存失败: ${error}`, 'error', {
      id: SETTINGS_CONFIG_NOTIFICATION_NOTICE_ID,
      action: { label: '重试保存', onClick: () => { retrySaveRef.current() } },
    })
  }, [error, syncState])

  const updateChannel = <K extends NotificationChannelName>(
    channel: K,
    patch: Partial<NotificationConfig['channels'][K]>,
    immediate = false,
  ) => {
    update((current: NotificationConfig) => ({
      ...current,
      channels: {
        ...current.channels,
        [channel]: { ...current.channels[channel], ...patch },
      } as NotificationConfig['channels'],
    }), immediate)
  }

  const testNotification = useCallback(async (targetChannel: NotificationChannelName) => {
    const current = getCurrentConfig()
    if (!current) return
    const channelConfig = current.channels[targetChannel]
    const controller = new AbortController()
    testAbortRef.current?.abort()
    testAbortRef.current = controller
    setTestingChannel(targetChannel)
    try {
      const data = await testNotificationChannel(targetChannel, { ...channelConfig }, controller.signal)
      if (controller.signal.aborted || !mountedRef.current || testAbortRef.current !== controller) return
      if (data.success) {
        notify(data.message || '测试通知已发送', 'success', { id: SETTINGS_NOTIFICATION_TEST_NOTICE_ID })
      } else {
        notify(getResponseMessage(data, '测试通知失败'), 'error', { id: SETTINGS_NOTIFICATION_TEST_NOTICE_ID })
      }
    } catch (error) {
      if (controller.signal.aborted || !mountedRef.current || testAbortRef.current !== controller) return
      notify(getErrorMessage(error, '测试通知失败'), 'error', { id: SETTINGS_NOTIFICATION_TEST_NOTICE_ID })
    } finally {
      if (testAbortRef.current === controller) {
        testAbortRef.current = null
        if (mountedRef.current) setTestingChannel(null)
      }
    }
  }, [getCurrentConfig])

  const handleRetrySave = () => {
    void saveNotificationConfig()
  }

  const feishu = config.channels.feishu
  const telegram = config.channels.telegram
  const webhook = config.channels.webhook
  const bark = config.channels.bark
  const feishuReady = Boolean(
    feishu.appId.trim() && feishu.appSecret.trim() && (feishu.chatId.trim() || feishu.openId.trim()),
  )
  const telegramReady = Boolean(telegram.botToken.trim() && telegram.chatId.trim())
  const webhookReady = Boolean(webhook.url.trim())
  const barkReady = Boolean(bark.deviceKey.trim())

  const renderTestButton = (channel: NotificationChannelName, ready: boolean) => (
    <Button
      type="button"
      size="sm"
      variant="secondary"
      className="shrink-0"
      onClick={() => void testNotification(channel)}
      disabled={!config.enabled || testingChannel !== null || !ready}
      aria-busy={testingChannel === channel || undefined}
    >
      {testingChannel === channel
        ? <><LoaderCircle className="animate-spin" aria-hidden="true" />发送中</>
        : <><Send size={14} aria-hidden="true" />发送测试消息</>}
    </Button>
  )

  return (
    <ConfigEditorCard
      feedback={feedback}
      onRetryLoad={loadError ? reload : undefined}
      onRetrySave={handleRetrySave}
      onFieldBlur={flush}
    >
      {!loaded ? (
        loadError ? null : <Loading size="sm" text="读取通知配置…" />
      ) : (
        <>
          <SwitchSettingRow
            id="settings-notification-enabled"
            label="启用通知"
            checked={config.enabled}
            onCheckedChange={(enabled) => update((current: NotificationConfig) => ({ ...current, enabled }), true)}
          />

          <section
            aria-labelledby="settings-notification-feishu-heading"
            className={cn('flex min-w-0 flex-col gap-3.5', !config.enabled && 'opacity-60')}
          >
            <ChannelHeading
              id="settings-notification-feishu-enabled"
              title="飞书"
              switchLabel="启用飞书"
              enabled={feishu.enabled}
              disabled={!config.enabled}
              onToggle={(enabled) => updateChannel('feishu', { enabled }, true)}
              action={feishu.enabled && renderTestButton('feishu', feishuReady)}
            />
            {feishu.enabled && (
              <>
                <ConfigFieldInput
                  id="settings-notification-feishu-app-id"
                  label="App ID"
                  value={feishu.appId}
                  onChange={event => updateChannel('feishu', { appId: event.target.value })}
                  placeholder="cli_..."
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-feishu-app-secret"
                  label="App Secret"
                  type="password"
                  value={feishu.appSecret}
                  onChange={event => updateChannel('feishu', { appSecret: event.target.value })}
                  placeholder="应用密钥"
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-feishu-chat-id"
                  label="Chat ID"
                  value={feishu.chatId}
                  onChange={event => updateChannel('feishu', { chatId: event.target.value })}
                  placeholder="oc_...（群聊）"
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-feishu-open-id"
                  label="Open ID（可选）"
                  value={feishu.openId}
                  onChange={event => updateChannel('feishu', { openId: event.target.value })}
                  placeholder="ou_...（私聊）"
                  disabled={!config.enabled}
                />
                <ConfigFieldSelect
                  id="settings-notification-feishu-msg-type"
                  label="消息类型"
                  items={MSG_TYPE_OPTIONS}
                  value={feishu.msgType}
                  onValueChange={(value) => {
                    if (isFeishuMessageType(value)) updateChannel('feishu', { msgType: value }, true)
                  }}
                  disabled={!config.enabled}
                />
              </>
            )}
          </section>

          <div className="border-t border-border" aria-hidden="true" />

          <section
            aria-labelledby="settings-notification-telegram-heading"
            className={cn('flex min-w-0 flex-col gap-3.5', !config.enabled && 'opacity-60')}
          >
            <ChannelHeading
              id="settings-notification-telegram-enabled"
              title="Telegram"
              switchLabel="启用 Telegram"
              enabled={telegram.enabled}
              disabled={!config.enabled}
              onToggle={(enabled) => updateChannel('telegram', { enabled }, true)}
              action={telegram.enabled && renderTestButton('telegram', telegramReady)}
            />
            {telegram.enabled && (
              <>
                <ConfigFieldInput
                  id="settings-notification-telegram-bot-token"
                  label="Bot Token"
                  value={telegram.botToken}
                  onChange={event => updateChannel('telegram', { botToken: event.target.value })}
                  placeholder="Telegram Bot Token"
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-telegram-chat-id"
                  label="Chat ID"
                  value={telegram.chatId}
                  onChange={event => updateChannel('telegram', { chatId: event.target.value })}
                  placeholder="Telegram Chat ID"
                  disabled={!config.enabled}
                />
              </>
            )}
          </section>

          <div className="border-t border-border" aria-hidden="true" />

          <section
            aria-labelledby="settings-notification-webhook-heading"
            className={cn('flex min-w-0 flex-col gap-3.5', !config.enabled && 'opacity-60')}
          >
            <ChannelHeading
              id="settings-notification-webhook-enabled"
              title="通用 Webhook"
              switchLabel="启用通用 Webhook"
              enabled={webhook.enabled}
              disabled={!config.enabled}
              onToggle={(enabled) => updateChannel('webhook', { enabled }, true)}
              action={webhook.enabled && renderTestButton('webhook', webhookReady)}
            />
            {webhook.enabled && (
              <>
                <ConfigFieldInput
                  id="settings-notification-webhook-url"
                  label="Webhook URL"
                  value={webhook.url}
                  onChange={event => updateChannel('webhook', { url: event.target.value })}
                  placeholder="https://..."
                  disabled={!config.enabled}
                />
                <ConfigFieldSelect
                  id="settings-notification-webhook-method"
                  label="请求方法"
                  items={WEBHOOK_METHOD_OPTIONS}
                  value={webhook.method}
                  onValueChange={(value) => {
                    if (isWebhookMethod(value)) updateChannel('webhook', { method: value }, true)
                  }}
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-webhook-secret"
                  label="签名密钥（可选）"
                  type="password"
                  value={webhook.secret}
                  onChange={event => updateChannel('webhook', { secret: event.target.value })}
                  placeholder="HMAC-SHA256 Secret"
                  disabled={!config.enabled}
                />
                <NotificationHeadersField
                  id="settings-notification-webhook-headers"
                  label="自定义请求头（可选）"
                  value={webhook.headers}
                  onChange={(headers) => updateChannel('webhook', { headers })}
                  disabled={!config.enabled}
                />
              </>
            )}
          </section>

          <div className="border-t border-border" aria-hidden="true" />

          <section
            aria-labelledby="settings-notification-bark-heading"
            className={cn('flex min-w-0 flex-col gap-3.5', !config.enabled && 'opacity-60')}
          >
            <ChannelHeading
              id="settings-notification-bark-enabled"
              title="Bark"
              switchLabel="启用 Bark"
              enabled={bark.enabled}
              disabled={!config.enabled}
              onToggle={(enabled) => updateChannel('bark', { enabled }, true)}
              action={bark.enabled && renderTestButton('bark', barkReady)}
            />
            {bark.enabled && (
              <>
                <ConfigFieldInput
                  id="settings-notification-bark-server-url"
                  label="服务端地址"
                  value={bark.serverUrl}
                  onChange={event => updateChannel('bark', { serverUrl: event.target.value })}
                  placeholder="https://api.day.app"
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-bark-device-key"
                  label="Device Key"
                  type="password"
                  value={bark.deviceKey}
                  onChange={event => updateChannel('bark', { deviceKey: event.target.value })}
                  placeholder="Bark Device Key"
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-bark-group"
                  label="分组（可选）"
                  value={bark.group}
                  onChange={event => updateChannel('bark', { group: event.target.value })}
                  placeholder="La Pluma Next"
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-bark-sound"
                  label="提示音（可选）"
                  value={bark.sound}
                  onChange={event => updateChannel('bark', { sound: event.target.value })}
                  placeholder="默认提示音"
                  disabled={!config.enabled}
                />
                <ConfigFieldSelect
                  id="settings-notification-bark-level"
                  label="通知级别"
                  items={BARK_LEVEL_OPTIONS}
                  value={bark.level}
                  onValueChange={(value) => {
                    if (isBarkLevel(value)) updateChannel('bark', { level: value }, true)
                  }}
                  disabled={!config.enabled}
                />
              </>
            )}
          </section>
        </>
      )}
    </ConfigEditorCard>
  )
}
