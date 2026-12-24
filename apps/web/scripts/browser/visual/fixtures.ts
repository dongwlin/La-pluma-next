import type { Page, Route } from '@playwright/test'

export const FIXED_NOW = new Date('2026-10-24T04:00:00+08:00')
export const DEFAULT_PROFILE_ID = '3f9b6c2e-8a41-4d7b-9f0c-6a1d2b3c4e5f'
export const DEFAULT_PLAN_ID = 'c4e8a1b2-3d5f-4a7b-8c9d-0e1f2a3b4c5d'
export const DEFAULT_OPERATOR_ID = 'char_002_amiya'
export const DEFAULT_OPERATOR_SIGNATURE = '今天也请多指教'

export interface ApiFixture {
  path: string
  method?: string
  query?: Record<string, string>
  payload: unknown
}

const visualRunId = 'run-visual-1'

const defaultTaskFlow = [
  {
    id: 'startup-visual-1',
    name: '启动游戏',
    type: 'StartUp',
    params: { clientType: 'Official', accountName: '', start_game_enabled: true },
    enabled: true,
  },
  {
    id: 'fight-visual-2',
    name: '理智作战',
    type: 'Fight',
    params: {
      stage: '1-7',
      times: '10',
      medicine: 0,
      medicineExpireDays: 0,
      stone: 0,
      series: '0',
      drops: '',
      clientType: '',
      DrGrandet: false,
      report_to_penguin: false,
      penguin_id: '',
      report_to_yituliu: false,
      yituliu_id: '',
    },
    enabled: true,
  },
  {
    id: 'award-visual-3',
    name: '领取奖励',
    type: 'Award',
    params: { award: true, mail: true, recruit: true },
    enabled: true,
  },
]

const defaultProfile = {
  id: DEFAULT_PROFILE_ID,
  name: '默认配置',
  active: true,
  connection: {
    adbPath: '/usr/bin/adb',
    address: 'emulator-5554',
    config: 'Official',
    clientType: 'Official',
    preset: 'ADB',
    autoReconnect: true,
  },
  instanceOptions: {
    touch_mode: 'MaaTouch',
    deployment_with_pause: false,
    adb_lite_enabled: false,
    kill_adb_on_exit: false,
  },
  taskFlow: defaultTaskFlow,
  createdAt: '2026-10-24T04:00:00+08:00',
  updatedAt: '2026-10-24T04:00:00+08:00',
}

const defaultPlans = {
  items: [
    {
      id: DEFAULT_PLAN_ID,
      name: '默认计划',
      profileIds: [DEFAULT_PROFILE_ID],
      failurePolicy: 'stop',
      schedule: {
        enabled: true,
        times: ['04:00', '12:00'],
        pausedTimes: [],
        registeredAt: null,
        lastError: null,
      },
      timezoneProfileId: DEFAULT_PROFILE_ID,
      planRevision: 'visual-plan-1',
      createdAt: '2026-10-24T04:00:00+08:00',
      updatedAt: '2026-10-24T04:00:00+08:00',
    },
  ],
}

const terminalRun = {
  id: visualRunId,
  operationId: '晨间日常',
  state: 'succeeded',
  profileId: DEFAULT_PROFILE_ID,
  planId: null,
  deviceKey: 'mumu-la-pluma',
  createdAt: '2026-10-24T03:50:00+08:00',
  startedAt: '2026-10-24T03:50:00+08:00',
  finishedAt: '2026-10-24T04:05:52+08:00',
  plan: { steps: [] },
  progress: null,
  result: {
    completion: 'completed',
    steps: [],
    summary: { total: 7, succeeded: 6, failed: 0, skipped: 1, stopped: 0, unknown: 0 },
  },
  error: null,
  recovery: null,
  revision: 1,
  links: { self: `/api/runs/${visualRunId}` },
}

const logMessages = [
  { level: 'INFO', msg: '连接模拟器成功（127.0.0.1:5555）' },
  { level: 'INFO', msg: '开始执行任务：理智作战' },
  { level: 'INFO', msg: '进入关卡 1-7，第 1/10 次' },
  { level: 'WARN', msg: '理智不足，等待 6 分钟后继续' },
  { level: 'INFO', msg: '使用理智药水 ×1，当前理智 82/130' },
  { level: 'INFO', msg: '关卡 1-7 代理指挥完成，获得固源岩 ×5' },
  { level: 'ERROR', msg: '识别不到任务界面，正在重试（3/5）' },
  { level: 'INFO', msg: '界面识别恢复，继续任务流程' },
  { level: 'DEBUG', msg: '截图耗时 42ms，识别耗时 156ms' },
  { level: 'INFO', msg: '任务执行完成，累计用时 12 分 38 秒' },
]

const logBaseTime = Date.parse('2026-10-24T03:59:58+08:00')

const visualLogs = logMessages.map((entry, index) => ({
  seq: index + 1,
  ts: logBaseTime + index * 2500,
  level: entry.level,
  source: 'core',
  msg: entry.msg,
}))

const visualLogsPage = { items: visualLogs, nextCursor: '' }

const visualLogFilePage = {
  items: [
    {
      seq: 1,
      ts: Date.parse('2026-10-24T04:00:21+08:00'),
      level: 'INFO',
      source: 'core',
      msg: '任务执行完成，累计用时 12 分 38 秒',
    },
  ],
  nextCursor: '',
}

const configUiResource = {
  namespace: 'ui',
  revision: 1,
  updatedAt: '2026-10-24T04:00:00+08:00',
  document: {
    operatorId: DEFAULT_OPERATOR_ID,
    signature: DEFAULT_OPERATOR_SIGNATURE,
    combatTasks: {
      taskInputs: { fight: '1-7', copilot: 'maa://10086' },
      advancedParams: {},
      autoFormation: {},
      copilotSetExecutionMode: 'cli',
      copilotSetSelections: {},
    },
    roguelikeTasks: {
      taskInputs: { roguelike: 'Mizuki' },
      advancedParams: {},
    },
  },
}

const configMaintenanceResource = {
  namespace: 'maintenance',
  revision: 1,
  updatedAt: '2026-10-24T04:00:00+08:00',
  document: {
    coreChannel: 'stable',
    autoUpdate: { enabled: true, time: '04:30', updateCore: true, updateCli: false },
    resourceSource: {
      autoUpdate: true,
      warnOnUpdateFailure: true,
      source: 'git',
      git: {
        backend: 'git',
        url: 'https://github.com/MaaAssistantArknights/MaaResource.git',
        branch: 'main',
      },
      local: { path: '' },
      mirrorchyan: { cdk: false, checkInterval: 600 },
    },
  },
}

const configPreviewResource = {
  namespace: 'preview',
  revision: 1,
  updatedAt: '2026-10-24T04:00:00+08:00',
  document: { defaultMode: 'off', snapshotIntervalSeconds: 10 },
}

const notificationsResource = {
  namespace: 'notifications',
  revision: 1,
  updatedAt: '2026-10-24T04:00:00+08:00',
  document: {
    enabled: true,
    channels: {
      feishu: {
        enabled: false,
        appId: '',
        appSecret: '',
        chatId: '',
        openId: '',
        msgType: 'text',
      },
      telegram: {
        enabled: true,
        botToken: '6123456789:AAVisualBaseline',
        chatId: '-1002345678901',
      },
    },
  },
}

const operatorRows = [
  { id: 'char_180_amgoat', name: '艾雅法拉', rarity: 6, profession: 'CASTER', level: 80, elite: 1, potential: 3, quote: '' },
  { id: 'char_202_demkni', name: '塞雷娅', rarity: 6, profession: 'TANK', level: 60, elite: 0, potential: 1, quote: '' },
  { id: 'char_010_chen', name: '陈', rarity: 6, profession: 'WARRIOR', level: 90, elite: 2, potential: 5, quote: '' },
  { id: 'char_103_angel', name: '能天使', rarity: 6, profession: 'SNIPER', level: 85, elite: 2, potential: 2, quote: '' },
  { id: 'char_002_amiya', name: '阿米娅', rarity: 5, profession: 'CASTER', level: 70, elite: 1, potential: 6, quote: DEFAULT_OPERATOR_SIGNATURE },
  { id: 'char_326_glacus', name: '格劳克斯', rarity: 5, profession: 'SPECIAL', level: 55, elite: 1, potential: 4, quote: '' },
]

const trainingOperatorRows = [
  { id: 'char_180_amgoat', name: '艾雅法拉', rarity: 6, profession: 'CASTER', currentElite: 1, targetElite: 2, owned: true, hasMaterialData: true, canTrain: true, progress: 0.35 },
  { id: 'char_202_demkni', name: '塞雷娅', rarity: 6, profession: 'TANK', currentElite: 0, targetElite: 2, owned: true, hasMaterialData: true, canTrain: true, progress: 0.12 },
  { id: 'char_010_chen', name: '陈', rarity: 6, profession: 'WARRIOR', currentElite: 2, targetElite: 2, owned: true, hasMaterialData: true, canTrain: false, disabledReason: 'already_elite2', trainingStatus: 'already_elite2' },
  { id: 'char_103_angel', name: '能天使', rarity: 6, profession: 'SNIPER', currentElite: 1, targetElite: 2, owned: true, hasMaterialData: true, canTrain: true, progress: 0.6 },
  { id: 'char_002_amiya', name: '阿米娅', rarity: 5, profession: 'CASTER', currentElite: 1, targetElite: 2, owned: true, hasMaterialData: true, canTrain: true, progress: 0.8 },
  { id: 'char_377_gdglow', name: '澄闪', rarity: 6, profession: 'CASTER', currentElite: 0, targetElite: 2, owned: false, hasMaterialData: true, canTrain: false, disabledReason: 'unowned', trainingStatus: 'unowned' },
  { id: 'char_113_cqbw', name: '闪灵', rarity: 6, profession: 'MEDIC', currentElite: 1, targetElite: 2, owned: true, hasMaterialData: false, canTrain: false, disabledReason: 'missing_material_data', trainingStatus: 'missing_material_data' },
  { id: 'char_326_glacus', name: '格劳克斯', rarity: 5, profession: 'SPECIAL', currentElite: 1, targetElite: 2, owned: true, hasMaterialData: true, canTrain: true, progress: 0.05 },
]

const trainingQueueSnapshot = {
  profileId: DEFAULT_PROFILE_ID,
  revision: 'visual-baseline-1',
  queue: [
    {
      operatorId: 'char_180_amgoat',
      currentElite: 1,
      targetElite: 2,
      operator: { name: '艾雅法拉', rarity: 6, profession: 'CASTER' },
      materials: [
        { id: '30063', name: '聚合剂', iconId: '30063', count: 4, have: 2, needed: 4, stillNeeded: 2 },
        { id: '30073', name: '晶体电路', iconId: '30073', count: 8, have: 8, needed: 8, stillNeeded: 0 },
      ],
      lmd: { needed: 120000, have: 90000, stillNeeded: 30000 },
      progress: 35,
      isComplete: false,
    },
    {
      operatorId: 'char_202_demkni',
      currentElite: 0,
      targetElite: 2,
      operator: { name: '塞雷娅', rarity: 6, profession: 'TANK' },
      materials: [
        { id: '30013', name: '固源岩组', iconId: '30013', count: 15, have: 9, needed: 15, stillNeeded: 6 },
      ],
      lmd: { needed: 180000, have: 40000, stillNeeded: 140000 },
      progress: 12,
      isComplete: false,
    },
  ],
  settings: { useMedicine: 0, useStone: 0, autoSwitch: true, notifyOnComplete: true },
  lastUpdated: '2026-10-24T04:00:00+08:00',
  gameDate: '2026-10-24',
  clientType: 'Official',
  flowSync: { status: 'not_applied', flowName: '自动任务' },
}

const operBoxView = {
  profileId: DEFAULT_PROFILE_ID,
  capturedAt: '2026-10-24T04:00:00+08:00',
  timestamp: '2026-10-24 04:00:00',
  operCount: 5,
  data: [
    { id: 'char_010_chen', name: '陈', rarity: 6, profession: 'WARRIOR', position: 'MELEE', level: 90, elite: 2, potential: 5 },
    { id: 'char_103_angel', name: '能天使', rarity: 6, profession: 'SNIPER', position: 'RANGED', level: 85, elite: 2, potential: 2 },
    { id: 'char_180_amgoat', name: '艾雅法拉', rarity: 6, profession: 'CASTER', position: 'RANGED', level: 80, elite: 1, potential: 3 },
    { id: 'char_202_demkni', name: '塞雷娅', rarity: 6, profession: 'TANK', position: 'MELEE', level: 60, elite: 0, potential: 1 },
    { id: 'char_002_amiya', name: '阿米娅', rarity: 5, profession: 'CASTER', position: 'RANGED', level: 70, elite: 1, potential: 6 },
  ],
  allOpers: [
    { id: 'char_010_chen', name: '陈', rarity: 6, owned: true },
    { id: 'char_103_angel', name: '能天使', rarity: 6, owned: true },
    { id: 'char_180_amgoat', name: '艾雅法拉', rarity: 6, owned: true },
    { id: 'char_202_demkni', name: '塞雷娅', rarity: 6, owned: true },
    { id: 'char_002_amiya', name: '阿米娅', rarity: 5, owned: true },
    { id: 'char_326_glacus', name: '格劳克斯', rarity: 5, owned: false },
  ],
  operTotal: 6,
  recognition: { status: 'complete', total: 6, owned: 5 },
}

const depotView = {
  profileId: DEFAULT_PROFILE_ID,
  capturedAt: '2026-10-24T04:00:00+08:00',
  timestamp: '2026-10-24 04:00:00',
  itemCount: 6,
  items: [
    { id: '30063', name: '聚合剂', iconId: '30063', count: 12, classifyType: 'MATERIAL' },
    { id: '4001', name: '赤金', iconId: '4001', count: 88, classifyType: 'MATERIAL' },
    { id: '30011', name: '固源岩', iconId: '30011', count: 145, classifyType: 'MATERIAL' },
    { id: '30013', name: '固源岩组', iconId: '30013', count: 37, classifyType: 'MATERIAL' },
    { id: '30073', name: '晶体电路', iconId: '30073', count: 21, classifyType: 'MATERIAL' },
    { id: '2004', name: '高级作战记录', iconId: '2004', count: 260, classifyType: 'CARD_EXP' },
  ],
}

const dropsPage = {
  items: [
    {
      id: 'drop-visual-1',
      businessDate: '2026-10-24',
      timestamp: '2026-10-24T04:00:00+08:00',
      stage: '1-7',
      times: 5,
      sanity: 30,
      sanityBefore: 130,
      maxSanity: 135,
      medicine: 0,
      stone: 0,
      source: 'fight',
      mode: 'auto',
      items: [
        { itemId: '30011', name: '固源岩', count: 5 },
        { itemId: '30012', name: '装置', count: 2 },
      ],
      recordKey: 'visual-1',
    },
    {
      id: 'drop-visual-2',
      businessDate: '2026-10-24',
      timestamp: '2026-10-24T04:01:00+08:00',
      stage: 'CE-6',
      times: 1,
      sanity: 36,
      sanityBefore: 100,
      maxSanity: 135,
      medicine: 0,
      stone: 0,
      source: 'fight',
      mode: 'auto',
      items: [{ itemId: '4001', name: '龙门币', count: 10000 }],
      recordKey: 'visual-2',
    },
    {
      id: 'drop-visual-3',
      businessDate: '2026-10-24',
      timestamp: '2026-10-24T04:02:00+08:00',
      stage: 'LS-6',
      times: 2,
      sanity: 60,
      sanityBefore: 64,
      maxSanity: 135,
      medicine: 0,
      stone: 0,
      source: 'fight',
      mode: 'auto',
      items: [{ itemId: '2004', name: '作战记录', count: 8 }],
      recordKey: 'visual-3',
    },
  ],
  nextCursor: null,
}

const dropStatsView = {
  groupBy: 'stage',
  from: '2026-10-18',
  to: '2026-10-24',
  total: { sanity: 2456, battles: 89, medicine: 12, stone: 3 },
  items: {
    固源岩: { count: 145, iconId: '30011' },
    固源岩组: { count: 37, iconId: '30013' },
    赤金: { count: 88, iconId: '4001' },
    聚合剂: { count: 6, iconId: '30063' },
    晶体电路: { count: 21, iconId: '30073' },
    高级作战记录: { count: 132, iconId: '2004' },
  },
  stages: {
    '1-7': { battles: 42, sanity: 336, items: { 固源岩: 61 } },
    'CE-6': { battles: 12, sanity: 360, items: { 赤金: 88 } },
    'LS-6': { battles: 20, sanity: 600, items: { 高级作战记录: 132 } },
    'S4-6': { battles: 15, sanity: 135, items: { 固源岩组: 37, 固源岩: 84 } },
  },
  groups: [],
  dailyTrend: [],
  dateRange: { start: '2026-10-18', end: '2026-10-24', days: 7 },
}

const openStagesView = {
  gameDate: '2026-10-24',
  clientType: 'Official',
  weekday: 6,
  allResourceStagesOpen: false,
  open: [
    { stage: 'CE-6', name: '龙门币补给', isOpen: true },
    { stage: 'AP-5', name: '采购凭证', isOpen: true },
    { stage: 'SK-5', name: '碳素元件', isOpen: true },
    { stage: 'PR-B-2', name: '芯片搜索', isOpen: true },
  ],
  closed: [
    { stage: 'LS-6', name: '经验补给', isOpen: false },
    { stage: 'CA-5', name: '技能概要', isOpen: false },
  ],
}

const activityView = {
  status: 'active',
  clientType: 'Official',
  source: 'maa',
  code: 'BP01',
  name: '春厦限定纪行',
  startTime: null,
  endTime: null,
  stages: [],
  rerun: false,
  activities: [],
  resourceCollection: {},
  dataUpdatedAt: 1_760_000_000_000,
  failure: null,
}

const versionView = { build: 'visual-baseline', apiVersion: '1' }

const deviceView = {
  deviceKey: 'mumu-la-pluma',
  state: 'idle',
  address: 'emulator-5554',
  adbPath: '/usr/bin/adb',
  config: 'Official',
  clientType: 'Official',
  connected: true,
  core: { available: true, version: 'v5.12.3', connected: true, poisoned: false },
  reconciledAt: '2026-10-24T04:00:00+08:00',
}

const diagnosticsView = {
  active: false,
  lastJob: null,
  coreActive: {
    version: 'v5.12.3',
    path: '/opt/maa/core',
    activatedAt: '2026-10-24T03:30:00+08:00',
  },
  resourceActive: {
    version: 'v5.12.3',
    path: '/opt/maa/resource',
    activatedAt: '2026-10-24T03:30:00+08:00',
  },
}

const previewView = {
  defaultMode: 'off',
  snapshotIntervalSeconds: 10,
  frameUrl: '/api/device/screenshot?source=preview',
  live: { serverRunning: false, reachable: false, signalingUrl: '/webrtc-signaling', devices: [] },
  snapshot: { available: false },
}

const copilotSearchResult = {
  keyword: '',
  stage: '',
  orderBy: 'hot',
  page: 1,
  limit: 30,
  total: 0,
  hasNext: false,
  copilots: [],
}

export const apiFixtures: ApiFixture[] = [
  { path: '/version', payload: versionView },
  { path: '/device', payload: deviceView },
  { path: '/maintenance/diagnostics', payload: diagnosticsView },
  { path: '/device/preview', payload: previewView },
  {
    path: '/runs',
    query: { state: 'active', limit: '50' },
    payload: { items: [], nextCursor: null },
  },
  {
    path: '/runs',
    query: { state: 'terminal', limit: '1' },
    payload: { items: [terminalRun], nextCursor: null },
  },
  {
    path: '/runs',
    query: { limit: '50' },
    payload: { items: [terminalRun], nextCursor: null },
  },
  { path: '/runs', payload: { items: [], nextCursor: null } },
  { path: '/config/ui', payload: configUiResource },
  { path: '/config/ui', method: 'PUT', payload: configUiResource },
  { path: '/config/maintenance', payload: configMaintenanceResource },
  { path: '/config/maintenance', method: 'PUT', payload: configMaintenanceResource },
  { path: '/config/preview', payload: configPreviewResource },
  { path: '/config/preview', method: 'PUT', payload: configPreviewResource },
  { path: '/notifications', payload: notificationsResource },
  { path: '/notifications', method: 'PUT', payload: notificationsResource },
  { path: '/profiles', payload: { items: [defaultProfile] } },
  { path: '/profiles/:profileId', method: 'PUT', payload: defaultProfile },
  { path: '/plans', payload: defaultPlans },
  {
    path: '/data/activity',
    payload: activityView,
  },
  { path: '/data/drops', payload: dropsPage },
  { path: '/data/drops/stats', payload: dropStatsView },
  { path: '/data/stages/open', payload: openStagesView },
  { path: '/data/operators', payload: { items: operatorRows } },
  { path: '/data/operbox', payload: operBoxView },
  { path: '/data/depot', payload: depotView },
  {
    path: '/training/queue',
    payload: trainingQueueSnapshot,
  },
  {
    path: '/training/queue',
    method: 'PUT',
    payload: trainingQueueSnapshot,
  },
  {
    path: '/training/operators',
    payload: {
      profileId: DEFAULT_PROFILE_ID,
      operators: trainingOperatorRows,
      count: trainingOperatorRows.length,
      recognition: {
        status: 'complete',
        recognizedAt: '2026-10-24T04:00:00+08:00',
        total: trainingOperatorRows.length,
        owned: 7,
        unknown: 0,
        missing: [],
      },
    },
  },
  {
    path: '/copilots',
    payload: copilotSearchResult,
  },
  {
    path: '/logs',
    query: { runId: visualRunId, limit: '1000' },
    payload: visualLogFilePage,
  },
  { path: '/logs', payload: visualLogsPage },
]

export const EXTERNAL_IMAGE_HOSTS = ['raw.githubusercontent.com']

export const PLACEHOLDER_PNG_BASE64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNcOnfpfwAH1QNYRxsAPQAAAABJRU5ErkJggg=='

export async function installPlaceholderAssetRoutes(page: Page): Promise<void> {
  const fulfill = (route: Route) => route.fulfill({
    status: 200,
    contentType: 'image/png',
    body: Buffer.from(PLACEHOLDER_PNG_BASE64, 'base64'),
  })
  for (const host of EXTERNAL_IMAGE_HOSTS) {
    await page.route(`https://${host}/**`, fulfill)
  }
  await page.route('**/game-assets/**', fulfill)
}
