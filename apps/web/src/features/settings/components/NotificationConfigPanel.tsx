import { useCallback, useEffect, useRef, useState } from 'react'
import { LoaderCircle, Send } from 'lucide-react'
import { cn } from 'cn'
import type { ApiResponse } from '@/shared/api'
import { InlineAlert, Loading } from '@/shared/components'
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
import type { FeishuConfig, NotificationConfig, TelegramConfig } from '../model/notificationConfig'
import ConfigEditorCard from './ConfigEditorCard'
import { ConfigFieldInput, ConfigFieldSelect } from './ConfigFieldControls'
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

const isFeishuMessageType = (value: string): value is FeishuConfig['msgType'] => (
  value === 'text' || value === 'interactive' || value === 'image'
)

interface ChannelHeadingProps {
  readonly id: string
  readonly title: string
  readonly description: string
  readonly switchLabel: string
  readonly enabled: boolean
  readonly disabled: boolean
  readonly onToggle: (enabled: boolean) => void
}

function ChannelHeading({
  id,
  title,
  description,
  switchLabel,
  enabled,
  disabled,
  onToggle,
}: ChannelHeadingProps) {
  return (
    <div className="flex min-h-11 items-center justify-between gap-3.5">
      <div className="min-w-0">
        <h3 id={`${id}-heading`} className="text-sm leading-snug font-medium text-foreground">{title}</h3>
        <p className="text-xs leading-5 text-muted-foreground">{description}</p>
      </div>
      <Switch
        id={id}
        aria-label={switchLabel}
        checked={enabled}
        onCheckedChange={onToggle}
        disabled={disabled}
      />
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
  const [testingChannel, setTestingChannel] = useState<'feishu' | 'telegram' | null>(null)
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

  const updateFeishu = (patch: Partial<FeishuConfig>, immediate = false) => {
    update((current: NotificationConfig) => ({
      ...current,
      channels: {
        ...current.channels,
        feishu: { ...current.channels.feishu, ...patch },
      },
    }), immediate)
  }

  const updateTelegram = (patch: Partial<TelegramConfig>, immediate = false) => {
    update((current: NotificationConfig) => ({
      ...current,
      channels: {
        ...current.channels,
        telegram: { ...current.channels.telegram, ...patch },
      },
    }), immediate)
  }

  const testNotification = useCallback(async (targetChannel: 'feishu' | 'telegram') => {
    const current = getCurrentConfig()
    if (!current) return
    const channelConfig = targetChannel === 'feishu' ? current.channels.feishu : current.channels.telegram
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
  const feishuReady = Boolean(
    feishu.appId.trim() && feishu.appSecret.trim() && (feishu.chatId.trim() || feishu.openId.trim()),
  )
  const telegramReady = Boolean(telegram.botToken.trim() && telegram.chatId.trim())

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
              description="企业自建应用机器人（主渠道）"
              switchLabel="启用飞书"
              enabled={feishu.enabled}
              disabled={!config.enabled}
              onToggle={(enabled) => updateFeishu({ enabled }, true)}
            />
            {feishu.enabled && (
              <>
                <ConfigFieldInput
                  id="settings-notification-feishu-app-id"
                  label="App ID"
                  value={feishu.appId}
                  onChange={event => updateFeishu({ appId: event.target.value })}
                  placeholder="cli_..."
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-feishu-app-secret"
                  label="App Secret"
                  type="password"
                  value={feishu.appSecret}
                  onChange={event => updateFeishu({ appSecret: event.target.value })}
                  placeholder="应用密钥"
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-feishu-chat-id"
                  label="Chat ID"
                  value={feishu.chatId}
                  onChange={event => updateFeishu({ chatId: event.target.value })}
                  placeholder="oc_...（群聊）"
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-feishu-open-id"
                  label="Open ID（可选）"
                  value={feishu.openId}
                  onChange={event => updateFeishu({ openId: event.target.value })}
                  placeholder="ou_...（私聊）"
                  disabled={!config.enabled}
                />
                <ConfigFieldSelect
                  id="settings-notification-feishu-msg-type"
                  label="消息类型"
                  items={MSG_TYPE_OPTIONS}
                  value={feishu.msgType}
                  onValueChange={(value) => {
                    if (isFeishuMessageType(value)) updateFeishu({ msgType: value }, true)
                  }}
                  disabled={!config.enabled}
                />
              </>
            )}
            {config.enabled && feishu.enabled && !feishuReady && (
              <InlineAlert tone="warning" showIcon={false}>飞书凭据不完整，不会发送</InlineAlert>
            )}
            <div className="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                size="sm"
                variant="secondary"
                onClick={() => void testNotification('feishu')}
                disabled={!config.enabled || testingChannel !== null || !feishuReady}
                aria-busy={testingChannel === 'feishu' || undefined}
              >
                {testingChannel === 'feishu'
                  ? <><LoaderCircle className="animate-spin" aria-hidden="true" />发送中</>
                  : <><Send size={14} aria-hidden="true" />发送测试消息</>}
              </Button>
            </div>
          </section>

          <div className="border-t border-border" aria-hidden="true" />

          <section
            aria-labelledby="settings-notification-telegram-heading"
            className={cn('flex min-w-0 flex-col gap-3.5', !config.enabled && 'opacity-60')}
          >
            <ChannelHeading
              id="settings-notification-telegram-enabled"
              title="Telegram"
              description="出站 Bot API，不接入站内命令"
              switchLabel="启用 Telegram"
              enabled={telegram.enabled}
              disabled={!config.enabled}
              onToggle={(enabled) => updateTelegram({ enabled }, true)}
            />
            {telegram.enabled && (
              <>
                <ConfigFieldInput
                  id="settings-notification-telegram-bot-token"
                  label="Bot Token"
                  value={telegram.botToken}
                  onChange={event => updateTelegram({ botToken: event.target.value })}
                  placeholder="Telegram Bot Token"
                  disabled={!config.enabled}
                />
                <ConfigFieldInput
                  id="settings-notification-telegram-chat-id"
                  label="Chat ID"
                  value={telegram.chatId}
                  onChange={event => updateTelegram({ chatId: event.target.value })}
                  placeholder="Telegram Chat ID"
                  disabled={!config.enabled}
                />
              </>
            )}
            {config.enabled && telegram.enabled && !telegramReady && (
              <InlineAlert tone="warning" showIcon={false}>Telegram 凭据不完整，不会发送</InlineAlert>
            )}
            <div className="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                size="sm"
                variant="secondary"
                onClick={() => void testNotification('telegram')}
                disabled={!config.enabled || testingChannel !== null || !telegramReady}
                aria-busy={testingChannel === 'telegram' || undefined}
              >
                {testingChannel === 'telegram'
                  ? <><LoaderCircle className="animate-spin" aria-hidden="true" />发送中</>
                  : <><Send size={14} aria-hidden="true" />发送测试消息</>}
              </Button>
            </div>
          </section>
        </>
      )}
    </ConfigEditorCard>
  )
}
