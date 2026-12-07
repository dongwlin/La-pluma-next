import operatorTrainingService from './operatorTrainingService.ts';
import type { TrainingPlan } from './operatorTrainingPlan.ts';
import type { ScheduledTask, ScheduledTaskParams } from './scheduleFlowPlan.ts';
import { resolveConnectionOrActive } from './connectionService.ts';
import { loadTrainingQueue, saveTrainingQueue } from './operatorTrainingStore.ts';
import type { TrainingQueueData } from './operatorTrainingStore.ts';
import { getExecutionProfile, loadExecutionProfiles, updateProfileTaskFlow } from './executionProfileService.ts';
import { createLogger } from '../utils/logger.ts';

// 流程结束后的智能养成关卡回写：读取养成队列、生成刷取计划并保存任务流程。
// 这是流程执行之外的存储适配，执行模块只通过端口请求刷新，不直接读写配置。
// 计划生成沿用连接 profile 的客户端类型，智能关卡与执行跳过按同一游戏日挑选。

const logger = createLogger('Scheduler');

export interface SmartTrainingStageSource {
  stage?: string;
  times?: unknown;
  totalTimes?: unknown;
  isOpen?: unknown;
}

export interface SmartTrainingPlanSource {
  openStages?: SmartTrainingStageSource[];
  stages?: SmartTrainingStageSource[];
  operators?: Array<{ name?: string }>;
}

export interface SmartTrainingStage {
  stage: string;
  times: string;
  smart: true;
  trainingOperators: string[];
  [extension: string]: unknown;
}

/** 只要求 params 的写入目标；调用方已确认是 fight 任务。 */
export interface SmartTrainingTask {
  params: ScheduledTaskParams;
}

export interface SmartTrainingLogger {
  info(message: string, data?: unknown): unknown;
  warn(message: string, data?: unknown): unknown;
  error(message: string, data?: unknown): unknown;
  success(message: string, data?: unknown): unknown;
}

export interface SmartTrainingPlanOptions {
  clientType?: string;
  profileId?: string;
}

export interface SmartTrainingUpdateDependencies {
  loadTaskFlow?: (profileId: string) => Promise<ScheduledTask[]>;
  saveTaskFlow?: (profileId: string, updateFn: (taskFlow: ScheduledTask[]) => ScheduledTask[]) => Promise<unknown>;
  loadQueue?: (profileId: string) => Promise<TrainingQueueData>;
  saveQueue?: (queue: TrainingQueueData, profileId: string) => Promise<unknown>;
  /** 连接 profile 的客户端类型；缺省读取当前连接，失败时返回 undefined。 */
  resolveClientType?: (profileId?: string) => Promise<string | undefined>;
  generateTrainingPlan?: (mode: string, options?: SmartTrainingPlanOptions) => Promise<TrainingPlan>;
  registerPlanSchedules?: (profileId: string) => Promise<unknown>;
  runtimeLogger?: SmartTrainingLogger;
}

/** 连接解析失败时按默认客户端生成计划，不阻断流程回写。 */
async function resolvePlanClientType(profileId?: string): Promise<string | undefined> {
  try {
    return (await resolveConnectionOrActive(profileId)).clientType;
  } catch (error) {
    logger.warn('读取连接配置失败，智能养成按默认客户端生成计划', {
      error: error instanceof Error ? error.message : String(error)
    });
    return undefined;
  }
}

function isRecordValue(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value);
}

function errorMessageOf(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function getPlanOpenStages(
  plan: SmartTrainingPlanSource = {}
): Array<SmartTrainingStageSource & { stage: string }> {
  const stages: SmartTrainingStageSource[] = Array.isArray(plan.openStages)
    ? plan.openStages
    : Array.isArray(plan.stages)
      ? plan.stages.filter(stage => stage?.isOpen !== false)
      : [];

  return stages.filter((stage): stage is SmartTrainingStageSource & { stage: string } => (
    Boolean(stage?.stage) && Number(stage.totalTimes ?? stage.times ?? 0) > 0
  ));
}

export function buildSmartTrainingStages(plan: SmartTrainingPlanSource = {}): SmartTrainingStage[] {
  const trainingOperatorNames = Array.isArray(plan.operators)
    ? plan.operators.map(op => op.name).filter((name): name is string => Boolean(name))
    : [];

  return getPlanOpenStages(plan).map(stage => ({
    stage: stage.stage,
    times: String(stage.totalTimes ?? stage.times ?? 0),
    smart: true,
    trainingOperators: trainingOperatorNames
  }));
}

export function replaceSmartTrainingStages(task: SmartTrainingTask, smartStages: SmartTrainingStage[] = []) {
  const currentStages = task.params.stages || [];
  const pinnedStages = currentStages.filter(s => typeof s === 'object' && s.pinned && s.stage && s.stage.trim());
  const normalStages = currentStages.filter(s =>
    (typeof s === 'string' && s.trim()) ||
    (typeof s === 'object' && !s.pinned && !s.smart && s.stage && s.stage.trim())
  );

  task.params.stages = [...pinnedStages, ...smartStages, ...normalStages];
}

export function clearSmartTrainingStagesFromTask(task: SmartTrainingTask) {
  const currentStages = task.params.stages || [];
  const newStages = currentStages.filter(s => !(typeof s === 'object' && s.smart));
  task.params.stages = newStages.length > 0 ? newStages : [{ stage: '', times: '' }];
}

export async function updateSmartTrainingStages(
  scheduleId: string,
  profileId?: string,
  {
    // 客户端类型读取可注入，不需要真实连接 profile。
    resolveClientType = resolvePlanClientType,
    generateTrainingPlan = async (mode: string, options: SmartTrainingPlanOptions = {}) => {
      const clientType = options.clientType ?? await resolveClientType(options.profileId);
      return operatorTrainingService.generateTrainingPlan(mode, { clientType, profileId: options.profileId });
    },
    loadTaskFlow = async targetProfileId => (await getExecutionProfile(targetProfileId)).taskFlow as ScheduledTask[],
    saveTaskFlow = async (targetProfileId, updateFn) => updateProfileTaskFlow(targetProfileId, current =>
      updateFn(current as ScheduledTask[])
    ),
    loadQueue = targetProfileId => loadTrainingQueue(targetProfileId),
    saveQueue = (queue, targetProfileId) => saveTrainingQueue(queue, targetProfileId),
    registerPlanSchedules = async targetProfileId => {
      const { registerExecutionPlanSchedules } = await import('./executionPlanScheduleService.ts');
      const document = await loadExecutionProfiles();
      const affected = {
        ...document,
        plans: document.plans.filter(plan =>
          plan.profileIds.includes(targetProfileId) || plan.timezoneProfileId === targetProfileId
        )
      };
      return registerExecutionPlanSchedules(affected);
    },
    runtimeLogger = logger
  }: SmartTrainingUpdateDependencies = {}
): Promise<void> {
  const targetProfileId = profileId ?? (await loadExecutionProfiles()).activeProfileId;
  runtimeLogger.info('智能养成开始动态更新关卡', { scheduleId, profileId: targetProfileId });

  try {
    if (!targetProfileId) {
      runtimeLogger.info('智能养成没有可用的执行配置，跳过更新', { scheduleId });
      return;
    }
    let taskFlow: ScheduledTask[] = await loadTaskFlow(targetProfileId);
    if (!Array.isArray(taskFlow) || taskFlow.length === 0) {
      runtimeLogger.info('智能养成未找到任务流程配置，跳过更新', { scheduleId, profileId: targetProfileId });
      return;
    }

    let fightTaskIndex = -1;

    for (let i = 0; i < taskFlow.length; i++) {
      const task = taskFlow[i];
      if (task.commandId === 'fight' && task.params?.stages) {
        const stages = task.params.stages;
        const smartStages = stages.filter(s => typeof s === 'object' && s.smart);
        if (smartStages.length > 0) {
          fightTaskIndex = i;
          break;
        }
      }
    }

    if (fightTaskIndex < 0) {
      runtimeLogger.info('智能养成未找到智能养成关卡，跳过更新', { scheduleId });
      return;
    }

    runtimeLogger.info('智能养成找到智能养成关卡，开始重新生成刷取计划', { scheduleId });

    const queueData = await loadQueue(targetProfileId);
    const queue = queueData.queue;

    const writeTaskFlow = async (updated: ScheduledTask[]) => {
      taskFlow = updated;
      await saveTaskFlow(targetProfileId, () => updated);
      await registerPlanSchedules(targetProfileId);
    };

    if (queue.length === 0) {
      runtimeLogger.info('智能养成队列为空，移除所有智能养成关卡', { scheduleId, profileId: targetProfileId });

      const task = taskFlow[fightTaskIndex];
      clearSmartTrainingStagesFromTask(task);

      await writeTaskFlow(taskFlow);
      runtimeLogger.success('智能养成已移除所有智能养成关卡', { scheduleId, profileId: targetProfileId });
      return;
    }

    const trainingSettings = queueData.settings || {};
    const shouldAutoSwitch = isRecordValue(trainingSettings) ? trainingSettings.autoSwitch !== false : true;

    const plan = await generateTrainingPlan('current', { profileId: targetProfileId });
    if (!plan || !plan.stages) {
      runtimeLogger.warn('智能养成生成刷取计划失败', { scheduleId });
      return;
    }

    const openSmartStages = buildSmartTrainingStages(plan);

    if (plan.stages.length === 0) {
      runtimeLogger.info('智能养成当前干员材料已集齐，检查是否需要切换到下一个干员', { scheduleId });

      if (shouldAutoSwitch && queue.length > 1) {
        const completedOperator = queue.shift();
        await saveQueue({
          ...queueData,
          queue,
          settings: trainingSettings,
          lastUpdated: new Date().toISOString()
        }, targetProfileId);
        runtimeLogger.success('智能养成已切换到下一个干员', {
          scheduleId,
          completedOperator: completedOperator?.operatorId,
          nextOperator: queue[0]?.operatorId
        });

        const newPlan = await generateTrainingPlan('current', { profileId: targetProfileId });
        const newSmartStages = buildSmartTrainingStages(newPlan || {});
        if (newPlan && newPlan.stages && newPlan.stages.length > 0 && newSmartStages.length > 0) {
          const task = taskFlow[fightTaskIndex];
          replaceSmartTrainingStages(task, newSmartStages);

          await writeTaskFlow(taskFlow);
          runtimeLogger.success('智能养成已更新智能养成关卡', {
            scheduleId,
            operators: newSmartStages[0]?.trainingOperators || [],
            stageCount: newSmartStages.length
          });
        } else {
          const task = taskFlow[fightTaskIndex];
          clearSmartTrainingStagesFromTask(task);

          await writeTaskFlow(taskFlow);
          runtimeLogger.info('智能养成新目标今天没有可刷关卡，已移除所有智能养成关卡', { scheduleId });
        }
      } else {
        runtimeLogger.info('智能养成不切换到下一个干员，移除所有智能养成关卡', {
          scheduleId,
          autoSwitch: shouldAutoSwitch,
          queueLength: queue.length
        });

        const task = taskFlow[fightTaskIndex];
        clearSmartTrainingStagesFromTask(task);

        await writeTaskFlow(taskFlow);
        runtimeLogger.success('智能养成已移除所有智能养成关卡', { scheduleId });
      }
    } else if (openSmartStages.length === 0) {
      runtimeLogger.info('智能养成当前计划今天没有开放关卡，移除所有智能养成关卡', {
        scheduleId,
        stageCount: plan.stages.length
      });

      const task = taskFlow[fightTaskIndex];
      clearSmartTrainingStagesFromTask(task);

      await writeTaskFlow(taskFlow);
    } else {
      runtimeLogger.info('智能养成更新剩余关卡', {
        scheduleId,
        stageCount: openSmartStages.length
      });

      const task = taskFlow[fightTaskIndex];
      replaceSmartTrainingStages(task, openSmartStages);

      await writeTaskFlow(taskFlow);
      runtimeLogger.success('智能养成已更新智能养成关卡', {
        scheduleId,
        stages: openSmartStages.map(s => `${s.stage}×${s.times}`)
      });
    }

  } catch (error) {
    runtimeLogger.error('智能养成动态更新失败', { scheduleId, profileId: targetProfileId, error: errorMessageOf(error) });
    throw error;
  }
}
