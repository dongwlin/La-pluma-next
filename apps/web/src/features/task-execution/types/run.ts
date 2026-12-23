// 与 apps/server/src/routes/agentContract.ts 的 Run / RunSnapshot / RunOccupancy schema 对齐；
// 这些类型只描述服务端事实，页面和控制器不得自行推导出额外的运行状态。

export const ACTIVE_RUN_STATES = ['accepted', 'waiting', 'running', 'stopping'] as const
export const TERMINAL_RUN_STATES = ['succeeded', 'failed', 'stopped', 'interrupted'] as const

export type ActiveRunState = (typeof ACTIVE_RUN_STATES)[number]
export type TerminalRunState = (typeof TERMINAL_RUN_STATES)[number]
export type RunState = ActiveRunState | TerminalRunState

const ACTIVE_RUN_STATE_SET: ReadonlySet<string> = new Set(ACTIVE_RUN_STATES)
const TERMINAL_RUN_STATE_SET: ReadonlySet<string> = new Set(TERMINAL_RUN_STATES)

export function isActiveRunState(state: unknown): state is ActiveRunState {
  return typeof state === 'string' && ACTIVE_RUN_STATE_SET.has(state)
}

export function isTerminalRunState(state: unknown): state is TerminalRunState {
  return typeof state === 'string' && TERMINAL_RUN_STATE_SET.has(state)
}

export interface RunLinks {
  self: string
  stop?: string
}

/**
 * 停止意图：`now` 立即停止设备任务；`after-combat` 等当前战斗结束后再停止，
 * 无法判定战斗状态时服务端退化为立即停止。
 */
export type StopMode = 'now' | 'after-combat'

/** 服务端受理的等待停止意图；等待期间随活动 run 的进度下发，进入 `stopping` 后消失。 */
export interface RunStopIntent {
  mode: 'after-combat'
  requestedAt: string
  deadline: string
  /** `null` 表示服务端无法判定当前是否在战斗中。 */
  combat: boolean | null
}

export const RUN_CHAIN_PROFILE_STATES = ['pending', 'running', 'succeeded', 'failed', 'stopped'] as const

export type RunChainProfileStatus = (typeof RUN_CHAIN_PROFILE_STATES)[number]

export interface RunChainProfileProgress {
  profileId: string
  profileName: string
  status: RunChainProfileStatus
  message?: string
}

export interface RunChainProfileResult extends RunChainProfileProgress {
  summary: unknown
}

/** 链式执行终态：`result.summary` 在成功、失败与停止的 Run 上都保留。 */
export interface RunChainSummary {
  planId: string
  planName: string
  totalProfiles: number
  succeededProfiles: number
  failedProfiles: number
  pendingProfiles: number
  stopped: boolean
  profiles: RunChainProfileResult[]
}

export interface RunTaskResult {
  index?: number
  itemIndex?: number
  name?: string
  status?: 'pending' | 'running' | 'success' | 'failed' | 'skipped' | 'stopped'
  error?: string
  [key: string]: unknown
}

/**
 * 活动 run 的进度投影。字段随 operationId 变化（日常流程、作业集、单任务各用一部分），
 * 因此只固定已知字段并允许服务端继续增字段。
 */
export interface RunProgress {
  scheduleId?: string | null
  /** 计划链身份；只有 run_daily_chain 提供。 */
  planId?: string | null
  /** 当前正在执行的配置序号；非链式执行或未开始时为 null。 */
  currentProfileIndex?: number | null
  totalProfiles?: number
  /** 与 `currentProfileIndex` 同步的逐配置链进度。 */
  profiles?: RunChainProfileProgress[]
  currentStep?: number | null
  totalSteps?: number | null
  currentTask?: string | null
  currentTaskId?: string | null
  /** 作业集当前条目（服务端 CopilotPlanEntry 投影）；只有 run_copilot_set 提供。 */
  currentEntry?: unknown
  /** 作业集名称；只有 run_copilot_set 提供该字段。 */
  name?: string | null
  nextEntry?: unknown
  shouldStop?: boolean
  stopIntent?: RunStopIntent
  phase?: 'starting' | 'running' | 'waiting_for_next' | string
  message?: string
  taskResults?: RunTaskResult[]
  [key: string]: unknown
}

export interface RunError {
  code?: string
  message?: string
  details?: Record<string, unknown>
  retryable?: boolean
  statusCode?: number
}

export interface RunRecovery {
  source?: string
  previousState?: ActiveRunState | null
  executionResumed?: false
  deviceState?: 'unknown'
}

export interface AgentRun {
  runId: string
  operationId: string
  /** 提交该 run 的执行配置；旧记录或未记录配置的入口缺省。 */
  profileId?: string
  state: RunState
  acceptedAt?: string
  startedAt?: string | null
  finishedAt?: string | null
  durationMs?: number | null
  progress?: RunProgress
  result?: unknown
  error?: RunError
  recovery?: RunRecovery
  links: RunLinks
  [key: string]: unknown
}

export type RunOccupancyState = 'idle' | 'pending' | 'run' | 'external' | 'unknown'

export interface RunLeaseOwner {
  pid?: number | null
  source?: string | null
  taskName?: string | null
  command?: string | null
  startedAt?: string | null
}

export interface RunLease {
  state: 'free' | 'held' | 'stale' | 'unknown'
  reason?: string | null
  owner?: RunLeaseOwner | null
}

export interface ScheduleExecutionSnapshot {
  isRunning?: boolean
  scheduleId?: string | null
  runId?: string | null
  /** 计划链身份；`run_daily_chain` 运行期间由服务端投影。 */
  planId?: string | null
  currentProfileIndex?: number | null
  totalProfiles?: number
  profiles?: RunChainProfileProgress[]
  currentStep?: number | null
  totalSteps?: number
  currentTask?: string | null
  currentTaskId?: string | null
  message?: string
  startTime?: number | null
  shouldStop?: boolean
  lastResult?: unknown
  taskResults?: RunTaskResult[]
  [key: string]: unknown
}

export interface RunOccupancy {
  state: RunOccupancyState
  runId: string | null
  runState: RunState | null
  sources: Array<'run' | 'task' | 'schedule' | 'lease'>
  lease: RunLease
  task: {
    isRunning: boolean
    taskName: string | null
    taskType: string | null
    stopRequested: boolean
  }
  schedule: ScheduleExecutionSnapshot
}

/**
 * `GET /api/agent/runs/current` 的响应。旧客户端字段原样保留，
 * `run`/`activeRuns`/`lastRun`/`occupancy` 是身份与占用事实。
 */
export interface RunSnapshot {
  isRunning?: boolean
  taskName?: string | null
  startTime?: number | null
  taskType?: string | null
  stopRequested?: boolean
  logs?: unknown[]
  schedule?: ScheduleExecutionSnapshot
  recentLogs?: unknown[]
  run: AgentRun | null
  activeRuns: AgentRun[]
  lastRun: AgentRun | null
  occupancy: RunOccupancy
  [key: string]: unknown
}

/** `POST /api/agent/actions/stop` 的 data；旧字段与目标停止结果都保留。 */
export interface StopRunResult {
  stopRequested: boolean
  deviceStopRequested: boolean
  run: AgentRun
  task?: {
    success?: boolean
    message?: string
    [key: string]: unknown
  }
  scheduleStopped?: boolean
  alreadyTerminal?: boolean
  alreadyStopping?: boolean
  acceptedRunCanceled?: boolean
  waitingRunStopped?: boolean
  /** 只有 `mode=after-combat` 被受理为等待时才返回；缺省表示服务端已立即停止。 */
  pendingStop?: RunStopIntent
  alreadyPending?: boolean
  [key: string]: unknown
}

/** 提交响应的身份字段；旧同步响应也可能完全没有这些字段。 */
export interface RunSubmissionData {
  runId?: string
  state?: RunState
  pollUrl?: string
  stopUrl?: string
  run?: AgentRun
  [key: string]: unknown
}

export function findRunById(snapshot: RunSnapshot | null, runId: string | null): AgentRun | null {
  if (!snapshot || !runId) return null
  const candidates = [snapshot.run, ...(snapshot.activeRuns || []), snapshot.lastRun]
  return candidates.find(run => run?.runId === runId) || null
}

export function readSubmittedRunId(data: unknown): string | null {
  if (!data || typeof data !== 'object' || Array.isArray(data)) return null
  const runId = (data as Record<string, unknown>).runId
  return typeof runId === 'string' && runId.trim() ? runId : null
}

export function readSubmittedRun(data: unknown, runId: string): AgentRun | null {
  if (!data || typeof data !== 'object' || Array.isArray(data)) return null
  const run = (data as Record<string, unknown>).run
  if (!run || typeof run !== 'object' || Array.isArray(run)) return null
  const candidate = run as AgentRun
  return typeof candidate.runId === 'string' && candidate.runId === runId ? candidate : null
}
