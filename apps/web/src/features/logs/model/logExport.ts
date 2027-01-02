import type { LogRecord } from '../types'

export function formatLogExport(records: readonly LogRecord[]): string {
  return records.map(record => JSON.stringify(record)).join('\n')
}

export function buildLogExportFileName(date: Date): string {
  return `maa-log-${date.toISOString().split('T')[0]}.jsonl`
}
