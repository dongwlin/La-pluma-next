import {
  resolveEventShopItemNames,
} from './miniGameCatalog'
import type {
  MiniGameEntry,
  MiniGameFieldError,
  MiniGameParamsState,
  MiniGameSubmission,
  MiniGameTip,
  ReclamationParams,
  ReclamationTheme,
  SecretFrontEnding,
  StrongholdMode,
  StrongholdTheme,
} from '../types'

export const SECRET_FRONT_ENDINGS: readonly SecretFrontEnding[] = ['A', 'B', 'C', 'D', 'E']

export const SECRET_FRONT_EVENTS: readonly { value: string; label: string }[] = [
  { value: '', label: '不指定' },
  { value: '支援作战平台', label: '支援作战平台' },
  { value: '游侠', label: '游侠' },
  { value: '诡影迷踪', label: '诡影迷踪' },
]

export const STRONGHOLD_THEMES: readonly { value: StrongholdTheme; label: string }[] = [
  { value: 'Regulation', label: '规程' },
  { value: 'Alliance', label: '盟约（未开放）' },
]

export const STRONGHOLD_MODES: readonly { value: StrongholdMode; label: string }[] = [
  { value: 'badge', label: '刷角标（完整通关）' },
  { value: 'score', label: '刷分（放生速通）' },
]

export const STRONGHOLD_TARGETS: readonly { value: '3' | '6'; label: string }[] = [
  { value: '3', label: '金色角标（通关 3 次）' },
  { value: '6', label: '彩色角标（通关 6 次）' },
]

export const STRONGHOLD_MAX_RUNS = 999

export const RECLAMATION_THEMES: readonly { value: ReclamationTheme; label: string }[] = [
  { value: 'Tales', label: '沙洲遗闻' },
  { value: 'RelaunchAnchor', label: '重启锚点' },
]

export const RECLAMATION_MODES: Record<ReclamationTheme, readonly { value: string; label: string }[]> = {
  Tales: [
    { value: '0', label: '无存档，通过进出关卡刷生息点数' },
    { value: '1', label: '有存档，通过组装支援道具刷生息点数' },
  ],
  RelaunchAnchor: [
    { value: '16', label: 'RA-1' },
    { value: '32', label: 'RA-15' },
    { value: '48', label: 'RA-4' },
  ],
}

export const RECLAMATION_INCREMENT_MODES: readonly { value: '0' | '1'; label: string }[] = [
  { value: '0', label: '连点' },
  { value: '1', label: '长按' },
]

export const DEFAULT_RECLAMATION_MODE = '1'
export const DEFAULT_RECLAMATION_BATCHES = '16'

export const DEFAULT_MINI_GAME_PARAMS: MiniGameParamsState = {
  secretFront: { ending: 'A', event: '' },
  stronghold: { mode: 'badge', theme: 'Regulation', target: 3, runs: '60' },
  reclamation: {
    theme: 'Tales',
    mode: DEFAULT_RECLAMATION_MODE,
    toolsToCraft: '',
    incrementMode: '0',
    numBatches: DEFAULT_RECLAMATION_BATCHES,
    clearStore: false,
  },
  eventShop: {
    dataSupplementInstrument: false,
    dataSupplementStick: false,
    lmd: false,
    furniturePart: false,
    other: false,
    otherKeywords: '',
  },
  yellowTicket: { headhuntingPermit: true, moduleDataBlock: false },
  autoRaisePotential: { useNormalToken: false },
}

const RECLAMATION_RA1_TIP = `收益参考：每把约 159 代币 + 统筹点数，单轮耗时约 2 分 10 秒

干员要求：无

前置步骤：推进主线至 RA-1 已通关状态

在大地图打开 RA-1，右下角出现 ｢开启建设｣ 时启动任务，即可自动循环

注意：如果已解锁开局额外携带物品的相关科技，请将基地内会导致开局额外携带物品的设施拆除，如食品供给站、饮品供给站、兽栏等

任务流程：自动执行精耕细作、建设、交付资源、结算循环`

const RECLAMATION_RA4_TIP = `收益参考：每把约 417 代币 + 统筹点数，单轮耗时约 1 分 40 秒

干员要求：维什戴尔（可以借助战）

前置步骤：
1. 推进主线至 RA-4 已通关状态
2. 解锁策略筹划经营
3. 如果自己有维什戴尔，请手动打开关卡并配队一次，保证为任意 5 个费用比维什戴尔低的干员 + 维什戴尔，且维什戴尔位于六号位即最后一个选的人，然后确认招募，放弃本次建设并在开始建设处开始
4. 如果使用助战维什戴尔，请保证维什戴尔在狙击助战首页（考虑挚友），请手动打开关卡编入任意 5 个费用比维什戴尔低的干员，六号位选择维什戴尔助战后确认招募，放弃本次建设并在开始建设处开始（保证队伍前五位有人且六号位为空）

在大地图打开 RA-4，右下角出现 ｢开启建设｣ 时启动任务，即可自动循环

注意：
1. 如果已解锁开局额外携带物品的相关科技，请将基地内会导致开局额外携带物品的设施拆除，如食品供给站、饮品供给站、兽栏等
2. 需要保证游戏和模拟器帧率为 60 帧，否则可能出现滑动异常导致任务出错

任务流程：使用筹划经营策略给予的赤金解锁区域，使用维什戴尔完成击杀 boss 任务`

const RECLAMATION_RA15_TIP = `收益参考：每把约 500 代币 + 统筹点数，单轮耗时约 3 分钟

干员要求：圣聆初雪（可以借助战）

前置步骤：
1. 推进主线至 RA-15 已通关状态
2. 如果自己有圣聆初雪，请手动打开关卡并配队一次，保证为五先锋（无练度要求）+ 初雪，且初雪位于六号位即最后一个选的人，然后保存配队并退出关卡
3. 如果使用助战圣聆初雪，请保证圣聆初雪在术士助战首页（考虑挚友）

在大地图打开 RA-15，右下角出现 ｢开启建设｣ 时启动任务，即可自动循环

注意：如果已解锁开局额外携带物品的相关科技，请将基地内会导致开局额外携带物品的设施拆除，如食品供给站、饮品供给站、兽栏等

任务流程：用圣聆初雪完成 60 杀任务`

const RECLAMATION_TALES_SAVE_TIP = `有存档通过制造刷点数：
  1. 要求是结算后的第一天，且后续三天没有敌袭进入驻扎地
  2. 必须在进入大地图后的界面开始（能看到驻扎地的界面）
  3. 如果能制造的数量刚好是 99 的倍数会卡住，在存档前可以先用掉一点，这个之后再修`

const RECLAMATION_TALES_NO_SAVE_TIP = `通过开局刷点数：(小心已有存档被删除)
  1. 点数刷满后会输出 ｢任务完成｣，自动停止任务
  2. 不要在生息演算的编队中有干员的情况下使用
  3. 手动确认存档情况并删除，以免 MAA 删除你的珍贵存档
  4. 需要在主界面右下角有开始演算的界面开始任务
  5. 如果任务过程中报错、点数没刷满就任务完成，请前往 GitHub 提交 issue`

const STRONGHOLD_BADGE_TIP = `请使用卫戍默认主题 UI，在有 ｢极速模拟｣ 的活动主界面启动任务。已有存档时，请先手动放弃。
MAA 会选择未达标的策略（不包含 ｢极速模拟｣ 无法使用的策略），并打完每一局。

本模式最多可借用 30 名助战干员。
建议先借齐商店优先名单中的干员，再借齐 VI 阶输出干员，名额允许时也尽量借齐 V 阶输出干员，可提高通过率。

MAA 会从自选编队中每阶选 2 名六星干员。
商店满级后，优先按自选 VI 阶 → 自选 V 阶 → 普通 VI 阶 → 账号替补 → 普通 V 阶的顺序购买干员。

PC 端需额外在游戏设置 ｢按键｣ 中关闭 ｢特殊玩法键位｣ 的快捷键显示。`

const STRONGHOLD_SCORE_TIP = `在活动主界面（有 ｢极速模拟｣ 处）开始任务
需要使用卫戍默认主题 UI
在有存档时需要先手动放弃
不干预对局，快速过回合刷等级奖励`

function parsePositiveInteger(value: string, max: number): number | null {
  const text = value.trim()
  if (!/^\d+$/.test(text)) return null
  const parsed = Number(text)
  if (!Number.isSafeInteger(parsed) || parsed < 1 || parsed > max) return null
  return parsed
}

export function splitBlacklistKeywords(value: string): string[] {
  return value
    .replace(/；/g, ';')
    .split(';')
    .map(item => item.trim())
    .filter(Boolean)
}

export function validateMiniGameParams(
  entry: MiniGameEntry,
  params: MiniGameParamsState,
): MiniGameFieldError | null {
  switch (entry.paramKind) {
    case 'secretFront': {
      const current = params.secretFront
      if (!SECRET_FRONT_ENDINGS.includes(current.ending)) {
        return { key: 'ending', message: '请选择合法的结局' }
      }
      if (!SECRET_FRONT_EVENTS.some(item => item.value === current.event)) {
        return { key: 'event', message: '请选择合法的优先系列事件' }
      }
      return null
    }
    case 'stronghold': {
      const current = params.stronghold
      if (current.mode !== 'badge' && current.mode !== 'score') {
        return { key: 'mode', message: '请选择合法的运行模式' }
      }
      if (current.theme !== 'Regulation' && current.theme !== 'Alliance') {
        return { key: 'theme', message: '请选择合法的卫戍协议主题' }
      }
      if (current.target !== 3 && current.target !== 6) {
        return { key: 'target', message: '请选择合法的角标目标' }
      }
      if (current.mode === 'badge') {
        if (current.theme === 'Alliance') {
          return { key: 'theme', message: '该赛季未开放，无法使用' }
        }
        if (parsePositiveInteger(current.runs, STRONGHOLD_MAX_RUNS) === null) {
          return { key: 'runs', message: `通关局数需为 1–${STRONGHOLD_MAX_RUNS} 的整数` }
        }
      }
      return null
    }
    case 'reclamation': {
      const current = params.reclamation
      if (!RECLAMATION_THEMES.some(item => item.value === current.theme)) {
        return { key: 'reclamationTheme', message: '请选择合法的生息演算主题' }
      }
      const modes = RECLAMATION_MODES[current.theme]
      if (!modes.some(item => item.value === current.mode)) {
        return { key: 'reclamationMode', message: '请选择合法的生息演算模式' }
      }
      if (current.theme === 'Tales' && current.mode === '1') {
        if (splitReclamationTools(current.toolsToCraft).length === 0) {
          return { key: 'toolsToCraft', message: '请填写制作工具名称：该模式必填，不能留空' }
        }
        if (parsePositiveInteger(current.numBatches, 1_000_000) === null) {
          return { key: 'numBatches', message: '批次数需为正整数' }
        }
        if (current.incrementMode !== '0' && current.incrementMode !== '1') {
          return { key: 'incrementMode', message: '请选择合法的增加方式' }
        }
      }
      return null
    }
    case 'yellowTicket': {
      const current = params.yellowTicket
      if (!current.headhuntingPermit && !current.moduleDataBlock) {
        return { key: 'yellowTicketTargets', message: '请至少选择一项要兑换的商品。' }
      }
      return null
    }
    default:
      return null
  }
}

export function splitReclamationTools(value: string): string[] {
  return value
    .split(/[，,;；\s]+/)
    .map(item => item.trim())
    .filter(Boolean)
}

function buildEventShopBlacklist(params: MiniGameParamsState, clientType: string): string[] {
  const current = params.eventShop
  const names = resolveEventShopItemNames(clientType)
  const result: string[] = []
  if (current.other) result.push(...splitBlacklistKeywords(current.otherKeywords))
  if (current.dataSupplementInstrument) result.push(names.dataSupplementInstrument)
  if (current.dataSupplementStick) result.push(names.dataSupplementStick)
  if (current.lmd) result.push(names.lmd)
  if (current.furniturePart) result.push(names.furniturePart)
  return Array.from(new Set(result))
}

export function buildMiniGameSubmission(
  entry: MiniGameEntry,
  params: MiniGameParamsState,
  clientType: string,
): MiniGameSubmission | null {
  if (validateMiniGameParams(entry, params)) return null

  switch (entry.paramKind) {
    case 'secretFront': {
      const current = params.secretFront
      const taskName = `MiniGame@SecretFront@Begin@Ending${current.ending}${current.event ? `@${current.event}` : ''}`
      return {
        type: 'MiniGame',
        name: entry.display,
        params: { task_names: [taskName] },
      }
    }
    case 'stronghold': {
      const current = params.stronghold
      if (current.mode === 'score') {
        return {
          type: 'StrongholdProtocol',
          name: entry.display,
          params: { mode: 'score' },
        }
      }
      return {
        type: 'StrongholdProtocol',
        name: entry.display,
        params: {
          mode: 'badge',
          theme: current.theme,
          target: current.target,
          runs: parsePositiveInteger(current.runs, STRONGHOLD_MAX_RUNS),
          attempts: 0,
        },
      }
    }
    case 'reclamation': {
      const current = params.reclamation
      const payload: Record<string, unknown> = {
        theme: current.theme,
        mode: Number(current.mode),
      }
      if (current.theme === 'Tales' && current.mode === '1') {
        payload.tools_to_craft = splitReclamationTools(current.toolsToCraft)
        payload.increment_mode = Number(current.incrementMode)
        payload.num_craft_batches = parsePositiveInteger(current.numBatches, 1_000_000)
      }
      if (current.theme === 'Tales' && current.mode === '0') {
        payload.clear_store = current.clearStore
      }
      return { type: 'Reclamation', name: entry.display, params: payload }
    }
    case 'eventShop': {
      const blacklist = buildEventShopBlacklist(params, clientType)
      const payload: Record<string, unknown> = { task_names: ['SS@Store@Begin'] }
      if (blacklist.length > 0) {
        payload.params = { event_shop: { blacklist } }
      }
      return { type: 'MiniGame', name: entry.display, params: payload }
    }
    case 'yellowTicket': {
      const current = params.yellowTicket
      const taskNames: string[] = []
      if (current.headhuntingPermit) taskNames.push('YellowTicket@Store@Begin')
      if (current.moduleDataBlock) taskNames.push('YellowTicketModuleDataBlock@Store@Begin')
      if (taskNames.length === 0) return null
      return {
        type: 'MiniGame',
        name: entry.display,
        params: taskNames.length > 1 ? { task_names: taskNames, sequential: true } : { task_names: taskNames },
      }
    }
    case 'autoRaisePotential': {
      const payload: Record<string, unknown> = {
        task_names: ['MiniGame@AutoRaisePotential@Begin'],
      }
      if (params.autoRaisePotential.useNormalToken) {
        payload.params = { auto_raise_potential: { use_normal_token: true } }
      }
      return { type: 'MiniGame', name: entry.display, params: payload }
    }
    default:
      return { type: 'MiniGame', name: entry.display, params: { task_names: [entry.value] } }
  }
}

export function describeMiniGameTips(
  entry: MiniGameEntry,
  params: MiniGameParamsState,
): MiniGameTip[] {
  const baseTip: MiniGameTip[] = entry.tip ? [{ tone: 'info', content: entry.tip }] : []
  switch (entry.paramKind) {
    case 'stronghold': {
      const current = params.stronghold
      if (current.theme === 'Alliance') {
        return [{ tone: 'warning', content: '该赛季未开放，无法使用' }]
      }
      if (current.mode === 'score') {
        return [{ tone: 'info', content: STRONGHOLD_SCORE_TIP }]
      }
      return [{ tone: 'info', content: STRONGHOLD_BADGE_TIP }]
    }
    case 'reclamation':
      return describeReclamationTips(params.reclamation)
    case 'yellowTicket': {
      const current = params.yellowTicket
      const tips: MiniGameTip[] = []
      if (!current.headhuntingPermit && !current.moduleDataBlock) {
        tips.push({ tone: 'warning', content: '请至少选择一项要兑换的商品。' })
        return tips
      }
      if (current.headhuntingPermit) {
        tips.push({ tone: 'warning', content: '购买寻访凭证请确保至少有 258 张黄票。' })
      }
      if (current.moduleDataBlock) {
        tips.push({ tone: 'info', content: '模组数据块每个 20 张黄票，每月最多 4 个，能买几个买几个。' })
      }
      return tips
    }
    default:
      return baseTip
  }
}

function describeReclamationTips(current: ReclamationParams): MiniGameTip[] {
  if (current.theme === 'RelaunchAnchor') {
    if (current.mode === '48') return [{ tone: 'info', content: RECLAMATION_RA4_TIP }]
    if (current.mode === '32') return [{ tone: 'info', content: RECLAMATION_RA15_TIP }]
    return [{ tone: 'info', content: RECLAMATION_RA1_TIP }]
  }
  if (current.mode === '1') {
    return [{ tone: 'info', content: RECLAMATION_TALES_SAVE_TIP }]
  }
  return [{ tone: 'warning', content: RECLAMATION_TALES_NO_SAVE_TIP }]
}
