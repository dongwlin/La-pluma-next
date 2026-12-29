import { apiFixtures, DEFAULT_PROFILE_ID } from '../visual/fixtures'

export interface SearchResultFixture {
  stage: string
  keyword: string
  orderBy: string
  page: number
  limit: number
  total: number
  hasNext: boolean
  copilots: Array<{
    id: string
    uri: string
    title: string
    views: number
    hotScore: number
  }>
}

export const SEARCH_RESULT: SearchResultFixture = {
  stage: '1-7',
  keyword: '1-7',
  orderBy: 'hot',
  page: 1,
  limit: 30,
  total: 5,
  hasNext: false,
  copilots: Array.from({ length: 5 }, (_, index) => ({
    id: String(20001 + index),
    uri: `prts://${20001 + index}`,
    title: `性能基线作业 ${index + 1}`,
    views: 100 - index,
    hotScore: 10 - index,
  })),
}

export const EMPTY_SEARCH_RESULT: SearchResultFixture = {
  stage: '',
  keyword: '',
  orderBy: 'hot',
  page: 1,
  limit: 30,
  total: 0,
  hasNext: false,
  copilots: [],
}

export const EMPTY_OPERBOX = {
  profileId: DEFAULT_PROFILE_ID,
  capturedAt: null,
  timestamp: null,
  operCount: 0,
  operTotal: 0,
  data: [],
  allOpers: [],
  recognition: { status: 'missing', total: 0, owned: 0 },
}

interface LogRecordFixture {
  seq: number
  ts: number
  level: string
  source: string
  msg: string
}

interface LogPageFixture {
  items: LogRecordFixture[]
  nextCursor: string
}

const logBaseTime = Date.parse('2026-10-24T04:00:00+08:00')

const initialLogRecords = Array.from({ length: 180 }, (_, index): LogRecordFixture => ({
  seq: index + 1,
  ts: logBaseTime,
  level: 'INFO',
  source: 'core',
  msg: `基线日志 ${String(index + 1).padStart(3, '0')}：关卡 1-7 任务状态已同步`,
}))

const appendedLogRecords = [
  ...initialLogRecords,
  ...Array.from({ length: 20 }, (_, index): LogRecordFixture => ({
    seq: 181 + index,
    ts: logBaseTime + 1000,
    level: 'INFO',
    source: 'core',
    msg: `追加日志 ${String(index + 1).padStart(3, '0')}：关卡 1-7 任务状态已同步`,
  })),
]

export const INITIAL_LOGS: LogPageFixture = {
  items: initialLogRecords,
  nextCursor: '',
}

export const APPENDED_LOGS: LogPageFixture = {
  items: appendedLogRecords,
  nextCursor: '',
}

export interface TrainingQueueItemFixture {
  operatorId: string
  operator: { name: string; rarity: number; profession: string }
  currentElite: number
  targetElite: number
  materials: Array<{
    id: string
    name: string
    iconId: string
    count: number
    have: number
    needed: number
    stillNeeded: number
  }>
  lmd: { needed: number; have: number; stillNeeded: number }
  progress: number
  isComplete: boolean
  [key: string]: unknown
}

export interface TrainingQueueFixture {
  profileId: string
  revision: string
  queue: TrainingQueueItemFixture[]
  settings: Record<string, unknown>
  lastUpdated: string
  gameDate: string
  clientType: string
  flowSync: Record<string, unknown>
  [key: string]: unknown
}

const trainingQueueFixture = apiFixtures.find(fixture => fixture.path === '/training/queue' && fixture.method !== 'PUT')
export const TRAINING_QUEUE = structuredClone(trainingQueueFixture!.payload) as TrainingQueueFixture

export interface ProfileFixture {
  id: string
  name: string
  active: boolean
  taskFlow: Array<Record<string, unknown>>
  [key: string]: unknown
}

interface PlanFixture {
  id: string
  name: string
  profileIds: string[]
  failurePolicy: string
  schedule: { enabled: boolean; times: string[]; pausedTimes: string[] }
  timezoneProfileId: string | null
  [key: string]: unknown
}

interface PlanListFixture {
  items: PlanFixture[]
}

const profileFixture = apiFixtures.find(fixture => fixture.path === '/profiles')
const planFixture = apiFixtures.find(fixture => fixture.path === '/plans')
export const AUTOMATION_PROFILE = structuredClone(
  (profileFixture!.payload as { items: ProfileFixture[] }).items[0]!,
)
export const AUTOMATION_PLANS = structuredClone(planFixture!.payload as PlanListFixture)
