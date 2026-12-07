export interface ScheduleTimeEntry {
  time: string
  enabled: boolean
}

export type ScheduleTimeUpdate =
  | { ok: true; entries: ScheduleTimeEntry[] }
  | { ok: false; reason: 'missing' | 'duplicate' | 'invalid' }

/** 界面上的“新增时间”上限。 */
export const MAX_SCHEDULE_ENTRIES = 6

const DEFAULT_SCHEDULE_TIMES = ['08:00', '14:00', '20:00'] as const
/** 新增时间点从中午开始扫描。 */
const SCHEDULE_ADD_START_HOUR = 12
const scheduleTimePattern = /^(?:[01]\d|2[0-3]):[0-5]\d$/

/** 默认执行时间；每次返回新对象，避免草稿之间共享可变的条目。 */
export function createDefaultScheduleEntries(): ScheduleTimeEntry[] {
  return DEFAULT_SCHEDULE_TIMES.map(time => ({ time, enabled: true }))
}

function formatScheduleTime(hour: number, minute: number): string {
  return `${String(hour).padStart(2, '0')}:${String(minute).padStart(2, '0')}`
}

/** 计划定时保存使用的时间点：只包含启用项。 */
export function activeScheduleTimes(entries: ScheduleTimeEntry[]): string[] {
  return entries.filter(entry => entry.enabled).map(entry => entry.time)
}

/** 从 12:00 起逐小时查找第一个未占用的整点；24 个整点都已占用时返回 null。 */
function findNextScheduleTime(entries: readonly ScheduleTimeEntry[]): string | null {
  const existingTimes = new Set(entries.map(entry => entry.time))
  for (let offset = 0; offset < 24; offset += 1) {
    const time = formatScheduleTime((SCHEDULE_ADD_START_HOUR + offset) % 24, 0)
    if (!existingTimes.has(time)) return time
  }
  return null
}

/** 追加默认候选时间；没有可用时间时返回 null，由调用方决定提示文案。 */
export function appendScheduleEntry(entries: readonly ScheduleTimeEntry[]): ScheduleTimeEntry[] | null {
  const nextTime = findNextScheduleTime(entries)
  if (!nextTime) return null
  return [...entries, { time: nextTime, enabled: true }]
}

/** 删除指定行；越界索引返回与输入内容相同的新数组。 */
export function removeScheduleEntry(
  entries: readonly ScheduleTimeEntry[],
  index: number,
): ScheduleTimeEntry[] {
  return entries.filter((_, itemIndex) => itemIndex !== index)
}

export function setScheduleEntryEnabled(
  entries: readonly ScheduleTimeEntry[],
  index: number,
  enabled: boolean,
): ScheduleTimeEntry[] {
  return entries.map((entry, itemIndex) => (
    itemIndex === index ? { ...entry, enabled } : entry
  ))
}

/** 设置一行的时间；索引越界、格式非法或与其它行重复时返回失败原因。 */
export function setScheduleTimeEntry(
  entries: readonly ScheduleTimeEntry[],
  index: number,
  time: string,
): ScheduleTimeUpdate {
  if (!entries[index]) return { ok: false, reason: 'missing' }
  if (!scheduleTimePattern.test(time)) return { ok: false, reason: 'invalid' }

  if (entries.some((entry, itemIndex) => itemIndex !== index && entry.time === time)) {
    return { ok: false, reason: 'duplicate' }
  }

  return {
    ok: true,
    entries: entries.map((entry, itemIndex) => (
      itemIndex === index ? { ...entry, time } : entry
    )),
  }
}
