import type { AutomationChainProfileSummary } from '../model/automationRun'

export const chainProfileStatusLabels: Record<AutomationChainProfileSummary['status'], string> = {
  pending: '待执行',
  running: '执行中',
  succeeded: '已完成',
  failed: '失败',
  stopped: '已停止',
}
