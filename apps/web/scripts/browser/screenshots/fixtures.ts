import {
  apiFixtures,
  DEFAULT_PLAN_ID as PLAN_DEFAULT_ID,
  DEFAULT_PROFILE_ID as PROFILE_OFFICIAL_ID,
  type ApiFixture,
} from '../visual/fixtures'

const PROFILE_BILIBILI_ID = '5a2c7d10-9b34-4e6f-8a1b-2c3d4e5f6a7b'

const officialTaskFlow = [
  {
    id: 'readme-startup-1',
    name: '启动游戏',
    type: 'StartUp',
    params: { clientType: 'Official', accountName: '' },
    enabled: true,
  },
  {
    id: 'readme-infrast-2',
    name: '基建换班',
    type: 'Infrast',
    params: {
      mode: '0',
      facility: ['Mfg', 'Trade', 'Power', 'Control', 'Reception', 'Office', 'Dorm'],
      drones: 'SyntheticJade',
      threshold: '0.3',
      replenish: true,
      filename: '',
      plan_index: 0,
      continue_training: false,
      dorm_notstationed_enabled: false,
      dorm_trust_enabled: false,
      reception_message_board: true,
      reception_clue_exchange: true,
      reception_send_clue: true,
    },
    enabled: true,
  },
  {
    id: 'readme-fight-3',
    name: '理智作战',
    type: 'Fight',
    params: {
      stage: '1-7',
      times: '',
      medicine: 0,
      medicineExpireDays: 0,
      stone: 0,
      series: '0',
      drops: '',
      clientType: 'Official',
      DrGrandet: false,
      report_to_penguin: true,
      penguin_id: '',
      report_to_yituliu: false,
      yituliu_id: '',
    },
    enabled: true,
  },
  {
    id: 'readme-recruit-4',
    name: '自动公招',
    type: 'Recruit',
    params: {
      refresh: true,
      force_refresh: true,
      select: [4, 5, 6],
      confirm: [3, 4, 5],
      first_tags: '',
      extra_tags_mode: 0,
      times: '4',
      set_time: true,
      expedite: false,
      expedite_times: 0,
      preserve_tags: '',
      recruitment_time: { '3': 540, '4': 540 },
    },
    enabled: true,
  },
  {
    id: 'readme-mall-5',
    name: '信用收支',
    type: 'Mall',
    params: {
      visit_friends: true,
      shopping: true,
      buy_first: '',
      blacklist: '',
      force_shopping_if_credit_full: false,
      only_buy_discount: false,
      reserve_max_credit: false,
      credit_fight: false,
      formation_index: 0,
    },
    enabled: true,
  },
  {
    id: 'readme-award-6',
    name: '领取奖励',
    type: 'Award',
    params: {
      award: true,
      mail: true,
      recruit: false,
      orundum: false,
      mining: false,
      specialaccess: false,
    },
    enabled: true,
  },
  {
    id: 'readme-closedown-7#depot',
    name: '关闭前仓库识别',
    type: 'Depot',
    params: { enable: true },
    enabled: true,
  },
  {
    id: 'readme-closedown-7',
    name: '关闭游戏',
    type: 'CloseDown',
    params: { clientType: 'Official' },
    enabled: true,
  },
]

const bilibiliTaskFlow = [
  {
    id: 'readme-bili-startup-1',
    name: '启动游戏',
    type: 'StartUp',
    params: { clientType: 'Bilibili', accountName: '' },
    enabled: true,
  },
  {
    id: 'readme-bili-fight-2',
    name: '理智作战',
    type: 'Fight',
    params: {
      stage: '1-7',
      times: '',
      medicine: 0,
      medicineExpireDays: 0,
      stone: 0,
      series: '0',
      drops: '',
      clientType: 'Bilibili',
      DrGrandet: false,
      report_to_penguin: false,
      penguin_id: '',
      report_to_yituliu: false,
      yituliu_id: '',
    },
    enabled: true,
  },
  {
    id: 'readme-bili-closedown-3',
    name: '关闭游戏',
    type: 'CloseDown',
    params: { clientType: 'Bilibili' },
    enabled: true,
  },
]

const sharedProfileFixture = apiFixtures.find(fixture => fixture.path === '/profiles')
if (!sharedProfileFixture) throw new Error('缺少 /profiles 共享 fixture')
const sharedProfile = (sharedProfileFixture.payload as { items: Array<Record<string, unknown>> }).items[0]!

const profilesFixture: ApiFixture = {
  path: '/profiles',
  payload: {
    items: [
      {
        ...sharedProfile,
        id: PROFILE_OFFICIAL_ID,
        name: '官服',
        active: true,
        taskFlow: officialTaskFlow,
      },
      {
        ...sharedProfile,
        id: PROFILE_BILIBILI_ID,
        name: 'B服',
        active: false,
        taskFlow: bilibiliTaskFlow,
      },
    ],
  },
}

const plansFixture: ApiFixture = {
  path: '/plans',
  payload: {
    items: [
      {
        id: PLAN_DEFAULT_ID,
        name: '默认计划',
        profileIds: [PROFILE_OFFICIAL_ID, PROFILE_BILIBILI_ID],
        failurePolicy: 'stop',
        schedule: {
          enabled: true,
          times: ['05:00', '12:00', '20:00'],
          pausedTimes: [],
          registeredAt: null,
          lastError: null,
        },
        timezoneProfileId: PROFILE_OFFICIAL_ID,
        planRevision: 'readme-plan-1',
        createdAt: '2026-10-24T04:00:00+08:00',
        updatedAt: '2026-10-24T04:00:00+08:00',
      },
    ],
  },
}

const sharedConfigUiFixture = apiFixtures.find(fixture => fixture.path === '/config/ui' && fixture.method !== 'PUT')
if (!sharedConfigUiFixture) throw new Error('缺少 /config/ui 共享 fixture')
const sharedConfigUi = sharedConfigUiFixture.payload as {
  document?: Record<string, unknown>
  [key: string]: unknown
}

const dailyQuoteFixture: ApiFixture = {
  path: '/config/ui',
  payload: {
    ...sharedConfigUi,
    document: {
      ...(sharedConfigUi.document ?? {}),
      operatorId: 'char_002_amiya',
      signature: '今天也请多指教',
    },
  },
}

const noRecentExecutionFixture: ApiFixture = {
  path: '/runs',
  payload: { items: [], nextCursor: null },
}

const overrides = [noRecentExecutionFixture, dailyQuoteFixture, profilesFixture, plansFixture]

export const readmeApiFixtures: ApiFixture[] = [
  ...apiFixtures.filter(fixture => !overrides.some(override => override.path === fixture.path)),
  ...overrides,
]
