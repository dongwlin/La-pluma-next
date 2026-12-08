import {
  AlertTriangle,
  CheckCircle2,
  Circle,
  CircleMinus,
  LoaderCircle,
} from 'lucide-react'
import { Badge } from '@/shared/ui/badge'
import { Card } from '@/shared/ui/card'
import type {
  AutomationChainProfileSummary,
  AutomationChainProgress,
  AutomationChainSummary,
  AutomationExecutionSummary as AutomationExecutionSummaryData,
} from '../model/automationRun'
import AutomationExecutionSummary from './AutomationExecutionSummary'

interface AutomationRunOutcomeCardProps {
  summary: AutomationExecutionSummaryData | null
  runId: string | null
  chainProgress: AutomationChainProgress | null
  chainSummary: AutomationChainSummary | null
}

const planStatusLabels: Record<AutomationChainProfileSummary['status'], string> = {
  pending: '待执行',
  running: '执行中',
  succeeded: '已完成',
  failed: '失败',
  stopped: '已停止',
}

function ChainStatusIcon({ status }: { status: AutomationChainProfileSummary['status'] }) {
  if (status === 'running') {
    return <LoaderCircle className="automation-plan-status-icon animate-spin" size={14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'succeeded') {
    return <CheckCircle2 className="automation-plan-status-icon" size={14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'failed') {
    return <AlertTriangle className="automation-plan-status-icon" size={14} strokeWidth={2} aria-hidden="true" />
  }
  if (status === 'stopped') {
    return <CircleMinus className="automation-plan-status-icon" size={14} strokeWidth={2} aria-hidden="true" />
  }
  return <Circle className="automation-plan-status-icon" size={12} strokeWidth={2} aria-hidden="true" />
}

function ChainProfileRow({
  profile,
  isCurrent,
}: {
  profile: AutomationChainProfileSummary
  isCurrent: boolean
}) {
  const summary = profile.summary
  const failures = summary?.errors?.slice(0, 2) ?? []
  return (
    <li
      className={`automation-plan-chain-item${isCurrent ? ' is-current' : ''}`}
      data-chain-status={profile.status}
      aria-current={isCurrent ? 'step' : undefined}
    >
      <div className="automation-plan-chain-heading">
        <ChainStatusIcon status={profile.status} />
        <span className="automation-plan-chain-name">{profile.profileName}</span>
        <Badge variant="secondary" className="shrink-0">{planStatusLabels[profile.status]}</Badge>
      </div>
      {summary && (
        <p className="automation-plan-chain-counts">
          {summary.successCount} 成功
          {summary.failedCount > 0 ? ` · ${summary.failedCount} 失败` : ''}
          {summary.skippedCount > 0 ? ` · ${summary.skippedCount} 跳过` : ''}
        </p>
      )}
      {failures.map((error, index) => (
        <p key={`${profile.profileId}-error-${index}`} className="automation-plan-chain-error">
          {typeof error === 'string' ? error : `${error.task}：${error.error}`}
        </p>
      ))}
    </li>
  )
}

function currentRunProfileId(chainProgress: AutomationChainProgress | null): string | null {
  const index = chainProgress?.currentProfileIndex
  if (index === null || index === undefined) return null
  return chainProgress?.profiles[index]?.profileId ?? null
}

function chainProfileRows(
  chainProgress: AutomationChainProgress | null,
  chainSummary: AutomationChainSummary | null,
): AutomationChainProfileSummary[] {
  if (chainProgress) {
    return chainProgress.profiles.map(profile => ({
      profileId: profile.profileId,
      profileName: profile.profileName,
      status: profile.status,
      message: profile.message ?? null,
      summary: null,
    }))
  }
  return chainSummary?.profiles ?? []
}

export default function AutomationRunOutcomeCard({
  summary,
  runId,
  chainProgress,
  chainSummary,
}: AutomationRunOutcomeCardProps) {
  const runningProfileId = currentRunProfileId(chainProgress)
  const chainRows = chainProfileRows(chainProgress, chainSummary)

  if (!summary && chainRows.length === 0) return null

  return (
    <Card className="automation-outcome-card gap-0 p-0!">
      <AutomationExecutionSummary summary={summary} runId={runId} divider={false} />
      {chainRows.length > 0 && (
        <section className="automation-outcome-chain" aria-label="链进度">
          <div className="automation-outcome-chain-heading">
            <span>链进度</span>
            {chainProgress?.currentProfileIndex !== null && chainProgress?.currentProfileIndex !== undefined && (
              <span className="automation-plan-section-count">
                {chainProgress.currentProfileIndex + 1}/{chainProgress.profiles.length}
              </span>
            )}
          </div>
          <ul className="automation-plan-chain">
            {chainRows.map(profile => (
              <ChainProfileRow
                key={profile.profileId}
                profile={profile}
                isCurrent={profile.profileId === runningProfileId}
              />
            ))}
          </ul>
        </section>
      )}
    </Card>
  )
}
