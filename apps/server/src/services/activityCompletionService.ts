import { createCopilotProgressStore } from './copilotProgressStore.ts';
import { getProfileDataPaths } from './profileDataPathService.ts';
import { resolveProfileId } from './executionProfileService.ts';

// 活动完成进度按执行配置落盘；环境变量仍可覆盖为显式共享文件（测试隔离用），
// 覆盖时不再按 profile 拆分。
const activityProgressPathOverride = process.env.LA_PLUMA_ACTIVITY_COPILOT_PROGRESS_STORE;
const activityProgressStore = createCopilotProgressStore({
  resolvePath: profileId => activityProgressPathOverride
    || getProfileDataPaths(profileId).activityCopilotProgressPath
});

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export interface ActivityCompletionSummary {
  known: boolean;
  complete: boolean;
  completedStages: string[];
  totalStages: number;
  source: 'local-activity-progress';
}

function readCompletedStages(value: unknown): string[] {
  const entry = isRecord(value) ? value : {};
  return Array.isArray(entry.stages)
    ? entry.stages.filter((stage): stage is string => typeof stage === 'string')
    : [];
}

function readActivityProgressEntry(progress: unknown, code: string): { stages: string[] } | null {
  if (!isRecord(progress) || !isRecord(progress[code])) return null;
  return { stages: readCompletedStages(progress[code]) };
}

export function summarizeActivityCompletion(
  activity: unknown = {},
  progress: unknown = {}
): ActivityCompletionSummary {
  const info = isRecord(activity) ? activity : {};
  const stages = [...new Set((Array.isArray(info.stages) ? info.stages : [])
    .map(stage => String(stage || '').toUpperCase())
    .filter(Boolean))];
  const code = typeof info.code === 'string' ? info.code : '';
  if (!code || !stages.length) {
    return {
      known: false,
      complete: false,
      completedStages: [],
      totalStages: stages.length,
      source: 'local-activity-progress'
    };
  }
  const completedStages = readActivityProgressEntry(progress, code.toUpperCase())?.stages || [];
  return {
    known: true,
    complete: stages.every(stage => completedStages.includes(stage)),
    completedStages: stages.filter(stage => completedStages.includes(stage)),
    totalStages: stages.length,
    source: 'local-activity-progress'
  };
}

export async function getActivityCompletion(
  activity: unknown = {},
  profileId?: string
): Promise<ActivityCompletionSummary> {
  const resolvedProfileId = await resolveProfileId(profileId);
  return summarizeActivityCompletion(activity, await activityProgressStore.load(resolvedProfileId));
}
