export const DASHBOARD_READINESS_ONBOARDING_STORAGE_KEY = 'la-pluma-dashboard-readiness-onboarding-v1'

type OnboardingStorage = Pick<Storage, 'getItem' | 'setItem'>

const COMPLETED_VALUE = 'done'

const defaultStorage = (): OnboardingStorage | null => {
  try {
    return typeof localStorage === 'undefined' ? null : localStorage
  } catch {
    return null
  }
}

export function isDashboardReadinessOnboardingComplete(
  storage: OnboardingStorage | null = defaultStorage(),
): boolean {
  if (!storage) return false
  try {
    return storage.getItem(DASHBOARD_READINESS_ONBOARDING_STORAGE_KEY) === COMPLETED_VALUE
  } catch {
    return false
  }
}

export function markDashboardReadinessOnboardingComplete(
  storage: OnboardingStorage | null = defaultStorage(),
): void {
  if (!storage) return
  try {
    storage.setItem(DASHBOARD_READINESS_ONBOARDING_STORAGE_KEY, COMPLETED_VALUE)
  } catch {
    return
  }
}
