import type {
  MiniGameApiEntry,
  MiniGameCategory,
  MiniGameEntry,
  MiniGameParamKind,
} from '../types'

export const MINI_GAME_CATEGORIES: readonly { key: MiniGameCategory; label: string }[] = [
  { key: 'current', label: '当期活动' },
  { key: 'permanent', label: '常驻活动' },
  { key: 'feature', label: '常驻功能' },
]

export const MINI_GAME_CATEGORY_LABELS: Record<MiniGameCategory, string> = {
  current: '当期活动',
  permanent: '常驻活动',
  feature: '常驻功能',
}

export const BUILTIN_MINI_GAME_ENTRIES: readonly MiniGameEntry[] = [
  {
    id: 'MiniGame@SecretFront',
    value: 'MiniGame@SecretFront',
    display: '隐秘战线',
    category: 'permanent',
    tip: '在选小队界面开始，如有存档须手动删除。\n第一次打自己看完把教程关了。\n推荐勾选游戏内 ｢继承上一支队伍发回的数据｣',
    paramKind: 'secretFront',
    source: 'builtin',
  },
  {
    id: 'StrongholdProtocol@Farm@Begin',
    value: 'StrongholdProtocol@Farm@Begin',
    display: '卫戍协议',
    category: 'permanent',
    tip: '在活动主界面（有 ｢极速模拟｣ 处）开始任务\n需要使用默认皮肤\n在有存档时需要先手动放弃',
    paramKind: 'stronghold',
    source: 'builtin',
  },
  {
    id: 'Reclamation',
    value: 'Reclamation',
    display: '生息演算',
    category: 'permanent',
    tip: '',
    paramKind: 'reclamation',
    source: 'builtin',
  },
  {
    id: 'SS@Store@Begin',
    value: 'SS@Store@Begin',
    display: '活动商店',
    category: 'feature',
    tip: '请在活动商店页面开始。\n不买无限池。',
    paramKind: 'eventShop',
    source: 'builtin',
  },
  {
    id: 'GreenTicket@Store@Begin',
    value: 'GreenTicket@Store@Begin',
    display: '绿票商店',
    category: 'feature',
    tip: '1层全买。\n2层买寻访凭证和招聘许可。',
    paramKind: 'none',
    source: 'builtin',
  },
  {
    id: 'YellowTicket@Store@Begin',
    value: 'YellowTicket@Store@Begin',
    display: '黄票商店',
    category: 'feature',
    tip: '',
    paramKind: 'yellowTicket',
    source: 'builtin',
  },
  {
    id: 'Monthly@RedTicket@Store@Begin',
    value: 'Monthly@RedTicket@Store@Begin',
    display: '红票商店',
    category: 'feature',
    tip: '只买模组数据块。\n每月最多 4 个。\n能买几个买几个。',
    paramKind: 'none',
    source: 'builtin',
  },
  {
    id: 'RA@Store@Begin',
    value: 'RA@Store@Begin',
    display: '生息演算商店',
    category: 'feature',
    tip: '请在活动商店页面开始。',
    paramKind: 'none',
    source: 'builtin',
  },
  {
    id: 'MiniGame@AutoRaisePotential@Begin',
    value: 'MiniGame@AutoRaisePotential@Begin',
    display: '自动提升潜能',
    category: 'feature',
    tip: '请先进入干员列表界面，再开始任务。自动提升所有带提示标记干员的潜能。\n完成后停留在最后一名干员档案；没有可提升目标时停留在干员列表。',
    paramKind: 'autoRaisePotential',
    source: 'builtin',
  },
  {
    id: 'MiniGame@MaterialSynthesis@Begin',
    value: 'MiniGame@MaterialSynthesis@Begin',
    display: '缺口材料合成',
    category: 'feature',
    tip: '请先手动从培养页面(如精英化、专精、模组升级)缺少的材料弹窗跳转到加工站合成页，再开始任务。\n会递归合成可加工的下级材料，材料不足时停止。',
    paramKind: 'none',
    source: 'builtin',
  },
]

const BUILTIN_VALUES = new Set(BUILTIN_MINI_GAME_ENTRIES.map(entry => entry.value))

const EXCLUDED_VALUE_PREFIXES = ['MiniGame@PixelPaint']

export const EVENT_SHOP_ITEM_NAMES: Record<string, {
  dataSupplementInstrument: string
  dataSupplementStick: string
  lmd: string
  furniturePart: string
}> = {
  Official: {
    dataSupplementInstrument: '数据增补仪',
    dataSupplementStick: '数据增补条',
    lmd: '龙门币',
    furniturePart: '家具零件',
  },
  Txwy: {
    dataSupplementInstrument: '數據增補儀',
    dataSupplementStick: '數據增補條',
    lmd: '龍門幣',
    furniturePart: '傢俱零件',
  },
  YoStarEN: {
    dataSupplementInstrument: 'Data Supplement Instrument',
    dataSupplementStick: 'Data Supplement Stick',
    lmd: 'LMD',
    furniturePart: 'Furniture Part',
  },
  YoStarJP: {
    dataSupplementInstrument: 'データ補完マシン',
    dataSupplementStick: 'データ補完チップ',
    lmd: '龍門幣',
    furniturePart: '家具',
  },
  YoStarKR: {
    dataSupplementInstrument: '데이터 리더기',
    dataSupplementStick: '데이터 메모리',
    lmd: '용문폐',
    furniturePart: '가구 부품',
  },
}

export function resolveEventShopItemNames(clientType: string) {
  return EVENT_SHOP_ITEM_NAMES[clientType] ?? EVENT_SHOP_ITEM_NAMES.Official!
}

export function categorizeApiMiniGame(entry: MiniGameApiEntry): MiniGameCategory {
  const category = entry.category.trim()
  if (category.includes('当期')) return 'current'
  if (category.includes('功能')) return 'feature'
  if (category.includes('常驻')) return 'permanent'
  return entry.startTime !== null || entry.endTime !== null ? 'current' : 'permanent'
}

export function resolveMiniGameParamKind(value: string): MiniGameParamKind {
  if (value === 'MiniGame@SecretFront' || value.startsWith('MiniGame@SecretFront@')) return 'secretFront'
  if (value === 'StrongholdProtocol@Farm@Begin') return 'stronghold'
  if (value === 'Reclamation') return 'reclamation'
  if (value === 'SS@Store@Begin') return 'eventShop'
  if (value === 'YellowTicket@Store@Begin') return 'yellowTicket'
  if (value === 'MiniGame@AutoRaisePotential@Begin') return 'autoRaisePotential'
  return 'none'
}

function mapApiEntry(entry: MiniGameApiEntry): MiniGameEntry | null {
  const value = entry.value.trim()
  if (!value || BUILTIN_VALUES.has(value)) return null
  if (EXCLUDED_VALUE_PREFIXES.some(prefix => value.startsWith(prefix))) return null
  const display = entry.display.trim() || value
  return {
    id: value,
    value,
    display,
    category: categorizeApiMiniGame(entry),
    tip: entry.tip.trim() || display,
    paramKind: resolveMiniGameParamKind(value),
    source: 'current',
    ...(entry.activity ? { activity: entry.activity } : {}),
    startTime: entry.startTime,
    endTime: entry.endTime,
  }
}

export function mergeMiniGameEntries(apiEntries: readonly MiniGameApiEntry[]): MiniGameEntry[] {
  const seen = new Set(BUILTIN_VALUES)
  const merged: MiniGameEntry[] = []
  for (const raw of apiEntries) {
    const entry = mapApiEntry(raw)
    if (!entry || seen.has(entry.value)) continue
    seen.add(entry.value)
    merged.push(entry)
  }
  merged.push(...BUILTIN_MINI_GAME_ENTRIES)
  return merged
}

export interface MiniGameGroup {
  readonly category: MiniGameCategory
  readonly label: string
  readonly entries: readonly MiniGameEntry[]
}

export function groupMiniGameEntries(entries: readonly MiniGameEntry[]): MiniGameGroup[] {
  return MINI_GAME_CATEGORIES.flatMap(({ key, label }) => {
    const items = entries.filter(entry => entry.category === key)
    return items.length > 0 ? [{ category: key, label, entries: items }] : []
  })
}
