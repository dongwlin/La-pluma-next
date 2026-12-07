import { getConfig, normalizeMaaConnectionPreset, validateMaaProfileName } from './maaConfigService.ts';
import type { MaaConnectionPreset, MaaProfileConnection } from './maaConfigService.ts';
import { resolveProfileId } from './executionProfileService.ts';
import { agentError } from '../utils/apiHelper.ts';
import {
  DEFAULT_ADB_ADDRESS,
  DEFAULT_ADB_PATH,
  DEFAULT_CLIENT_TYPE
} from '../config/connectionDefaults.ts';

export interface ConnectionProfile {
  profileId: string;
  adbPath: string;
  address: string;
  clientType: string;
  /** maa-cli `[connection].preset`；缺省时 maa-cli 按 `ADB` 处理。 */
  preset: MaaConnectionPreset | null;
}

export type ConnectionConfigReader = (profileId: string) => Promise<MaaProfileConnection>;

export interface ResolveConnectionOptions {
  readConfig?: ConnectionConfigReader;
}

export type ConnectionResolver = (profileId?: unknown) => Promise<ConnectionProfile>;

export interface ResolveConnectionInputOptions {
  allowOverrides?: boolean;
  resolver?: ConnectionResolver;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function readProfileValue(config: MaaProfileConnection, keys: readonly string[]): string | null {
  for (const key of keys) {
    const value = config[key];
    if (typeof value === 'string' && value !== '') return value;
  }
  return null;
}

function readOverride(value: unknown): string | null {
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  return trimmed ? trimmed : null;
}

/**
 * 解析指定执行配置的连接参数；profile 不存在或读取失败时由
 * `maaConfigService` 返回环境默认配置，这里再补齐连接默认值。
 * profileId 必须由调用方显式给出（`resolveActiveConnection` 用于“当前配置”语义）。
 */
export async function resolveConnection(
  profileId: string,
  options: ResolveConnectionOptions = {}
): Promise<ConnectionProfile> {
  const normalizedProfileId = String(profileId ?? '').trim();
  if (!normalizedProfileId) {
    throw agentError('AGENT_VALIDATION_PROFILE_ID_REQUIRED', '缺少执行配置 id', {
      statusCode: 400,
      retryable: false
    });
  }
  try {
    validateMaaProfileName(normalizedProfileId);
  } catch {
    throw agentError('AGENT_VALIDATION_PROFILE_ID_INVALID', '连接配置名称不合法', {
      statusCode: 400,
      details: { profileId },
      retryable: false
    });
  }

  const readConfig = options.readConfig ?? getConfig;
  const config = await readConfig(normalizedProfileId);
  return {
    profileId: normalizedProfileId,
    adbPath: readProfileValue(config, ['adb_path', 'adbPath']) ?? DEFAULT_ADB_PATH,
    address: readProfileValue(config, ['address']) ?? DEFAULT_ADB_ADDRESS,
    clientType: readProfileValue(config, ['client_type', 'clientType']) ?? DEFAULT_CLIENT_TYPE,
    preset: normalizeMaaConnectionPreset(config.preset)
  };
}

/** “当前执行配置”的连接解析；没有活动配置时由执行配置服务给出明确错误。 */
export async function resolveActiveConnection(
  options: ResolveConnectionOptions = {}
): Promise<ConnectionProfile> {
  return resolveConnection(await resolveProfileId(undefined), options);
}

/** 可选 profileId 的兼容入口：缺省时显式回退活动配置，不隐式使用固定 profile。 */
export async function resolveConnectionOrActive(
  profileId?: string,
  options: ResolveConnectionOptions = {}
): Promise<ConnectionProfile> {
  return profileId ? resolveConnection(profileId, options) : resolveActiveConnection(options);
}

/**
 * 先解析 profile，再在允许时应用请求级显式覆盖；空白或缺失的覆盖值保留
 * profile 值。`input` 来自查询参数与请求体合并，按 `unknown` 收窄。
 * 显式传入的 `profileId` 必须是已存在的 UUID；非 UUID 直接拒绝，不静默回退。
 */
export async function resolveConnectionInput(
  input: unknown = {},
  options: ResolveConnectionInputOptions = {}
): Promise<ConnectionProfile> {
  const { allowOverrides = false, resolver = resolveConnection } = options;
  const values = isRecord(input) ? input : {};
  const requestedProfileId = typeof values.profileId === 'string' ? values.profileId.trim() : '';
  const profileId = requestedProfileId
    ? await resolveProfileId(requestedProfileId)
    : await resolveProfileId(undefined);
  const base = await resolver(profileId);
  if (!allowOverrides) return base;

  return {
    ...base,
    adbPath: readOverride(values.adbPath) ?? base.adbPath,
    address: readOverride(values.address) ?? base.address,
    clientType: readOverride(values.clientType) ?? base.clientType
  };
}
