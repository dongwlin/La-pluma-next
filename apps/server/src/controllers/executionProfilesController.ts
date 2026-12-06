import type { ApiResponseWriter } from '../utils/apiHelper.ts';
import { agentError, sendSuccess } from '../utils/apiHelper.ts';
import type { ReadRequest } from './readDto.ts';
import {
  createExecutionProfile,
  deleteExecutionProfile,
  getExecutionPlanSnapshot,
  importMaaProfile,
  listMaaProfileImportCandidates,
  loadExecutionProfiles,
  saveExecutionProfilesDocument,
  setActiveProfile
} from '../services/executionProfileService.ts';
import type { ExecutionPlan, ExecutionProfilesDocument } from '../services/executionProfileService.ts';
import { resolveConnection } from '../services/connectionService.ts';
import { setupSchedule, stopSchedule } from '../services/schedulerService.ts';
import { executeScheduleNow } from '../services/schedulerService.ts';
import { beginAgentRun, completeAgentRun, failAgentRun, startAgentRunForExecution, stopAgentRun } from '../services/agentRunService.ts';
import type { ScheduleFlowExecutionResult } from '../services/scheduleFlowExecution.ts';

export interface ExecutionProfilesRequest extends ReadRequest {
  params?: Record<string, string | undefined>;
}

interface PlanRegistrationResult {
  planId: string;
  profileId: string | null;
  registered: boolean;
  message: string;
  times: string[];
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function normalizeError(error: unknown): unknown {
  if (error instanceof TypeError) {
    return agentError('AGENT_EXECUTION_PROFILES_INVALID', error.message, {
      statusCode: 400,
      retryable: false
    });
  }
  return error;
}

function readExpectedRevision(body: Record<string, unknown>): number {
  const value = body.expectedRevision;
  if (typeof value !== 'number' || !Number.isInteger(value) || value < 0) {
    throw agentError('AGENT_EXECUTION_PROFILES_REVISION_REQUIRED', '必须提供 expectedRevision', {
      statusCode: 400,
      retryable: false
    });
  }
  return value;
}

async function registerPlan(
  plan: ExecutionPlan,
  document: ExecutionProfilesDocument
): Promise<PlanRegistrationResult> {
  if (!plan.schedule.enabled || plan.schedule.times.length === 0) {
    stopSchedule(plan.id);
    return {
      planId: plan.id,
      profileId: plan.profileIds[0] ?? null,
      registered: false,
      message: '计划定时未启用',
      times: []
    };
  }
  const profileId = plan.timezoneProfileId ?? plan.profileIds[0];
  const profile = document.profiles.find(entry => entry.id === profileId);
  if (!profile) {
    return {
      planId: plan.id,
      profileId,
      registered: false,
      message: '计划引用的配置不存在',
      times: []
    };
  }
  let clientType: string | undefined;
  try {
    clientType = (await resolveConnection(profileId)).clientType;
  } catch {
    clientType = undefined;
  }
  const result = setupSchedule(plan.id, plan.schedule.times, profile.taskFlow, clientType, profileId);
  return {
    planId: plan.id,
    profileId,
    registered: result.success,
    message: result.message,
    times: result.times ?? []
  };
}

async function registerPlans(document: ExecutionProfilesDocument): Promise<PlanRegistrationResult[]> {
  const results: PlanRegistrationResult[] = [];
  for (const plan of document.plans) {
    results.push(await registerPlan(plan, document));
  }
  return results;
}

export async function readExecutionProfiles(req: ExecutionProfilesRequest, res: ApiResponseWriter): Promise<void> {
  try {
    return sendSuccess(res, req, await loadExecutionProfiles(), '已获取执行配置');
  } catch (error) {
    throw normalizeError(error);
  }
}

export async function saveExecutionProfiles(req: ExecutionProfilesRequest, res: ApiResponseWriter): Promise<void> {
  const body = isRecord(req.body) ? req.body : {};
  try {
    const expectedRevision = readExpectedRevision(body);
    const document = await saveExecutionProfilesDocument({
      document: body.document,
      expectedRevision
    });
    const planRegistration = await registerPlans(document);
    const registrationSuccess = planRegistration.every(entry => entry.registered || entry.message === '计划定时未启用');
    return sendSuccess(res, req, {
      document,
      planRegistration: {
        success: registrationSuccess,
        plans: planRegistration
      }
    }, registrationSuccess ? '执行配置已保存' : '执行配置已保存，部分计划定时注册失败');
  } catch (error) {
    throw normalizeError(error);
  }
}

export async function setActiveExecutionProfile(req: ExecutionProfilesRequest, res: ApiResponseWriter): Promise<void> {
  const body = isRecord(req.body) ? req.body : {};
  try {
    const expectedRevision = readExpectedRevision(body);
    const document = await setActiveProfile(body.profileId, expectedRevision);
    return sendSuccess(res, req, document, '当前执行配置已切换');
  } catch (error) {
    throw normalizeError(error);
  }
}

export async function createExecutionProfileAction(req: ExecutionProfilesRequest, res: ApiResponseWriter): Promise<void> {
  const body = isRecord(req.body) ? req.body : {};
  try {
    const expectedRevision = readExpectedRevision(body);
    const document = await createExecutionProfile(
      { name: body.name, taskFlow: body.taskFlow },
      expectedRevision
    );
    const planRegistration = await registerPlans(document);
    return sendSuccess(res, req, {
      document,
      planRegistration: {
        success: planRegistration.every(entry => entry.registered || entry.message === '计划定时未启用'),
        plans: planRegistration
      }
    }, '执行配置已创建');
  } catch (error) {
    throw normalizeError(error);
  }
}

export async function deleteExecutionProfileAction(req: ExecutionProfilesRequest, res: ApiResponseWriter): Promise<void> {
  const body = isRecord(req.body) ? req.body : {};
  const profileId = req.params?.profileId;
  try {
    const expectedRevision = readExpectedRevision(body);
    const document = await deleteExecutionProfile(profileId, {
      deleteData: body.deleteData === true,
      confirmDeleteData: body.confirmDeleteData === true
    }, expectedRevision);
    const planRegistration = await registerPlans(document);
    return sendSuccess(res, req, {
      document,
      planRegistration: {
        success: planRegistration.every(entry => entry.registered || entry.message === '计划定时未启用'),
        plans: planRegistration
      }
    }, body.deleteData === true ? '执行配置及其数据已删除' : '执行配置已删除，数据与 TOML 保留');
  } catch (error) {
    throw normalizeError(error);
  }
}

export async function listExecutionProfileImportCandidates(
  req: ExecutionProfilesRequest,
  res: ApiResponseWriter
): Promise<void> {
  try {
    const candidates = await listMaaProfileImportCandidates();
    return sendSuccess(res, req, { candidates }, '已获取可导入的 MAA profile');
  } catch (error) {
    throw normalizeError(error);
  }
}

export async function importExecutionProfile(req: ExecutionProfilesRequest, res: ApiResponseWriter): Promise<void> {
  const body = isRecord(req.body) ? req.body : {};
  try {
    const expectedRevision = readExpectedRevision(body);
    const document = await importMaaProfile(body.profileName, body.name, expectedRevision);
    return sendSuccess(res, req, { document }, 'MAA profile 已导入');
  } catch (error) {
    throw normalizeError(error);
  }
}

function settleRun(runId: string, results: Array<{ profileId: string; result: ScheduleFlowExecutionResult }>): void {
  if (results.some(entry => entry.result.success === false)) {
    const failed = results.find(entry => entry.result.success === false);
    failAgentRun(runId, agentError('AGENT_EXECUTION_PLAN_FAILED', failed?.result.message || '执行计划失败', {
      statusCode: 422,
      details: { results },
      retryable: false
    }));
    return;
  }
  if (results.some(entry => entry.result.success && entry.result.stopped)) {
    stopAgentRun(runId, { results });
    return;
  }
  completeAgentRun(runId, { results });
}

export async function executeExecutionPlan(req: ExecutionProfilesRequest, res: ApiResponseWriter): Promise<void> {
  const planId = req.params?.planId;
  try {
    const snapshot = await getExecutionPlanSnapshot(planId);
    const reservation = beginAgentRun({
      operationId: 'execute_execution_plan',
      input: { planId: snapshot.plan.id },
      metadata: {
        taskName: `执行计划 ${snapshot.plan.name}`,
        taskType: 'schedule',
        planId: snapshot.plan.id,
        trigger: 'plan-api'
      }
    });
    const runId = reservation.run.runId;
    const results: Array<{ profileId: string; profileName: string; result: ScheduleFlowExecutionResult }> = [];
    try {
      for (const [index, profile] of snapshot.profiles.entries()) {
        const result = await executeScheduleNow(
          snapshot.plan.id,
          profile.taskFlow,
          index === 0 ? { onBeforeStart: () => startAgentRunForExecution(runId) } : {},
          { runId, profileId: profile.id }
        );
        results.push({ profileId: profile.id, profileName: profile.name, result });
        if (!result.success && snapshot.plan.failurePolicy === 'stop') break;
      }
      settleRun(runId, results);
    } catch (error) {
      failAgentRun(runId, error);
      throw error;
    }
    return sendSuccess(res, req, {
      runId,
      planId: snapshot.plan.id,
      success: results.every(entry => entry.result.success),
      results
    }, '执行计划已完成');
  } catch (error) {
    throw normalizeError(error);
  }
}
