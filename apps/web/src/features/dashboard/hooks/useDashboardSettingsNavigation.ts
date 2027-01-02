import { useCallback } from 'react'
import { useNavigate } from 'react-router'
import { settingsSectionNavigationState, type SettingsSectionId } from '@/features/settings'
import { appTabRoute } from '@/shared/navigation'

export function useDashboardSettingsNavigation() {
  const navigate = useNavigate()

  return useCallback((section: SettingsSectionId) => {
    navigate(appTabRoute('config'), { state: settingsSectionNavigationState(section) })
  }, [navigate])
}
