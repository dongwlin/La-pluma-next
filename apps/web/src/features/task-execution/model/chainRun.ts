import { isActiveRunState, isTerminalRunState } from '../types'
import type {
  AgentRun,
  RunChainProfileProgress,
  RunChainProfileResult,
  RunChainProfileStatus,
  RunChainSummary,
} from '../types'

const CHAIN_PROFILE_STATES: ReadonlySet<string> = new Set([
  'pending',
  'running',
  'succeeded',
  'failed',
  'stopped',
])

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function isChainProfileStatus(value: unknown): value is RunChainProfileStatus {
  return typeof value === 'string' && CHAIN_PROFILE_STATES.has(value)
}

function readChainProfileProgress(value: unknown): RunChainProfileProgress | null {
  if (!isRecord(value)) return null
  if (typeof value.profileId !== 'string' || typeof value.profileName !== 'string') return null
  if (!isChainProfileStatus(value.status)) return null
  return {
    profileId: value.profileId,
    profileName: value.profileName,
    status: value.status,
    ...(typeof value.message === 'string' ? { message: value.message } : {}),
  }
}

function readChainProfiles(value: unknown): RunChainProfileProgress[] | null {
  if (!Array.isArray(value)) return null
  const profiles: RunChainProfileProgress[] = []
  for (const entry of value) {
    const profile = readChainProfileProgress(entry)
    if (!profile) return null
    profiles.push(profile)
  }
  return profiles
}

function readNumber(value: unknown): number | null {
  return typeof value === 'number' && Number.isFinite(value) ? value : null
}

/**
 * 活动 `run_daily_chain` 的链进度投影。服务端把同一份投影放进
 * Run 的 `progress` 与快照的 `schedule`；这里只认 Run 自己的进度，
 * 避免把别的流程配置借给当前 Run。
 */
export function readRunChainProgress(run: AgentRun | null): RunChainProfileProgress[] | null {
  if (!run || !isActiveRunState(run.state)) return null
  const progress = run.progress
  if (!progress || typeof progress.planId !== 'string') return null
  const profiles = readChainProfiles(progress.profiles)
  if (!profiles || profiles.length === 0) return null
  return profiles
}

export function readRunChainCurrentProfileIndex(run: AgentRun | null): number | null {
  if (!run) return null
  const index = readNumber(run.progress?.currentProfileIndex)
  if (index === null || !Number.isInteger(index) || index < 0) return null
  return index
}

function readChainProfileResults(value: unknown): RunChainProfileResult[] | null {
  if (!Array.isArray(value)) return null
  const profiles: RunChainProfileResult[] = []
  for (const entry of value) {
    const profile = readChainProfileProgress(entry)
    if (!profile || !isRecord(entry)) return null
    profiles.push({ ...profile, summary: entry.summary ?? null })
  }
  return profiles
}

/**
 * 链式执行的终态摘要。`run.result.summary` 同时出现在 succeeded、failed 与
 * stopped 三个终态；缺失或形状不符时返回 null，不根据 Run 状态伪造每配置结果。
 */
export function readRunChainSummary(run: AgentRun | null): RunChainSummary | null {
  if (!run || !isTerminalRunState(run.state)) return null
  if (!isRecord(run.result)) return null
  const summary = run.result.summary
  if (!isRecord(summary)) return null
  if (typeof summary.planId !== 'string' || typeof summary.planName !== 'string') return null
  const profiles = readChainProfileResults(summary.profiles)
  if (!profiles) return null
  const totalProfiles = readNumber(summary.totalProfiles)
  if (totalProfiles === null) return null
  return {
    planId: summary.planId,
    planName: summary.planName,
    totalProfiles,
    succeededProfiles: readNumber(summary.succeededProfiles) ?? profiles.filter(p => p.status === 'succeeded').length,
    failedProfiles: readNumber(summary.failedProfiles) ?? profiles.filter(p => p.status === 'failed').length,
    pendingProfiles: readNumber(summary.pendingProfiles) ?? profiles.filter(p => p.status === 'pending').length,
    stopped: summary.stopped === true,
    profiles,
  }
}

export function readRunChainResultMessage(run: AgentRun | null): string | null {
  if (!run || !isRecord(run.result)) return null
  const message = run.result.message
  return typeof message === 'string' && message.trim() ? message.trim() : null
}
