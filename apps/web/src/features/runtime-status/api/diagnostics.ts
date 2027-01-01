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

type Schemas = components['schemas']

export const RUNTIME_DIAGNOSTICS_STATUSES = ['ok', 'warn', 'error'] as const
export type RuntimeDiagnosticsStatus = (typeof RUNTIME_DIAGNOSTICS_STATUSES)[number]

export const RUNTIME_DIAGNOSTIC_CHECK_STATUSES = ['pass', 'warn', 'fail', 'unknown'] as const
export type RuntimeDiagnosticCheckStatus = (typeof RUNTIME_DIAGNOSTIC_CHECK_STATUSES)[number]

export const RUNTIME_DIAGNOSTIC_CHECK_IDS = ['runtime', 'connection', 'resource', 'execution'] as const
export type RuntimeDiagnosticCheckId = (typeof RUNTIME_DIAGNOSTIC_CHECK_IDS)[number]

export interface RuntimeDiagnosticCheck {
  id: RuntimeDiagnosticCheckId
  title: string
  status: RuntimeDiagnosticCheckStatus
  summary: string
  details: string[]
  hint?: string
  locations?: string[]
}

export interface RuntimeDiagnosticsReport {
  ok: boolean
  status: RuntimeDiagnosticsStatus
  generatedAt: string
  conclusion: string
  checks: RuntimeDiagnosticCheck[]
}

export const INVALID_DIAGNOSTICS_PAYLOAD_MESSAGE = '诊断结果格式不正确'

export const isRuntimeDiagnosticsReport = (payload: unknown): payload is RuntimeDiagnosticsReport => {
  if (!isRecord(payload)) return false
  if (typeof payload.ok !== 'boolean') return false
  if (typeof payload.status !== 'string' || !(RUNTIME_DIAGNOSTICS_STATUSES as readonly string[]).includes(payload.status)) return false
  if (typeof payload.generatedAt !== 'string' || !payload.generatedAt.trim()) return false
  if (typeof payload.conclusion !== 'string') return false
  if (!Array.isArray(payload.checks)) return false
  return payload.checks.every(check => isRecord(check)
    && typeof check.id === 'string'
    && (RUNTIME_DIAGNOSTIC_CHECK_IDS as readonly string[]).includes(check.id)
    && typeof check.title === 'string'
    && typeof check.status === 'string'
    && (RUNTIME_DIAGNOSTIC_CHECK_STATUSES as readonly string[]).includes(check.status)
    && typeof check.summary === 'string'
    && Array.isArray(check.details))
}

export interface FetchAgentDiagnosticsOptions {
  command?: string
  signal?: AbortSignal
}

export async function fetchAgentDiagnostics({
  signal,
}: FetchAgentDiagnosticsOptions = {}): Promise<ApiResponse<RuntimeDiagnosticsReport>> {
  try {
    const [diagnosticsParsed, deviceParsed] = await Promise.all([
      apiClient.GET('/api/maintenance/diagnostics', { signal }),
      apiClient.GET('/api/device', { signal }),
    ])
    if (!diagnosticsParsed.success) {
      return apiFailureResult<RuntimeDiagnosticsReport>(diagnosticsParsed)
    }
    const diagnostics: Partial<Schemas['MaintenanceDiagnostics']> = isRecord(diagnosticsParsed.data)
      ? diagnosticsParsed.data
      : {}
    const device: Partial<Schemas['DeviceView']> = deviceParsed.success && isRecord(deviceParsed.data)
      ? deviceParsed.data
      : {}
    const core: Partial<Schemas['DeviceCoreView']> = isRecord(device.core) ? device.core : {}
    const lastJob: Partial<Schemas['MaintenanceJobView']> | null = isRecord(diagnostics.lastJob)
      ? diagnostics.lastJob
      : null
    const active = diagnostics.active === true
    const deviceState = typeof device.state === 'string' ? device.state : 'unknown'
    const deviceReconciled = deviceState === 'idle'
    const coreAvailable = core.available === true
    const resourceActive = isRecord(diagnostics.resourceActive) ? diagnostics.resourceActive : null
    const resourceReady = diagnostics.resourceReady === true || resourceActive !== null
    const activeResourceVersion = resourceActive && typeof resourceActive.version === 'string'
      ? resourceActive.version
      : ''
    const resourceVersion = typeof diagnostics.resourceVersion === 'string'
      && diagnostics.resourceVersion.trim()
      ? diagnostics.resourceVersion.trim()
      : activeResourceVersion
    const jobFailed = lastJob && lastJob.stage === 'failed'
    const checks: RuntimeDiagnosticCheck[] = [
      {
        id: 'runtime',
        title: '运行环境',
        status: 'pass',
        summary: '控制面服务可访问',
        details: [
          typeof diagnostics.coreActive === 'object' && isRecord(diagnostics.coreActive) && typeof diagnostics.coreActive.version === 'string'
            ? `Core active 版本：${diagnostics.coreActive.version}`
            : '未观测到 Core active 指针',
        ],
      },
      {
        id: 'connection',
        title: '设备与 Core 连接',
        status: deviceReconciled && coreAvailable ? 'pass' : deviceReconciled ? 'warn' : 'fail',
        summary: deviceReconciled
          ? (coreAvailable ? '设备已对账，Core 可用' : '设备已对账，但 Core 未就绪')
          : '设备尚未对账',
        details: [
          `设备状态：${deviceState}`,
          `Core 可用：${coreAvailable ? '是' : '否'}${typeof core.version === 'string' && core.version ? `（${core.version}）` : ''}`,
          `设备地址：${typeof device.address === 'string' && device.address ? device.address : '未配置'}`,
        ],
        ...(deviceReconciled ? {} : { hint: '确认设备在线，或在设备页点击“测试连接”刷新状态' }),
      },
      {
        id: 'resource',
        title: '游戏资源',
        status: resourceReady ? 'pass' : 'unknown',
        summary: resourceReady
          ? (resourceActive ? '已记录资源 active 指针' : '游戏资源已就绪')
          : '未观测到在线资源 active 指针（可能使用显式资源目录）',
        details: resourceVersion ? [`资源版本：${resourceVersion}`] : [],
      },
      {
        id: 'execution',
        title: '维护与执行任务',
        status: active ? 'warn' : jobFailed ? 'warn' : 'pass',
        summary: active
          ? '维护任务正在进行'
          : jobFailed ? '最近一次维护任务失败' : '当前没有进行中的维护任务',
        details: lastJob
          ? [
              `任务类型：${String(lastJob.kind ?? '')}`,
              `阶段：${String(lastJob.stage ?? '')}`,
              ...(typeof lastJob.version === 'string' && lastJob.version ? [`版本：${lastJob.version}`] : []),
              ...(isRecord(lastJob.error) && typeof lastJob.error.message === 'string' ? [`错误：${lastJob.error.message}`] : []),
            ]
          : [],
      },
    ]
    const hasFail = checks.some(check => check.status === 'fail')
    const hasWarn = checks.some(check => check.status === 'warn') || active
    const status: RuntimeDiagnosticsStatus = hasFail ? 'error' : hasWarn ? 'warn' : 'ok'
    const report: RuntimeDiagnosticsReport = {
      ok: status === 'ok',
      status,
      generatedAt: new Date().toISOString(),
      conclusion: status === 'ok'
        ? '运行环境、连接与资源检查通过'
        : status === 'warn'
          ? '存在需要留意的事项'
          : '发现阻断执行的问题',
      checks,
    }
    return { success: true, data: report, meta: diagnosticsParsed.meta }
  } catch (error) {
    if (isAbortError(error)) throw error
    return apiFailureResponse<RuntimeDiagnosticsReport>(new ApiRequestError({
      kind: 'transport', code: 'NETWORK_ERROR',
      message: error instanceof Error ? error.message : '诊断请求失败', retryable: true,
    }))
  }
}
