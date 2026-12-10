import { AsyncLocalStorage } from 'node:async_hooks';
import { randomUUID } from 'node:crypto';
import { constants } from 'node:fs';
import { copyFile, readdir, rename, rm, stat } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { agentError } from '../utils/apiHelper.ts';
import { createLogger } from '../utils/logger.ts';
import { JsonFileParseError, ensureDir, readJsonFile, writeJsonFile } from '../utils/fileHelper.ts';
import { resolveAppPaths } from '../config/runtimeConfig.ts';
import { getMaaConfigDir, getProfile, saveProfile, validateMaaProfileName } from './maaConfigService.ts';
import {
  getProfileDataDir,
  getProfileDataPaths,
  isValidProfileId,
  normalizeProfileId
} from './profileDataPathService.ts';

export const EXECUTION_PROFILES_CONFIG_TYPE = 'execution-profiles';
export const EXECUTION_PROFILES_DOCUMENT_VERSION = 2;

export type ExecutionPlanFailurePolicy = 'stop' | 'continue';

export interface ExecutionProfile {
  id: string;
  name: string;
  taskFlow: unknown[];
}

export interface ExecutionPlanSchedule {
  enabled: boolean;
  times: string[];
  pausedTimes: string[];
}

export interface ExecutionPlan {
  id: string;
  name: string;
  profileIds: string[];
  failurePolicy: ExecutionPlanFailurePolicy;
  schedule: ExecutionPlanSchedule;
  timezoneProfileId: string | null;
}

export interface ExecutionProfilesDocument {
  version: typeof EXECUTION_PROFILES_DOCUMENT_VERSION;
  revision: number;
  activeProfileId: string;
  profiles: ExecutionProfile[];
  plans: ExecutionPlan[];
}

export interface ExecutionPlanSnapshot {
  plan: ExecutionPlan;
  profiles: ExecutionProfile[];
  revision: number;
}

export interface ImportCandidate {
  name: string;
  path: string;
}

const logger = createLogger('ExecutionProfile');

const LEGACY_PROFILE_NAME = '默认配置';
const LEGACY_PLAN_NAME = '默认计划';
const SCHEDULE_TIME_PATTERN = /^(?:[01]\d|2[0-3]):[0-5]\d$/;
const MAX_PROFILE_NAME_LENGTH = 64;

let documentQueue: Promise<unknown> = Promise.resolve();
const documentLockScope = new AsyncLocalStorage<boolean>();

/**
 * 串行化执行配置文档的读改写。
 *
 * 队列不可重入：持锁回调里再次调用任何加锁入口都会永久等待自己。这里显式
 * 检测重入并抛出可诊断错误，避免把这种误用变成整个进程的静默挂起。
 */
function withDocumentLock<T>(operation: () => Promise<T>): Promise<T> {
  if (documentLockScope.getStore()) {
    throw new TypeError('执行配置文档锁不可重入：持锁回调内不能再次读写文档');
  }
  const current = documentQueue
    .catch(() => undefined)
    .then(() => documentLockScope.run(true, operation));
  documentQueue = current;
  return current;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isMissingError(error: unknown): boolean {
  return isRecord(error) && error.code === 'ENOENT';
}

function errorCode(error: unknown): unknown {
  return isRecord(error) ? error.code : undefined;
}

function requireProfileUuid(value: unknown, field: string): string {
  const normalized = normalizeProfileId(value);
  if (!normalized) {
    throw agentError('AGENT_VALIDATION_PROFILE_ID_INVALID', '执行配置 id 不合法', {
      statusCode: 400,
      details: { field, value },
      retryable: false
    });
  }
  return normalized;
}

function invalidDocument(message: string, details: Record<string, unknown> = {}): Error {
  return agentError('AGENT_EXECUTION_PROFILES_INVALID', message, {
    statusCode: 400,
    details,
    retryable: false
  });
}

function revisionConflict(expected: number, actual: number): Error {
  return agentError('AGENT_EXECUTION_PROFILES_REVISION_CONFLICT', '配置文档已被修改，请刷新后重试', {
    statusCode: 409,
    details: { expectedRevision: expected, revision: actual },
    retryable: true
  });
}

export function getExecutionProfilesPath(): string {
  return join(resolveAppPaths().userConfigsDir, `${EXECUTION_PROFILES_CONFIG_TYPE}.json`);
}

function normalizeName(value: unknown, field: string): string {
  if (typeof value !== 'string') {
    throw invalidDocument(`${field} 必须是字符串`, { field });
  }
  const name = value.trim();
  if (!name || name.length > MAX_PROFILE_NAME_LENGTH) {
    throw invalidDocument(`${field} 长度必须在 1-${MAX_PROFILE_NAME_LENGTH} 之间`, { field });
  }
  return name;
}

function ensureNameUnique(profiles: readonly ExecutionProfile[], name: string, ignoreId?: string): void {
  const lowered = name.toLowerCase();
  const duplicate = profiles.find(profile => profile.id !== ignoreId && profile.name.toLowerCase() === lowered);
  if (duplicate) {
    throw agentError('AGENT_EXECUTION_PROFILE_NAME_CONFLICT', '配置名称已存在', {
      statusCode: 409,
      details: { name, existingProfileId: duplicate.id },
      retryable: false
    });
  }
}

function normalizeScheduleTimes(value: unknown): string[] {
  if (!Array.isArray(value)) return [];
  const times = value
    .map(time => (typeof time === 'string' ? time.trim() : ''))
    .filter(time => SCHEDULE_TIME_PATTERN.test(time));
  return [...new Set(times)];
}

function normalizeSchedule(value: unknown): ExecutionPlanSchedule {
  const schedule = isRecord(value) ? value : {};
  const times = normalizeScheduleTimes(schedule.times);
  const pausedTimes = normalizeScheduleTimes(schedule.pausedTimes)
    .filter(time => !times.includes(time));
  return {
    enabled: schedule.enabled === true,
    times,
    pausedTimes
  };
}

function normalizeTaskFlow(value: unknown): unknown[] {
  return Array.isArray(value) ? value : [];
}

function normalizeProfile(value: unknown, index: number): ExecutionProfile {
  if (!isRecord(value)) throw invalidDocument('profile 必须是对象', { index });
  const id = requireProfileUuid(value.id, `profiles[${index}].id`);
  return {
    id,
    name: normalizeName(value.name, `profiles[${index}].name`),
    taskFlow: normalizeTaskFlow(value.taskFlow)
  };
}

function normalizePlan(value: unknown, index: number): ExecutionPlan {
  if (!isRecord(value)) throw invalidDocument('plan 必须是对象', { index });
  const id = requireProfileUuid(value.id, `plans[${index}].id`);
  const profileIds = Array.isArray(value.profileIds)
    ? value.profileIds.map((entry, profileIndex) => requireProfileUuid(entry, `plans[${index}].profileIds[${profileIndex}]`))
    : [];
  const failurePolicy: ExecutionPlanFailurePolicy = value.failurePolicy === 'continue' ? 'continue' : 'stop';
  const timezone = typeof value.timezoneProfileId === 'string' && value.timezoneProfileId
    ? requireProfileUuid(value.timezoneProfileId, `plans[${index}].timezoneProfileId`)
    : null;
  return {
    id,
    name: normalizeName(value.name, `plans[${index}].name`),
    profileIds: [...new Set(profileIds)],
    failurePolicy,
    schedule: normalizeSchedule(value.schedule),
    timezoneProfileId: timezone
  };
}

function normalizeRevision(value: unknown): number {
  return typeof value === 'number' && Number.isInteger(value) && value >= 0 ? value : 0;
}

export function normalizeExecutionProfilesDocument(value: unknown): ExecutionProfilesDocument {
  if (!isRecord(value)) throw invalidDocument('配置文档必须是 JSON 对象');
  const rawProfiles = value.profiles === undefined ? [] : value.profiles;
  const rawPlans = value.plans === undefined ? [] : value.plans;
  if (!Array.isArray(rawProfiles)) throw invalidDocument('profiles 必须是数组');
  if (!Array.isArray(rawPlans)) throw invalidDocument('plans 必须是数组');

  const profiles = rawProfiles.map(normalizeProfile);
  const profileIds = new Set(profiles.map(profile => profile.id));
  if (profileIds.size !== profiles.length) throw invalidDocument('profile id 不能重复');
  const names = new Set<string>();
  for (const profile of profiles) {
    const lowered = profile.name.toLowerCase();
    if (names.has(lowered)) throw invalidDocument('配置名称不能重复', { name: profile.name });
    names.add(lowered);
  }

  const plans = rawPlans.map(normalizePlan);
  const planIds = new Set(plans.map(plan => plan.id));
  if (planIds.size !== plans.length) throw invalidDocument('plan id 不能重复');
  for (const plan of plans) {
    for (const profileId of plan.profileIds) {
      if (!profileIds.has(profileId)) {
        throw invalidDocument('计划引用了不存在的配置', { planId: plan.id, profileId });
      }
    }
    if (plan.timezoneProfileId && !profileIds.has(plan.timezoneProfileId)) {
      throw invalidDocument('计划时区配置不存在', { planId: plan.id, profileId: plan.timezoneProfileId });
    }
  }

  const requestedActive = typeof value.activeProfileId === 'string' ? value.activeProfileId : '';
  const activeProfileId = profileIds.has(requestedActive) ? requestedActive : profiles[0]?.id ?? '';

  return {
    version: EXECUTION_PROFILES_DOCUMENT_VERSION,
    revision: normalizeRevision(value.revision),
    activeProfileId,
    profiles,
    plans
  };
}

async function readDocumentFile(): Promise<unknown | null> {
  return readJsonFile(getExecutionProfilesPath(), null);
}

async function persistDocument(document: ExecutionProfilesDocument): Promise<void> {
  const path = getExecutionProfilesPath();
  await ensureDir(dirname(path));
  await writeJsonFile(path, document);
}

async function pathExists(path: string): Promise<boolean> {
  try {
    await stat(path);
    return true;
  } catch (error) {
    if (isMissingError(error)) return false;
    throw error;
  }
}

async function copyFileExclusive(source: string, target: string): Promise<boolean> {
  try {
    await ensureDir(dirname(target));
    await copyFile(source, target, constants.COPYFILE_EXCL);
    return true;
  } catch (error) {
    if (errorCode(error) === 'EEXIST') return false;
    if (isMissingError(error)) return false;
    throw error;
  }
}

/**
 * 递归复制目录，目标存在则跳过。只跟随真实目录与文件，符号链接一律跳过：
 * 迁移是内部数据搬运，不能把链接指向的内容带进新配置目录。
 */
async function copyDirectoryExclusive(sourceDir: string, targetDir: string): Promise<void> {
  let entries;
  try {
    entries = await readdir(sourceDir, { withFileTypes: true });
  } catch (error) {
    if (isMissingError(error)) return;
    throw error;
  }
  await ensureDir(targetDir);
  for (const entry of entries) {
    const source = join(sourceDir, entry.name);
    const target = join(targetDir, entry.name);
    if (entry.isDirectory()) {
      await copyDirectoryExclusive(source, target);
      continue;
    }
    if (entry.isFile()) await copyFileExclusive(source, target);
  }
}

async function copyLegacyAccountData(profileId: string): Promise<void> {
  const appPaths = resolveAppPaths();
  const target = getProfileDataPaths(profileId);
  const legacyConfigDir = join(appPaths.trainingDataDir, 'user-configs');
  await ensureDir(target.dataDir);
  await copyFileExclusive(join(appPaths.trainingDataDir, 'depot.json'), target.depotPath);
  await copyFileExclusive(join(appPaths.trainingDataDir, 'operbox.json'), target.operboxPath);
  if (!(await copyFileExclusive(join(legacyConfigDir, 'training-queue.json'), target.trainingQueuePath))) {
    await copyFileExclusive(join(appPaths.userConfigsDir, 'training-queue.json'), target.trainingQueuePath);
  }
  await copyFileExclusive(join(appPaths.trainingDataDir, 'copilot-progress.json'), target.copilotProgressPath);
  await copyFileExclusive(
    join(appPaths.trainingDataDir, 'activity-copilot-progress.json'),
    target.activityCopilotProgressPath
  );
  await copyDirectoryExclusive(appPaths.dropRecordsDir, target.dropRecordsDir);
}

async function resolveMaaProfilesDir(): Promise<string | null> {
  try {
    const configDir = (await getMaaConfigDir()).trim();
    return configDir ? join(configDir, 'profiles') : null;
  } catch {
    return null;
  }
}

async function copyDefaultProfileToml(profileId: string): Promise<void> {
  try {
    const source = await getProfile('default');
    await saveProfile(profileId, {
      connection: source.connection,
      instance_options: source.instance_options
    });
  } catch (error) {
    logger.warn('无法写入配置 TOML，执行前需补齐 MAA 配置目录', {
      profileId,
      error: error instanceof Error ? error.message : String(error)
    });
  }
}

interface LegacyAutomationConfig {
  taskFlow: unknown[];
  schedule: ExecutionPlanSchedule;
}

async function readLegacyAutomationConfig(): Promise<LegacyAutomationConfig> {
  const appPaths = resolveAppPaths();
  const legacyConfigDir = join(appPaths.trainingDataDir, 'user-configs');
  const raw = (await readJsonFile(join(legacyConfigDir, 'automation-tasks.json'), null))
    ?? (await readJsonFile(join(appPaths.userConfigsDir, 'automation-tasks.json'), null));
  if (!isRecord(raw)) return { taskFlow: [], schedule: { enabled: false, times: [], pausedTimes: [] } };
  return {
    taskFlow: normalizeTaskFlow(raw.taskFlow),
    schedule: normalizeSchedule(raw.schedule)
  };
}

function getMigrationMarkerPath(): string {
  return join(resolveAppPaths().userConfigsDir, '.execution-profiles-migration.json');
}

interface PendingMigration {
  profileId: string;
  planId: string;
}

async function readPendingMigration(): Promise<PendingMigration | null> {
  const raw = await readJsonFile(getMigrationMarkerPath(), null);
  if (!isRecord(raw)) return null;
  const profileId = normalizeProfileId(raw.profileId);
  const planId = normalizeProfileId(raw.planId);
  return profileId && planId ? { profileId, planId } : null;
}

async function migrateLegacyDocument(): Promise<{ document: ExecutionProfilesDocument; markerPath: string }> {
  const markerPath = getMigrationMarkerPath();
  const pending = await readPendingMigration();
  const profileId = pending?.profileId ?? randomUUID();
  const planId = pending?.planId ?? randomUUID();
  if (!pending) await writeJsonFile(markerPath, { version: 1, profileId, planId });
  const automation = await readLegacyAutomationConfig();

  await copyDefaultProfileToml(profileId);
  // 复制本身对缺失文件是无操作，不再用文件名清单做闸门：清单漏项会让整段
  // 迁移被跳过，新增账户文件时还要同步两处。
  await copyLegacyAccountData(profileId);

  const profiles: ExecutionProfile[] = [{
    id: profileId,
    name: LEGACY_PROFILE_NAME,
    taskFlow: automation.taskFlow
  }];
  const hasLegacyPlan = automation.taskFlow.length > 0 || automation.schedule.enabled || automation.schedule.times.length > 0;
  const plans: ExecutionPlan[] = hasLegacyPlan
    ? [{
        id: planId,
        name: LEGACY_PLAN_NAME,
        profileIds: [profileId],
        failurePolicy: 'stop',
        schedule: automation.schedule,
        timezoneProfileId: profileId
      }]
    : [];

  return {
    document: {
      version: EXECUTION_PROFILES_DOCUMENT_VERSION,
      revision: 1,
      activeProfileId: profileId,
      profiles,
      plans
    },
    markerPath
  };
}

/**
 * 文档损坏时把原文件改名保留，并抛出可诊断错误。
 *
 * 不能用空文档或迁移结果覆盖：那会静默丢弃用户全部配置与计划，且原内容无法
 * 恢复。改名后留在原目录，人工或后续工具仍可取回。
 */
async function quarantineCorruptDocument(error: unknown, path: string): Promise<never> {
  const backupPath = `${path}.corrupt-${Date.now()}`;
  try {
    await rename(path, backupPath);
  } catch (renameError) {
    logger.error('备份损坏的执行配置文档失败', {
      path,
      error: renameError instanceof Error ? renameError.message : String(renameError)
    });
  }
  logger.error('执行配置文档损坏，已备份等待人工修复', {
    path,
    backupPath,
    error: error instanceof Error ? error.message : String(error)
  });
  throw agentError('AGENT_EXECUTION_PROFILES_DOCUMENT_CORRUPT', '执行配置文档已损坏，需要人工修复', {
    statusCode: 500,
    details: { path, backupPath },
    retryable: false
  });
}

async function loadDocumentLocked(): Promise<ExecutionProfilesDocument> {
  const path = getExecutionProfilesPath();
  let raw: unknown | null;
  try {
    raw = await readDocumentFile();
  } catch (error) {
    if (error instanceof JsonFileParseError) return quarantineCorruptDocument(error, path);
    throw error;
  }
  if (raw !== null) {
    const document = normalizeExecutionProfilesDocument(raw);
    if (JSON.stringify(document) !== JSON.stringify(raw)) await persistDocument(document);
    return document;
  }
  const migrated = await migrateLegacyDocument();
  await persistDocument(migrated.document);
  await rm(migrated.markerPath, { force: true });
  return migrated.document;
}

export function loadExecutionProfiles(): Promise<ExecutionProfilesDocument> {
  return withDocumentLock(loadDocumentLocked);
}

export async function resolveActiveProfileId(): Promise<string> {
  const document = await loadExecutionProfiles();
  if (!document.activeProfileId) {
    throw agentError('AGENT_EXECUTION_PROFILE_MISSING', '尚未创建执行配置', {
      statusCode: 409,
      retryable: false
    });
  }
  return document.activeProfileId;
}

/**
 * 请求里可选 `profileId` 的解析：空白返回 undefined，由调用方回退到 activeProfileId；
 * 显式传入的非 UUID 值直接拒绝，避免旧连接 profile 名被静默当成活动配置。
 */
export async function resolveProvidedProfileId(value: unknown): Promise<string | undefined> {
  const raw = typeof value === 'string' ? value.trim() : '';
  if (!raw) return undefined;
  const normalized = requireProfileUuid(raw, 'profileId');
  const document = await loadExecutionProfiles();
  if (!document.profiles.some(profile => profile.id === normalized)) {
    throw agentError('AGENT_EXECUTION_PROFILE_NOT_FOUND', '执行配置不存在', {
      statusCode: 404,
      details: { profileId: normalized },
      retryable: false
    });
  }
  return normalized;
}

export async function resolveProfileId(profileId?: unknown): Promise<string> {
  const document = await loadExecutionProfiles();
  const requested = typeof profileId === 'string' ? profileId.trim() : '';
  if (!requested) return document.activeProfileId;
  // 以归一化后的 UUID 比较：requireProfileUuid 会统一小写，用原始输入比较会
  // 把大写形式的同一 id 判成不存在。
  const normalized = requireProfileUuid(requested, 'profileId');
  if (!document.profiles.some(profile => profile.id === normalized)) {
    throw agentError('AGENT_EXECUTION_PROFILE_NOT_FOUND', '执行配置不存在', {
      statusCode: 404,
      details: { profileId: normalized },
      retryable: false
    });
  }
  return normalized;
}

export async function getExecutionProfile(profileId: unknown): Promise<ExecutionProfile> {
  const normalized = requireProfileUuid(profileId, 'profileId');
  const document = await loadExecutionProfiles();
  const profile = document.profiles.find(entry => entry.id === normalized);
  if (!profile) {
    throw agentError('AGENT_EXECUTION_PROFILE_NOT_FOUND', '执行配置不存在', {
      statusCode: 404,
      details: { profileId: normalized },
      retryable: false
    });
  }
  return profile;
}

export async function getExecutionPlanSnapshot(planId: unknown): Promise<ExecutionPlanSnapshot> {
  const normalized = requireProfileUuid(planId, 'planId');
  const document = await loadExecutionProfiles();
  const plan = document.plans.find(entry => entry.id === normalized);
  if (!plan) {
    throw agentError('AGENT_EXECUTION_PLAN_NOT_FOUND', '执行计划不存在', {
      statusCode: 404,
      details: { planId: normalized },
      retryable: false
    });
  }
  const profiles = plan.profileIds.map(profileId => {
    const profile = document.profiles.find(entry => entry.id === profileId);
    if (!profile) {
      throw agentError('AGENT_EXECUTION_PROFILE_NOT_FOUND', '执行计划引用的配置不存在', {
        statusCode: 409,
        details: { planId: normalized, profileId },
        retryable: false
      });
    }
    return { ...profile, taskFlow: structuredClone(profile.taskFlow) };
  });
  return { plan: structuredClone(plan), profiles, revision: document.revision };
}

export interface SaveExecutionProfilesInput {
  document: unknown;
  expectedRevision: unknown;
}

export async function saveExecutionProfilesDocument(
  input: SaveExecutionProfilesInput
): Promise<ExecutionProfilesDocument> {
  return withDocumentLock(async () => {
    const current = await loadDocumentLocked();
    const expectedRevision = input.expectedRevision;
    if (typeof expectedRevision === 'number' && expectedRevision !== current.revision) {
      throw revisionConflict(expectedRevision, current.revision);
    }
    const document = normalizeExecutionProfilesDocument(input.document);
    if (document.profiles.length === 0) {
      throw invalidDocument('执行配置文档至少需要一个配置');
    }
    const activeProfileId = document.profiles.some(profile => profile.id === document.activeProfileId)
      ? document.activeProfileId
      : document.profiles[0].id;
    const next: ExecutionProfilesDocument = {
      ...document,
      activeProfileId,
      revision: current.revision + 1
    };
    // 整份保存也可能新增配置（文档允许客户端提交新 UUID），必须像创建入口一样
    // 物化 TOML 与账户数据目录；否则执行时按该 UUID 找不到 profile 文件。
    const currentIds = new Set(current.profiles.map(profile => profile.id));
    for (const profile of next.profiles) {
      if (currentIds.has(profile.id)) continue;
      await copyDefaultProfileToml(profile.id);
      await ensureDir(getProfileDataDir(profile.id));
    }
    await persistDocument(next);
    return next;
  });
}

export async function setActiveProfile(
  profileId: unknown,
  expectedRevision?: unknown
): Promise<ExecutionProfilesDocument> {
  return withDocumentLock(async () => {
    const current = await loadDocumentLocked();
    if (typeof expectedRevision === 'number' && expectedRevision !== current.revision) {
      throw revisionConflict(expectedRevision, current.revision);
    }
    const normalized = requireProfileUuid(profileId, 'profileId');
    if (!current.profiles.some(profile => profile.id === normalized)) {
      throw agentError('AGENT_EXECUTION_PROFILE_NOT_FOUND', '执行配置不存在', {
        statusCode: 404,
        details: { profileId: normalized },
        retryable: false
      });
    }
    if (current.activeProfileId === normalized) return current;
    const next = { ...current, activeProfileId: normalized, revision: current.revision + 1 };
    await persistDocument(next);
    return next;
  });
}

export interface CreateExecutionProfileInput {
  name: unknown;
  taskFlow?: unknown;
}

export async function createExecutionProfile(
  input: CreateExecutionProfileInput,
  expectedRevision?: unknown
): Promise<ExecutionProfilesDocument> {
  return withDocumentLock(async () => {
    const current = await loadDocumentLocked();
    if (typeof expectedRevision === 'number' && expectedRevision !== current.revision) {
      throw revisionConflict(expectedRevision, current.revision);
    }
    const name = normalizeName(input.name, 'name');
    ensureNameUnique(current.profiles, name);
    const profileId = randomUUID();
    await copyDefaultProfileToml(profileId);
    await ensureDir(getProfileDataDir(profileId));
    const profiles = [...current.profiles, { id: profileId, name, taskFlow: normalizeTaskFlow(input.taskFlow) }];
    const next: ExecutionProfilesDocument = {
      ...current,
      profiles,
      activeProfileId: current.activeProfileId || profileId,
      revision: current.revision + 1
    };
    await persistDocument(next);
    return next;
  });
}

export interface DeleteExecutionProfileOptions {
  deleteData?: boolean;
  confirmDeleteData?: boolean;
}

export interface DeleteExecutionProfileResult {
  document: ExecutionProfilesDocument;
  /** 因引用被删配置而一并删除的计划；调用方需要显式提示用户。 */
  removedPlans: Array<{ id: string; name: string }>;
  /** 文档已删除但磁盘清理失败的文件；调用方应提示用户手动清理。 */
  pendingCleanup: string[];
}

export async function deleteExecutionProfile(
  profileId: unknown,
  options: DeleteExecutionProfileOptions = {},
  expectedRevision?: unknown
): Promise<DeleteExecutionProfileResult> {
  const normalized = requireProfileUuid(profileId, 'profileId');
  if (options.deleteData && options.confirmDeleteData !== true) {
    throw agentError('AGENT_EXECUTION_PROFILE_DELETE_CONFIRM_REQUIRED', '删除配置数据需要二次确认', {
      statusCode: 400,
      details: { profileId: normalized },
      retryable: false
    });
  }
  return withDocumentLock(async () => {
    const current = await loadDocumentLocked();
    if (typeof expectedRevision === 'number' && expectedRevision !== current.revision) {
      throw revisionConflict(expectedRevision, current.revision);
    }
    if (!current.profiles.some(profile => profile.id === normalized)) {
      throw agentError('AGENT_EXECUTION_PROFILE_NOT_FOUND', '执行配置不存在', {
        statusCode: 404,
        details: { profileId: normalized },
        retryable: false
      });
    }
    const profiles = current.profiles.filter(profile => profile.id !== normalized);
    if (profiles.length === 0) {
      throw agentError('AGENT_EXECUTION_PROFILE_LAST_PROFILE', '不能删除最后一个执行配置', {
        statusCode: 409,
        details: { profileId: normalized },
        retryable: false
      });
    }
    // 文档校验要求计划引用的配置必须存在，因此引用该配置的计划只能整体删除。
    // 级联删除是唯一可行语义，但必须把被删计划交回调用方，不能静默丢弃。
    const removedPlans = current.plans
      .filter(plan => plan.profileIds.includes(normalized))
      .map(plan => ({ id: plan.id, name: plan.name }));
    const plans = current.plans
      .filter(plan => !plan.profileIds.includes(normalized))
      .map(plan => ({
        ...plan,
        timezoneProfileId: plan.timezoneProfileId === normalized ? null : plan.timezoneProfileId
      }));
    const activeProfileId = current.activeProfileId === normalized
      ? profiles[0]?.id ?? ''
      : current.activeProfileId;
    const next: ExecutionProfilesDocument = {
      ...current,
      profiles,
      plans,
      activeProfileId,
      revision: current.revision + 1
    };
    await persistDocument(next);
    // 文档已经提交，磁盘清理失败不能回滚文档（否则会留下「配置仍存在但其数据
    // 已删」的中间态），也不能让整个请求失败跳过计划定时对账。按 best-effort
    // 清理并把失败项交回调用方。
    const pendingCleanup: string[] = [];
    if (options.deleteData) {
      const cleanup = async (path: string): Promise<void> => {
        try {
          await rm(path, { recursive: true, force: true });
        } catch (error) {
          pendingCleanup.push(path);
          logger.warn('删除执行配置数据失败，需要手动清理', {
            profileId: normalized,
            path,
            error: error instanceof Error ? error.message : String(error)
          });
        }
      };
      const profilesDir = await resolveMaaProfilesDir();
      if (profilesDir) await cleanup(join(profilesDir, `${normalized}.toml`));
      else pendingCleanup.push(`<maa-config>/profiles/${normalized}.toml`);
      await cleanup(getProfileDataDir(normalized));
    }
    return { document: next, removedPlans, pendingCleanup };
  });
}

export async function readProfileTaskFlow(profileId: unknown): Promise<unknown[]> {
  const profile = await getExecutionProfile(profileId);
  return structuredClone(profile.taskFlow);
}

/**
 * 读改写单个配置的任务流；文档锁覆盖读取、更新与写入，并发更新不会相互覆盖，
 * 写入成功后 revision 递增。
 */
export async function updateProfileTaskFlow(
  profileId: unknown,
  updateFn: (taskFlow: unknown[]) => unknown[] | Promise<unknown[]>
): Promise<ExecutionProfilesDocument> {
  const normalized = requireProfileUuid(profileId, 'profileId');
  return withDocumentLock(async () => {
    const current = await loadDocumentLocked();
    const profile = current.profiles.find(entry => entry.id === normalized);
    if (!profile) {
      throw agentError('AGENT_EXECUTION_PROFILE_NOT_FOUND', '执行配置不存在', {
        statusCode: 404,
        details: { profileId: normalized },
        retryable: false
      });
    }
    const taskFlow = await updateFn(structuredClone(profile.taskFlow));
    if (!Array.isArray(taskFlow)) throw invalidDocument('taskFlow 必须是数组');
    const profiles = current.profiles.map(entry =>
      entry.id === normalized ? { ...entry, taskFlow } : entry
    );
    const next: ExecutionProfilesDocument = {
      ...current,
      profiles,
      revision: current.revision + 1
    };
    await persistDocument(next);
    return next;
  });
}

export async function listMaaProfileImportCandidates(): Promise<ImportCandidate[]> {
  const profilesDir = await resolveMaaProfilesDir();
  if (!profilesDir) return [];
  let entries;
  try {
    entries = await readdir(profilesDir, { withFileTypes: true });
  } catch (error) {
    if (isMissingError(error)) return [];
    throw error;
  }
  return entries
    .filter(entry => entry.isFile() && entry.name.endsWith('.toml'))
    .map(entry => entry.name.slice(0, -'.toml'.length))
    .filter(name => name !== 'default' && !isValidProfileId(name))
    .map(name => ({ name, path: join(profilesDir, `${name}.toml`) }));
}

export async function importMaaProfile(
  profileName: unknown,
  displayName?: unknown,
  expectedRevision?: unknown
): Promise<ExecutionProfilesDocument> {
  const normalizedName = validateMaaProfileName(profileName);
  if (normalizedName === 'default') {
    throw agentError('AGENT_EXECUTION_PROFILE_IMPORT_INVALID', '默认 profile 由迁移流程处理', {
      statusCode: 400,
      retryable: false
    });
  }
  const profilesDir = await resolveMaaProfilesDir();
  if (!profilesDir) {
    throw agentError('AGENT_EXECUTION_PROFILE_IMPORT_UNAVAILABLE', '无法解析 MAA 配置目录', {
      statusCode: 503,
      retryable: true
    });
  }
  const sourcePath = join(profilesDir, `${normalizedName}.toml`);
  if (!(await pathExists(sourcePath))) {
    throw agentError('AGENT_EXECUTION_PROFILE_IMPORT_NOT_FOUND', 'MAA profile 不存在', {
      statusCode: 404,
      details: { profileName: normalizedName },
      retryable: false
    });
  }
  const name = normalizeName(displayName ?? normalizedName, 'name');

  return withDocumentLock(async () => {
    const current = await loadDocumentLocked();
    if (typeof expectedRevision === 'number' && expectedRevision !== current.revision) {
      throw revisionConflict(expectedRevision, current.revision);
    }
    ensureNameUnique(current.profiles, name);
    const profileId = randomUUID();
    await ensureDir(profilesDir);
    await copyFileExclusive(sourcePath, join(profilesDir, `${profileId}.toml`));
    await ensureDir(getProfileDataDir(profileId));
    const profiles = [...current.profiles, { id: profileId, name, taskFlow: [] }];
    const next: ExecutionProfilesDocument = {
      ...current,
      profiles,
      activeProfileId: current.activeProfileId || profileId,
      revision: current.revision + 1
    };
    await persistDocument(next);
    return next;
  });
}
