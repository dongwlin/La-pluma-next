import { resolveConnectionOrActive } from './connectionService.ts';
import { getExecutionProfile } from './executionProfileService.ts';
import { agentError } from '../utils/apiHelper.ts';
import { withExecutionLogContext } from '../utils/logContext.ts';
import { createLogger } from '../utils/logger.ts';
import {
  beginAgentRun,
  completeAgentRun,
  failAgentRun,
  flushAgentRunStore,
  getAgentRun,
  startAgentRunForExecution,
  stopAgentRun
} from './agentRunService.ts';
import { createDailyFlowExecutionError } from './agentActionService.ts';
import { buildScheduledTaskFlowPlan, validateScheduledTaskFlow } from './scheduleFlowPlan.ts';
import type { ScheduledTaskFlowPlanResult } from './scheduleFlowPlan.ts';
import { createScheduleFlowExecutor } from './scheduleFlowExecution.ts';
import type {
  ScheduleFlowExecutionOptions,
  ScheduleFlowExecutionResult,
  ScheduleFlowExecutor,
  ScheduleFlowLifecycle
} from './scheduleFlowExecution.ts';
import type { FlowExecutionSummary } from './scheduleFlowResult.ts';
import { createPlanChainRunner, createRejectedPlanChainResult } from './planChainExecution.ts';
import type {
  PlanChainExecutionResult,
  PlanChainRunner,
  PlanChainSnapshot,
  ScheduleExecutionStatusView
} from './planChainExecution.ts';
import { createScheduleExecutionPorts } from './scheduleExecutionPorts.ts';
import {
  attachScheduleTriggersToLifecycle as attachScheduleTriggers,
  createScheduleTriggerRuntime as createTriggerRuntime
} from './scheduleTriggerService.ts';
import type {
  AutoUpdateConfig,
  AutoUpdateSetupResult,
  ScheduleRegistrationStatus,
  ScheduleSetupResult,
  ScheduleTriggerLifecycle,
  ScheduleTriggerRuntime,
  ScheduleTriggerRuntimeOptions
} from './scheduleTriggerService.ts';

// 流程编排的组装入口：纯计划/结果聚合、步骤执行、cron 触发源分别由独立模块持有，
// 设备命令、通知与存储适配在端口模块接线。HTTP 与 cron 共用同一执行器与生命周期门禁，
// 终态按实际执行结果结算，不由触发时机推断。

const logger = createLogger('Scheduler');

const scheduleFlowExecutor = createScheduleFlowExecutor({
  ports: createScheduleExecutionPorts()
});

const planChainRunner: PlanChainRunner = createPlanChainRunner({
  executor: scheduleFlowExecutor
});

// 进程内定时触发源注册表（cron 计划与自动更新共用）；工厂可注入 cron 与时钟。
const scheduleTriggerRuntime = createTriggerRuntime({
  runScheduleFlow: executeScheduledTaskFromCron,
  runPlanChain: executeScheduledPlanFromCron
});

export { buildScheduledTaskFlowPlan, validateScheduledTaskFlow };

/** 运行时装配可替换执行器；默认仍使用模块级单例。 */
export interface ScheduledFlowExecutionContext {
  executor?: ScheduleFlowExecutor;
}

export interface ScheduledDailyFlowRunResult {
  success: boolean;
  message: string;
  stopped?: boolean;
  busy?: boolean;
  owner?: unknown;
  scheduleId: string;
  totalSteps: number;
  summary?: FlowExecutionSummary;
}

function errorMessageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

function errorFieldOf(error: unknown, key: string): unknown {
  return error && typeof error === 'object' ? (error as Record<string, unknown>)[key] : undefined;
}

export async function getScheduledTaskFlowPlan(taskFlow: unknown, profileId?: string): Promise<ScheduledTaskFlowPlanResult> {
  const validation = validateScheduledTaskFlow(taskFlow);
  if (!validation.success) return validation;

  const flow: unknown[] = Array.isArray(taskFlow) ? taskFlow : [];
  const needsConnection = flow.some(task => {
    const entry = task as Record<string, unknown>;
    if (!entry.enabled) return false;
    const commandId = entry.commandId || String(entry.id || '').split('-')[0];
    return commandId === 'startup' || commandId === 'closedown';
  });
  const connection = needsConnection ? await resolveConnectionOrActive(profileId) : {};
  return buildScheduledTaskFlowPlan(taskFlow, connection);
}

export function getScheduleExecutionStatus(): ScheduleExecutionStatusView {
  const status = scheduleFlowExecutor.getStatus();
  const chain = planChainRunner.getStatus();
  if (!chain.isRunning) {
    return {
      ...status,
      planId: null,
      currentProfileIndex: null,
      totalProfiles: 0,
      profiles: []
    };
  }
  return {
    ...status,
    isRunning: true,
    scheduleId: status.scheduleId ?? chain.planId,
    runId: chain.runId ?? status.runId,
    shouldStop: status.shouldStop || chain.shouldStop,
    planId: chain.planId,
    currentProfileIndex: chain.currentProfileIndex,
    totalProfiles: chain.totalProfiles,
    profiles: chain.profiles
  };
}

export function stopScheduleExecution(): boolean {
  const chainStopped = planChainRunner.requestStop();
  const flowStopped = scheduleFlowExecutor.stop();
  return chainStopped || flowStopped;
}

const ACTIVE_DAILY_FLOW_RUN_STATES = new Set<string>(['accepted', 'running', 'stopping']);

function settleDailyFlowRun(
  runId: string,
  result: ScheduledDailyFlowRunResult | null,
  error: unknown = null
) {
  try {
    const run = getAgentRun(runId);
    if (!run || !ACTIVE_DAILY_FLOW_RUN_STATES.has(run.state)) return;

    if (error) {
      if (errorFieldOf(error, 'stopped') || run.state === 'stopping') {
        stopAgentRun(runId, { message: errorFieldOf(error, 'message') || '任务流程已被终止' });
      } else {
        failAgentRun(runId, error);
      }
      return;
    }
    if (result?.stopped || run.state === 'stopping') {
      stopAgentRun(runId, result);
      return;
    }
    if (result?.success === false) {
      failAgentRun(runId, createDailyFlowExecutionError(result) || new Error(result.message || '任务流程未能执行'));
      return;
    }
    completeAgentRun(runId, result);
  } catch (settleError) {
    logger.error('定时流程终态写入失败', { runId, error: errorMessageOf(settleError) });
  }
}

async function flushDailyFlowRunStore(context: string, runId: string) {
  try {
    await flushAgentRunStore();
  } catch (error) {
    logger.error(context, { runId, error: errorMessageOf(error) });
  }
}

function planChainRunResultPayload(result: PlanChainExecutionResult): Record<string, unknown> {
  return {
    planId: result.summary.planId,
    planName: result.summary.planName,
    success: result.success,
    stopped: result.stopped,
    message: result.message,
    summary: result.summary
  };
}

export function settlePlanChainRun(
  runId: string,
  result: PlanChainExecutionResult | null,
  error: unknown = null
): void {
  try {
    const run = getAgentRun(runId);
    if (!run || !ACTIVE_DAILY_FLOW_RUN_STATES.has(run.state)) return;

    if (error) {
      if (errorFieldOf(error, 'stopped') || run.state === 'stopping') {
        stopAgentRun(runId, { message: errorFieldOf(error, 'message') || '执行计划已被终止' });
      } else {
        failAgentRun(runId, error);
      }
      return;
    }
    if (!result) return;
    if (result.stopped || run.state === 'stopping') {
      stopAgentRun(runId, planChainRunResultPayload(result));
      return;
    }
    if (!result.success) {
      const error = result.busy
        ? agentError('AGENT_EXECUTION_BUSY', result.message, {
          statusCode: 409,
          details: { owner: result.owner ?? null },
          retryable: true
        })
        : agentError('AGENT_EXECUTION_PLAN_FAILED', result.message, {
          statusCode: 422,
          details: { planId: result.summary.planId },
          retryable: false
        });
      failAgentRun(runId, error, planChainRunResultPayload(result));
      return;
    }
    completeAgentRun(runId, planChainRunResultPayload(result));
  } catch (settleError) {
    logger.error('执行计划终态写入失败', { runId, error: errorMessageOf(settleError) });
  }
}

/**
 * 完成通知与智能养成回写属于执行之后的副作用：租约已经释放、Run 已经结算后才运行。
 * 副作用失败只记录并返回错误，不把已经成功的执行改写成失败。
 */
async function dispatchCompletionEffects(
  executor: ScheduleFlowExecutor,
  result: ScheduleFlowExecutionResult,
  context: string
): Promise<void> {
  try {
    const completion = await executor.dispatchCompletion(result);
    if (!completion.performed) return;
    for (const error of completion.errors) logger.error(context, { error });
  } catch (error) {
    logger.error(context, { error: errorMessageOf(error) });
  }
}

export async function executeScheduledTaskFromCron(
  taskFlow: unknown,
  scheduleId: string,
  profileId?: string,
  context: ScheduledFlowExecutionContext = {}
): Promise<ScheduleFlowExecutionResult> {
  const executor = context.executor || scheduleFlowExecutor;
  let runId: string | undefined;
  try {
    const reservation = beginAgentRun({
      operationId: 'run_daily_flow',
      input: { scheduleId, taskFlow },
      metadata: {
        taskName: `定时流程 ${scheduleId}`,
        taskType: 'schedule',
        scheduleId,
        ...(profileId ? { profileId } : {}),
        trigger: 'cron'
      }
    });
    runId = reservation.run.runId;
    await flushAgentRunStore();
  } catch (error) {
    logger.error('定时任务未能获得 Run 身份，已跳过执行', { scheduleId, error: errorMessageOf(error) });
    if (runId) {
      try {
        failAgentRun(runId, error);
      } catch (settleError) {
        logger.error('定时流程准入失败终态写入失败', { runId, error: errorMessageOf(settleError) });
      }
      await flushDailyFlowRunStore('定时流程准入失败持久化失败', runId);
    }
    return { success: false, message: errorMessageOf(error) };
  }

  try {
    // 定时触发同样拥有 Run 身份：执行、终态结算与落盘日志都记录同一个
    // runId/operationId，关联生命周期跟随流程本身而不是触发时机。
    return await withExecutionLogContext({
      runId,
      operationId: 'run_daily_flow',
      ...(profileId ? { profileId } : {})
    }, async () => {
      const profileName = await resolveProfileName(profileId);
      const result = await executor.execute(taskFlow, scheduleId, {
        onBeforeStart: () => startAgentRunForExecution(runId)
      }, { runId, profileId, profileName });
      const totalSteps = Array.isArray(taskFlow) ? taskFlow.filter(task => task?.enabled).length : 0;
      settleDailyFlowRun(runId, { ...result, scheduleId, totalSteps });
      await flushDailyFlowRunStore('定时流程终态持久化失败', runId);
      // Run 已落终态并完成持久化，设备租约也已在 execute 返回时释放；通知与
      // 智能养成回写不再位于执行关键路径。
      await dispatchCompletionEffects(executor, result, '定时流程完成副作用失败');
      return result;
    });
  } catch (error) {
    settleDailyFlowRun(runId, null, error);
    await flushDailyFlowRunStore('定时流程失败终态持久化失败', runId);
    logger.error('定时任务回调执行失败', { scheduleId, runId, error: errorMessageOf(error) });
    return { success: false, message: errorMessageOf(error) };
  }
}

async function dispatchPlanChainCompletions(
  result: PlanChainExecutionResult,
  context: string
): Promise<void> {
  for (const completion of result.completions) {
    await dispatchCompletionEffects(scheduleFlowExecutor, completion, context);
  }
}

export async function executeScheduledPlanFromCron(
  snapshot: PlanChainSnapshot,
  scheduleId: string
): Promise<PlanChainExecutionResult> {
  let runId: string | undefined;
  try {
    const reservation = beginAgentRun({
      operationId: 'run_daily_chain',
      input: {
        planId: snapshot.planId,
        planRevision: snapshot.planRevision,
        scheduleId,
        profiles: snapshot.profiles.map(profile => ({
          profileId: profile.profileId,
          profileName: profile.profileName
        }))
      },
      metadata: {
        taskName: `执行计划 ${snapshot.planName}`,
        taskType: 'schedule',
        planId: snapshot.planId,
        scheduleId,
        ...(snapshot.profiles[0] ? { profileId: snapshot.profiles[0].profileId } : {}),
        trigger: 'cron'
      }
    });
    runId = reservation.run.runId;
    await flushAgentRunStore();
  } catch (error) {
    logger.error('执行计划未能获得 Run 身份，已跳过执行', {
      planId: snapshot.planId,
      error: errorMessageOf(error)
    });
    if (runId) {
      settlePlanChainRun(runId, null, error);
      await flushDailyFlowRunStore('执行计划准入失败持久化失败', runId);
    }
    return createRejectedPlanChainResult(snapshot, errorMessageOf(error));
  }

  const chainRunId = runId;
  try {
    return await withExecutionLogContext({
      runId: chainRunId,
      operationId: 'run_daily_chain',
      ...(snapshot.profiles[0] ? { profileId: snapshot.profiles[0].profileId } : {})
    }, async () => {
      const result = await planChainRunner.execute(snapshot, {
        onBeforeStart: () => startAgentRunForExecution(chainRunId)
      }, { runId: chainRunId });
      settlePlanChainRun(chainRunId, result);
      await flushDailyFlowRunStore('执行计划终态持久化失败', chainRunId);
      await dispatchPlanChainCompletions(result, '执行计划完成副作用失败');
      return result;
    });
  } catch (error) {
    settlePlanChainRun(chainRunId, null, error);
    await flushDailyFlowRunStore('执行计划失败终态持久化失败', chainRunId);
    logger.error('执行计划回调执行失败', {
      planId: snapshot.planId,
      runId: chainRunId,
      error: errorMessageOf(error)
    });
    return createRejectedPlanChainResult(snapshot, errorMessageOf(error));
  }
}

export async function executePlanChainNow(
  snapshot: PlanChainSnapshot,
  lifecycle: ScheduleFlowLifecycle = {},
  options: ScheduleFlowExecutionOptions = {}
): Promise<PlanChainExecutionResult> {
  logger.info('手动触发执行计划', {
    planId: snapshot.planId,
    runId: options.runId || null
  });
  // HTTP 入口不经过 cron 的执行上下文；在这里绑定 Run 身份，子进程才能按 runId 停止。
  const initiatingProfileId = snapshot.profiles[0]?.profileId;
  const result = typeof options.runId === 'string' && options.runId
    ? await withExecutionLogContext({
        runId: options.runId,
        operationId: 'run_daily_chain',
        ...(initiatingProfileId ? { profileId: initiatingProfileId } : {})
      }, () => planChainRunner.execute(snapshot, lifecycle, options))
    : await planChainRunner.execute(snapshot, lifecycle, options);
  const runId = typeof options.runId === 'string' && options.runId ? options.runId : null;
  setImmediate(() => {
    void (async () => {
      if (runId) await flushDailyFlowRunStore('手动执行计划完成副作用前 Run 落盘失败', runId);
      await dispatchPlanChainCompletions(result, '手动执行计划完成副作用失败');
    })();
  });
  return result;
}

/**
 * 创建定时触发源注册表；默认执行入口为日常流程、执行计划与自动更新，可注入 cron、时钟与执行端口。
 */
export function createScheduleTriggerRuntime(
  options: ScheduleTriggerRuntimeOptions = {}
): ScheduleTriggerRuntime {
  return createTriggerRuntime({
    runScheduleFlow: executeScheduledTaskFromCron,
    runPlanChain: executeScheduledPlanFromCron,
    ...options
  });
}

export function attachScheduleTriggersToLifecycle(
  lifecycle: ScheduleTriggerLifecycle | null | undefined,
  runtime: ScheduleTriggerRuntime = scheduleTriggerRuntime
): { attached: boolean; duplicate: boolean } {
  return attachScheduleTriggers(lifecycle, runtime);
}

// 创建或更新定时任务；重复配置同一 scheduleId 替换旧注册，不叠加 job。
// 日常流程按客户端服务区时区触发；未指定时使用连接默认客户端。
export function setupSchedule(
  scheduleId: string,
  times: unknown,
  taskFlow: unknown,
  clientType?: string,
  profileId?: string
): ScheduleSetupResult {
  return scheduleTriggerRuntime.setupSchedule(scheduleId, times, taskFlow, clientType, profileId);
}

export function setupPlanSchedule(
  scheduleId: string,
  times: unknown,
  snapshot: PlanChainSnapshot,
  clientType?: string
): ScheduleSetupResult {
  return scheduleTriggerRuntime.setupPlanSchedule(scheduleId, times, snapshot, clientType);
}

export function stopSchedule(scheduleId: string): ScheduleSetupResult {
  return scheduleTriggerRuntime.stopSchedule(scheduleId);
}

export function getScheduleStatus(): ScheduleRegistrationStatus[] {
  return scheduleTriggerRuntime.getStatus();
}

/** 执行计划注册单独读取：文档对账只处理计划自己的 cron，不触碰旧 `/schedules`。 */
export function getPlanScheduleStatus(): ScheduleRegistrationStatus[] {
  return scheduleTriggerRuntime.getPlanStatus();
}

async function resolveProfileName(profileId?: string): Promise<string | undefined> {
  if (!profileId) return undefined;
  try {
    return (await getExecutionProfile(profileId)).name;
  } catch {
    return undefined;
  }
}

export async function executeScheduleNow(
  scheduleId: string,
  taskFlow: unknown,
  lifecycle: ScheduleFlowLifecycle = {},
  options: ScheduleFlowExecutionOptions = {},
  context: ScheduledFlowExecutionContext = {}
): Promise<ScheduleFlowExecutionResult> {
  logger.info('手动触发执行', { scheduleId, runId: options.runId || null, profileId: options.profileId || null });
  const executor = context.executor || scheduleFlowExecutor;
  const profileName = options.profileName ?? await resolveProfileName(options.profileId);
  const result = await executor.execute(taskFlow, scheduleId, lifecycle, { ...options, profileName });
  const runId = typeof options.runId === 'string' && options.runId ? options.runId : null;
  // 调用方（HTTP Run 结算或后台 onSettled）在 execute 返回后的微任务里写终态；
  // 把副作用放到下一轮事件循环，并先 flush Run 存储，避免通知/养成占用租约或
  // 早于 Run 终态落库。Telegram 等未纳管调用同样不阻塞命令响应。
  setImmediate(() => {
    void (async () => {
      if (runId) {
        try {
          await flushAgentRunStore();
        } catch (error) {
          logger.error('手动流程完成副作用前 Run 落盘失败', { runId, error: errorMessageOf(error) });
        }
      }
      await dispatchCompletionEffects(executor, result, '手动流程完成副作用失败');
    })();
  });
  return result;
}

// 自动更新任务：重复配置替换旧注册，禁用时停止并移除。
export function setupAutoUpdate(config: AutoUpdateConfig = {}): AutoUpdateSetupResult {
  return scheduleTriggerRuntime.setupAutoUpdate(config);
}

export function getAutoUpdateStatus(): { enabled: boolean; time: string | null } {
  return scheduleTriggerRuntime.getAutoUpdateStatus();
}
