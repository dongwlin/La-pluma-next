import type { SettingsSectionId } from '@/features/settings'

export const DASHBOARD_READINESS_REFERENCE_STATUSES = ['ready', 'stale', 'missing', 'refreshing'] as const
export type DashboardReadinessReferenceStatus = (typeof DASHBOARD_READINESS_REFERENCE_STATUSES)[number]

export interface DashboardReadinessReferenceGroup {
  readonly status: DashboardReadinessReferenceStatus
  readonly updatedAt?: string
  readonly lastError?: string
}

export interface DashboardReadinessReferenceData {
  readonly status: DashboardReadinessReferenceStatus
  readonly lastError?: string
  readonly gamedata: DashboardReadinessReferenceGroup
  readonly penguin: DashboardReadinessReferenceGroup
}

export interface DashboardReadinessDiagnostics {
  readonly active: boolean
  readonly lastJob: { readonly kind: string; readonly progressPercent?: number } | null
  readonly coreActive: { readonly version: string } | null
  readonly resourceActive: { readonly version: string } | null
  readonly resourceReady: boolean
  readonly resourceVersion?: string
  readonly referenceData: DashboardReadinessReferenceData | null
}

export interface DashboardReadinessDevice {
  readonly address: string
  readonly state: string
  readonly connected: boolean
  readonly core: { readonly available: boolean; readonly version?: string }
  readonly lastError?: { readonly code?: string; readonly message?: string }
}

export type DashboardReadinessStatus = 'ready' | 'working' | 'pending'

export type DashboardReadinessAction =
  | { readonly kind: 'navigate'; readonly label: string; readonly section: SettingsSectionId }
  | { readonly kind: 'refresh-reference'; readonly label: string }

export type DashboardReadinessCheckId = 'core' | 'resource' | 'device' | 'reference'

export interface DashboardReadinessItem {
  readonly id: DashboardReadinessCheckId
  readonly title: string
  readonly status: DashboardReadinessStatus
  readonly statusLabel: string
  readonly detail: string
  readonly actions: readonly DashboardReadinessAction[]
}

export interface DashboardReadinessChecklistView {
  readonly readyCount: number
  readonly total: number
  readonly progressLabel: string
  readonly items: readonly DashboardReadinessItem[]
  readonly complete: boolean
}

export interface DashboardReadinessInput {
  readonly diagnostics: DashboardReadinessDiagnostics
  readonly device: DashboardReadinessDevice
  readonly referenceRefreshing?: boolean
}

const firstNonEmpty = (...values: Array<string | undefined>): string => (
  values.find(value => typeof value === 'string' && value.trim().length > 0)?.trim() ?? ''
)

const formatProgressDetail = (prefix: string, progressPercent: number | undefined): string => (
  progressPercent === undefined ? prefix : `${prefix}（${progressPercent}%）`
)

const deviceStateLabel = (state: string): string => {
  const normalized = state.trim()
  if (!normalized || normalized === 'unknown') return '未知'
  if (normalized === 'idle') return '待命'
  return normalized
}

const coreCheck = ({ diagnostics, device }: DashboardReadinessInput): DashboardReadinessItem => {
  const updating = diagnostics.active && diagnostics.lastJob?.kind === 'core'
  if (updating) {
    return {
      id: 'core',
      title: 'MaaCore',
      status: 'working',
      statusLabel: '更新中',
      detail: formatProgressDetail('正在更新 MaaCore', diagnostics.lastJob?.progressPercent),
      actions: [{ kind: 'navigate', label: '去安装/更新', section: 'updates' }],
    }
  }
  if (device.core.available) {
    const version = firstNonEmpty(device.core.version, diagnostics.coreActive?.version)
    return {
      id: 'core',
      title: 'MaaCore',
      status: 'ready',
      statusLabel: '就绪',
      detail: version ? `版本 ${version}` : 'MaaCore 已可用',
      actions: [],
    }
  }
  return {
    id: 'core',
    title: 'MaaCore',
    status: 'pending',
    statusLabel: '待处理',
    detail: '未检测到可用的 MaaCore，请先安装或更新',
    actions: [{ kind: 'navigate', label: '去安装/更新', section: 'updates' }],
  }
}

const resourceCheck = ({ diagnostics }: DashboardReadinessInput): DashboardReadinessItem => {
  const updating = diagnostics.active && diagnostics.lastJob?.kind === 'resource'
  if (updating) {
    return {
      id: 'resource',
      title: '游戏资源',
      status: 'working',
      statusLabel: '更新中',
      detail: formatProgressDetail('正在更新游戏资源', diagnostics.lastJob?.progressPercent),
      actions: [{ kind: 'navigate', label: '去更新资源', section: 'updates' }],
    }
  }
  if (diagnostics.resourceReady) {
    const version = firstNonEmpty(diagnostics.resourceVersion, diagnostics.resourceActive?.version)
    return {
      id: 'resource',
      title: '游戏资源',
      status: 'ready',
      statusLabel: '就绪',
      detail: version ? `版本 ${version}` : '游戏资源已就绪',
      actions: [],
    }
  }
  return {
    id: 'resource',
    title: '游戏资源',
    status: 'pending',
    statusLabel: '待处理',
    detail: '未检测到游戏资源，请先更新资源',
    actions: [{ kind: 'navigate', label: '去更新资源', section: 'updates' }],
  }
}

const deviceCheck = ({ device }: DashboardReadinessInput): DashboardReadinessItem => {
  const ready = device.connected || device.state === 'idle'
  if (ready) {
    return {
      id: 'device',
      title: '设备连接',
      status: 'ready',
      statusLabel: '就绪',
      detail: device.address.trim() || '设备已就绪',
      actions: [],
    }
  }
  const address = device.address.trim()
  const errorMessage = device.lastError?.message?.trim()
  const detail = !address
    ? '未配置设备地址'
    : errorMessage || `当前状态：${deviceStateLabel(device.state)}`
  return {
    id: 'device',
    title: '设备连接',
    status: 'pending',
    statusLabel: '待处理',
    detail,
    actions: [{ kind: 'navigate', label: '去配置设备', section: 'connection' }],
  }
}

const referenceDataDetail = (referenceData: DashboardReadinessReferenceData | null): string => {
  const lastError = referenceData?.lastError?.trim()
  const base = referenceData === null
    ? '参考数据尚未加载'
    : referenceData.status === 'missing'
      ? '尚未获取参考数据'
      : referenceData.status === 'stale'
        ? '参考数据已过期或部分数据源不可用'
        : '参考数据暂不可用'
  return lastError ? `${base}：${lastError}` : base
}

const referenceCheck = ({ diagnostics, referenceRefreshing }: DashboardReadinessInput): DashboardReadinessItem => {
  const referenceData = diagnostics.referenceData
  if (referenceRefreshing || referenceData?.status === 'refreshing') {
    return {
      id: 'reference',
      title: '参考数据',
      status: 'working',
      statusLabel: '刷新中',
      detail: '正在刷新干员材料与企鹅物流数据',
      actions: [
        { kind: 'refresh-reference', label: '立即刷新' },
        { kind: 'navigate', label: '去组件更新', section: 'updates' },
      ],
    }
  }
  if (referenceData?.status === 'ready') {
    return {
      id: 'reference',
      title: '参考数据',
      status: 'ready',
      statusLabel: '就绪',
      detail: '干员材料与企鹅物流数据已就绪',
      actions: [],
    }
  }
  return {
    id: 'reference',
    title: '参考数据',
    status: 'pending',
    statusLabel: '待处理',
    detail: referenceDataDetail(referenceData),
    actions: [
      { kind: 'refresh-reference', label: '立即刷新' },
      { kind: 'navigate', label: '去组件更新', section: 'updates' },
    ],
  }
}

export function buildDashboardReadinessChecklistView(
  input: DashboardReadinessInput,
): DashboardReadinessChecklistView {
  const items: DashboardReadinessItem[] = [
    coreCheck(input),
    resourceCheck(input),
    deviceCheck(input),
    referenceCheck(input),
  ]
  const readyCount = items.filter(item => item.status === 'ready').length
  return {
    readyCount,
    total: items.length,
    progressLabel: `环境准备 ${readyCount}/${items.length}`,
    items,
    complete: readyCount === items.length,
  }
}
