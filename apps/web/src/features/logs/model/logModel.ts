import type {
  LogDropItem,
  LogLevel,
  LogLevelFilter,
  LogRecord,
  LogTone,
} from '../types'

export const LOG_LEVEL_OPTIONS: readonly { readonly value: LogLevelFilter; readonly label: string }[] = [
  { value: 'all', label: '全部级别' },
  { value: 'error', label: '错误' },
  { value: 'warn', label: '警告' },
  { value: 'info', label: '信息' },
  { value: 'debug', label: '调试' },
]

export const LOG_LEVEL_LABEL: Record<LogLevel, string> = {
  error: 'ERROR',
  warn: 'WARN',
  info: 'INFO',
  debug: 'DEBUG',
}

const TONE_PRIORITY: Record<LogTone, number> = {
  muted: 0,
  default: 1,
  info: 2,
  success: 3,
  warn: 4,
  rare: 5,
  error: 6,
}

const TASK_CHAIN_FALLBACK_NAMES: Readonly<Record<string, string>> = {
  StartUp: '启动游戏',
  CloseDown: '关闭游戏',
  Fight: '刷理智',
  Recruit: '公开招募',
  Infrast: '基建换班',
  Mall: '信用商店',
  Award: '领取奖励',
  Roguelike: '集成战略',
  Reclamation: '生息演算',
  ReclamationAlgorithm: '生息演算',
  Copilot: '作业执行',
  SSSCopilot: '保全派驻',
  ParadoxCopilot: '悖论模拟',
  Depot: '仓库识别',
  OperBox: '干员识别',
  SwitchTheme: '切换主题',
  OperProgress: '干员培养',
  Custom: '自定义任务',
  SingleStep: '单步任务',
  VideoRecognition: '视频识别',
  Gacha: '抽卡',
  MiniGame: '小游戏',
  StrongholdProtocol: '卫戍协议',
}

export interface CollapsedLogItem {
  readonly key: string
  readonly record: LogRecord
  readonly count: number
  readonly members: readonly LogRecord[]
}

export interface LogCardGroup {
  readonly id: string
  readonly startTs: number
  readonly endTs: number
  readonly tone: LogTone
  readonly hasError: boolean
  readonly items: readonly CollapsedLogItem[]
}

export type TaskSectionStatus = 'running' | 'completed' | 'error' | 'stopped'

export interface TaskTimelineSection {
  readonly id: string
  readonly isGlobal: boolean
  readonly taskId?: number
  readonly taskChain?: string
  readonly title: string
  readonly startTs: number
  readonly endTs?: number
  readonly elapsedMs?: number
  readonly status: TaskSectionStatus
  readonly headerRecord?: LogRecord
  readonly cards: readonly LogCardGroup[]
  readonly recordCount: number
}

export function formatLogTime(ts: number): string {
  if (!Number.isFinite(ts) || ts <= 0) return ''
  const date = new Date(ts)
  if (Number.isNaN(date.getTime())) return ''
  return [date.getHours(), date.getMinutes(), date.getSeconds()]
    .map(part => part.toString().padStart(2, '0'))
    .join(':')
}

export function formatLogDateTime(ts: number): string {
  if (!Number.isFinite(ts) || ts <= 0) return ''
  const date = new Date(ts)
  if (Number.isNaN(date.getTime())) return ''
  const day = [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
  ].join('-')
  return `${day} ${formatLogTime(ts)}`
}

export function formatElapsedMs(elapsedMs: number): string {
  if (!Number.isFinite(elapsedMs) || elapsedMs <= 0) return '0秒'
  if (elapsedMs < 1000) return `${Math.round(elapsedMs)}ms`
  const totalSec = Math.floor(elapsedMs / 1000)
  const hours = Math.floor(totalSec / 3600)
  const minutes = Math.floor((totalSec % 3600) / 60)
  const seconds = totalSec % 60
  if (hours > 0) return `${hours}小时${minutes}分${seconds}秒`
  if (minutes > 0) return `${minutes}分${seconds}秒`
  return `${seconds}秒`
}

export function getRecordKey(record: LogRecord, fallbackIndex?: number): string {
  if (record.seq > 0) {
    return record.runId ? `${record.runId}:${record.seq}` : `seq:${record.seq}`
  }
  return `idx:${fallbackIndex ?? 0}:${record.ts}:${record.summary}`
}

export function resolveRecordTone(record: LogRecord): LogTone {
  if (record.tone) return record.tone
  if (record.level === 'error') return 'error'
  if (record.level === 'warn') return 'warn'
  if (record.level === 'debug') return 'muted'
  return 'default'
}

export function safeSerializeData(data: Readonly<Record<string, unknown>> | undefined): string {
  if (!data || Object.keys(data).length === 0) return ''
  try {
    return JSON.stringify(data)
  } catch {
    return ''
  }
}

export function filterLogRecords(
  records: readonly LogRecord[],
  options: { readonly level: LogLevelFilter; readonly search: string },
): LogRecord[] {
  const query = options.search.trim().toLocaleLowerCase('zh-CN')
  return records.filter(record => {
    if (options.level !== 'all' && record.level !== options.level) return false
    if (!query) return true
    const haystack = [
      record.summary,
      record.what,
      record.subTask,
      record.taskChain,
      record.kind,
      record.runId,
      record.source,
      record.raw,
      safeSerializeData(record.data),
    ]
      .filter(Boolean)
      .join(' ')
      .toLocaleLowerCase('zh-CN')
    return haystack.includes(query)
  })
}

function canCollapsePair(a: LogRecord, b: LogRecord): boolean {
  if (
    a.source !== b.source
    || a.level !== b.level
    || a.kind !== b.kind
    || a.summary !== b.summary
    || a.runId !== b.runId
    || a.taskChain !== b.taskChain
    || a.what !== b.what
    || a.subTask !== b.subTask
    || a.tone !== b.tone
    || a.cardSplit !== b.cardSplit
    || a.raw !== b.raw
  ) {
    return false
  }
  return safeSerializeData(a.data) === safeSerializeData(b.data)
}

export function collapseConsecutiveRecords(records: readonly LogRecord[]): CollapsedLogItem[] {
  const out: CollapsedLogItem[] = []
  for (let i = 0; i < records.length; i++) {
    const record = records[i]!
    const prev = out[out.length - 1]
    if (prev && canCollapsePair(prev.members[prev.members.length - 1]!, record)) {
      out[out.length - 1] = {
        ...prev,
        count: prev.count + 1,
        members: [...prev.members, record],
      }
    } else {
      out.push({
        key: getRecordKey(record, i),
        record,
        count: 1,
        members: [record],
      })
    }
  }
  return out
}

function deriveSectionTitle(record: LogRecord): string {
  const trimmed = record.summary.trim()
  if (trimmed.startsWith('开始任务：')) {
    const rest = trimmed.slice('开始任务：'.length).trim()
    if (rest) return rest
  }
  if (record.taskChain) {
    return TASK_CHAIN_FALLBACK_NAMES[record.taskChain] ?? record.taskChain
  }
  return trimmed || '任务'
}

function buildCards(
  records: readonly LogRecord[],
  sectionId: string,
  collapseRepeats: boolean,
): LogCardGroup[] {
  const rawGroups: LogRecord[][] = []
  let current: LogRecord[] = []

  const flush = () => {
    if (current.length > 0) {
      rawGroups.push(current)
      current = []
    }
  }

  for (const record of records) {
    const split = record.cardSplit ?? 'none'
    if (split === 'before') {
      flush()
      current.push(record)
    } else if (split === 'after') {
      current.push(record)
      flush()
    } else {
      current.push(record)
    }
  }
  flush()

  return rawGroups.map((group, index) => {
    const first = group[0]!
    const last = group[group.length - 1]!
    const items = collapseRepeats
      ? collapseConsecutiveRecords(group)
      : group.map((record, i) => ({
          key: getRecordKey(record, i),
          record,
          count: 1,
          members: [record],
        }))
    let tone: LogTone = 'default'
    let hasError = false
    for (const record of group) {
      const nextTone = resolveRecordTone(record)
      if (record.level === 'error' || nextTone === 'error') hasError = true
      if (TONE_PRIORITY[nextTone] > TONE_PRIORITY[tone]) tone = nextTone
    }
    return {
      id: `${sectionId}:card:${getRecordKey(first, index)}`,
      startTs: first.ts,
      endTs: last.ts,
      tone,
      hasError,
      items,
    }
  })
}

interface MutableSection {
  id: string
  isGlobal: boolean
  taskId?: number
  taskChain?: string
  title: string
  startTs: number
  endTs?: number
  elapsedMs?: number
  status: TaskSectionStatus
  headerRecord?: LogRecord
  records: LogRecord[]
}

const TASK_END_STATUS: Readonly<Record<string, Exclude<TaskSectionStatus, 'running'>>> = {
  TaskChainCompleted: 'completed',
  TaskChainError: 'error',
  TaskChainStopped: 'stopped',
}

function findMatchingOpenSection(
  sections: readonly MutableSection[],
  record: LogRecord,
): MutableSection | null {
  if (record.taskId && record.taskId > 0) {
    for (let i = sections.length - 1; i >= 0; i--) {
      const candidate = sections[i]!
      if (!candidate.isGlobal && candidate.status === 'running' && candidate.taskId === record.taskId) {
        return candidate
      }
    }
  }
  if (record.taskChain) {
    for (let i = sections.length - 1; i >= 0; i--) {
      const candidate = sections[i]!
      if (!candidate.isGlobal && candidate.status === 'running' && candidate.taskChain === record.taskChain) {
        return candidate
      }
    }
  }
  return null
}

function readElapsedMs(record: LogRecord, startTs: number): number | undefined {
  const raw = record.data?.elapsedMs
  if (typeof raw === 'number' && Number.isFinite(raw) && raw >= 0) return raw
  if (record.ts > 0 && startTs > 0 && record.ts >= startTs) return record.ts - startTs
  return undefined
}

const COALESCED_SYNC_SUBTASKS = new Set(['DepotInfo', 'OperBoxInfo'])

function isRedundantCompletedEcho(record: LogRecord, matchedCompleted: boolean): boolean {
  if (matchedCompleted && record.what === 'TaskChainCompleted') return true
  if (
    (record.source === 'run' || record.source === 'system')
    && (record.summary.startsWith('开始步骤：') || record.summary.startsWith('步骤完成：'))
  ) {
    return true
  }
  return false
}

function coalesceSectionSyncRecords(
  cards: readonly LogCardGroup[],
  sectionId: string,
): LogCardGroup[] {
  const groups = new Map<string, LogRecord[]>()
  for (const card of cards) {
    for (const item of card.items) {
      const subTask = item.record.subTask
      if (subTask && COALESCED_SYNC_SUBTASKS.has(subTask)) {
        const list = groups.get(subTask) ?? []
        list.push(...item.members)
        groups.set(subTask, list)
      }
    }
  }
  if (groups.size === 0) return [...cards]

  const lastKeyBySubTask = new Map<string, string>()
  for (const card of cards) {
    for (const item of card.items) {
      const subTask = item.record.subTask
      if (subTask && COALESCED_SYNC_SUBTASKS.has(subTask)) {
        lastKeyBySubTask.set(subTask, item.key)
      }
    }
  }

  const out: LogCardGroup[] = []
  for (const card of cards) {
    const nextItems: CollapsedLogItem[] = []
    let startTs = Number.POSITIVE_INFINITY
    let endTs = 0
    for (const item of card.items) {
      const subTask = item.record.subTask
      if (subTask && COALESCED_SYNC_SUBTASKS.has(subTask)) {
        if (lastKeyBySubTask.get(subTask) !== item.key) continue
        const members = groups.get(subTask) ?? [...item.members]
        const latest = members[members.length - 1] ?? item.record
        const first = members[0] ?? latest
        nextItems.push({
          key: item.key,
          record: latest,
          count: members.length,
          members,
        })
        if (first.ts > 0 && first.ts < startTs) startTs = first.ts
        if (latest.ts > endTs) endTs = latest.ts
        continue
      }
      nextItems.push(item)
      const firstMember = item.members[0] ?? item.record
      const lastMember = item.members[item.members.length - 1] ?? item.record
      if (firstMember.ts > 0 && firstMember.ts < startTs) startTs = firstMember.ts
      if (lastMember.ts > endTs) endTs = lastMember.ts
    }
    if (nextItems.length === 0) continue
    out.push({
      ...card,
      id: `${sectionId}:card:${nextItems[0]!.key}`,
      startTs: Number.isFinite(startTs) ? startTs : card.startTs,
      endTs: endTs > 0 ? endTs : card.endTs,
      items: nextItems,
    })
  }
  return out
}

export function buildTimelineSections(
  records: readonly LogRecord[],
  collapseRepeats: boolean,
): TaskTimelineSection[] {
  const sections: MutableSection[] = []

  const ensureGlobalSection = (ts: number): MutableSection => {
    const last = sections[sections.length - 1]
    if (last && last.isGlobal) return last
    const created: MutableSection = {
      id: `global:${sections.length}:${ts}`,
      isGlobal: true,
      title: '系统事件',
      startTs: ts,
      status: 'running',
      records: [],
    }
    sections.push(created)
    return created
  }

  for (let i = 0; i < records.length; i++) {
    const record = records[i]!
    if (record.kind === 'section') {
      sections.push({
        id: `section:${getRecordKey(record, i)}`,
        isGlobal: false,
        ...(record.taskId && record.taskId > 0 ? { taskId: record.taskId } : {}),
        ...(record.taskChain ? { taskChain: record.taskChain } : {}),
        title: deriveSectionTitle(record),
        startTs: record.ts,
        status: 'running',
        headerRecord: record,
        records: [],
      })
      continue
    }

    const endStatus = record.what ? TASK_END_STATUS[record.what] : undefined
    if (endStatus) {
      const matched = findMatchingOpenSection(sections, record)
      if (matched) {
        matched.status = endStatus
        matched.endTs = record.ts
        matched.elapsedMs = readElapsedMs(record, matched.startTs)
        if (!isRedundantCompletedEcho(record, endStatus === 'completed')) {
          matched.records.push(record)
        }
        continue
      }
    }

    if (isRedundantCompletedEcho(record, false) && sections.some(s => !s.isGlobal)) {
      continue
    }

    const target = sections.length > 0 ? sections[sections.length - 1]! : ensureGlobalSection(record.ts)
    target.records.push(record)
  }

  return sections.map(section => ({
    id: section.id,
    isGlobal: section.isGlobal,
    ...(section.taskId !== undefined ? { taskId: section.taskId } : {}),
    ...(section.taskChain ? { taskChain: section.taskChain } : {}),
    title: section.title,
    startTs: section.startTs,
    ...(section.endTs !== undefined ? { endTs: section.endTs } : {}),
    ...(section.elapsedMs !== undefined ? { elapsedMs: section.elapsedMs } : {}),
    status: section.status,
    ...(section.headerRecord ? { headerRecord: section.headerRecord } : {}),
    cards: coalesceSectionSyncRecords(
      buildCards(section.records, section.id, collapseRepeats),
      section.id,
    ),
    recordCount: section.records.length,
  }))
}

export function extractDropItems(data: Readonly<Record<string, unknown>> | undefined): LogDropItem[] {
  if (!data || !Array.isArray(data.drops)) return []
  return data.drops.flatMap(entry => {
    if (!entry || typeof entry !== 'object' || Array.isArray(entry)) return []
    const item = entry as Record<string, unknown>
    const name = typeof item.name === 'string' && item.name.trim()
      ? item.name.trim()
      : typeof item.itemId === 'string' ? item.itemId : ''
    if (!name) return []
    return [{
      itemId: typeof item.itemId === 'string' ? item.itemId : name,
      name,
      add: typeof item.add === 'number' && Number.isFinite(item.add) ? item.add : 0,
      total: typeof item.total === 'number' && Number.isFinite(item.total) ? item.total : 0,
    }]
  })
}

export function extractStringArray(
  data: Readonly<Record<string, unknown>> | undefined,
  key: string,
): string[] {
  if (!data || !Array.isArray(data[key])) return []
  return data[key].filter((item): item is string => typeof item === 'string' && item.trim().length > 0)
}

export function formatRecordDetailPayload(record: LogRecord): {
  readonly rawText: string | null
  readonly dataJson: string | null
} {
  let rawText: string | null = null
  let rawCompact: string | null = null

  if (record.raw) {
    const trimmedRaw = record.raw.trim()
    if (trimmedRaw && trimmedRaw !== '{}' && trimmedRaw !== '[]') {
      try {
        const parsed: unknown = JSON.parse(trimmedRaw)
        rawText = JSON.stringify(parsed, null, 2)
        rawCompact = JSON.stringify(parsed)
      } catch {
        rawText = record.raw
        rawCompact = trimmedRaw
      }
    }
  }

  let dataJson: string | null = null
  if (record.data) {
    const filteredEntries = Object.entries(record.data).filter(([key]) => key !== 'profileId')
    if (filteredEntries.length > 0) {
      const filteredData = Object.fromEntries(filteredEntries)
      try {
        const compact = JSON.stringify(filteredData)
        if (!rawCompact || rawCompact !== compact) {
          dataJson = JSON.stringify(filteredData, null, 2)
        }
      } catch {
        dataJson = null
      }
    }
  }

  return { rawText, dataJson }
}

export function hasMeaningfulDetails(record: LogRecord, count: number): boolean {
  if (count > 1) return true
  const { rawText, dataJson } = formatRecordDetailPayload(record)
  return Boolean(rawText || dataJson)
}
