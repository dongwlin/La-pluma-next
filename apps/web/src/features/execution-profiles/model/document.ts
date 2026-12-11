import { isRecord } from '@/shared/api'
import type {
  ExecutionPlan,
  ExecutionPlanFailurePolicy,
  ExecutionPlanSchedule,
  ExecutionProfile,
  ExecutionProfilesDocument,
} from './types'

const EXECUTION_PROFILES_DOCUMENT_VERSION = 2

const normalizeString = (value: unknown): string | null => (
  typeof value === 'string' && value.trim() ? value.trim() : null
)

const normalizeTaskFlow = (value: unknown): readonly unknown[] | null => (
  Array.isArray(value) ? value : null
)

const normalizeProfile = (value: unknown): ExecutionProfile | null => {
  if (!isRecord(value)) return null
  const id = normalizeString(value.id)
  const name = normalizeString(value.name)
  const taskFlow = normalizeTaskFlow(value.taskFlow)
  if (!id || !name || taskFlow === null) return null
  return { id, name, taskFlow }
}

const normalizeSchedule = (value: unknown): ExecutionPlanSchedule => {
  const schedule = isRecord(value) ? value : {}
  const times = Array.isArray(schedule.times)
    ? schedule.times.filter((time): time is string => typeof time === 'string')
    : []
  const pausedTimes = Array.isArray(schedule.pausedTimes)
    ? schedule.pausedTimes.filter((time): time is string => typeof time === 'string' && !times.includes(time))
    : []
  return { enabled: schedule.enabled === true, times, pausedTimes }
}

const normalizeFailurePolicy = (value: unknown): ExecutionPlanFailurePolicy => (
  value === 'continue' ? 'continue' : 'stop'
)

const normalizePlan = (value: unknown): ExecutionPlan | null => {
  if (!isRecord(value)) return null
  const id = normalizeString(value.id)
  const name = normalizeString(value.name)
  if (!id || !name) return null
  const profileIds = Array.isArray(value.profileIds)
    ? value.profileIds.map(normalizeString).filter((profileId): profileId is string => profileId !== null)
    : []
  return {
    id,
    name,
    profileIds: [...new Set(profileIds)],
    failurePolicy: normalizeFailurePolicy(value.failurePolicy),
    schedule: normalizeSchedule(value.schedule),
    timezoneProfileId: normalizeString(value.timezoneProfileId),
  }
}

export function normalizeExecutionProfilesDocument(value: unknown): ExecutionProfilesDocument | null {
  if (!isRecord(value)) return null
  if (value.version !== EXECUTION_PROFILES_DOCUMENT_VERSION) return null
  if (!Array.isArray(value.profiles) || !Array.isArray(value.plans)) return null
  if (typeof value.revision !== 'number' || !Number.isInteger(value.revision) || value.revision < 0) {
    return null
  }
  if (typeof value.activeProfileId !== 'string') return null

  const profiles: ExecutionProfile[] = []
  for (const entry of value.profiles) {
    const profile = normalizeProfile(entry)
    if (!profile) return null
    profiles.push(profile)
  }

  const plans: ExecutionPlan[] = []
  for (const entry of value.plans) {
    const plan = normalizePlan(entry)
    if (!plan) return null
    plans.push(plan)
  }

  const profileIds = new Set(profiles.map(profile => profile.id))
  const activeProfileId = profileIds.has(value.activeProfileId)
    ? value.activeProfileId
    : profiles[0]?.id ?? ''

  return {
    version: EXECUTION_PROFILES_DOCUMENT_VERSION,
    revision: value.revision,
    activeProfileId,
    profiles,
    plans: plans.map(plan => ({
      ...plan,
      profileIds: plan.profileIds.filter(profileId => profileIds.has(profileId)),
      timezoneProfileId: plan.timezoneProfileId && profileIds.has(plan.timezoneProfileId)
        ? plan.timezoneProfileId
        : null,
    })),
  }
}

export function readExecutionProfilesDocument(value: unknown): ExecutionProfilesDocument | null {
  if (isRecord(value) && 'document' in value) {
    return normalizeExecutionProfilesDocument(value.document)
  }
  return normalizeExecutionProfilesDocument(value)
}
