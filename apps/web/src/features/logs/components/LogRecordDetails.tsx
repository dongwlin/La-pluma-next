import { formatLogDateTime, formatRecordDetailPayload } from '../model/logModel'
import type { LogRecord } from '../types'

interface LogRecordDetailsProps {
  readonly record: LogRecord
  readonly index?: number
  readonly total?: number
}

export default function LogRecordDetails({ record, index, total }: LogRecordDetailsProps) {
  const { rawText, dataJson } = formatRecordDetailPayload(record)
  const metaParts: string[] = []
  if (total && total > 1 && index !== undefined) {
    metaParts.push(`第 ${index + 1} 条`)
  }
  const timeText = formatLogDateTime(record.ts)
  if (timeText) metaParts.push(timeText)
  metaParts.push(`seq #${record.seq}`)
  metaParts.push(`来源 ${record.source || '-'}`)
  if (record.runId) metaParts.push(`Run ${record.runId}`)
  if (record.taskChain) metaParts.push(`TaskChain ${record.taskChain}`)
  if (record.taskId) metaParts.push(`TaskID ${record.taskId}`)
  if (record.what) metaParts.push(`What ${record.what}`)
  if (record.subTask) metaParts.push(`SubTask ${record.subTask}`)

  return (
    <div className="log-detail-panel">
      <div className="log-detail-meta">{metaParts.join(' · ')}</div>
      {dataJson && (
        <div className="log-detail-block">
          <div className="log-detail-label">Data</div>
          <pre>{dataJson}</pre>
        </div>
      )}
      {rawText && (
        <div className="log-detail-block">
          <div className="log-detail-label">Raw</div>
          <pre>{rawText}</pre>
        </div>
      )}
      {!dataJson && !rawText && (
        <div className="log-detail-empty">无额外原始载荷</div>
      )}
    </div>
  )
}
