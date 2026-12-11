export const EXECUTION_PROFILES_LOCAL_STORAGE_KEY = 'maa-execution-profiles-v2'

const CONFIG_KEY_PREFIX = 'execution-profile-task-flow'
const PENDING_KEY_PREFIX = 'maa-execution-profiles-v2-pending'

export function executionProfileTaskFlowConfigKey(profileId: string): string {
  return `${CONFIG_KEY_PREFIX}:${profileId}`
}

export function executionProfileTaskFlowPendingKey(profileId: string): string {
  return `${PENDING_KEY_PREFIX}:${profileId}`
}
