import { toast } from 'sonner'
import { detectNoticeType, type NoticeType } from './noticeType'

export const EXECUTION_NOTICE_ID = 'execution'
export const STATISTICS_NOTICE_ID = 'statistics'
export const STATISTICS_EXPORT_NOTICE_ID = 'statistics-export'
export const SETTINGS_UPDATE_NOTICE_ID = 'settings-update'
export const SETTINGS_UPDATE_CHANNEL_NOTICE_ID = 'settings-update-channel'
export const SETTINGS_AUTO_UPDATE_NOTICE_ID = 'settings-auto-update'
export const SETTINGS_CONFIG_CONNECTION_NOTICE_ID = 'settings-config:connection'
export const SETTINGS_CONFIG_IDENTITY_NOTICE_ID = 'settings-config:identity'
export const SETTINGS_CONFIG_INSTANCE_NOTICE_ID = 'settings-config:instance'
export const SETTINGS_CONFIG_NOTIFICATION_NOTICE_ID = 'settings-config:notification'
export const SETTINGS_CONFIG_PREVIEW_NOTICE_ID = 'settings-config:preview'
export const SETTINGS_CONFIG_RESOURCE_SOURCE_NOTICE_ID = 'settings-config:resource-source'
export const SETTINGS_CONNECTION_TEST_NOTICE_ID = 'settings-connection-test'
export const SETTINGS_NOTIFICATION_TEST_NOTICE_ID = 'settings-notification-test'
export const SETTINGS_ACCESS_TOKEN_NOTICE_ID = 'settings-access-token'
export const COMBAT_PREVIEW_NOTICE_ID = 'combat-preview'
export const COMBAT_QUEUE_PREVIEW_NOTICE_ID = 'combat-queue-preview'
export const COMBAT_PARADOX_SEARCH_NOTICE_ID = 'combat-paradox-search'
export const DASHBOARD_CONNECTION_NOTICE_ID = 'dashboard-connection'
export const DASHBOARD_READINESS_NOTICE_ID = 'dashboard-readiness'
export const LOGS_NOTICE_ID = 'logs'
export const LOGS_COVERAGE_NOTICE_ID = 'logs-coverage'
export const LOGS_HIDDEN_MATCHES_NOTICE_ID = 'logs-hidden-matches'
export const LOGS_REFRESH_NOTICE_ID = 'logs-refresh'
export const PREVIEW_QUALITY_NOTICE_ID = 'preview-quality'
export const PREVIEW_INPUT_NOTICE_ID = 'preview-input'

export interface NoticeOptions {
  id?: string
  duration?: number
  description?: string
  action?: { label: string; onClick: () => void }
}

export type Notify = (message: string, type?: NoticeType, options?: NoticeOptions) => string

let notificationsSuspended = false
// Sonner 在旧通知 200ms 卸载完成前复用同 id 会继承 delete 状态，延迟同 id 重建以保留新结果。（#198）
const DISMISS_SETTLE_MS = 250
const pendingDismissals = new Set<string>()
const pendingNotices = new Map<string, () => void>()

export function setNotificationsSuspended(suspended: boolean): void {
  notificationsSuspended = suspended
  if (suspended) {
    pendingNotices.clear()
    toast.dismiss()
  }
}

const NOTICE_DURATION_MS: Record<NoticeType, number> = {
  success: 2500,
  error: Infinity,
  warning: 4000,
  info: 4000,
  default: 4000,
}

function createOrDeferNotice(id: string | undefined, create: () => string): string {
  if (id !== undefined && pendingDismissals.has(id)) {
    pendingNotices.set(id, () => {
      create()
    })
    return id
  }
  return create()
}

export function notify(message: string, type?: NoticeType, options: NoticeOptions = {}): string {
  if (!message || notificationsSuspended) return ''

  const resolvedType = type ?? detectNoticeType(message)
  const duration = options.duration ?? NOTICE_DURATION_MS[resolvedType]
  const toastOptions = {
    duration,
    ...(options.id === undefined ? {} : { id: options.id }),
    ...(options.description === undefined ? {} : { description: options.description }),
    ...(options.action === undefined ? {} : { action: options.action }),
  }
  return createOrDeferNotice(options.id, () => {
    if (notificationsSuspended) return ''
    const id = resolvedType === 'default'
      ? toast(message, toastOptions)
      : toast[resolvedType](message, toastOptions)
    return String(id)
  })
}

export function notifyProgress(message: string, id: string): string {
  if (!message || notificationsSuspended) return ''
  return createOrDeferNotice(id, () => {
    if (notificationsSuspended) return ''
    return String(toast.loading(message, { id, duration: Infinity }))
  })
}

export function dismissNotice(id?: string): void {
  if (id === undefined) {
    pendingNotices.clear()
    toast.dismiss(id)
    return
  }
  if (pendingNotices.delete(id)) return
  if (pendingDismissals.has(id)) return
  if (!toast.getToasts().some(item => String(item.id) === id)) return
  toast.dismiss(id)
  pendingDismissals.add(id)
  setTimeout(() => {
    pendingDismissals.delete(id)
    const emitPending = pendingNotices.get(id)
    if (!emitPending) return
    pendingNotices.delete(id)
    emitPending()
  }, DISMISS_SETTLE_MS)
}
