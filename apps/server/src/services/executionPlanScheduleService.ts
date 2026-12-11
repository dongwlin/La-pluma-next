import { resolveConnection } from './connectionService.ts';
import { getPlanScheduleStatus, setupPlanSchedule, stopSchedule } from './schedulerService.ts';
import { buildPlanChainSnapshot } from './planChainExecution.ts';
import { createLogger } from '../utils/logger.ts';
import type { ExecutionPlan, ExecutionProfilesDocument } from './executionProfileService.ts';

const logger = createLogger('PlanSchedule');

export interface PlanScheduleRegistration {
  planId: string;
  planName: string;
  profileId: string | null;
  registered: boolean;
  message: string;
  times: string[];
  /** 读取连接失败、按默认客户端类型注册了时区；触发时间可能偏移。 */
  clientTypeFallback?: boolean;
}

export interface PlanScheduleRegistrationSummary {
  success: boolean;
  plans: PlanScheduleRegistration[];
}

/**
 * 单个计划的注册结果：`registered` 表示是否已安装 cron，`skipped` 表示该计划
 * 本就无需注册（定时关闭），不参与整体成功判定。
 */
interface PlanRegistrationOutcome {
  registration: PlanScheduleRegistration;
  skipped: boolean;
}

async function registerPlan(
  plan: ExecutionPlan,
  document: ExecutionProfilesDocument
): Promise<PlanRegistrationOutcome> {
  const timezoneProfileId = plan.timezoneProfileId ?? plan.profileIds[0] ?? null;
  const profile = timezoneProfileId
    ? document.profiles.find(entry => entry.id === timezoneProfileId)
    : undefined;

  if (!plan.schedule.enabled) {
    stopSchedule(plan.id);
    return {
      registration: {
        planId: plan.id,
        planName: plan.name,
        profileId: timezoneProfileId,
        registered: false,
        message: '计划定时未启用',
        times: []
      },
      skipped: true
    };
  }

  if (plan.schedule.times.length === 0) {
    stopSchedule(plan.id);
    return {
      registration: {
        planId: plan.id,
        planName: plan.name,
        profileId: timezoneProfileId,
        registered: false,
        message: '计划已启用定时但未设置执行时间',
        times: []
      },
      skipped: false
    };
  }

  if (!profile) {
    return {
      registration: {
        planId: plan.id,
        planName: plan.name,
        profileId: timezoneProfileId,
        registered: false,
        message: '计划引用的配置不存在',
        times: []
      },
      skipped: false
    };
  }

  const snapshot = buildPlanChainSnapshot(document, plan);
  if (!snapshot) {
    return {
      registration: {
        planId: plan.id,
        planName: plan.name,
        profileId: profile.id,
        registered: false,
        message: '计划引用的配置不存在',
        times: []
      },
      skipped: false
    };
  }

  let clientType: string | undefined;
  let clientTypeFallback = false;
  try {
    clientType = (await resolveConnection(profile.id)).clientType;
  } catch (error) {
    // 静默用默认时区会让触发时间整体偏移，必须把降级原因带回注册结果。
    clientTypeFallback = true;
    logger.warn('读取计划时区配置失败，按默认客户端类型注册', {
      planId: plan.id,
      profileId: profile.id,
      error: error instanceof Error ? error.message : String(error)
    });
  }

  const result = setupPlanSchedule(plan.id, plan.schedule.times, snapshot, clientType);
  return {
    registration: {
      planId: plan.id,
      planName: plan.name,
      profileId: profile.id,
      registered: result.success,
      message: clientTypeFallback
        ? `${result.message}（未能读取连接配置，按默认时区注册）`
        : result.message,
      times: result.times ?? [],
      ...(clientTypeFallback ? { clientTypeFallback: true } : {})
    },
    skipped: false
  };
}

export interface RegisterExecutionPlanSchedulesOptions {
  /** 只有完整文档保存才允许按集合对账停止未列出的计划。 */
  reconcile?: boolean;
}

export async function registerExecutionPlanSchedules(
  document: ExecutionProfilesDocument,
  { reconcile = false }: RegisterExecutionPlanSchedulesOptions = {}
): Promise<PlanScheduleRegistrationSummary> {
  const outcomes: PlanRegistrationOutcome[] = [];
  for (const plan of document.plans) {
    outcomes.push(await registerPlan(plan, document));
  }
  if (reconcile) {
    const activePlanIds = new Set(document.plans.map(plan => plan.id));
    // 只对账计划类型注册：自动更新与旧 /schedules 注册不属于执行配置文档。
    for (const registration of getPlanScheduleStatus()) {
      if (activePlanIds.has(registration.scheduleId)) continue;
      stopSchedule(registration.scheduleId);
    }
  }
  return {
    success: outcomes.every(outcome => outcome.skipped || outcome.registration.registered),
    plans: outcomes.map(outcome => outcome.registration)
  };
}

export function stopExecutionPlanSchedule(planId: string): void {
  stopSchedule(planId);
}
