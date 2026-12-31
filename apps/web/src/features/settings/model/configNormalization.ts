// 服务端载荷、页面默认值与时间校验集中在这里；connection 段必须保留服务端载荷中的
// 未知字段（MAA profile 可能含本页不展示的选项），显式保存按整份快照回写。

import { isRecord } from '@/shared/api'
import {
  MAA_CONNECTION_PRESETS,
  MAA_RUNTIME_STOPS,
  MAA_RUNTIME_STARTS,
  MAA_TOUCH_MODES,
  PREVIEW_MODES,
  type AutoUpdateConfig,
  type MaaConnectionConfig,
  type MaaConnectionPreset,
  type MaaInstanceOptions,
  type MaaRuntimeStart,
  type MaaRuntimeStop,
  type MaaTouchMode,
  type OperatorIdentityDraft,
  type PreviewConfigDraft,
  type PreviewMode,
} from '../types'

export const DEFAULT_CONNECTION_CONFIG: MaaConnectionConfig = {
  adb_path: '/opt/homebrew/bin/adb',
  address: '127.0.0.1:16384',
  config: 'CompatMac',
  preset: 'ADB',
  runtime_stop: 'never',
  runtime_start: 'auto',
  auto_reconnect: true,
}

export const DEFAULT_INSTANCE_OPTIONS: MaaInstanceOptions = {
  touch_mode: 'Adb',
  deployment_with_pause: false,
  adb_lite_enabled: false,
  kill_adb_on_exit: false,
}

export const AUTO_UPDATE_INTERVAL_MINUTES_MIN = 1
export const AUTO_UPDATE_INTERVAL_MINUTES_MAX = 525600

export const DEFAULT_AUTO_UPDATE_CONFIG: AutoUpdateConfig = {
  enabled: false,
  intervalMinutes: 30,
  updateCore: true,
  updateResource: false,
  warnOnFailure: false,
}

export const DEFAULT_OPERATOR_IDENTITY: OperatorIdentityDraft = {
  displayName: '',
  operatorId: 'char_002_amiya',
  signature: '',
}

export const DEFAULT_PREVIEW_CONFIG: PreviewConfigDraft = {
  defaultMode: 'snapshot',
  snapshotIntervalSeconds: 10,
}

export const isMaaConnectionPreset = (value: unknown): value is MaaConnectionPreset => (
  typeof value === 'string' && (MAA_CONNECTION_PRESETS as readonly string[]).includes(value)
)

export const isMaaTouchMode = (value: unknown): value is MaaTouchMode => (
  typeof value === 'string' && (MAA_TOUCH_MODES as readonly string[]).includes(value)
)

export const isMaaRuntimeStop = (value: unknown): value is MaaRuntimeStop => (
  typeof value === 'string' && (MAA_RUNTIME_STOPS as readonly string[]).includes(value)
)

export const isMaaRuntimeStart = (value: unknown): value is MaaRuntimeStart => (
  typeof value === 'string' && (MAA_RUNTIME_STARTS as readonly string[]).includes(value)
)

export const isPreviewMode = (value: unknown): value is PreviewMode => (
  typeof value === 'string' && (PREVIEW_MODES as readonly string[]).includes(value)
)

/**
 * 归一化 MAA profile 的 connection 段。
 *
 * - 非对象载荷返回 `null`，由调用方决定报错或回退本地草稿；
 * - 已知字段类型不合法时使用页面原有默认值；
 * - 未知字段原样保留，显式保存按整份 connection 快照回写。
 */
export const normalizeConnectionConfig = (value: unknown): MaaConnectionConfig | null => {
  if (!isRecord(value)) return null

  return {
    ...value,
    adb_path: typeof value.adb_path === 'string' ? value.adb_path : DEFAULT_CONNECTION_CONFIG.adb_path,
    address: typeof value.address === 'string' ? value.address : DEFAULT_CONNECTION_CONFIG.address,
    config: typeof value.config === 'string' ? value.config : DEFAULT_CONNECTION_CONFIG.config,
    preset: isMaaConnectionPreset(value.preset) ? value.preset : DEFAULT_CONNECTION_CONFIG.preset,
    runtime_stop: isMaaRuntimeStop(value.runtime_stop)
      ? value.runtime_stop
      : DEFAULT_CONNECTION_CONFIG.runtime_stop,
    runtime_start: isMaaRuntimeStart(value.runtime_start)
      ? value.runtime_start
      : DEFAULT_CONNECTION_CONFIG.runtime_start,
    auto_reconnect: typeof value.auto_reconnect === 'boolean'
      ? value.auto_reconnect
      : DEFAULT_CONNECTION_CONFIG.auto_reconnect,
  }
}

/**
 * 归一化 MAA profile 的 instance_options 段；缺失或类型不合法字段使用 MaaCore
 * 默认值（ADB 触控、不暂停部署、关闭 AdbLite、退出不结束 ADB），未知字段保留。
 */
export const normalizeInstanceOptionsConfig = (value: unknown): MaaInstanceOptions | null => {
  if (!isRecord(value)) return null

  return {
    ...value,
    touch_mode: isMaaTouchMode(value.touch_mode) ? value.touch_mode : DEFAULT_INSTANCE_OPTIONS.touch_mode,
    deployment_with_pause: typeof value.deployment_with_pause === 'boolean'
      ? value.deployment_with_pause
      : DEFAULT_INSTANCE_OPTIONS.deployment_with_pause,
    adb_lite_enabled: typeof value.adb_lite_enabled === 'boolean'
      ? value.adb_lite_enabled
      : DEFAULT_INSTANCE_OPTIONS.adb_lite_enabled,
    kill_adb_on_exit: typeof value.kill_adb_on_exit === 'boolean'
      ? value.kill_adb_on_exit
      : DEFAULT_INSTANCE_OPTIONS.kill_adb_on_exit,
  }
}

/**
 * 归一化自动更新设置。非对象载荷返回 `null`；缺失或类型不合法字段沿用
 * 页面原有默认值。该形状与本地 `autoUpdateConfig` 回退格式一致。
 */
export const normalizeAutoUpdateIntervalMinutes = (value: number): number => {
  if (!Number.isFinite(value) || value < AUTO_UPDATE_INTERVAL_MINUTES_MIN) {
    return DEFAULT_AUTO_UPDATE_CONFIG.intervalMinutes
  }
  return Math.min(AUTO_UPDATE_INTERVAL_MINUTES_MAX, Math.trunc(value))
}

export const normalizeAutoUpdateConfig = (value: unknown): AutoUpdateConfig | null => {
  if (!isRecord(value)) return null

  return {
    enabled: typeof value.enabled === 'boolean' ? value.enabled : DEFAULT_AUTO_UPDATE_CONFIG.enabled,
    intervalMinutes: typeof value.intervalMinutes === 'number'
      ? normalizeAutoUpdateIntervalMinutes(value.intervalMinutes)
      : DEFAULT_AUTO_UPDATE_CONFIG.intervalMinutes,
    updateCore: typeof value.updateCore === 'boolean' ? value.updateCore : DEFAULT_AUTO_UPDATE_CONFIG.updateCore,
    updateResource: typeof value.updateResource === 'boolean'
      ? value.updateResource
      : DEFAULT_AUTO_UPDATE_CONFIG.updateResource,
    warnOnFailure: typeof value.warnOnFailure === 'boolean'
      ? value.warnOnFailure
      : DEFAULT_AUTO_UPDATE_CONFIG.warnOnFailure,
  }
}

/**
 * 归一化 `/config/ui` 中个人名片使用的字段；缺失或类型不合法的字段使用默认值。
 */
export const normalizeOperatorIdentityDraft = (value: unknown): OperatorIdentityDraft | null => {
  if (!isRecord(value)) return null

  return {
    displayName: typeof value.displayName === 'string'
      ? value.displayName
      : DEFAULT_OPERATOR_IDENTITY.displayName,
    operatorId: typeof value.operatorId === 'string' && value.operatorId.trim()
      ? value.operatorId
      : DEFAULT_OPERATOR_IDENTITY.operatorId,
    signature: typeof value.signature === 'string'
      ? value.signature
      : DEFAULT_OPERATOR_IDENTITY.signature,
  }
}

export const normalizePreviewSnapshotInterval = (value: number): number => {
  if (!value) return DEFAULT_PREVIEW_CONFIG.snapshotIntervalSeconds
  return Math.min(60, Math.max(1, Math.trunc(value)))
}

export const normalizePreviewConfigDraft = (value: unknown): PreviewConfigDraft | null => {
  if (!isRecord(value)) return null

  return {
    defaultMode: isPreviewMode(value.defaultMode) ? value.defaultMode : DEFAULT_PREVIEW_CONFIG.defaultMode,
    snapshotIntervalSeconds: typeof value.snapshotIntervalSeconds === 'number'
      ? normalizePreviewSnapshotInterval(value.snapshotIntervalSeconds)
      : DEFAULT_PREVIEW_CONFIG.snapshotIntervalSeconds,
  }
}
