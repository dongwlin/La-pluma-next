import { join, resolve } from 'node:path';
import { resolveAppPaths } from '../config/runtimeConfig.ts';

const PROFILE_ID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

export interface ProfileDataPaths {
  profileId: string;
  dataDir: string;
  depotPath: string;
  operboxPath: string;
  trainingQueuePath: string;
  dropRecordsDir: string;
  copilotProgressPath: string;
  activityCopilotProgressPath: string;
}

export function isValidProfileId(value: unknown): value is string {
  return typeof value === 'string' && PROFILE_ID_PATTERN.test(value);
}

export function normalizeProfileId(value: unknown): string | null {
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  return isValidProfileId(trimmed) ? trimmed.toLowerCase() : null;
}

export function assertProfileId(value: unknown): string {
  const profileId = normalizeProfileId(value);
  if (!profileId) throw new TypeError('配置 id 不合法');
  return profileId;
}

export function getProfilesDataRoot(): string {
  return resolve(resolveAppPaths().appDataDir, 'profiles');
}

export function getProfileDataDir(profileId: unknown): string {
  const normalized = assertProfileId(profileId);
  const profilesRoot = getProfilesDataRoot();
  const profileDir = resolve(profilesRoot, normalized);
  if (profileDir === profilesRoot || !profileDir.startsWith(`${profilesRoot}${process.platform === 'win32' ? '\\' : '/'}`)) {
    throw new TypeError('配置数据路径不合法');
  }
  return profileDir;
}

export function getProfileDataPaths(profileId: unknown): ProfileDataPaths {
  const normalized = assertProfileId(profileId);
  const dataDir = getProfileDataDir(normalized);
  return {
    profileId: normalized,
    dataDir,
    depotPath: join(dataDir, 'depot.json'),
    operboxPath: join(dataDir, 'operbox.json'),
    trainingQueuePath: join(dataDir, 'training-queue.json'),
    dropRecordsDir: join(dataDir, 'drop-records'),
    copilotProgressPath: join(dataDir, 'copilot-progress.json'),
    activityCopilotProgressPath: join(dataDir, 'activity-copilot-progress.json')
  };
}
