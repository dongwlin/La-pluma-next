import { isSettingsSectionId, type SettingsSectionId } from './settingsSections'

export interface SettingsSectionNavigationState {
  readonly settingsSection: SettingsSectionId
  readonly skipScrollRestore: true
}

export const settingsSectionNavigationState = (section: SettingsSectionId): SettingsSectionNavigationState => ({
  settingsSection: section,
  skipScrollRestore: true,
})

export const readSettingsSectionNavigationState = (state: unknown): SettingsSectionId | null => {
  if (typeof state !== 'object' || state === null) return null
  const section = (state as { readonly settingsSection?: unknown }).settingsSection
  return isSettingsSectionId(section) ? section : null
}
