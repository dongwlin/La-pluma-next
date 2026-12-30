import type { DepotItem } from '@/features/game-data'

export type DepotExportAction = 'arkplanner' | 'lolicon' | 'markdown' | 'csv'

export const DEPOT_EXPORT_FILENAMES = {
  markdown: 'Arknights_Depot_Export.md',
  csv: 'Arknights_Depot_Export.csv',
} as const

const escapeCsvField = (value: string): string => (
  value.includes(',') || value.includes('"') || value.includes('\n') || value.includes('\r')
    ? `"${value.replace(/"/g, '""')}"`
    : value
)

export function getDepotExportItems(items: readonly DepotItem[]): DepotItem[] {
  return items.filter(item => item.count >= 0)
}

export function buildArkPlannerDepotExport(items: readonly DepotItem[]): string {
  return JSON.stringify({
    '@type': '@penguin-statistics/depot',
    items: getDepotExportItems(items).map(item => ({
      id: item.id,
      have: item.count,
      name: item.name,
    })),
  })
}

export function buildLoliconDepotExport(items: readonly DepotItem[]): string {
  const payload: Record<string, number> = {}
  for (const item of getDepotExportItems(items)) {
    payload[item.id] = item.count
  }
  return JSON.stringify(payload)
}

export function buildDepotMarkdownExport(items: readonly DepotItem[]): string {
  const rows = getDepotExportItems(items).map(
    item => `| ${item.id} | ${item.name} | ${item.count} |`,
  )
  return [
    '# Arknights Depot Export',
    '',
    '| ID | Name | Count |',
    '| --- | --- | --- |',
    ...rows,
  ].join('\n')
}

export function buildDepotCsvExport(items: readonly DepotItem[]): string {
  const rows = getDepotExportItems(items).map(
    item => `${escapeCsvField(item.id)},${escapeCsvField(item.name)},${item.count}`,
  )
  return ['ID,Name,Count', ...rows].join('\n')
}
