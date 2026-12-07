import { resolveConnection } from './connectionService.ts';
import { getPlanScheduleStatus, setupPlanSchedule, stopSchedule } from './schedulerService.ts';
import { buildPlanChainSnapshot } from './planChainExecution.ts';
import type { ExecutionPlan, ExecutionProfilesDocument } from './executionProfileService.ts';

export interface PlanScheduleRegistration {
  planId: string;
  profileId: string | null;
  registered: boolean;
  message: string;
  times: string[];
}

export interface PlanScheduleRegistrationSummary {
  success: boolean;
  plans: PlanScheduleRegistration[];
}

function isPlanScheduled(plan: ExecutionPlan): boolean {
  return plan.schedule.enabled && plan.schedule.times.length > 0;
}

async function registerPlan(
  plan: ExecutionPlan,
  document: ExecutionProfilesDocument
): Promise<PlanScheduleRegistration> {
  const timezoneProfileId = plan.timezoneProfileId ?? plan.profileIds[0] ?? null;
  const profile = timezoneProfileId
    ? document.profiles.find(entry => entry.id === timezoneProfileId)
    : undefined;

  if (!isPlanScheduled(plan)) {
    stopSchedule(plan.id);
    return {
      planId: plan.id,
      profileId: timezoneProfileId,
      registered: false,
      message: '计划定时未启用',
      times: []
    };
  }

  if (!profile) {
    return {
      planId: plan.id,
      profileId: timezoneProfileId,
      registered: false,
      message: '计划引用的配置不存在',
      times: []
    };
  }

  const snapshot = buildPlanChainSnapshot(document, plan);
  if (!snapshot) {
    return {
      planId: plan.id,
      profileId: profile.id,
      registered: false,
      message: '计划引用的配置不存在',
      times: []
    };
  }

  let clientType: string | undefined;
  try {
    clientType = (await resolveConnection(profile.id)).clientType;
  } catch {
    clientType = undefined;
  }

  const result = setupPlanSchedule(plan.id, plan.schedule.times, snapshot, clientType);
  return {
    planId: plan.id,
    profileId: profile.id,
    registered: result.success,
    message: result.message,
    times: result.times ?? []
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
  const plans: PlanScheduleRegistration[] = [];
  for (const plan of document.plans) {
    plans.push(await registerPlan(plan, document));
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
    success: plans.every(entry => entry.registered || entry.message === '计划定时未启用'),
    plans
  };
}

export function stopExecutionPlanSchedule(planId: string): void {
  stopSchedule(planId);
}
