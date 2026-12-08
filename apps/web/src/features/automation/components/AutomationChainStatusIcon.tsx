import {
  AlertTriangle,
  CheckCircle2,
  Circle,
  CircleMinus,
  LoaderCircle,
} from 'lucide-react'
import type { AutomationChainProfileSummary } from '../model/automationRun'

export default function AutomationChainStatusIcon({
  status,
  size,
}: {
  status: AutomationChainProfileSummary['status']
  size?: number
}) {
  if (status === 'running') {
    return <LoaderCircle className="automation-plan-status-icon animate-spin" size={size ?? 14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'succeeded') {
    return <CheckCircle2 className="automation-plan-status-icon" size={size ?? 14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'failed') {
    return <AlertTriangle className="automation-plan-status-icon" size={size ?? 14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'stopped') {
    return <CircleMinus className="automation-plan-status-icon" size={size ?? 14} strokeWidth={2} aria-hidden="true" />
  }
  return <Circle className="automation-plan-status-icon" size={size ?? 12} strokeWidth={2} aria-hidden="true" />
}
