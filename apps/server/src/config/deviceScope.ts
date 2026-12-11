import { createHash } from 'node:crypto';
import { join, resolve, sep } from 'node:path';
import { resolveAppPaths } from './runtimeConfig.ts';

const DEVICE_KEY_PATTERN = /^[a-z0-9][a-z0-9-]{0,79}$/;
const UNKNOWN_DEVICE_KEY = 'unknown-device';

/**
 * 由连接地址派生稳定的设备标识：展示用前缀加地址摘要，不同地址不会碰撞，
 * 同一模拟器地址的不同 profile 归入同一设备，继续共享串行保护。
 */
export function normalizeDeviceKey(address: unknown): string | null {
  if (typeof address !== 'string') return null;
  const normalized = address.trim().toLowerCase();
  if (!normalized) return null;
  const readable = normalized.replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 48) || 'device';
  const digest = createHash('sha256').update(normalized).digest('hex').slice(0, 12);
  return `${readable}-${digest}`;
}

export function isDeviceKey(value: unknown): value is string {
  return typeof value === 'string' && DEVICE_KEY_PATTERN.test(value);
}

export function getDeviceStateRoot(): string {
  return resolve(resolveAppPaths().appDataDir, 'maa-state');
}

export function getDeviceStateDir(deviceKey: unknown): string {
  const key = isDeviceKey(deviceKey) ? deviceKey : UNKNOWN_DEVICE_KEY;
  const root = getDeviceStateRoot();
  const dir = resolve(root, key);
  if (dir === root || !dir.startsWith(`${root}${sep}`)) {
    throw new TypeError('设备状态路径不合法');
  }
  return dir;
}

export function getDeviceLogDir(deviceKey: unknown): string {
  return join(getDeviceStateDir(deviceKey), 'debug');
}

export function mergeProcessEnv(
  base: NodeJS.ProcessEnv | undefined,
  overlay: NodeJS.ProcessEnv
): NodeJS.ProcessEnv {
  return { ...(base ?? {}), ...overlay };
}
