import {
  apiClient,
  apiFailureResponse,
  apiFailureResult,
  ApiRequestError,
  isAbortError,
  isRecord,
  type ApiResponse,
  type components,
} from '@/shared/api'
import type {
  AutoUpdateConfig,
  OperatorIdentityDraft,
  ResourceSourceConfig,
  UpdateChannelScope,
} from '../types'
import {
  normalizeMaintenanceDiagnostics,
  normalizeMaintenanceUpdateCheck,
  normalizeReferenceData,
  type MaintenanceDiagnostics,
  type MaintenanceUpdateCheck,
  type ReferenceDataState,
} from '../model/maintenanceUpdates'

type Schemas = components['schemas']
type ProfileWire = Schemas['ProfileView']
type ConfigResourceWire = Schemas['ConfigResource']

async function fetchJson<T>(request: Promise<ApiResponse<T>>): Promise<ApiResponse<T>> {
  try {
    return await request
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<T>(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '暂时无法连接服务器', retryable: true,
    }))
  }
}

const failure = (code: string, message: string): ApiResponse => (
  apiFailureResponse(new ApiRequestError({ kind: 'api', code, message }))
)

const contractFailure = <T>(message: string): ApiResponse<T> => (
  apiFailureResponse<T>(new ApiRequestError({
    kind: 'contract',
    code: 'INVALID_DOMAIN_PAYLOAD',
    message,
  }))
)

async function readProfiles(signal?: AbortSignal): Promise<ApiResponse<Schemas['ProfileListBody']>> {
  return fetchJson(apiClient.GET('/api/profiles', { signal }))
}

function resolveProfile(items: ProfileWire[], profileName: string | undefined): ProfileWire | null {
  if (profileName && profileName !== 'default') {
    const matched = items.find(profile => profile.id === profileName)
    if (matched) return matched
  }
  return items.find(profile => profile.active) ?? items[0] ?? null
}

function mapConnectionToLegacy(value: unknown): Record<string, unknown> {
  const connection = isRecord(value) ? value : {}
  return {
    ...connection,
    adb_path: typeof connection.adbPath === 'string' ? connection.adbPath : '',
    address: typeof connection.address === 'string' ? connection.address : '',
    config: typeof connection.config === 'string' ? connection.config : '',
    preset: typeof connection.preset === 'string' && connection.preset ? connection.preset : 'ADB',
    runtime_stop: typeof connection.runtimeStop === 'string' && connection.runtimeStop
      ? connection.runtimeStop
      : 'never',
    runtime_start: typeof connection.runtimeStart === 'string' && connection.runtimeStart
      ? connection.runtimeStart
      : 'auto',
    ...(typeof connection.clientType === 'string' ? { client_type: connection.clientType } : {}),
    ...(typeof connection.autoReconnect === 'boolean' ? { auto_reconnect: connection.autoReconnect } : {}),
  }
}

function mapConnectionToWire(legacy: Record<string, unknown>, current: Record<string, unknown>): Schemas['ConnectionView'] {
  const output: Schemas['ConnectionView'] = {}
  if (typeof current.adbPath === 'string') output.adbPath = current.adbPath
  if (typeof current.address === 'string') output.address = current.address
  if (typeof current.config === 'string') output.config = current.config
  if (typeof current.preset === 'string') output.preset = current.preset
  if (typeof current.clientType === 'string') output.clientType = current.clientType
  if (typeof current.autoReconnect === 'boolean') output.autoReconnect = current.autoReconnect
  if (typeof current.runtimeStop === 'string') output.runtimeStop = current.runtimeStop
  if (typeof current.runtimeStart === 'string') output.runtimeStart = current.runtimeStart
  if (typeof current.legacyPreset === 'string') output.legacyPreset = current.legacyPreset
  if (typeof legacy.adb_path === 'string') output.adbPath = legacy.adb_path
  if (typeof legacy.address === 'string') output.address = legacy.address
  if (typeof legacy.config === 'string') output.config = legacy.config
  if (typeof legacy.preset === 'string' && legacy.preset) output.preset = legacy.preset
  if (typeof legacy.auto_reconnect === 'boolean') output.autoReconnect = legacy.auto_reconnect
  if (typeof legacy.runtime_stop === 'string') output.runtimeStop = legacy.runtime_stop
  if (typeof legacy.runtime_start === 'string') output.runtimeStart = legacy.runtime_start
  if (typeof legacy.client_type === 'string') output.clientType = legacy.client_type
  return output
}

async function readMaintenanceDocument(signal?: AbortSignal): Promise<ApiResponse<ConfigResourceWire>> {
  return fetchJson(apiClient.GET('/api/config/{namespace}', {
    params: { path: { namespace: 'maintenance' } },
    signal,
  }))
}

async function writeMaintenanceDocument(
  document: Record<string, unknown>,
  revision?: number,
): Promise<ApiResponse<ConfigResourceWire>> {
  const body: Schemas['ConfigPutBody'] = { document }
  if (typeof revision === 'number') body.revision = revision
  return fetchJson(apiClient.PUT('/api/config/{namespace}', {
    params: { path: { namespace: 'maintenance' } },
    body,
  }))
}

async function mutateMaintenanceDocument(
  mutate: (document: Record<string, unknown>) => Record<string, unknown>,
): Promise<ApiResponse<ConfigResourceWire>> {
  for (let attempt = 0; attempt < 3; attempt += 1) {
    const current = await readMaintenanceDocument()
    if (!current.success) return current
    const document = isRecord(current.data?.document) ? current.data.document : {}
    const written = await writeMaintenanceDocument(mutate(document), current.data?.revision)
    if (written.success) return written
    if (written.errorInfo?.code === 'config.revision_conflict' && attempt < 2) continue
    return written
  }
  return failure('config.revision_conflict', '维护配置已被更新，请重试')
}

export async function getVersion(signal?: AbortSignal): Promise<ApiResponse> {
  const [version, device, diagnostics, maintenance] = await Promise.all([
    fetchJson(apiClient.GET('/api/version', { signal })),
    fetchJson(apiClient.GET('/api/device', { signal })),
    fetchJson(apiClient.GET('/api/maintenance/diagnostics', { signal })),
    fetchJson(apiClient.GET('/api/config/{namespace}', {
      params: { path: { namespace: 'maintenance' } },
      signal,
    })),
  ])
  if (!version.success) return version
  const deviceData: Partial<Schemas['DeviceView']> = device.success && isRecord(device.data) ? device.data : {}
  const core: Partial<Schemas['DeviceCoreView']> = isRecord(deviceData.core) ? deviceData.core : {}
  const diag: Partial<Schemas['MaintenanceDiagnostics']> = diagnostics.success && isRecord(diagnostics.data)
    ? diagnostics.data
    : {}
  const coreActive: Partial<Schemas['MaintenanceActivePointer']> | null = isRecord(diag.coreActive) ? diag.coreActive : null
  const resourceActive: Partial<Schemas['MaintenanceActivePointer']> | null = isRecord(diag.resourceActive)
    ? diag.resourceActive
    : null
  const versionData: Partial<Schemas['VersionBody']> = isRecord(version.data) ? version.data : {}
  const maintenanceData: Partial<ConfigResourceWire> = maintenance.success && isRecord(maintenance.data)
    ? maintenance.data
    : {}
  const maintenanceDoc: Record<string, unknown> = isRecord(maintenanceData.document) ? maintenanceData.document : {}
  const coreChannel = maintenanceDoc.coreChannel === 'beta' || maintenanceDoc.coreChannel === 'alpha' ? maintenanceDoc.coreChannel : 'stable'
  const coreVersion = typeof core.version === 'string' && core.version
    ? core.version
    : coreActive && typeof coreActive.version === 'string' && coreActive.version
      ? coreActive.version
      : '未安装'
  return {
    success: true,
    data: {
      cli: '',
      core: coreVersion,
      raw: `${typeof versionData.apiVersion === 'string' ? versionData.apiVersion : ''} · ${typeof versionData.build === 'string' ? versionData.build : ''}`,
      apiVersion: versionData.apiVersion,
      build: versionData.build,
      coreAvailable: core.available === true,
      updateChannels: { core: coreChannel, cli: 'stable' },
      ...(resourceActive ? {
        resource: {
          lastUpdated: typeof resourceActive.activatedAt === 'string' ? resourceActive.activatedAt : null,
          modifiedAt: null,
          ageDays: null,
          status: 'current',
          message: typeof resourceActive.version === 'string' ? `资源版本 ${resourceActive.version}` : '资源已就绪',
        },
      } : {}),
      resourceActive,
    },
    meta: version.meta,
  }
}

export async function getConfig(profileName: string = 'default', signal?: AbortSignal): Promise<ApiResponse> {
  const profiles = await readProfiles(signal)
  if (!profiles.success) return profiles
  const profile = resolveProfile(profiles.data?.items ?? [], profileName)
  if (!profile) return failure('profile.not_found', '尚未创建执行配置')
  return {
    success: true,
    data: {
      connection: mapConnectionToLegacy(profile.connection),
      instance_options: isRecord(profile.instanceOptions) ? profile.instanceOptions : {},
    },
    meta: profiles.meta,
  }
}

export async function saveConfig(
  profileName: string = 'default',
  config: Record<string, unknown>,
): Promise<ApiResponse> {
  const profiles = await readProfiles()
  if (!profiles.success) return profiles
  const profile = resolveProfile(profiles.data?.items ?? [], profileName)
  if (!profile) return failure('profile.not_found', '尚未创建执行配置')
  const body: Schemas['ProfileUpdateBody'] = {}
  if (isRecord(config.connection)) {
    body.connection = mapConnectionToWire(config.connection, isRecord(profile.connection) ? profile.connection : {})
  }
  if (isRecord(config.instance_options)) {
    body.instanceOptions = config.instance_options
  }
  if (Object.keys(body).length === 0) return failure('validation.invalid_argument', '没有可保存的配置')
  return fetchJson(apiClient.PUT('/api/profiles/{profileId}', {
    params: { path: { profileId: profile.id } },
    body,
  }))
}

function cdkKindOf(value: unknown): ResourceSourceConfig['mirrorchyan']['cdkKind'] {
  if (typeof value === 'string' && value.trim()) return 'plain'
  if (value === true) return 'prompt'
  if (isRecord(value)) {
    if (typeof value.env === 'string') return 'env'
    if (Array.isArray(value.cmd)) return 'command'
  }
  return 'none'
}

function mapResourceSource(value: unknown): Record<string, unknown> {
  const source = isRecord(value) ? value : {}
  const git = isRecord(source.git) ? source.git : {}
  const local = isRecord(source.local) ? source.local : {}
  const mirror = isRecord(source.mirrorchyan) ? source.mirrorchyan : {}
  const kind = source.source === 'mirrorchyan' || source.source === 'local' ? source.source : 'git'
  return {
    source: kind,
    git: {
      url: typeof git.url === 'string' ? git.url : '',
      branch: typeof git.branch === 'string' ? git.branch : null,
    },
    local: { path: typeof local.path === 'string' ? local.path : '' },
    mirrorchyan: {
      cdkKind: cdkKindOf(mirror.cdk),
      checkInterval: typeof mirror.checkInterval === 'number' ? mirror.checkInterval : 600,
    },
  }
}

export async function getResourceSource(signal?: AbortSignal): Promise<ApiResponse> {
  const result = await readMaintenanceDocument(signal)
  if (!result.success) return result
  const document = isRecord(result.data?.document) ? result.data.document : {}
  return { success: true, data: mapResourceSource(document.resourceSource), meta: result.meta }
}

export async function saveResourceSource(config: Record<string, unknown>): Promise<ApiResponse> {
  const result = await mutateMaintenanceDocument(document => {
    const current = isRecord(document.resourceSource) ? document.resourceSource : {}
    const currentGitRaw = isRecord(current.git) ? current.git : {}
    const currentGit: Record<string, unknown> = { ...currentGitRaw }
    delete currentGit.backend
    const currentMirror = isRecord(current.mirrorchyan) ? current.mirrorchyan : {}
    const next: Record<string, unknown> = {
      ...current,
      source: config.source === 'mirrorchyan' || config.source === 'local' ? config.source : 'git',
    }
    delete next.autoUpdate
    delete next.warnOnUpdateFailure
    if (isRecord(config.git)) {
      next.git = {
        ...currentGit,
        ...(typeof config.git.url === 'string' ? { url: config.git.url } : {}),
        ...('branch' in config.git ? { branch: typeof config.git.branch === 'string' && config.git.branch.trim() ? config.git.branch.trim() : null } : {}),
      }
    }
    if (isRecord(config.local)) {
      next.local = {
        ...(isRecord(current.local) ? current.local : {}),
        ...(typeof config.local.path === 'string' ? { path: config.local.path.trim() } : {}),
      }
    }
    if (isRecord(config.mirrorchyan)) {
      const mirror = { ...currentMirror }
      if (typeof config.mirrorchyan.checkInterval === 'number') {
        mirror.checkInterval = config.mirrorchyan.checkInterval
      }
      if (config.mirrorchyan.clearCdk === true) {
        mirror.cdk = false
      } else if (typeof config.mirrorchyan.cdk === 'string' && config.mirrorchyan.cdk.trim()) {
        mirror.cdk = config.mirrorchyan.cdk.trim()
      }
      next.mirrorchyan = mirror
    }
    return { ...document, resourceSource: next }
  })
  if (!result.success) return result
  const document = isRecord(result.data?.document) ? result.data.document : {}
  return { success: true, data: mapResourceSource(document.resourceSource), meta: result.meta }
}

export async function getNotificationConfig(signal?: AbortSignal): Promise<ApiResponse> {
  try {
    const parsed = await apiClient.GET('/api/notifications', { signal })
    if (!parsed.success) return parsed
    const raw: unknown = parsed.data
    const document = isRecord(raw) && 'document' in raw ? raw.document : raw
    return { success: true, data: document, meta: { ...(parsed.meta ?? {}), revision: parsed.data?.revision } }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR', message: error instanceof Error ? error.message : '通知配置读取失败', retryable: true,
    }))
  }
}

export async function saveNotificationConfig(
  config: unknown,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  const parsed = await apiClient.PUT('/api/notifications', {
    body: { document: config },
    signal,
  })
  if (!parsed.success) return parsed
  return { success: true, data: parsed.data?.document ?? parsed.data, meta: parsed.meta }
}

export async function testNotificationChannel(
  channel: string,
  config: unknown,
  signal?: AbortSignal,
): Promise<ApiResponse> {
  const payload = { channel, config }
  const parsed = await apiClient.POST('/api/notifications/test', {
    body: isRecord(config) ? { channel, config } : { channel },
    bodySerializer: () => JSON.stringify(payload),
    signal,
  })
  if (!parsed.success) return parsed
  const data: Record<string, unknown> = isRecord(parsed.data) ? parsed.data : {}
  return {
    success: data.success !== false,
    data: { success: data.success !== false, message: typeof data.message === 'string' ? data.message : '' },
    message: typeof data.message === 'string' ? data.message : undefined,
  }
}

export async function testConnection(adbPath?: string, address?: string, signal?: AbortSignal): Promise<ApiResponse> {
  void adbPath
  void address
  const reconcile = await fetchJson(apiClient.POST('/api/device/reconcile', {
    body: { confirm: true },
    signal,
  }))
  if (!reconcile.success) return reconcile
  const connect = await fetchJson(apiClient.POST('/api/device/connect', {
    body: {},
    signal,
  }))
  if (!connect.success) return connect
  const device: Partial<Schemas['DeviceView']> = isRecord(connect.data) ? connect.data : {}
  const core: Partial<Schemas['DeviceCoreView']> = isRecord(device.core) ? device.core : {}
  const version = typeof core.version === 'string' && core.version ? `（Core ${core.version}）` : ''
  return {
    success: true,
    data: { success: true, message: `设备对账与 Core 连接测试通过${version}` },
    meta: connect.meta,
  }
}

export interface DiscoverDevicesQuery {
  adbPath?: string
  address?: string
  preset?: string
  clientType?: string
}

export async function discoverDevices(query: DiscoverDevicesQuery = {}, signal?: AbortSignal): Promise<ApiResponse> {
  const params: {
    adbPath?: string
    address?: string
    preset?: string
    clientType?: string
  } = {}
  if (query.adbPath && query.adbPath.trim()) params.adbPath = query.adbPath.trim()
  if (query.address && query.address.trim()) params.address = query.address.trim()
  if (query.preset && query.preset.trim()) params.preset = query.preset.trim()
  if (query.clientType && query.clientType.trim()) params.clientType = query.clientType.trim()
  return fetchJson(apiClient.GET('/api/device/discover', {
    params: { query: params },
    signal,
  }))
}

export async function updateMaaCore(version?: string): Promise<ApiResponse> {
  const body: Schemas['MaintenanceCoreUpdateBody'] = {}
  if (version === 'stable' || version === 'beta' || version === 'alpha') body.channel = version
  else if (version && version.trim()) body.version = version.trim()
  return fetchJson(apiClient.POST('/api/maintenance/core-update', { body }))
}

export async function updateMaaCli(_channel?: string): Promise<ApiResponse> {
  void _channel
  return failure('request.unsupported', 'MAA CLI 层已由 Go 直连 Core 替代，不再提供 CLI 更新')
}

export async function saveUpdateChannel(
  scope: UpdateChannelScope,
  channel: string,
): Promise<ApiResponse> {
  if (scope === 'cli') return failure('request.unsupported', 'MAA CLI 更新渠道已移除')
  if (channel !== 'stable' && channel !== 'beta' && channel !== 'alpha') {
    return failure('validation.invalid_argument', 'Core 渠道必须是 stable、beta 或 alpha')
  }
  const result = await mutateMaintenanceDocument(document => ({ ...document, coreChannel: channel }))
  if (!result.success) return result
  return { success: true, data: { channelPersisted: true }, meta: result.meta }
}

export async function hotUpdateResources(): Promise<ApiResponse> {
  return fetchJson(apiClient.POST('/api/maintenance/resource-update', { body: {} }))
}

export async function setupAutoUpdate(config: AutoUpdateConfig): Promise<ApiResponse> {
  const result = await mutateMaintenanceDocument(document => {
    const previous = isRecord(document.autoUpdate) ? document.autoUpdate : {}
    return {
      ...document,
      autoUpdate: {
        ...previous,
        enabled: config.enabled === true,
        intervalMinutes: config.intervalMinutes,
        updateCore: config.updateCore !== false,
        updateResource: config.updateResource === true,
        warnOnFailure: config.warnOnFailure === true,
      },
    }
  })
  if (!result.success) return result
  return { success: true, data: { success: true, message: '自动更新设置已保存' }, meta: result.meta }
}

export async function checkMaintenanceUpdate(): Promise<ApiResponse<MaintenanceUpdateCheck>> {
  const result = await fetchJson(apiClient.POST('/api/maintenance/check-update'))
  if (!result.success) return apiFailureResult<MaintenanceUpdateCheck>(result)
  const data = normalizeMaintenanceUpdateCheck(result.data)
  if (!data) return contractFailure<MaintenanceUpdateCheck>('检查更新结果格式不正确')
  return { ...result, data }
}

export async function cancelMaintenanceUpdate(jobId: string): Promise<ApiResponse> {
  return fetchJson(apiClient.POST('/api/maintenance/cancel', { body: { jobId } }))
}

export async function getMaintenanceDiagnostics(signal?: AbortSignal): Promise<ApiResponse<MaintenanceDiagnostics>> {
  const result = await fetchJson(apiClient.GET('/api/maintenance/diagnostics', { signal }))
  if (!result.success) return apiFailureResult<MaintenanceDiagnostics>(result)
  const data = normalizeMaintenanceDiagnostics(result.data)
  if (!data) return contractFailure<MaintenanceDiagnostics>('维护诊断结果格式不正确')
  return { ...result, data }
}

export async function refreshReferenceData(): Promise<ApiResponse<ReferenceDataState>> {
  const result = await fetchJson(apiClient.POST('/api/maintenance/reference/refresh'))
  if (!result.success) return apiFailureResult<ReferenceDataState>(result)
  const data = normalizeReferenceData(result.data)
  if (!data) return contractFailure<ReferenceDataState>('参考数据状态格式不正确')
  return { ...result, data }
}

export async function startCoreUpdateJob(body: { channel?: string; version?: string; sha256?: string }): Promise<ApiResponse> {
  return fetchJson(apiClient.POST('/api/maintenance/core-update', { body }))
}

export async function startResourceUpdateJob(body: { sha256?: string } = {}): Promise<ApiResponse> {
  return fetchJson(apiClient.POST('/api/maintenance/resource-update', { body }))
}

export interface OperatorDirectoryEntry {
  id: string
  name: string
}

export interface OperatorIdentitySnapshot {
  displayName: string
  operatorId: string
  signature: string
  operators: OperatorDirectoryEntry[]
}

export async function getOperatorIdentitySnapshot(signal?: AbortSignal): Promise<ApiResponse<OperatorIdentitySnapshot>> {
  const [config, operators] = await Promise.all([
    fetchJson(apiClient.GET('/api/config/{namespace}', {
      params: { path: { namespace: 'ui' } },
      signal,
    })),
    fetchJson(apiClient.GET('/api/data/operators', { signal })),
  ])
  if (!config.success) return apiFailureResult<OperatorIdentitySnapshot>(config)
  if (!operators.success) return apiFailureResult<OperatorIdentitySnapshot>(operators)
  const document: Record<string, unknown> = isRecord(config.data?.document) ? config.data.document : {}
  const operatorData: Partial<Schemas['OperatorListBody']> = isRecord(operators.data) ? operators.data : {}
  const items = Array.isArray(operatorData.items) ? operatorData.items : []
  return {
    success: true,
    data: {
      displayName: typeof document.displayName === 'string' ? document.displayName : '',
      operatorId: typeof document.operatorId === 'string' && document.operatorId.trim() ? document.operatorId : 'char_002_amiya',
      signature: typeof document.signature === 'string' ? document.signature : '',
      operators: items.flatMap(item => {
        if (!isRecord(item) || typeof item.id !== 'string') return []
        return [{
          id: item.id,
          name: typeof item.name === 'string' ? item.name : item.id,
        }]
      }),
    },
    meta: config.meta,
  }
}

export async function saveOperatorIdentity(identity: OperatorIdentityDraft): Promise<ApiResponse> {
  for (let attempt = 0; attempt < 3; attempt += 1) {
    const current = await fetchJson(apiClient.GET('/api/config/{namespace}', {
      params: { path: { namespace: 'ui' } },
    }))
    if (!current.success) return current
    const document = isRecord(current.data?.document) ? current.data.document : {}
    const written = await writeMaintenanceLikeConfig('ui', {
      ...document,
      displayName: identity.displayName,
      operatorId: identity.operatorId,
      signature: identity.signature,
    }, current.data?.revision)
    if (written.success) return written
    if (written.errorInfo?.code === 'config.revision_conflict' && attempt < 2) continue
    return written
  }
  return failure('config.revision_conflict', '界面配置已被更新，请重试')
}

async function writeMaintenanceLikeConfig(
  namespace: string,
  document: Record<string, unknown>,
  revision?: number,
): Promise<ApiResponse<ConfigResourceWire>> {
  const body: Schemas['ConfigPutBody'] = { document }
  if (typeof revision === 'number') body.revision = revision
  return fetchJson(apiClient.PUT('/api/config/{namespace}', {
    params: { path: { namespace } },
    body,
  }))
}

export interface PreviewSettings {
  defaultMode: 'off' | 'snapshot' | 'live'
  snapshotIntervalSeconds: number
  revision: number
}

export async function getPreviewSettings(signal?: AbortSignal): Promise<ApiResponse<PreviewSettings>> {
  const result = await fetchJson(apiClient.GET('/api/config/{namespace}', {
    params: { path: { namespace: 'preview' } },
    signal,
  }))
  if (!result.success) return apiFailureResult<PreviewSettings>(result)
  const document: Record<string, unknown> = isRecord(result.data?.document) ? result.data.document : {}
  const mode = document.defaultMode === 'off' || document.defaultMode === 'live' ? document.defaultMode : 'snapshot'
  const interval = typeof document.snapshotIntervalSeconds === 'number' ? document.snapshotIntervalSeconds : 10
  return {
    success: true,
    data: { defaultMode: mode, snapshotIntervalSeconds: interval, revision: result.data?.revision ?? 0 },
    meta: result.meta,
  }
}

export async function savePreviewSettings(defaultMode: PreviewSettings['defaultMode'], snapshotIntervalSeconds: number): Promise<ApiResponse> {
  const current = await fetchJson(apiClient.GET('/api/config/{namespace}', {
    params: { path: { namespace: 'preview' } },
  }))
  if (!current.success) return current
  const document: Record<string, unknown> = isRecord(current.data?.document) ? current.data.document : {}
  return writeMaintenanceLikeConfig('preview', {
    ...document,
    defaultMode,
    snapshotIntervalSeconds,
  }, current.data?.revision)
}
