import { useCallback, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  createExecutionPlan,
  deleteExecutionPlan,
  updateExecutionPlan,
  type ExecutionPlanCommandResult,
  type ExecutionPlanDraft,
  type ExecutionPlanPatch,
} from '../model/commands'

export interface ExecutionPlanActions {
  readonly busy: boolean
  readonly createPlan: (draft: ExecutionPlanDraft) => Promise<ExecutionPlanCommandResult>
  readonly updatePlan: (planId: string, patch: ExecutionPlanPatch) => Promise<ExecutionPlanCommandResult>
  readonly deletePlan: (planId: string) => Promise<ExecutionPlanCommandResult>
}

export function useExecutionPlanActions(): ExecutionPlanActions {
  const client = useQueryClient()
  const [pending, setPending] = useState(0)

  const run = useCallback(async (
    command: () => Promise<ExecutionPlanCommandResult>,
  ): Promise<ExecutionPlanCommandResult> => {
    setPending(count => count + 1)
    try {
      return await command()
    } finally {
      setPending(count => count - 1)
    }
  }, [])

  const createPlan = useCallback((draft: ExecutionPlanDraft) => (
    run(() => createExecutionPlan(client, draft))
  ), [client, run])

  const updatePlan = useCallback((planId: string, patch: ExecutionPlanPatch) => (
    run(() => updateExecutionPlan(client, planId, patch))
  ), [client, run])

  const deletePlan = useCallback((planId: string) => (
    run(() => deleteExecutionPlan(client, planId))
  ), [client, run])

  return { busy: pending > 0, createPlan, updatePlan, deletePlan }
}
