import { useRef } from 'react'
import { useAuthTokenMode } from '@/features/auth'
import { visibleSettingsSectionIds } from '../model/settingsSections'
import { useSettingsSectionNavigation } from '../hooks/useSettingsSectionNavigation'
import { useDeviceConnectionActivityCleanup } from '../hooks/useSettingsDeviceConnection'
import { useSettingsOwnerCleanup } from '../hooks/useSettingsOwnerCleanup'
import AccessTokenCard from './AccessTokenCard'
import AppearanceCard from './AppearanceCard'
import ConnectionConfigPanel from './ConnectionConfigPanel'
import InstanceOptionsPanel from './InstanceOptionsPanel'
import NotificationConfigPanel from './NotificationConfigPanel'
import OperatorIdentityPanel from './OperatorIdentityPanel'
import PreviewConfigPanel from './PreviewConfigPanel'
import ResourceSourcePanel from './ResourceSourcePanel'
import SettingsSection from './SettingsSection'
import SettingsSectionNav from './SettingsSectionNav'
import SettingsUpdatesPanel from './SettingsUpdatesPanel'

export default function SettingsWorkspace() {
  const contentRef = useRef<HTMLDivElement>(null)
  const tokenMode = useAuthTokenMode()
  const sectionIds = visibleSettingsSectionIds(tokenMode)
  const { activeSection, selectSection } = useSettingsSectionNavigation(contentRef)
  useDeviceConnectionActivityCleanup()
  useSettingsOwnerCleanup()

  return (
    <div className="mx-auto grid w-full max-w-6xl min-w-0 gap-6 xl:grid-cols-[minmax(0,1fr)_13rem] xl:items-start xl:gap-10">
      <div ref={contentRef} className="flex min-w-0 flex-col gap-10">
        <SettingsSection id="connection">
          <ConnectionConfigPanel />
        </SettingsSection>
        {tokenMode && (
          <SettingsSection id="access-token">
            <AccessTokenCard />
          </SettingsSection>
        )}
        <SettingsSection id="resource">
          <ResourceSourcePanel />
        </SettingsSection>
        <SettingsSection id="instance">
          <InstanceOptionsPanel />
        </SettingsSection>
        <SettingsSection id="notification">
          <NotificationConfigPanel />
        </SettingsSection>
        <SettingsSection id="appearance">
          <AppearanceCard />
        </SettingsSection>
        <SettingsSection id="identity">
          <OperatorIdentityPanel />
        </SettingsSection>
        <SettingsSection id="preview">
          <PreviewConfigPanel />
        </SettingsSection>
        <SettingsSection id="updates">
          <SettingsUpdatesPanel />
        </SettingsSection>
      </div>
      <SettingsSectionNav
        sections={sectionIds}
        activeSection={activeSection}
        onSelect={selectSection}
      />
    </div>
  )
}
