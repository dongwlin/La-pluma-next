import { CONFIG_SECTION_IDS } from './configSection'

export const SETTINGS_SECTION_IDS = [
  CONFIG_SECTION_IDS[0],
  'access-token',
  CONFIG_SECTION_IDS[1],
  CONFIG_SECTION_IDS[2],
  'notification',
  'appearance',
  'identity',
  'preview',
  'updates',
] as const

export type SettingsSectionId = (typeof SETTINGS_SECTION_IDS)[number]

export const SETTINGS_SECTION_LABELS: Record<SettingsSectionId, string> = {
  connection: '连接',
  'access-token': '访问令牌',
  resource: '资源',
  instance: '实例',
  notification: '通知',
  appearance: '外观',
  identity: '个人名片',
  preview: '实时预览',
  updates: '组件更新',
}

export const settingsSectionAnchorId = (section: SettingsSectionId) => (
  `settings-section-${section}`
)

export const isSettingsSectionId = (value: unknown): value is SettingsSectionId => (
  typeof value === 'string' && (SETTINGS_SECTION_IDS as readonly string[]).includes(value)
)

export const visibleSettingsSectionIds = (tokenMode: boolean): readonly SettingsSectionId[] => (
  tokenMode ? SETTINGS_SECTION_IDS : SETTINGS_SECTION_IDS.filter(id => id !== 'access-token')
)
