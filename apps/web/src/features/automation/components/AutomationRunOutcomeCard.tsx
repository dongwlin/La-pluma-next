import {
  AlertTriangle,
  CheckCircle2,
  Circle,
  CircleMinus,
  LoaderCircle,
} from 'lucide-react'
import { Badge } from '@/shared/ui/badge'
import { Card } from '@/shared/ui/card'
import { describeFlowTaskExecutionState } from '../model/flowExecution'
import type {
  AutomationChainProfileSummary,
  AutomationChainProgress,
  AutomationChainSummary,
  AutomationExecutionSummary as AutomationExecutionSummaryData,
} from '../model/automationRun'
import type { TaskExecutionResult } from '../utils/automationTaskProgress'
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

interface ChainStep {
  key: string
  name: string
  status: TaskExecutionResult['status']
}

function readSummarySteps(profile: AutomationChainProfileSummary): ChainStep[] {
  const summary = profile.summary
  if (!summary) return []
  if (summary.taskResults && summary.taskResults.length > 0) {
    return summary.taskResults.map(result => ({
      key: result.taskId,
      name: result.task,
      status: result.status,
    }))
  }
  return (summary.actions ?? []).map((action, index) => ({
    key: `${action.task}-${index}`,
    name: action.task,
    status: action.status,
  }))
}

function chainStepRows(profile: AutomationChainProfileSummary): ChainStep[] {
  if (profile.status === 'running' && !profile.summary) return []
  return readSummarySteps(profile)
}

function readProgressSteps(progress: AutomationChainProgress): ChainStep[] {
  return progress.taskResults.map(result => ({
    key: result.taskId,
    name: result.task,
    status: result.status,
  }))
}

function ChainStepList({ steps, isRunning }: { steps: ChainStep[]; isRunning: boolean }) {
  if (steps.length === 0) return null
  return (
    <ul className="automation-plan-steps">
      {steps.map(step => (
        <li key={step.key} data-status={step.status}>
          <span className="automation-plan-step-dot" aria-hidden="true" />
          <span className="automation-plan-step-name">{step.name}</span>
          <span className="automation-plan-step-status">
            {describeFlowTaskExecutionState(step.status, isRunning)}
          </span>
        </li>
      ))}
    </ul>
  )
}

function ChainProfileRow({
  profile,
  steps,
  isRunning,
  isCurrent,
}: {
  profile: AutomationChainProfileSummary
  steps: ChainStep[]
  isRunning: boolean
  isCurrent: boolean
}) {
  const summary = profile.summary
  const failures = summary?.errors?.slice(0, 2) ?? []
  return (
    <li
      className={`automation-plan-chain-item${isCurrent ? ' is-current' : ''}`}
      data-chain-status={profile.status}
    >
      <div className="automation-plan-chain-heading">
        <ChainStatusIcon status={profile.status} />
        <span className="automation-plan-chain-name">{profile.profileName}</span>
        {isCurrent && <span className="automation-plan-chain-current">当前配置</span>}
        <Badge variant="secondary" className="shrink-0">{planStatusLabels[profile.status]}</Badge>
      </div>
      {summary && (
        <p className="automation-plan-chain-counts">
          {summary.successCount} 成功
          {summary.failedCount > 0 ? ` · ${summary.failedCount} 失败` : ''}
          {summary.skippedCount > 0 ? ` · ${summary.skippedCount} 跳过` : ''}
        </p>
      )}
      {!summary && profile.message && (
        <p className="automation-plan-chain-message">{profile.message}</p>
      )}
      <ChainStepList steps={steps} isRunning={isRunning} />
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
  chainProgress,
  chainSummary,
}: AutomationRunOutcomeCardProps) {
  const runningProfileId = chainProgress?.currentProfileIndex !== null
    && chainProgress?.currentProfileIndex !== undefined
    ? chainProgress.profiles[chainProgress.currentProfileIndex]?.profileId ?? null
    : null
  const chainRows: Array<{ profile: AutomationChainProfileSummary; steps: ChainStep[] }> = chainProgress
    ? chainProgress.profiles.map(profile => ({
        profile: {
          profileId: profile.profileId,
          profileName: profile.profileName,
          status: profile.status,
          message: profile.message ?? null,
          summary: null,
        },
        steps: profile.profileId === runningProfileId ? readProgressSteps(chainProgress) : [],
      }))
    : chainSummary
      ? chainSummary.profiles.map(profile => ({
          profile,
          steps: chainStepRows(profile),
        }))
      : []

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
            {chainRows.map(({ profile, steps }) => (
              <ChainProfileRow
                key={profile.profileId}
                profile={profile}
                steps={steps}
                isRunning={Boolean(chainProgress)}
                isCurrent={profile.profileId === runningProfileId}
              />
            ))}
          </ul>
        </section>
      )}
    </Card>
  )
}
