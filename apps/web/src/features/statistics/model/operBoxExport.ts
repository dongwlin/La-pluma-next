import type { OperBoxCatalogOperator, OperBoxData, OperatorDetailed } from '@/features/game-data'

export type OperBoxExportAction = 'clipboard' | 'json' | 'markdown' | 'csv'

export interface OperBoxExportOperator {
  id: string
  name: string
  rarity: number
  elite: number
  level: number
  own: boolean
  potential: number
}

export const OPER_BOX_EXPORT_FILENAMES = {
  json: 'Arknights_OperBox_Export.json',
  markdown: 'Arknights_OperBox_Export.md',
  csv: 'Arknights_OperBox_Export.csv',
} as const

const escapeCsvField = (value: string): string => (
  value.includes(',') || value.includes('"') || value.includes('\n') || value.includes('\r')
    ? `"${value.replace(/"/g, '""')}"`
    : value
)

const toOwnedExportOperator = (item: OperatorDetailed): OperBoxExportOperator => ({
  id: item.id,
  name: item.name,
  rarity: item.rarity,
  elite: item.elite,
  level: item.level,
  own: true,
  potential: item.potential,
})

const toUnownedExportOperator = (entry: OperBoxCatalogOperator): OperBoxExportOperator => ({
  id: entry.id,
  name: entry.name,
  rarity: entry.rarity ?? 0,
  elite: 0,
  level: 0,
  own: false,
  potential: 0,
})

const compareExportOperators = (left: OperBoxExportOperator, right: OperBoxExportOperator): number => (
  right.rarity - left.rarity || left.id.localeCompare(right.id)
)

export function buildOperBoxExportList(operBox: OperBoxData | null): OperBoxExportOperator[] {
  if (!operBox || operBox.data.length === 0) return []

  const ownedById = new Map<string, OperatorDetailed>()
  for (const item of operBox.data) {
    if (!item.id || ownedById.has(item.id)) continue
    ownedById.set(item.id, item)
  }

  const catalog = operBox.allOpers ?? []
  if (catalog.length === 0) {
    return Array.from(ownedById.values(), toOwnedExportOperator).sort(compareExportOperators)
  }

  const catalogById = new Map<string, OperBoxCatalogOperator>()
  for (const entry of catalog) {
    if (!entry.id || catalogById.has(entry.id)) continue
    catalogById.set(entry.id, entry)
  }

  const ownedBaseNames = new Set<string>()
  for (const item of ownedById.values()) {
    const baseName = catalogById.get(item.id)?.name || item.name
    if (baseName) ownedBaseNames.add(baseName)
  }

  const rows: OperBoxExportOperator[] = []
  const emittedIds = new Set<string>()

  for (const entry of catalog) {
    if (!entry.id || emittedIds.has(entry.id)) continue
    const owned = ownedById.get(entry.id)
    if (owned) {
      rows.push(toOwnedExportOperator(owned))
      emittedIds.add(entry.id)
      continue
    }
    if (entry.name && ownedBaseNames.has(entry.name)) continue
    rows.push(toUnownedExportOperator(entry))
    emittedIds.add(entry.id)
  }

  for (const item of ownedById.values()) {
    if (emittedIds.has(item.id)) continue
    rows.push(toOwnedExportOperator(item))
    emittedIds.add(item.id)
  }

  return rows.sort(compareExportOperators)
}

export function buildOperBoxJsonExport(operators: readonly OperBoxExportOperator[]): string {
  return JSON.stringify(operators, null, 2)
}

export function buildOperBoxMarkdownExport(operators: readonly OperBoxExportOperator[]): string {
  const rows = operators.map(operator => (
    `| ${operator.name} | ${operator.id} | ${operator.rarity} | ${operator.elite} | ${operator.level} | ${operator.own ? '是' : '否'} | ${operator.potential} |`
  ))
  return [
    '| 干员 | ID | 星级 | 精英化等级 | 等级 | 是否拥有 | 潜能 |',
    '| :-- | :-- | :-- | :-- | :-- | :-- | :-- |',
    ...rows,
  ].join('\n')
}

export function buildOperBoxCsvExport(operators: readonly OperBoxExportOperator[]): string {
  const rows = operators.map(operator => (
    [
      escapeCsvField(operator.name),
      escapeCsvField(operator.id),
      operator.rarity,
      operator.elite,
      operator.level,
      operator.own ? '是' : '否',
      operator.potential,
    ].join(',')
  ))
  return ['干员,ID,星级,精英化等级,等级,是否拥有,潜能', ...rows].join('\n')
}
