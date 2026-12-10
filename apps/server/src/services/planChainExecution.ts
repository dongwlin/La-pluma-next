import { withMaaExecutionLease } from './executionCoordinatorService.ts';
import { createLogger } from '../utils/logger.ts';
import type { MaaExecutionLease, MaaExecutionLeaseRequest } from './executionCoordinatorService.ts';
import type { ExecutionPlanFailurePolicy, ExecutionProfile, ExecutionProfilesDocument } from './executionProfileService.ts';
import { flowSummaryHasFailure } from './scheduleFlowResult.ts';
import type { FlowExecutionSummary } from './scheduleFlowResult.ts';
import type {
  ScheduleExecutionStatus,
  ScheduleFlowExecutionOptions,
  ScheduleFlowExecutionResult,
  ScheduleFlowExecutor,
  ScheduleFlowLifecycle,
  ScheduleFlowLogger
} from './scheduleFlowExecution.ts';

export interface PlanChainProfileSnapshot {
  profileId: string;
  profileName: string;
  taskFlow: unknown[];
}

export interface PlanChainSnapshot {
  planId: string;
  planName: string;
  planRevision: number;
  failurePolicy: ExecutionPlanFailurePolicy;
  profiles: PlanChainProfileSnapshot[];
}

export type PlanChainProfileStatus = 'pending' | 'running' | 'succeeded' | 'failed' | 'stopped';

export interface PlanChainProfileProgress {
  profileId: string;
  profileName: string;
  status: PlanChainProfileStatus;
  message?: string;
}

export interface PlanChainProfileOutcome extends PlanChainProfileProgress {
  status: Exclude<PlanChainProfileStatus, 'running'>;
  summary: FlowExecutionSummary | null;
}

export interface PlanChainSummary {
  planId: string;
  planName: string;
  totalProfiles: number;
  succeededProfiles: number;
  failedProfiles: number;
  pendingProfiles: number;
  stopped: boolean;
  profiles: PlanChainProfileOutcome[];
}

export interface PlanChainExecutionResult {
  success: boolean;
  stopped: boolean;
  message: string;
  busy?: boolean;
  owner?: unknown;
  summary: PlanChainSummary;
  completions: ScheduleFlowExecutionResult[];
}

export interface PlanChainStatusFields {
  planId: string | null;
  currentProfileIndex: number | null;
  totalProfiles: number;
  profiles: PlanChainProfileProgress[];
}

export interface PlanChainStatus extends PlanChainStatusFields {
  isRunning: boolean;
  runId: string | null;
  shouldStop: boolean;
  message: string;
}

export type ScheduleExecutionStatusView = ScheduleExecutionStatus & PlanChainStatusFields;

export interface PlanChainRunner {
  execute(
    snapshot: PlanChainSnapshot,
    lifecycle?: ScheduleFlowLifecycle,
    options?: ScheduleFlowExecutionOptions
  ): Promise<PlanChainExecutionResult>;
  getStatus(): PlanChainStatus;
  requestStop(): boolean;
}

export interface PlanChainRunnerOptions {
  executor: ScheduleFlowExecutor;
  withLease?: <T>(
    request: MaaExecutionLeaseRequest,
    run: (lease: MaaExecutionLease) => T | Promise<T>
  ) => Promise<T>;
  logger?: ScheduleFlowLogger;
}

function errorMessageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function errorFieldOf(error: unknown, key: string): unknown {
  return error && typeof error === 'object' ? (error as Record<string, unknown>)[key] : undefined;
}

function cloneTaskFlow(taskFlow: unknown[]): unknown[] {
  return structuredClone(taskFlow);
}

export function createPlanChainSnapshot(
  plan: ExecutionProfilesDocument['plans'][number],
  profiles: ExecutionProfile[],
  revision: number
): PlanChainSnapshot | null {
  if (!Array.isArray(plan.profileIds) || plan.profileIds.length === 0) return null;
  const chainProfiles: PlanChainProfileSnapshot[] = [];
  for (const profileId of plan.profileIds) {
    const profile = profiles.find(entry => entry.id === profileId);
    if (!profile) return null;
    chainProfiles.push({
      profileId: profile.id,
      profileName: profile.name,
      taskFlow: cloneTaskFlow(Array.isArray(profile.taskFlow) ? profile.taskFlow : [])
    });
  }
  return {
    planId: plan.id,
    planName: plan.name,
    planRevision: revision,
    failurePolicy: plan.failurePolicy,
    profiles: chainProfiles
  };
}

export function buildPlanChainSnapshot(
  document: ExecutionProfilesDocument,
  plan: ExecutionProfilesDocument['plans'][number]
): PlanChainSnapshot | null {
  return createPlanChainSnapshot(plan, document.profiles, document.revision);
}

export function createRejectedPlanChainResult(
  snapshot: PlanChainSnapshot,
  message: string,
  extra: { busy?: boolean; owner?: unknown } = {}
): PlanChainExecutionResult {
  const profiles: PlanChainProfileOutcome[] = snapshot.profiles.map(profile => ({
    profileId: profile.profileId,
    profileName: profile.profileName,
    status: 'pending',
    message,
    summary: null
  }));
  return {
    success: false,
    stopped: false,
    message,
    ...(extra.busy ? { busy: true } : {}),
    ...(extra.owner === undefined ? {} : { owner: extra.owner }),
    summary: {
      planId: snapshot.planId,
      planName: snapshot.planName,
      totalProfiles: profiles.length,
      succeededProfiles: 0,
      failedProfiles: 0,
      pendingProfiles: profiles.length,
      stopped: false,
      profiles
    },
    completions: []
  };
}

function buildSummary(
  snapshot: PlanChainSnapshot,
  outcomes: PlanChainProfileOutcome[],
  stopped: boolean
): PlanChainSummary {
  return {
    planId: snapshot.planId,
    planName: snapshot.planName,
    totalProfiles: outcomes.length,
    succeededProfiles: outcomes.filter(entry => entry.status === 'succeeded').length,
    failedProfiles: outcomes.filter(entry => entry.status === 'failed').length,
    pendingProfiles: outcomes.filter(entry => entry.status === 'pending').length,
    stopped,
    profiles: outcomes.map(entry => ({ ...entry }))
  };
}

export function createPlanChainRunner(options: PlanChainRunnerOptions): PlanChainRunner {
  const { executor, logger = createLogger('Scheduler') } = options;
  const withLease = options.withLease ?? withMaaExecutionLease;

  const status: PlanChainStatus = {
    isRunning: false,
    planId: null,
    currentProfileIndex: null,
    totalProfiles: 0,
    profiles: [],
    runId: null,
    shouldStop: false,
    message: ''
  };
  let stopRequested = false;
  let activeToken: symbol | null = null;

  function getStatus(): PlanChainStatus {
    return { ...status, profiles: status.profiles.map(profile => ({ ...profile })) };
  }

  function requestStop(): boolean {
    if (!status.isRunning) return false;
    stopRequested = true;
    status.shouldStop = true;
    status.message = '正在终止执行计划';
    return true;
  }

  function updateProfile(index: number, patch: Partial<PlanChainProfileProgress>) {
    status.profiles = status.profiles.map((profile, position) =>
      position === index ? { ...profile, ...patch } : profile
    );
  }

  function settleFailureOutcome(
    outcome: PlanChainProfileOutcome,
    message: string
  ): PlanChainProfileOutcome {
    return { ...outcome, status: 'failed', message, summary: null };
  }

  /** 流程跑完但有失败任务：保留完整摘要，终态仍按失败结算。 */
  function settleFailedCompletedOutcome(
    outcome: PlanChainProfileOutcome,
    message: string,
    summary: FlowExecutionSummary
  ): PlanChainProfileOutcome {
    return { ...outcome, status: 'failed', message, summary };
  }

  async function execute(
    snapshot: PlanChainSnapshot,
    lifecycle: ScheduleFlowLifecycle = {},
    executionOptions: ScheduleFlowExecutionOptions = {}
  ): Promise<PlanChainExecutionResult> {
    if (status.isRunning) {
      return createRejectedPlanChainResult(snapshot, '已有执行计划正在执行');
    }
    const profiles = Array.isArray(snapshot.profiles) ? snapshot.profiles : [];
    if (profiles.length === 0) {
      return createRejectedPlanChainResult(snapshot, '执行计划没有可执行的配置');
    }

    const token = Symbol(snapshot.planId);
    const runId = typeof executionOptions.runId === 'string' && executionOptions.runId
      ? executionOptions.runId
      : null;
    activeToken = token;
    stopRequested = false;
    Object.assign(status, {
      isRunning: true,
      planId: snapshot.planId,
      currentProfileIndex: null,
      totalProfiles: profiles.length,
      runId,
      shouldStop: false,
      message: '开始执行计划',
      profiles: profiles.map(profile => ({
        profileId: profile.profileId,
        profileName: profile.profileName,
        status: 'pending' as const
      }))
    });

    const outcomes: PlanChainProfileOutcome[] = profiles.map(profile => ({
      profileId: profile.profileId,
      profileName: profile.profileName,
      status: 'pending',
      message: '未执行',
      summary: null
    }));
    const completions: ScheduleFlowExecutionResult[] = [];
    let stopped = false;
    let busyMessage: string | null = null;
    let busyOwner: unknown = null;

    try {
      await withLease({
        source: 'schedule',
        taskName: `执行计划 ${snapshot.planName}`,
        command: 'schedule',
        // 计划会跨多个配置：外层按首个配置的设备取锁，避免整条计划阻塞其它设备；
        // 后续步骤各自经执行器取得目标设备的租约。
        profileId: profiles[0]?.profileId ?? null
      }, async () => {
        if (stopRequested) {
          stopped = true;
          return;
        }
        try {
          await lifecycle.onBeforeStart?.();
        } catch (error) {
          if (errorFieldOf(error, 'stopped')) {
            stopped = true;
            return;
          }
          throw error;
        }
        lifecycle.onStarted?.();

        for (let index = 0; index < profiles.length; index += 1) {
          if (stopRequested) {
            stopped = true;
            break;
          }

          const profile = profiles[index];
          status.currentProfileIndex = index;
          status.message = `正在执行配置 ${profile.profileName} (${index + 1}/${profiles.length})`;
          updateProfile(index, { status: 'running', message: '执行中' });

          let result: ScheduleFlowExecutionResult;
          try {
            result = await executor.execute(profile.taskFlow, snapshot.planId, {}, {
              runId,
              profileId: profile.profileId,
              profileName: profile.profileName,
              completionTaskName: `执行计划 ${snapshot.planName}`,
              profileNameInTitle: true
            });
          } catch (error) {
            if (errorFieldOf(error, 'stopped')) {
              outcomes[index] = { ...outcomes[index], status: 'stopped', message: '执行已被终止', summary: null };
              updateProfile(index, { status: 'stopped', message: '执行已被终止' });
              stopped = true;
              break;
            }
            const message = errorMessageOf(error);
            outcomes[index] = settleFailureOutcome(outcomes[index], message);
            updateProfile(index, { status: 'failed', message });
            logger.error('执行计划中的配置执行失败', {
              planId: snapshot.planId,
              profileId: profile.profileId,
              error: message
            });
            if (snapshot.failurePolicy === 'stop') break;
            continue;
          }

          if (result.success && result.stopped) {
            outcomes[index] = { ...outcomes[index], status: 'stopped', message: result.message, summary: result.summary };
            updateProfile(index, { status: 'stopped', message: result.message });
            completions.push(result);
            stopped = true;
            break;
          }

          if (!result.success) {
            outcomes[index] = settleFailureOutcome(outcomes[index], result.message);
            updateProfile(index, { status: 'failed', message: result.message });
            // 配置因设备被其它执行占用而无法开始时，整条链的失败原因就是占用，
            // 不能降级成普通配置失败：调用方需要 409 busy 才能正确提示与重试。
            if (result.busy === true) {
              busyOwner = result.owner ?? null;
              busyMessage = result.message;
              break;
            }
            if (snapshot.failurePolicy === 'stop' || stopRequested) {
              stopped = stopRequested;
              break;
            }
            continue;
          }

          // 单条流程「跑完即完成」的历史终态不能直接当作配置成功：任务失败、
          // 错误条目与掉落汇报失败都意味着这个配置没有完成它承诺的事，
          // 必须按失败结算，`failurePolicy` 才有意义。
          if (flowSummaryHasFailure(result.summary)) {
            const failedMessage = result.message || '任务流程执行完成，存在失败任务';
            outcomes[index] = settleFailedCompletedOutcome(outcomes[index], failedMessage, result.summary);
            updateProfile(index, { status: 'failed', message: failedMessage });
            // 仍然记录完成载荷：成功任务的通知、掉落与养成回写照常执行。
            completions.push(result);
            logger.warn('执行计划中的配置已完成但存在失败任务', {
              planId: snapshot.planId,
              profileId: profile.profileId,
              failedCount: result.summary.failedCount
            });
            if (snapshot.failurePolicy === 'stop' || stopRequested) {
              stopped = stopRequested;
              break;
            }
            continue;
          }

          outcomes[index] = { ...outcomes[index], status: 'succeeded', message: result.message, summary: result.summary };
          updateProfile(index, { status: 'succeeded', message: result.message });
          completions.push(result);

          if (index < profiles.length - 1 && stopRequested) {
            stopped = true;
            break;
          }
        }
      });
    } catch (error) {
      if (errorFieldOf(error, 'code') === 'MAA_EXECUTION_BUSY') {
        const rejected = createRejectedPlanChainResult(snapshot, errorMessageOf(error), {
          busy: true,
          owner: errorFieldOf(error, 'owner')
        });
        Object.assign(status, { shouldStop: false, message: rejected.message });
        return rejected;
      }
      throw error;
    } finally {
      if (activeToken === token) {
        activeToken = null;
        stopRequested = false;
        Object.assign(status, {
          isRunning: false,
          currentProfileIndex: null,
          shouldStop: false,
          runId: null
        });
      }
    }

    const summary = buildSummary(snapshot, outcomes, stopped);
    if (busyMessage !== null) {
      return {
        success: false,
        stopped: false,
        busy: true,
        owner: busyOwner,
        message: busyMessage,
        summary,
        completions
      };
    }
    const message = stopped
      ? '执行计划已停止，未开始的配置保持待执行'
      : summary.failedProfiles > 0
        ? `执行计划完成，${summary.failedProfiles} 个配置失败`
        : '执行计划执行完成';
    return {
      success: !stopped && summary.failedProfiles === 0 && summary.pendingProfiles === 0,
      stopped,
      message,
      summary,
      completions
    };
  }

  return {
    execute,
    getStatus,
    requestStop
  };
}
