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
import { registerExecutionPlanSchedules } from '../services/executionPlanScheduleService.ts';
import type { PlanScheduleRegistrationSummary } from '../services/executionPlanScheduleService.ts';
import { executePlanChainNow, settlePlanChainRun } from '../services/schedulerService.ts';
import { createPlanChainSnapshot } from '../services/planChainExecution.ts';
import {
  beginAgentRun,
  flushAgentRunStore,
  startAgentRunForExecution
} from '../services/agentRunService.ts';

export interface ExecutionProfilesRequest extends ReadRequest {
  params?: Record<string, string | undefined>;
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
    const planRegistration: PlanScheduleRegistrationSummary = await registerExecutionPlanSchedules(document, { reconcile: true });
    return sendSuccess(res, req, {
      document,
      planRegistration
    }, planRegistration.success ? '执行配置已保存' : '执行配置已保存，部分计划定时注册失败');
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
    const planRegistration: PlanScheduleRegistrationSummary = await registerExecutionPlanSchedules(document, { reconcile: true });
    return sendSuccess(res, req, { document, planRegistration }, '执行配置已创建');
  } catch (error) {
    throw normalizeError(error);
  }
}

export async function deleteExecutionProfileAction(req: ExecutionProfilesRequest, res: ApiResponseWriter): Promise<void> {
  const body = isRecord(req.body) ? req.body : {};
  const profileId = req.params?.profileId;
  try {
    const expectedRevision = readExpectedRevision(body);
    const { document, removedPlans, pendingCleanup } = await deleteExecutionProfile(profileId, {
      deleteData: body.deleteData === true,
      confirmDeleteData: body.confirmDeleteData === true
    }, expectedRevision);
    const planRegistration: PlanScheduleRegistrationSummary = await registerExecutionPlanSchedules(document, { reconcile: true });
    const baseMessage = body.deleteData === true ? '执行配置及其数据已删除' : '执行配置已删除，数据与 TOML 保留';
    const planNote = removedPlans.length === 0
      ? ''
      : `；同时删除了引用该配置的 ${removedPlans.length} 个计划`;
    const cleanupNote = pendingCleanup.length === 0
      ? ''
      : `；${pendingCleanup.length} 项数据未能删除，需要手动清理`;
    return sendSuccess(res, req, { document, planRegistration, removedPlans, pendingCleanup },
      `${baseMessage}${planNote}${cleanupNote}`);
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

export async function executeExecutionPlan(req: ExecutionProfilesRequest, res: ApiResponseWriter): Promise<void> {
  const planId = req.params?.planId;
  try {
    const snapshot = await getExecutionPlanSnapshot(planId);
    const chainSnapshot = createPlanChainSnapshot(snapshot.plan, snapshot.profiles, snapshot.revision);
    if (!chainSnapshot) {
      throw agentError('AGENT_EXECUTION_PLAN_NOT_FOUND', '执行计划没有可执行的配置', {
        statusCode: 409,
        details: { planId: snapshot.plan.id },
        retryable: false
      });
    }
    const reservation = beginAgentRun({
      operationId: 'run_daily_chain',
      input: {
        planId: snapshot.plan.id,
        planRevision: snapshot.revision,
        profiles: chainSnapshot.profiles.map(profile => ({
          profileId: profile.profileId,
          profileName: profile.profileName
        }))
      },
      metadata: {
        taskName: `执行计划 ${snapshot.plan.name}`,
        taskType: 'schedule',
        planId: snapshot.plan.id,
        ...(chainSnapshot.profiles[0] ? { profileId: chainSnapshot.profiles[0].profileId } : {}),
        trigger: 'plan-api'
      }
    });
    const runId = reservation.run.runId;
    try {
      const result = await executePlanChainNow(
        chainSnapshot,
        { onBeforeStart: () => startAgentRunForExecution(runId) },
        { runId }
      );
      settlePlanChainRun(runId, result);
      await flushAgentRunStore();
      return sendSuccess(res, req, {
        runId,
        planId: snapshot.plan.id,
        success: result.success,
        stopped: result.stopped,
        message: result.message,
        summary: result.summary
      }, result.stopped ? '执行计划已停止' : result.success ? '执行计划已完成' : '执行计划执行失败');
    } catch (error) {
      settlePlanChainRun(runId, null, error);
      await flushAgentRunStore();
      throw error;
    }
  } catch (error) {
    throw normalizeError(error);
  }
}
