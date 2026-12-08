import { Card } from '@/shared/ui/card'
import type {
  AutomationChainProfileSummary,
  AutomationChainSummary,
  AutomationExecutionSummary as AutomationExecutionSummaryData,
} from '../model/automationRun'
import AutomationChainStatusIcon from './AutomationChainStatusIcon'
import AutomationExecutionSummary from './AutomationExecutionSummary'
import { chainProfileStatusLabels } from '../model/chainProfileStatus'

interface AutomationRunOutcomeCardProps {
  summary: AutomationExecutionSummaryData | null
  runId: string | null
  chainSummary: AutomationChainSummary | null
}

function ChainProfileRow({ profile }: { profile: AutomationChainProfileSummary }) {
  const summary = profile.summary
  const failures = summary?.errors?.slice(0, 2) ?? []
  return (
    <li className="automation-plan-chain-item" data-chain-status={profile.status}>
      <div className="automation-plan-chain-heading">
        <AutomationChainStatusIcon status={profile.status} />
        <span className="automation-plan-chain-name">{profile.profileName}</span>
        <span className="sr-only">{chainProfileStatusLabels[profile.status]}</span>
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

export default function AutomationRunOutcomeCard({
  summary,
  runId,
  chainSummary,
}: AutomationRunOutcomeCardProps) {
  const chainRows = chainSummary?.profiles ?? []

  if (!summary && chainRows.length === 0) return null

  return (
    <Card className="automation-outcome-card gap-0 p-0!">
      <AutomationExecutionSummary summary={summary} runId={runId} divider={false} />
      {chainRows.length > 0 && (
        <section className="automation-outcome-chain" aria-label="链进度">
          <div className="automation-outcome-chain-heading">
            <span>链进度</span>
            {chainSummary && (
              <span className="automation-plan-section-count">
                {chainSummary.succeededProfiles + chainSummary.failedProfiles}/{chainSummary.totalProfiles}
              </span>
            )}
          </div>          <ul className="automation-plan-chain">
            {chainRows.map(profile => (
              <ChainProfileRow key={profile.profileId} profile={profile} />
            ))}
          </ul>
        </section>
      )}
    </Card>
  )
}
