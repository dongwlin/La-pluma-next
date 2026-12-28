import { useCallback, useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { LoaderCircle, Save, Send } from 'lucide-react'
import type { ApiResponse } from '@/shared/api'
import { InlineAlert, Loading } from '@/shared/components'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import { Field, FieldDescription, FieldLabel } from '@/shared/ui/field'
import { Input } from '@/shared/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/shared/ui/select'
import { Switch } from '@/shared/ui/switch'
import { dismissNotice, notify } from '@/shared/notifications'
import { saveNotificationConfig, testNotificationChannel } from '../api'
import {
  cloneNotificationConfig,
  type FeishuConfig,
  type NotificationConfig,
  type TelegramConfig,
} from '../model/notificationConfig'
import { notificationConfigQueryOptions } from '../model/queries'

const getResponseMessage = (data: Partial<ApiResponse>, fallback: string) =>
  data.message || data.errorInfo?.message || data.error || fallback

const getErrorMessage = (error: unknown, fallback: string) =>
  error instanceof Error && error.message ? error.message : fallback

const LOAD_NOTICE_ID = 'automation-notification-load'
const TEST_NOTICE_ID = 'automation-notification-test'
const SAVE_NOTICE_ID = 'automation-notification-save'

const MSG_TYPE_OPTIONS = [
  { value: 'text', label: '文本' },
  { value: 'interactive', label: '卡片（interactive）' },
  { value: 'image', label: '图片（image）' },
]

export default function NotificationSettings() {
  const queryClient = useQueryClient()
  const configQuery = useQuery(notificationConfigQueryOptions())
  const [config, setConfig] = useState<NotificationConfig>(() => cloneNotificationConfig())
  const [saving, setSaving] = useState(false)
  const [testingChannel, setTestingChannel] = useState<'feishu' | 'telegram' | null>(null)
  const [dirty, setDirty] = useState(false)
  const draftRevisionRef = useRef(0)
  const committedRevisionRef = useRef(0)
  const mountedRef = useRef(true)
  const testAbortRef = useRef<AbortController | null>(null)

  const refetchConfig = configQuery.refetch
  const loading = configQuery.isPending
  const loadError = configQuery.isError
    ? getErrorMessage(configQuery.error, '加载通知配置失败')
    : null

  useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
      testAbortRef.current?.abort()
    }
  }, [])

  useEffect(() => {
    if (!configQuery.data) return
    if (draftRevisionRef.current !== committedRevisionRef.current) return
    setConfig(cloneNotificationConfig(configQuery.data))
    setDirty(false)
  }, [configQuery.data])

  useEffect(() => {
    if (!loadError) {
      dismissNotice(LOAD_NOTICE_ID)
      return
    }
    notify(loadError, 'error', {
      id: LOAD_NOTICE_ID,
      action: { label: '重新加载', onClick: () => { void refetchConfig() } },
    })
  }, [refetchConfig, loadError])

  const updateConfig = (updater: (current: NotificationConfig) => NotificationConfig) => {
    draftRevisionRef.current += 1
    setDirty(true)
    setConfig(updater)
  }

  const updateFeishu = (patch: Partial<FeishuConfig>) => {
    updateConfig(current => ({
      ...current,
      channels: {
        ...current.channels,
        feishu: { ...current.channels.feishu, ...patch },
      },
    }))
  }

  const updateTelegram = (patch: Partial<TelegramConfig>) => {
    updateConfig(current => ({
      ...current,
      channels: {
        ...current.channels,
        telegram: { ...current.channels.telegram, ...patch },
      },
    }))
  }

  const saveConfig = async () => {
    const snapshot = cloneNotificationConfig(config)
    const revisionSnapshot = draftRevisionRef.current
    setSaving(true)
    try {
      const data = await saveNotificationConfig(snapshot)
      if (data.success) {
        queryClient.setQueryData(notificationConfigQueryOptions().queryKey, snapshot)
        if (revisionSnapshot === draftRevisionRef.current) {
          committedRevisionRef.current = revisionSnapshot
          setDirty(false)
        }
        if (mountedRef.current) notify(data.message || '通知配置已保存', 'success', { id: SAVE_NOTICE_ID })
      } else if (mountedRef.current) {
        notify(getResponseMessage(data, '通知配置保存失败'), 'error', { id: SAVE_NOTICE_ID })
      }
    } catch (error) {
      if (mountedRef.current) notify(getErrorMessage(error, '通知配置保存失败'), 'error', { id: SAVE_NOTICE_ID })
    } finally {
      if (mountedRef.current) setSaving(false)
    }
  }

  const testNotification = useCallback(async (channel: 'feishu' | 'telegram') => {
    const channelConfig = channel === 'feishu' ? config.channels.feishu : config.channels.telegram
    const controller = new AbortController()
    testAbortRef.current?.abort()
    testAbortRef.current = controller
    setTestingChannel(channel)
    try {
      const data = await testNotificationChannel(channel, { ...channelConfig }, controller.signal)
      if (controller.signal.aborted || !mountedRef.current || testAbortRef.current !== controller) return
      if (data.success) notify(data.message || '测试通知已发送', 'success', { id: TEST_NOTICE_ID })
      else notify(getResponseMessage(data, '测试通知失败'), 'error', { id: TEST_NOTICE_ID })
    } catch (error) {
      if (controller.signal.aborted || !mountedRef.current || testAbortRef.current !== controller) return
      notify(getErrorMessage(error, '测试通知失败'), 'error', { id: TEST_NOTICE_ID })
    } finally {
      if (testAbortRef.current === controller) {
        testAbortRef.current = null
        if (mountedRef.current) setTestingChannel(null)
      }
    }
  }, [config])

  const feishu = config.channels.feishu
  const telegram = config.channels.telegram
  const feishuReady = feishu.appId.trim() && feishu.appSecret.trim() && (feishu.chatId.trim() || feishu.openId.trim())
  const telegramReady = telegram.botToken.trim() && telegram.chatId.trim()
  const anyChannelEnabled = feishu.enabled || telegram.enabled

  return (
    <Card className="automation-side-card gap-0 p-0!">
      <div className="automation-side-card-heading">
        <div className="automation-side-card-heading-text">
          <h3><span>通知</span></h3>
        </div>
        <div className="automation-side-card-heading-actions">
          <Switch
            checked={config.enabled}
            onCheckedChange={(enabled) => updateConfig(current => ({ ...current, enabled }))}
            disabled={loading || saving || Boolean(loadError)}
            aria-label="启用通知"
            className="automation-card-switch"
          />
        </div>
      </div>

      {loading ? (
        <div className="min-h-24 p-4"><Loading size="sm" text="读取通知配置…" /></div>
      ) : loadError ? (
        <div className="min-h-24 p-4"><InlineAlert tone="error">通知配置暂不可用</InlineAlert></div>
      ) : (
        <>
          <div className={`automation-notification-channel${config.enabled ? '' : ' is-parent-disabled'}`}>
            <div className="automation-notification-channel-heading">
              <div>
                <strong>飞书</strong>
                <small>企业自建应用机器人（主渠道）</small>
              </div>
              <Switch
                checked={feishu.enabled}
                onCheckedChange={(enabled) => updateFeishu({ enabled })}
                disabled={!config.enabled || saving}
                aria-label="启用飞书"
                className="automation-card-switch"
              />
            </div>
            {feishu.enabled && (
              <div className="automation-notification-details">
                <Field data-disabled={!config.enabled || saving || undefined}>
                  <FieldLabel htmlFor="automation-notification-feishu-app-id" className="text-muted-foreground">App ID</FieldLabel>
                  <Input id="automation-notification-feishu-app-id" type="text" value={feishu.appId} onChange={event => updateFeishu({ appId: event.target.value })} placeholder="cli_..." disabled={!config.enabled || saving} autoComplete="off" />
                </Field>
                <Field data-disabled={!config.enabled || saving || undefined}>
                  <FieldLabel htmlFor="automation-notification-feishu-app-secret" className="text-muted-foreground">App Secret</FieldLabel>
                  <Input id="automation-notification-feishu-app-secret" type="password" value={feishu.appSecret} onChange={event => updateFeishu({ appSecret: event.target.value })} placeholder="应用密钥" disabled={!config.enabled || saving} autoComplete="off" />
                </Field>
                <Field data-disabled={!config.enabled || saving || undefined}>
                  <FieldLabel htmlFor="automation-notification-feishu-chat-id" className="text-muted-foreground">Chat ID</FieldLabel>
                  <Input id="automation-notification-feishu-chat-id" type="text" value={feishu.chatId} onChange={event => updateFeishu({ chatId: event.target.value })} placeholder="oc_...（群聊）" disabled={!config.enabled || saving} autoComplete="off" />
                </Field>
                <Field data-disabled={!config.enabled || saving || undefined}>
                  <FieldLabel htmlFor="automation-notification-feishu-open-id" className="text-muted-foreground">Open ID（可选）</FieldLabel>
                  <Input id="automation-notification-feishu-open-id" type="text" value={feishu.openId} onChange={event => updateFeishu({ openId: event.target.value })} placeholder="ou_...（私聊）" disabled={!config.enabled || saving} autoComplete="off" />
                </Field>
                <Field data-disabled={!config.enabled || saving || undefined}>
                  <FieldLabel className="text-muted-foreground">消息类型</FieldLabel>
                  <Select items={MSG_TYPE_OPTIONS} value={feishu.msgType} onValueChange={value => { if (value === 'text' || value === 'interactive' || value === 'image') updateFeishu({ msgType: value }) }} disabled={!config.enabled || saving}>
                    <SelectTrigger aria-label="飞书消息类型"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      {MSG_TYPE_OPTIONS.map(item => <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>)}
                    </SelectContent>
                  </Select>
                </Field>
              </div>
            )}
            {config.enabled && feishu.enabled && !feishuReady && (
              <InlineAlert tone="warning" showIcon={false}>飞书凭据不完整，不会发送</InlineAlert>
            )}
            <div className="automation-notification-actions">
              <Button size="sm" variant="secondary" onClick={() => void testNotification('feishu')} disabled={!config.enabled || saving || testingChannel !== null || !feishuReady} aria-busy={testingChannel === 'feishu' || undefined}>
                {testingChannel === 'feishu' ? <><LoaderCircle className="animate-spin" aria-hidden="true" />发送中</> : <><Send size={14} aria-hidden="true" />发送测试消息</>}
              </Button>
            </div>
          </div>

          <div className={`automation-notification-channel${config.enabled ? '' : ' is-parent-disabled'}`}>
            <div className="automation-notification-channel-heading">
              <div>
                <strong>Telegram</strong>
                <small>出站 Bot API，不接入站内命令</small>
              </div>
              <Switch
                checked={telegram.enabled}
                onCheckedChange={(enabled) => updateTelegram({ enabled })}
                disabled={!config.enabled || saving}
                aria-label="启用 Telegram"
                className="automation-card-switch"
              />
            </div>
            {telegram.enabled && (
              <div className="automation-notification-details">
                <Field data-disabled={!config.enabled || saving || undefined}>
                  <FieldLabel htmlFor="automation-notification-bot-token" className="text-muted-foreground">Bot Token</FieldLabel>
                  <Input id="automation-notification-bot-token" type="text" value={telegram.botToken} onChange={event => updateTelegram({ botToken: event.target.value })} placeholder="Telegram Bot Token" disabled={!config.enabled || saving} autoComplete="off" />
                </Field>
                <Field data-disabled={!config.enabled || saving || undefined}>
                  <FieldLabel htmlFor="automation-notification-chat-id" className="text-muted-foreground">Chat ID</FieldLabel>
                  <Input id="automation-notification-chat-id" type="text" value={telegram.chatId} onChange={event => updateTelegram({ chatId: event.target.value })} placeholder="Telegram Chat ID" disabled={!config.enabled || saving} autoComplete="off" />
                </Field>
              </div>
            )}
            {config.enabled && telegram.enabled && !telegramReady && (
              <InlineAlert tone="warning" showIcon={false}>Telegram 凭据不完整，不会发送</InlineAlert>
            )}
            <div className="automation-notification-actions">
              <Button size="sm" variant="secondary" onClick={() => void testNotification('telegram')} disabled={!config.enabled || saving || testingChannel !== null || !telegramReady} aria-busy={testingChannel === 'telegram' || undefined}>
                {testingChannel === 'telegram' ? <><LoaderCircle className="animate-spin" aria-hidden="true" />发送中</> : <><Send size={14} aria-hidden="true" />发送测试消息</>}
              </Button>
            </div>
          </div>

          {!anyChannelEnabled && (
            <FieldDescription className="mt-0 px-4 pb-3 text-xs">
              {config.enabled ? '未启用任何渠道，不会发送通知' : '先启用通知，再启用飞书或 Telegram'}
            </FieldDescription>
          )}

          <div className="automation-side-card-footer">
            <Badge variant="secondary" className="font-normal text-tertiary">
              {saving ? '保存中…' : dirty ? '有未保存的更改' : '已保存'}
            </Badge>
            <Button size="sm" onClick={() => void saveConfig()} disabled={!dirty || loading || saving} aria-busy={saving || undefined}>
              {saving ? <><LoaderCircle className="animate-spin" aria-hidden="true" />保存中</> : <><Save size={14} aria-hidden="true" />保存</>}
            </Button>
          </div>
        </>
      )}
    </Card>
  )
}
