import {
  AlertTriangle,
  Check,
  Circle,
  LoaderCircle,
  Minus,
} from 'lucide-react'
import type { AutomationChainProfileSummary } from '../model/automationRun'

export default function AutomationChainStatusIcon({
  status,
}: {
  status: AutomationChainProfileSummary['status']
}) {
  if (status === 'running') {
    return <LoaderCircle className="automation-plan-status-icon animate-spin" size={15} strokeWidth={2.3} aria-hidden="true" />
  }
  if (status === 'succeeded') {
    return <Check className="automation-plan-status-icon" size={15} strokeWidth={2.6} aria-hidden="true" />
  }
  if (status === 'failed') {
    return <AlertTriangle className="automation-plan-status-icon" size={14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'stopped') {
    return <Minus className="automation-plan-status-icon" size={15} strokeWidth={2.6} aria-hidden="true" />
  }
  return <Circle className="automation-plan-status-icon" size={13} strokeWidth={2} aria-hidden="true" />
}
