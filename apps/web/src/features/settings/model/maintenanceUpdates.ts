import { isRecord } from '@/shared/api'

export const MAINTENANCE_UPDATE_TARGETS = ['core', 'resource'] as const
export type MaintenanceUpdateTarget = (typeof MAINTENANCE_UPDATE_TARGETS)[number]

export interface MaintenanceComponentCheck {
  readonly available: boolean
  readonly currentVersion?: string
  readonly latestVersion?: string
  readonly error?: string
}

export interface MaintenanceUpdateCheck {
  readonly core: MaintenanceComponentCheck
  readonly resource: MaintenanceComponentCheck
}

export interface MaintenanceJobError {
  readonly code: string
  readonly message: string
}

export interface MaintenanceJob {
  readonly id: string
  readonly kind: string
  readonly stage: string
  readonly progressPercent?: number
  readonly version?: string
  readonly runtimeVersion?: string
  readonly error?: MaintenanceJobError
}

export interface MaintenanceActivePointer {
  readonly version: string
}

export const REFERENCE_DATA_STATUSES = ['ready', 'stale', 'missing', 'refreshing'] as const
export type ReferenceDataStatus = (typeof REFERENCE_DATA_STATUSES)[number]

export interface ReferenceGroupState {
  readonly status: ReferenceDataStatus
  readonly updatedAt?: string
  readonly lastError?: string
}

export interface ReferenceDataState {
  readonly status: ReferenceDataStatus
  readonly updatedAt?: string
  readonly lastError?: string
  readonly gamedata: ReferenceGroupState
  readonly penguin: ReferenceGroupState
}

export interface MaintenanceDiagnostics {
  readonly active: boolean
  readonly lastJob: MaintenanceJob | null
  readonly coreActive: MaintenanceActivePointer | null
  readonly resourceActive: MaintenanceActivePointer | null
  readonly resourceReady: boolean
  readonly resourceVersion?: string
  readonly referenceData: ReferenceDataState | null
}

const TERMINAL_STAGES = ['succeeded', 'failed', 'canceled'] as const

const readString = (value: unknown): string | undefined => (
  typeof value === 'string' && value.trim() ? value.trim() : undefined
)

const normalizeProgressPercent = (value: unknown): number | undefined => {
  if (typeof value !== 'number' || !Number.isFinite(value)) return undefined
  return Math.min(100, Math.max(0, Math.round(value)))
}

const normalizeJobError = (value: unknown): MaintenanceJobError | undefined => {
  if (!isRecord(value)) return undefined
  const message = readString(value.message)
  if (!message) return undefined
  return {
    code: readString(value.code) ?? '',
    message,
  }
}

const normalizeComponentCheck = (value: unknown): MaintenanceComponentCheck | null => {
  if (!isRecord(value) || typeof value.available !== 'boolean') return null
  const currentVersion = readString(value.currentVersion)
  const latestVersion = readString(value.latestVersion)
  const error = readString(value.error)
  return {
    available: value.available,
    ...(currentVersion ? { currentVersion } : {}),
    ...(latestVersion ? { latestVersion } : {}),
    ...(error ? { error } : {}),
  }
}

export const normalizeMaintenanceUpdateCheck = (value: unknown): MaintenanceUpdateCheck | null => {
  if (!isRecord(value)) return null
  const core = normalizeComponentCheck(value.core)
  const resource = normalizeComponentCheck(value.resource)
  if (!core || !resource) return null
  return { core, resource }
}

export const normalizeMaintenanceJob = (value: unknown): MaintenanceJob | null => {
  if (!isRecord(value)) return null
  const id = readString(value.id)
  const kind = readString(value.kind)
  const stage = readString(value.stage)
  if (!id || !kind || !stage) return null
  const progressPercent = normalizeProgressPercent(value.progressPercent)
  const version = readString(value.version)
  const runtimeVersion = readString(value.runtimeVersion)
  const error = normalizeJobError(value.error)
  return {
    id,
    kind,
    stage,
    ...(progressPercent !== undefined ? { progressPercent } : {}),
    ...(version ? { version } : {}),
    ...(runtimeVersion ? { runtimeVersion } : {}),
    ...(error ? { error } : {}),
  }
}

const normalizeActivePointer = (value: unknown): MaintenanceActivePointer | null => {
  if (!isRecord(value)) return null
  const version = readString(value.version)
  return version ? { version } : null
}

const normalizeReferenceStatus = (value: unknown): ReferenceDataStatus | null => (
  typeof value === 'string' && (REFERENCE_DATA_STATUSES as readonly string[]).includes(value)
    ? value as ReferenceDataStatus
    : null
)

const normalizeReferenceGroup = (value: unknown): ReferenceGroupState | null => {
  if (!isRecord(value)) return null
  const status = normalizeReferenceStatus(value.status)
  if (!status) return null
  const updatedAt = readString(value.updatedAt)
  const lastError = readString(value.lastError)
  return {
    status,
    ...(updatedAt ? { updatedAt } : {}),
    ...(lastError ? { lastError } : {}),
  }
}

export const normalizeReferenceData = (value: unknown): ReferenceDataState | null => {
  if (!isRecord(value)) return null
  const status = normalizeReferenceStatus(value.status)
  const gamedata = normalizeReferenceGroup(value.gamedata)
  const penguin = normalizeReferenceGroup(value.penguin)
  if (!status || !gamedata || !penguin) return null
  const updatedAt = readString(value.updatedAt)
  const lastError = readString(value.lastError)
  return {
    status,
    ...(updatedAt ? { updatedAt } : {}),
    ...(lastError ? { lastError } : {}),
    gamedata,
    penguin,
  }
}

export const normalizeMaintenanceDiagnostics = (value: unknown): MaintenanceDiagnostics | null => {
  if (!isRecord(value)) return null
  const resourceVersion = readString(value.resourceVersion)
  return {
    active: value.active === true,
    lastJob: normalizeMaintenanceJob(value.lastJob),
    coreActive: normalizeActivePointer(value.coreActive),
    resourceActive: normalizeActivePointer(value.resourceActive),
    resourceReady: value.resourceReady === true,
    ...(resourceVersion ? { resourceVersion } : {}),
    referenceData: normalizeReferenceData(value.referenceData),
  }
}

export const isMaintenanceTerminalStage = (stage: string): boolean => (
  (TERMINAL_STAGES as readonly string[]).includes(stage)
)

export const maintenanceTargetOfKind = (kind: string): MaintenanceUpdateTarget | null => {
  if (kind === 'core' || kind === 'resource') return kind
  return null
}

export const formatCoreDisplayVersion = (value: string | undefined): string => {
  const version = value?.trim() ?? ''
  if (!version) return ''
  return /^[vV]/.test(version) ? version : `v${version}`
}

export const formatMaintenanceUpdateTooltip = (
  target: MaintenanceUpdateTarget,
  latestVersion?: string,
): string => {
  if (!latestVersion) return '更新到最新'
  if (target === 'core') return `更新到 ${formatCoreDisplayVersion(latestVersion)}`
  return `更新到 ${latestVersion}`
}
