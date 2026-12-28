import type {
  AgentRun,
  RunChainProfileProgress,
  RunProgress,
  RunSnapshot,
  RunState,
  RunTaskResult,
  StopRunResult,
} from '../types'

type JsonRecord = Record<string, unknown>

const isRecord = (value: unknown): value is JsonRecord => (
  Boolean(value) && typeof value === 'object' && !Array.isArray(value)
)

const text = (value: unknown): string | null => (
  typeof value === 'string' && value.trim() ? value.trim() : null
)

const finiteNumber = (value: unknown): number | null => (
  typeof value === 'number' && Number.isFinite(value) ? value : null
)

export interface WireStepDefinition {
  name?: string
  type: string
  params?: unknown
  required?: boolean
  sourceTaskKey?: string
}

export interface WireStepProgress {
  index: number
  type: string
  state: string
  progress?: unknown
}

export interface WireProgress {
  planId?: string
  currentProfileIndex?: number
  totalProfiles?: number
  profiles?: Array<{ profileId: string; profileName?: string; status: string }> | null
  currentStep?: number
  totalSteps?: number
  currentType?: string
  steps?: WireStepProgress[] | null
  stopIntent?: string
  degraded?: boolean
  fight?: unknown
  roguelike?: JsonRecord | null
  reclamation?: JsonRecord | null
  copilot?: unknown
  operProgress?: unknown
  switchTheme?: unknown
  [key: string]: unknown
}

export interface WireRunView {
  id: string
  operationId: string
  state: string
  profileId?: string | null
  planId?: string | null
  deviceKey?: string
  createdAt?: string
  startedAt?: string | null
  finishedAt?: string | null
  plan?: { steps?: WireStepDefinition[] | null; onFailure?: string } | null
  progress?: WireProgress | null
  result?: unknown
  error?: { code?: string; message?: string; details?: unknown; retryable?: boolean; statusCode?: number } | null
  recovery?: { source?: string; previousState?: string | null; deviceState?: string } | null
  revision?: number
  links?: { self?: string; stop?: string }
}

/** 新 Run 状态映射到既有前端展示词汇（queued→accepted、paused→waiting）。 */
export function mapWireState(state: string): RunState {
  if (state === 'queued') return 'accepted'
  if (state === 'paused') return 'waiting'
  if (state === 'running' || state === 'stopping' || state === 'succeeded'
    || state === 'failed' || state === 'stopped' || state === 'interrupted') {
    return state
  }
  return 'accepted'
}

function mapStepState(state: string): RunTaskResult['status'] {
  switch (state) {
    case 'succeeded': return 'success'
    case 'failed': return 'failed'
    case 'skipped': return 'skipped'
    case 'stopped': return 'stopped'
    case 'running': return 'running'
    case 'unknown': return 'failed'
    case 'not_started': return 'pending'
    default: return 'pending'
  }
}

function stepStatusForResult(state: string): 'succeeded' | 'failed' | 'stopped' | 'incomplete' {
  if (state === 'succeeded') return 'succeeded'
  if (state === 'failed') return 'failed'
  if (state === 'stopped') return 'stopped'
  return 'incomplete'
}

function mapRecentRuns(value: unknown) {
  if (!Array.isArray(value)) return []
  return value.flatMap(entry => {
    if (!isRecord(entry)) return []
    const index = finiteNumber(entry.index)
    const result = text(entry.result) ?? 'unknown'
    const outcome = result === 'passed' ? 'passed' : result === 'not_passed' ? 'not_passed' : 'unknown'
    return [{
      index,
      outcome,
      settled: true,
      floor: finiteNumber(entry.floor),
      score: finiteNumber(entry.score),
      endedAt: text(entry.endedAt),
    }]
  })
}

function mapRoguelikeSnapshot(
  wire: JsonRecord,
  command: 'roguelike' | 'reclamation',
  run: WireRunView,
): Record<string, unknown> {
  const observed = wire.observed === true
  const degraded = wire.degraded === true
  const recentRuns = Array.isArray(wire.recentRuns) ? wire.recentRuns : []
  const recentEvents = Array.isArray(wire.recentEvents)
    ? wire.recentEvents
    : Array.isArray(wire.events)
      ? wire.events
      : []
  const settlement = isRecord(wire.settlement) ? wire.settlement : null
  const investment = isRecord(wire.investment) ? wire.investment : null
  const combat = isRecord(wire.combat) ? wire.combat : null
  const blackflow = isRecord(wire.blackflow) ? wire.blackflow : null
  const lastRun = recentRuns.length > 0 && isRecord(recentRuns[recentRuns.length - 1])
    ? recentRuns[recentRuns.length - 1]
    : null
  const roundsEnded = lastRun ? finiteNumber(lastRun.index) ?? recentRuns.length : recentRuns.length
  const roundsPassed = recentRuns.filter(entry => isRecord(entry) && entry.result === 'passed').length
  const lastEvent = recentEvents.length > 0 && isRecord(recentEvents[recentEvents.length - 1])
    ? recentEvents[recentEvents.length - 1]
    : null
  const lastEventType = lastEvent ? text(lastEvent.type) : null
  const lastEventKind = lastEventType === 'RoguelikeEvent' || lastEventType === 'RoguelikeEventSelected'
    ? 'event'
    : lastEventType === 'StageInfo' || lastEventType === 'StageInfoError'
      ? 'combat'
      : lastEventType === 'RoguelikeInvestment'
        ? 'investment'
        : lastEventType?.startsWith('TaskChain')
          ? 'task'
          : lastEventType?.startsWith('RoguelikeSettlement')
            ? 'round'
            : null
  const investmentOld = investment ? {
    rounds: finiteNumber(investment.rounds) ?? 0,
    count: finiteNumber(investment.count) ?? 0,
    total: finiteNumber(investment.total),
    deposit: finiteNumber(investment.deposit),
  } : null
  const rawPhase = text(wire.phase)
  const phase = command === 'reclamation'
    ? (rawPhase === 'starting' || rawPhase === 'exploring' || rawPhase === 'ended' ? rawPhase : 'unknown')
    : observed
      ? (combat?.inCombat === true ? 'exploring' : (text(wire.currentNode) || finiteNumber(wire.currentFloor) !== null ? 'exploring' : 'unknown'))
      : 'unknown'
  const updatedAt = text(lastEvent?.at)
    ?? (isRecord(blackflow) ? text(blackflow.updatedAt) : null)
    ?? text(run.finishedAt)
    ?? text(run.startedAt)
    ?? text(run.createdAt)
    ?? new Date().toISOString()
  return {
    command,
    theme: text(wire.theme) ?? '',
    mode: finiteNumber(wire.mode),
    phase,
    currentRound: finiteNumber(wire.currentFloor),
    roundStartedAt: null,
    targetRounds: null,
    roundsStarted: roundsEnded + (observed && !settlement ? 1 : 0),
    roundsEnded,
    roundsSettled: recentRuns.length,
    roundsPassed,
    settlementSupported: settlement ? true : observed ? null : null,
    currentAction: command === 'reclamation'
      ? text(wire.currentAction)
      : text(combat?.stage) ?? text(wire.currentNode),
    lastEventKind,
    lastEventName: lastEvent ? text(lastEvent.name) : null,
    lastEventAt: lastEvent ? text(lastEvent.at) : null,
    combatCount: recentEvents.filter(entry => isRecord(entry) && (entry.type === 'StageInfo' || entry.type === 'StageInfoError' || entry.name === 'StageInfo' || entry.name === 'StageInfoError')).length,
    investment: investmentOld,
    recentRounds: mapRecentRuns(recentRuns),
    ...(blackflow ? { blackflow } : {}),
    updatedAt,
    degraded,
    observed,
  }
}

function mapRoguelikeSummary(
  wire: JsonRecord,
  run: WireRunView,
  stepState: string,
  command: 'roguelike' | 'reclamation',
): JsonRecord {
  const status = run.state === 'stopped' ? 'stopped' : stepStatusForResult(stepState)
  const recentEvents = Array.isArray(wire.recentEvents)
    ? wire.recentEvents
    : Array.isArray(wire.events)
      ? wire.events
      : []
  const recentRuns = Array.isArray(wire.recentRuns) ? wire.recentRuns : []
  const settlement = isRecord(wire.settlement) ? wire.settlement : null
  const investment = isRecord(wire.investment) ? wire.investment : null
  const blackflow = isRecord(wire.blackflow) ? wire.blackflow : null
  const strategy = isRecord(blackflow?.strategy) ? blackflow.strategy : null
  const events = recentEvents.flatMap(entry => {
    if (!isRecord(entry) || typeof entry.name !== 'string') return []
    return [{ name: entry.name, option: text(entry.option) }]
  })
  return {
    command,
    theme: text(wire.theme) ?? '',
    status: status === 'incomplete' && stepState === 'succeeded' ? 'success' : status,
    observed: wire.observed === true,
    message: text(run.error?.message) ?? '',
    settlement: settlement ? {
      gamePass: typeof settlement.gamePass === 'boolean' ? settlement.gamePass : null,
      floor: finiteNumber(settlement.floor),
      step: finiteNumber(settlement.steps),
      combat: finiteNumber(settlement.combat),
      recruit: finiteNumber(settlement.recruit),
      collection: finiteNumber(settlement.collection),
      boss: finiteNumber(settlement.boss),
      emergency: finiteNumber(settlement.emergency),
      difficulty: finiteNumber(settlement.difficulty),
      score: finiteNumber(settlement.score),
      exp: finiteNumber(settlement.exp),
      skill: text(settlement.skill),
    } : null,
    investment: investment ? {
      rounds: finiteNumber(investment.rounds) ?? 0,
      count: finiteNumber(investment.count) ?? 0,
      total: finiteNumber(investment.total),
      deposit: finiteNumber(investment.deposit),
      reachedLimit: investment.reachedLimit === true,
      reachedFull: investment.full === true,
    } : null,
    events,
    coppers: [],
    milestones: Array.isArray(blackflow?.milestones)
      ? blackflow.milestones.flatMap(entry => {
          if (!isRecord(entry) || typeof entry.id !== 'string') return []
          const label = text(entry.status) ?? ''
          return [`${entry.id}${label ? ` (${label})` : ''}`]
        })
      : [],
    warnings: Array.isArray(blackflow?.warnings)
      ? blackflow.warnings.flatMap(entry => {
          if (!isRecord(entry) || typeof entry.code !== 'string') return []
          return [text(entry.message) ?? entry.code]
        })
      : [],
    strategy: strategy ? {
      profile: text(strategy.profile),
      outcome: text(strategy.outcome),
      succeeded: typeof strategy.succeeded === 'boolean' ? strategy.succeeded : null,
    } : null,
    combats: recentEvents.filter(entry => isRecord(entry) && (entry.type === 'StageInfo' || entry.name === 'StageInfo')).length,
    taskChain: {
      started: stepState !== 'not_started',
      completed: stepState === 'succeeded',
      failed: stepState === 'failed' || stepState === 'unknown',
      stopped: stepState === 'stopped',
    },
    runs: recentRuns.length,
  }
}

type StepActionStatus = 'success' | 'skipped' | 'failed' | 'pending'

interface StepActionDescription {
  message: string
  fields?: JsonRecord
}

interface DropEntry {
  name: string
  count: number
}

const readTextList = (value: unknown): string[] => (
  Array.isArray(value)
    ? value.flatMap(entry => {
        const item = text(entry)
        return item ? [item] : []
      })
    : []
)

function readDropEntries(value: unknown): DropEntry[] {
  if (!Array.isArray(value)) return []
  return value.flatMap(entry => {
    if (!isRecord(entry)) return []
    const name = text(entry.name)
    const count = finiteNumber(entry.count)
    return name && count !== null && count > 0 ? [{ name, count }] : []
  })
}

function formatDropEntries(entries: readonly DropEntry[]): string {
  return entries.map(entry => `${entry.name} × ${entry.count}`).join(', ')
}

function readMastery(value: unknown): [number, number, number] | undefined {
  if (!Array.isArray(value) || value.length !== 3) return undefined
  const levels: number[] = []
  for (const raw of value) {
    const level = finiteNumber(raw)
    if (level === null || !Number.isInteger(level) || level < 0 || level > 3) return undefined
    levels.push(level)
  }
  return [levels[0]!, levels[1]!, levels[2]!]
}

function readFightDrops(data: JsonRecord): DropEntry[] {
  const drops = readDropEntries(data.drops)
  return drops.length > 0 ? drops : readDropEntries(data.cumulativeDrops)
}

function readOperProgressDetails(value: unknown): JsonRecord[] {
  if (!Array.isArray(value)) return []
  return value.flatMap(entry => {
    if (!isRecord(entry)) return []
    const name = text(entry.name)
    const result = text(entry.result)
    if (!name || (result !== 'Success' && result !== 'Failed' && result !== 'Skipped')) return []
    const role = text(entry.role)
    const resultDetail = text(entry.resultDetail) ?? ''
    const elite = finiteNumber(entry.elite)
    const skillLevel = finiteNumber(entry.skillLevel)
    const skillMastery = readMastery(entry.skillMastery)
    return [{
      name,
      ...(role ? { role } : {}),
      result,
      resultDetail,
      ...(elite !== null ? { elite } : {}),
      ...(skillLevel !== null ? { skillLevel } : {}),
      ...(skillMastery ? { skillMastery } : {}),
    }]
  })
}

function describeStepAction(
  task: string,
  actionType: string,
  status: StepActionStatus,
  data: JsonRecord | null,
  errorMessage: string | null,
  params: JsonRecord | null,
): StepActionDescription {
  if (status === 'failed') return { message: errorMessage ?? `${task}执行失败` }
  if (status === 'skipped') return { message: `${task}已跳过` }
  if (status !== 'success') return { message: `${task}未完成` }

  switch (actionType) {
    case 'fight': {
      if (!data) return { message: `${task}完成` }
      const stage = text(data.stage) ?? ''
      const times = finiteNumber(data.times) ?? finiteNumber(data.battles) ?? 0
      const drops = readFightDrops(data)
      const dropCount = drops.length
      const sanityAfter = finiteNumber(data.sanityAfter)
      const sanityBefore = finiteNumber(data.sanityBeforeStage)
      const sanityDepleted = sanityAfter === 0 || (times === 0 && sanityBefore === 0)
      const details: string[] = []
      if (times > 0) details.push(`${stage || '当前关卡'} × ${times}`)
      else if (stage) details.push(stage)
      if (dropCount > 0) details.push(`获得 ${dropCount} 种掉落`)
      if (sanityDepleted) details.push('理智已耗尽')
      return {
        message: details.length > 0 ? `作战完成：${details.join('；')}` : '理智作战已完成',
        fields: {
          stage,
          times,
          dropCount,
          drops: formatDropEntries(drops),
          sanityDepleted,
        },
      }
    }
    case 'depot': {
      const itemCount = finiteNumber(data?.itemCount) ?? 0
      if (itemCount > 0) return { message: `${task}完成，共 ${itemCount} 项` }
      return { message: data?.done === true ? `${task}完成` : `${task}完成，但未获取到仓库数据` }
    }
    case 'operbox': {
      const operCount = finiteNumber(data?.operCount) ?? 0
      if (operCount > 0) return { message: `${task}完成，共 ${operCount} 名干员` }
      return { message: data?.done === true ? `${task}完成` : `${task}完成，但未获取到干员数据` }
    }
    case 'award':
      return { message: `${task}完成` }
    case 'infrast': {
      const configuredFacilities = readTextList(params?.facility)
      if (configuredFacilities.length === 0) return { message: `${task}完成` }
      return {
        message: `${task}完成，处理 ${configuredFacilities.length} 类设施`,
        fields: { configuredFacilities },
      }
    }
    case 'operprogress': {
      const observed = data?.observed === true
      const details = readOperProgressDetails(data?.details)
      const summary = isRecord(data?.summary) ? data.summary : null
      const successCount = finiteNumber(summary?.success) ?? 0
      const failedCount = finiteNumber(summary?.failed) ?? 0
      const skippedCount = finiteNumber(summary?.skipped) ?? 0
      const parts: string[] = []
      if (successCount > 0) parts.push(`成功 ${successCount} 项`)
      if (failedCount > 0) parts.push(`失败 ${failedCount} 项`)
      if (skippedCount > 0) parts.push(`跳过 ${skippedCount} 项`)
      return {
        message: observed
          ? (parts.length > 0 ? `${task}完成：${parts.join('；')}` : `${task}完成`)
          : `${task}流程已完成，游戏结果未确认`,
        fields: {
          observed,
          ...(details.length > 0 ? { details } : {}),
        },
      }
    }
    case 'switchtheme': {
      const observed = data?.observed === true
      if (!observed) {
        return { message: `${task}流程已完成，游戏结果未确认`, fields: { observed } }
      }
      if (data?.skipped === true || text(data?.status) === 'skipped') {
        return { message: `${task}已跳过`, fields: { observed } }
      }
      const notFound = readTextList(data?.notFound)
      if (notFound.length > 0) {
        return { message: `${task}完成，未找到主题：${notFound.join('、')}`, fields: { observed } }
      }
      return { message: `${task}完成`, fields: { observed } }
    }
    default:
      return { message: `${task}完成` }
  }
}

function buildFightSummary(task: string, data: JsonRecord | null): JsonRecord | null {
  if (!data) return null
  const stage = text(data.stage)
  const times = finiteNumber(data.times) ?? finiteNumber(data.battles)
  const dropsText = formatDropEntries(readFightDrops(data))
  if (!stage && !dropsText) return null
  return {
    task,
    ...(stage ? { stage } : {}),
    ...(times !== null && times > 0 ? { times: String(times) } : {}),
    ...(dropsText ? { drops: dropsText } : {}),
  }
}

function mapStepResults(
  result: JsonRecord,
  definitions: WireStepDefinition[],
): {
  taskResults: RunTaskResult[]
  actions: JsonRecord[]
  errors: Array<{ task: string; error: string }>
  summaries: JsonRecord[]
  roguelikeSummary: JsonRecord | null
} {
  const steps = Array.isArray(result.steps) ? result.steps : []
  const taskResults: RunTaskResult[] = []
  const actions: JsonRecord[] = []
  const errors: Array<{ task: string; error: string }> = []
  const summaries: JsonRecord[] = []
  let roguelikeSummary: JsonRecord | null = null
  for (const raw of steps) {
    if (!isRecord(raw)) continue
    const index = finiteNumber(raw.index) ?? taskResults.length
    const definition = definitions[index]
    const type = text(raw.type) ?? definition?.type ?? 'Step'
    const actionType = type.toLowerCase()
    const name = text(definition?.name) ?? type
    const taskId = text(raw.sourceTaskKey) ?? text(definition?.sourceTaskKey) ?? `step-${index}`
    const taskState = text(raw.state) ?? 'unknown'
    const status = mapStepState(taskState)
    if (status) taskResults.push({ index, taskId, task: name, status })
    const data = isRecord(raw.data) ? raw.data : null
    const params = isRecord(definition?.params) ? definition.params : null
    const errorRecord = isRecord(raw.error) ? raw.error : null
    const errorMessage = errorRecord ? text(errorRecord.message) ?? '执行失败' : null
    const actionStatus: StepActionStatus = status === 'success'
      ? 'success'
      : status === 'skipped'
        ? 'skipped'
        : status === 'pending' || status === 'running'
          ? 'pending'
          : 'failed'
    const description = describeStepAction(name, actionType, actionStatus, data, errorMessage, params)
    actions.push({
      index,
      taskId,
      task: name,
      action: actionType,
      status: actionStatus,
      message: description.message,
      ...(description.fields ?? {}),
    })
    if (status === 'failed') errors.push({ task: name, error: errorMessage ?? '执行失败' })
    if (actionType === 'fight') {
      const fightSummary = buildFightSummary(name, data)
      if (fightSummary) summaries.push(fightSummary)
    }
    if ((type === 'Roguelike' || type === 'Reclamation') && data && !roguelikeSummary) {
      roguelikeSummary = mapRoguelikeSummary(
        data,
        { id: '' } as WireRunView,
        taskState,
        type === 'Reclamation' ? 'reclamation' : 'roguelike',
      )
    }
  }
  return { taskResults, actions, errors, summaries, roguelikeSummary }
}

function buildLegacySummary(
  run: WireRunView,
  progress: WireProgress | null,
  result: JsonRecord,
  definitions: WireStepDefinition[],
): JsonRecord {
  const counts = isRecord(result.summary) ? result.summary : {}
  const succeeded = finiteNumber(counts.succeeded) ?? 0
  const failed = finiteNumber(counts.failed) ?? 0
  const skipped = finiteNumber(counts.skipped) ?? 0
  const stoppedValue = counts.stopped
  const stopped = finiteNumber(stoppedValue) ?? finiteNumber(counts.stoppedCount) ?? 0
  const total = finiteNumber(counts.total) ?? succeeded + failed + skipped + stopped
  const startedAt = Date.parse(run.startedAt ?? run.createdAt ?? '')
  const finishedAt = Date.parse(run.finishedAt ?? '')
  const durationMs = Number.isFinite(startedAt) && Number.isFinite(finishedAt)
    ? Math.max(0, finishedAt - startedAt)
    : 0
  const { taskResults, actions, errors, summaries, roguelikeSummary } = mapStepResults(result, definitions)
  const summary: JsonRecord = {
    ...counts,
    succeeded,
    failed,
    skipped,
    stopped: run.operationId === 'run_daily_chain' && typeof stoppedValue === 'boolean' ? stoppedValue : stopped,
    unknown: finiteNumber(counts.unknown) ?? 0,
    total,
    successCount: succeeded,
    failedCount: failed,
    skippedCount: skipped + stopped,
    durationMs,
    summaries,
    reports: [],
    actions,
    errors,
    warnings: [],
    taskResults,
  }
  if (roguelikeSummary) Object.assign(summary, roguelikeSummary)
  if (run.operationId === 'run_daily_chain' && progress?.profiles && progress.profiles.length > 0) {
    const profiles = progress.profiles.map(profile => ({
      profileId: profile.profileId,
      profileName: profile.profileName ?? profile.profileId,
      status: profile.status,
      summary: null,
    }))
    summary.planId = run.planId ?? progress.planId ?? ''
    summary.planName = ''
    summary.totalProfiles = profiles.length
    summary.succeededProfiles = profiles.filter(profile => profile.status === 'succeeded').length
    summary.failedProfiles = profiles.filter(profile => profile.status === 'failed').length
    summary.pendingProfiles = profiles.filter(profile => profile.status === 'pending').length
    summary.stopped = run.state === 'stopped'
    summary.profiles = profiles
  }
  return summary
}

export function mapRunProgress(run: WireRunView): RunProgress | undefined {
  const raw = run.progress
  if (!raw) return undefined
  const definitions = run.plan?.steps ?? []
  const steps = raw.steps ?? []
  const currentIndex = typeof raw.currentStep === 'number' && raw.currentStep > 0 ? raw.currentStep - 1 : null
  const currentDefinition = currentIndex !== null ? definitions[currentIndex] : undefined
  const mappedSteps: RunTaskResult[] = steps.map((step, index) => {
    const definition = definitions[index]
    return {
      index,
      taskId: definition?.sourceTaskKey ?? `step-${index}`,
      task: definition?.name || definition?.type || step.type,
      status: mapStepState(step.state),
    }
  })
  const profiles = Array.isArray(raw.profiles)
    ? raw.profiles.map(entry => ({
        profileId: entry.profileId,
        profileName: entry.profileName ?? entry.profileId,
        status: entry.status,
      })) as RunChainProfileProgress[]
    : undefined
  const typed: JsonRecord = {}
  if (raw.roguelike && isRecord(raw.roguelike)) {
    typed.roguelike = mapRoguelikeSnapshot(raw.roguelike, 'roguelike', run)
  }
  if (raw.reclamation && isRecord(raw.reclamation)) {
    typed.roguelike = mapRoguelikeSnapshot(raw.reclamation, 'reclamation', run)
  }
  if (raw.fight !== undefined) typed.fight = raw.fight
  if (raw.copilot !== undefined) typed.copilot = raw.copilot
  if (raw.operProgress !== undefined) typed.operProgress = raw.operProgress
  if (raw.switchTheme !== undefined) typed.switchTheme = raw.switchTheme
  const stopMode = text(raw.stopIntent)
  const stopIntent = stopMode === 'afterCombat'
    ? {
        mode: 'after-combat' as const,
        requestedAt: text(run.startedAt) ?? text(run.createdAt) ?? '',
        deadline: '',
        combat: null,
      }
    : undefined
  const message = text(run.error?.message)
  return {
    planId: raw.planId || run.planId || undefined,
    currentProfileIndex: typeof raw.currentProfileIndex === 'number' ? raw.currentProfileIndex : null,
    totalProfiles: typeof raw.totalProfiles === 'number' ? raw.totalProfiles : profiles?.length,
    profiles,
    currentStep: currentIndex,
    totalSteps: typeof raw.totalSteps === 'number' ? raw.totalSteps : steps.length,
    currentTask: text(currentDefinition?.name) ?? text(raw.currentType),
    currentTaskId: text(currentDefinition?.sourceTaskKey),
    taskResults: mappedSteps,
    shouldStop: Boolean(stopMode),
    stopIntent,
    phase: run.state === 'paused' ? 'waiting_for_next' : 'running',
    message: message ?? undefined,
    degraded: raw.degraded === true || undefined,
    ...typed,
  }
}

export function mapRunView(wire: WireRunView): AgentRun {
  const definitions = wire.plan?.steps ?? []
  const progress = mapRunProgress(wire)
  let result: unknown = wire.result ?? null
  if (isRecord(wire.result)) {
    const raw = wire.result
    const legacySummary = buildLegacySummary(wire, wire.progress ?? null, raw, definitions)
    if (progress?.roguelike) legacySummary.progress = progress.roguelike
    result = { ...raw, summary: { ...(isRecord(raw.summary) ? raw.summary : {}), ...legacySummary } }
  }
  const startedAt = wire.startedAt ?? null
  const finishedAt = wire.finishedAt ?? null
  let durationMs: number | null = null
  if (startedAt && finishedAt) {
    const delta = Date.parse(finishedAt) - Date.parse(startedAt)
    if (Number.isFinite(delta)) durationMs = Math.max(0, delta)
  }
  return {
    runId: wire.id,
    operationId: wire.operationId,
    ...(wire.profileId ? { profileId: wire.profileId } : {}),
    state: mapWireState(wire.state),
    acceptedAt: wire.createdAt,
    startedAt,
    finishedAt,
    durationMs,
    progress,
    result,
    ...(wire.error ? {
      error: {
        code: wire.error.code,
        message: wire.error.message,
        details: isRecord(wire.error.details) ? wire.error.details : undefined,
        retryable: wire.error.retryable,
        statusCode: wire.error.statusCode,
      },
    } : {}),
    ...(wire.recovery ? {
      recovery: {
        source: wire.recovery.source,
        previousState: wire.recovery.previousState && ['queued', 'running', 'paused', 'stopping'].includes(wire.recovery.previousState)
          ? mapWireState(wire.recovery.previousState) as 'running' | 'waiting' | 'accepted' | 'stopping'
          : null,
        executionResumed: false,
        deviceState: 'unknown',
      },
    } : {}),
    links: {
      self: wire.links?.self ?? `/api/runs/${wire.id}`,
      ...(wire.links?.stop ? { stop: wire.links.stop } : {}),
    },
    revision: wire.revision,
    ...(wire.deviceKey ? { deviceKey: wire.deviceKey } : {}),
    ...(wire.planId ? { planId: wire.planId } : {}),
    rawPlan: wire.plan,
  }
}

export function mapRunList(items: WireRunView[] | null | undefined): AgentRun[] {
  return (items ?? []).map(mapRunView)
}

export function buildRunSnapshot(active: WireRunView[], latestTerminal: WireRunView | null): RunSnapshot {
  const activeRuns = mapRunList(active)
  const lastRun = latestTerminal ? mapRunView(latestTerminal) : null
  const run = activeRuns.find(candidate => candidate.state === 'running' || candidate.state === 'stopping')
    ?? activeRuns[0]
    ?? null
  const terminalState = run?.state
  const occupancy = {
    state: run ? 'run' as const : 'idle' as const,
    runId: run ? run.runId : null,
    runState: run ? run.state : null,
    sources: run ? ['run' as const] : [],
    lease: { state: 'free' as const },
    task: {
      isRunning: Boolean(run && (run.state === 'running' || run.state === 'stopping')),
      taskName: run?.progress?.currentTask ?? null,
      taskType: typeof run?.progress?.currentTask === 'string' ? run.progress.currentTask : null,
      stopRequested: Boolean(terminalState === 'stopping' || run?.progress?.shouldStop),
    },
    schedule: {
      isRunning: Boolean(run),
      runId: run?.runId ?? null,
      planId: run?.progress?.planId ?? null,
      currentProfileIndex: run?.progress?.currentProfileIndex ?? null,
      totalProfiles: run?.progress?.totalProfiles,
      currentStep: run?.progress?.currentStep ?? null,
      totalSteps: typeof run?.progress?.totalSteps === 'number' ? run.progress.totalSteps : undefined,
      currentTask: run?.progress?.currentTask ?? null,
      currentTaskId: run?.progress?.currentTaskId ?? undefined,
      message: run?.progress?.message ?? undefined,
      taskResults: run?.progress?.taskResults ?? [],
    },
  }
  return {
    isRunning: Boolean(activeRuns.length),
    taskName: run?.progress?.currentTask ?? null,
    taskType: run?.progress?.currentTask ?? null,
    stopRequested: Boolean(occupancy.task.stopRequested),
    run,
    activeRuns,
    lastRun,
    occupancy,
    schedule: occupancy.schedule,
  }
}

export function mapStopResponse(wire: WireRunView & { alreadyStopping?: boolean; alreadyTerminal?: boolean }, requestedMode?: string): StopRunResult {
  const run = mapRunView(wire)
  const pendingStop = requestedMode === 'after-combat' && run.state === 'running' && run.progress?.stopIntent
    ? run.progress.stopIntent
    : undefined
  return {
    stopRequested: true,
    deviceStopRequested: true,
    run,
    ...(wire.alreadyTerminal ? { alreadyTerminal: true } : {}),
    ...(wire.alreadyStopping ? { alreadyStopping: true } : {}),
    ...(pendingStop ? { pendingStop } : {}),
  }
}
