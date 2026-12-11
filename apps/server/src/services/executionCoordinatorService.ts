/**
 * 设备变更租约
 *
 * 协作进程通过锁文件表达“谁在变更设备”。租约只做互斥，不记录业务结果：
 * - `held`：锁记录的 PID 仍存活；
 * - `stale`：锁文件仍存在但记录的进程已不存活，可以回收；
 * - `unknown`：锁文件存在但无法解析，必须按未知处理，不能当作空闲。
 *
 * 同一异步流内的重入只增加深度，不重复写锁；关闭开始时拒绝新的设备变更权。
 */

import { AsyncLocalStorage } from 'async_hooks';
import { randomUUID } from 'crypto';
import { link, mkdir, open, readdir, readFile, rename, unlink } from 'fs/promises';
import type { FileHandle } from 'fs/promises';
import { basename, dirname, join } from 'path';
import { fileURLToPath } from 'url';
import { isDeviceKey } from '../config/deviceScope.ts';
import { createLogger } from '../utils/logger.ts';
import { assertExecutionAdmissionOpen } from './executionAdmissionService.ts';

const logger = createLogger('ExecutionCoordinator');

const serviceDir = dirname(fileURLToPath(import.meta.url));
const defaultLockPath = join(serviceDir, '../../data/maa-execution.lock');

export interface MaaExecutionLeaseRequest {
  source?: string | null;
  taskName?: string | null;
  command?: string | null;
  profileId?: string | null;
  deviceKey?: string | null;
}

/** 锁文件记录的主体；无法核实的字段为 null，调用方不能把 null 当成已知值。 */
export interface MaaExecutionOwner {
  pid: number | null;
  source: string | null;
  taskName: string | null;
  command: string | null;
  startedAt: string | null;
}

export interface MaaExecutionLeaseMetadata {
  pid: number;
  source: string;
  taskName: string | null;
  command: string | null;
  startedAt: string;
}

export type MaaExecutionLeaseState = 'free' | 'held' | 'stale' | 'unknown';

/** 只读租约投影；`unknown` 必须区别于 `free`。 */
export type MaaExecutionLeaseSnapshot =
  | { state: 'free'; owner: null }
  | { state: 'held' | 'stale'; owner: MaaExecutionOwner }
  | { state: 'unknown'; owner: null; reason: string };

export interface MaaExecutionLease {
  owner: MaaExecutionOwner;
  lockPath: string;
  deviceKey: string | null;
  /** true 表示同一异步流内复用已持有租约的重入句柄。 */
  reentrant: boolean;
  /** 租约是否已释放；上下文里残留的条目据此失效，不再算作重入。 */
  readonly released: boolean;
  release(): Promise<void>;
}

interface ExecutionContextEntry {
  lease: MaaExecutionLease;
}

const executionContext = new AsyncLocalStorage<Map<string, ExecutionContextEntry>>();

export class MaaExecutionBusyError extends Error {
  code: string;
  statusCode: number;
  retryable: boolean;
  owner: MaaExecutionOwner | null;
  details: { owner: MaaExecutionOwner | null };

  constructor(owner: MaaExecutionOwner | null = null) {
    super(owner?.taskName ? `MAA 正在执行：${owner.taskName}` : 'MAA 正在被其他任务使用');
    this.name = 'MaaExecutionBusyError';
    this.code = 'MAA_EXECUTION_BUSY';
    this.statusCode = 409;
    this.retryable = true;
    this.owner = owner;
    this.details = { owner };
  }
}

function getBaseLockPath(): string {
  return process.env.LA_PLUMA_MAA_LOCK_FILE || defaultLockPath;
}

/**
 * 锁按设备分片：同一设备（相同连接地址）共享一把锁保持串行，不同设备拿
 * 不同的锁文件可以真正并发。没有设备作用域的维护动作沿用全局锁。
 */
function getLockPath(deviceKey: string | null): string {
  const baseLockPath = getBaseLockPath();
  if (!deviceKey) return baseLockPath;
  return join(dirname(baseLockPath), `${basename(baseLockPath, '.lock')}.${deviceKey}.lock`);
}

function getScopedLockPrefix(): string {
  return `${basename(getBaseLockPath(), '.lock')}.`;
}

async function resolveLeaseDeviceKey(request: MaaExecutionLeaseRequest): Promise<string | null> {
  if (request.deviceKey) {
    if (!isDeviceKey(request.deviceKey)) throw new TypeError('设备标识不合法');
    return request.deviceKey;
  }
  // 显式 null 表示维护动作的基础锁；缺省则与内层命令使用同一 profile 回落规则。
  if (request.deviceKey === null) return null;
  // 动态导入断开 设备作用域解析 → 连接配置 → MAA 进程 → 租约 的静态环。
  const { resolveActiveProfileId } = await import('./executionProfileService.ts');
  const { resolveDeviceScope } = await import('./deviceScopeService.ts');
  // 与内层 resolveCommandProfileId 保持同一错误语义：没有活动配置时，内层命令
  // 抛 AGENT_EXECUTION_PROFILE_MISSING（409），这里不能先以 400/作用域错误拒绝。
  const profileId = request.profileId ?? await resolveActiveProfileId();
  return (await resolveDeviceScope(profileId)).deviceKey;
}

function isProcessAlive(pid: number | null): boolean {
  if (pid === null || !Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    return errorCodeOf(error) === 'EPERM';
  }
}

function errorCodeOf(error: unknown): string | null {
  if (typeof error !== 'object' || error === null || !('code' in error)) return null;
  const code = (error as { code?: unknown }).code;
  return typeof code === 'string' ? code : null;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

type LeaseFileRead =
  | { state: 'missing' }
  | { state: 'unreadable'; reason: string }
  | { state: 'invalid'; reason: string }
  | { state: 'present'; owner: MaaExecutionOwner };

async function readLeaseFile(lockPath: string): Promise<LeaseFileRead> {
  let raw: string;
  try {
    raw = await readFile(lockPath, 'utf8');
  } catch (error) {
    if (errorCodeOf(error) === 'ENOENT') return { state: 'missing' };
    return { state: 'unreadable', reason: errorCodeOf(error) || 'read_failed' };
  }

  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return { state: 'invalid', reason: 'invalid_json' };
  }
  const owner = normalizeLeaseOwner(parsed);
  // 没有可核实 PID 的记录无法判断持有进程是否存活，按 unknown 拒绝而不是 stale 回收。
  if (!owner || owner.pid === null) return { state: 'invalid', reason: 'invalid_owner' };
  return { state: 'present', owner };
}

function normalizeLeaseOwner(owner: unknown): MaaExecutionOwner | null {
  if (!isRecord(owner)) return null;
  const pid = Number(owner.pid);
  return {
    pid: Number.isInteger(pid) && pid > 0 ? pid : null,
    source: stringField(owner.source),
    taskName: stringField(owner.taskName),
    command: stringField(owner.command),
    startedAt: stringField(owner.startedAt)
  };
}

function stringField(value: unknown): string | null {
  return typeof value === 'string' ? value : null;
}

async function listDeviceLockPaths(): Promise<string[]> {
  const baseLockPath = getBaseLockPath();
  const dir = dirname(baseLockPath);
  const prefix = getScopedLockPrefix();
  const baseName = basename(baseLockPath);
  const names = await readdir(dir).catch(() => [] as string[]);
  return names
    .filter(name => name !== baseName && name.startsWith(prefix) && name.endsWith('.lock'))
    .map(name => join(dir, name));
}

async function listLeaseLockPaths(): Promise<string[]> {
  return [getBaseLockPath(), ...await listDeviceLockPaths()];
}

/**
 * Reports the lease without mutating it. `held` means the recorded owner
 * process is alive; `stale` means the lock file exists but is reclaimable;
 * `unknown` means the file exists but cannot be interpreted. Without a
 * deviceKey, all device-scoped locks are aggregated, with a live holder
 * taking precedence over stale or unknown files.
 */
export async function getMaaExecutionLeaseSnapshot(
  deviceKey?: string | null
): Promise<MaaExecutionLeaseSnapshot> {
  const lockPaths = deviceKey ? [getLockPath(deviceKey)] : await listLeaseLockPaths();
  let staleOwner: MaaExecutionOwner | null = null;
  let unknownReason: string | null = null;
  for (const lockPath of lockPaths) {
    const read = await readLeaseFile(lockPath);
    if (read.state === 'present') {
      if (isProcessAlive(read.owner.pid)) return { state: 'held', owner: read.owner };
      staleOwner ??= read.owner;
      continue;
    }
    if (read.state === 'unreadable' || read.state === 'invalid') {
      unknownReason ??= read.reason;
    }
  }
  if (unknownReason) return { state: 'unknown', owner: null, reason: unknownReason };
  if (staleOwner) return { state: 'stale', owner: staleOwner };
  return { state: 'free', owner: null };
}

type ReclaimOutcome =
  | { status: 'missing' }
  | { status: 'live'; owner: MaaExecutionOwner }
  | { status: 'reclaimed' }
  | { status: 'replaced' };

/**
 * 回收一个确认已失效的锁；未知内容一律视为仍被占用并拒绝获取。
 *
 * 回收先把锁文件 rename 到本次调用独有的名字：同一个源文件只能被一次 rename
 * 移走，因此两个进程不会都认为自己回收了同一份陈旧锁。rename 后核对内容，
 * 若移走的其实是别人刚发布的锁，用 link 放回原名（已有更新的锁时不覆盖）。
 *
 * 放回失败（原名已有别的锁，EEXIST）时不能删除 claim：claim 可能是某人唯一的
 * 活锁，删掉它等于放行一个仍在执行的持有者。此时保留 claim 作为可诊断证据，
 * 并返回 `replaced` 让调用方失败关闭。
 */
async function reclaimLockIfStale(lockPath: string): Promise<ReclaimOutcome> {
  const read = await readLeaseFile(lockPath);
  if (read.state === 'missing') return { status: 'missing' };
  if (read.state === 'unreadable' || read.state === 'invalid') {
    // 无法核实的锁不能当作 stale：内容损坏也可能是另一个进程正在写入或持有。
    throw new MaaExecutionBusyError(null);
  }
  if (isProcessAlive(read.owner.pid)) return { status: 'live', owner: read.owner };

  const claimPath = `${lockPath}.${process.pid}.${randomUUID()}.reclaim`;
  try {
    await rename(lockPath, claimPath);
  } catch (error) {
    if (errorCodeOf(error) === 'ENOENT') return { status: 'missing' };
    throw error;
  }

  const claimed = await readLeaseFile(claimPath);
  const claimedSameOwner = claimed.state === 'present'
    && claimed.owner.pid === read.owner.pid
    && claimed.owner.startedAt === read.owner.startedAt;
  if (claimedSameOwner) {
    await unlinkLock(claimPath);
    return { status: 'reclaimed' };
  }

  try {
    await link(claimPath, lockPath);
  } catch (error) {
    if (errorCodeOf(error) === 'EEXIST') {
      // 原位置已有更新的锁：claim 不是重复副本，不能删。保留它并失败关闭，
      // 由人工核对哪一份才是真实持有者。
      logger.error('回收陈旧锁时发现被替换的锁，已保留待人工核对', {
        lockPath,
        claimPath,
        claimedState: claimed.state
      });
      return { status: 'replaced' };
    }
    throw error;
  }
  await unlinkLock(claimPath);
  return { status: 'replaced' };
}

async function unlinkLock(lockPath: string): Promise<void> {
  await unlink(lockPath).catch(error => {
    if (errorCodeOf(error) !== 'ENOENT') throw error;
  });
}

function isLockHeldInCurrentFlow(lockPath: string): boolean {
  const entry = executionContext.getStore()?.get(lockPath);
  // 上下文条目只在回调结束后摘除；迟到的异步资源仍能看到它，但已释放的租约
  // 不代表当前仍持有锁，不能据此跳过双向校验。
  return Boolean(entry && !entry.lease.released);
}

/**
 * 设备锁持有者要求基础锁空闲：基础锁是维护动作与无配置入口的独占开关，
 * 先持有设备锁再检查基础锁，可与维护方「先持有基础锁再扫描设备锁」形成闭环。
 * 同一异步流已持有基础锁时允许嵌套，保持既有重入语义。
 */
async function assertBaseLockClear(): Promise<void> {
  const baseLockPath = getLockPath(null);
  if (isLockHeldInCurrentFlow(baseLockPath)) return;
  const outcome = await reclaimLockIfStale(baseLockPath);
  if (outcome.status === 'live') throw new MaaExecutionBusyError(outcome.owner);
  if (outcome.status === 'replaced') {
    // 回收时发现锁已被别人替换：不能证明现在空闲，交给下一次获取判断。
    throw new MaaExecutionBusyError(null);
  }
}

/**
 * 基础锁持有者要求所有设备锁空闲；同一异步流内已持有的设备锁视为自身嵌套，
 * 其它设备的存活或无法解析的锁都拒绝获取。
 */
async function assertDeviceLocksClear(): Promise<void> {
  for (const lockPath of await listDeviceLockPaths()) {
    const outcome = await reclaimLockIfStale(lockPath);
    if (outcome.status === 'live' && !isLockHeldInCurrentFlow(lockPath)) {
      throw new MaaExecutionBusyError(outcome.owner);
    }
    if (outcome.status === 'replaced') throw new MaaExecutionBusyError(null);
  }
}

/**
 * 先把完整内容写入同目录临时文件，再用 link() 原子发布为锁文件。
 * link 在目标已存在时返回 EEXIST，因此不会覆盖正在持有的锁；锁文件从出现的第一刻
 * 起就是完整 JSON，不存在“先创建空文件再写入”的可见窗口。
 */
async function publishLockFile(lockPath: string, metadata: MaaExecutionLeaseMetadata): Promise<void> {
  const tempPath = join(
    dirname(lockPath),
    `.${basename(lockPath)}.${process.pid}.${randomUUID()}.tmp`
  );
  let handle: FileHandle | null | undefined;
  try {
    handle = await open(tempPath, 'wx', 0o600);
    await handle.writeFile(JSON.stringify(metadata, null, 2), 'utf8');
    await handle.sync();
    await handle.close();
    handle = null;
    await link(tempPath, lockPath);
  } finally {
    await handle?.close().catch(() => undefined);
    // 临时文件清理失败不影响已发布的锁；残留的 .tmp 不含锁语义。
    await unlink(tempPath).catch(() => undefined);
  }
}

export async function acquireMaaExecutionLease(
  owner: MaaExecutionLeaseRequest = {}
): Promise<MaaExecutionLease> {
  const deviceKey = await resolveLeaseDeviceKey(owner);
  return acquireLeaseForScope(owner, deviceKey);
}

async function acquireLeaseForScope(
  owner: MaaExecutionLeaseRequest,
  deviceKey: string | null
): Promise<MaaExecutionLease> {
  const lockPath = getLockPath(deviceKey);
  const active = executionContext.getStore()?.get(lockPath);
  if (active && !active.lease.released) {
    // 重入不写锁、也不改变上下文里的条目：释放责任只属于取得租约的调用方，
    // 嵌套执行的 release 是空操作。
    return {
      ...active.lease,
      reentrant: true,
      release: async () => undefined
    };
  }

  // 关闭开始后不再授予新的设备变更权。已经持有租约的执行（流程步、重入调用）
  // 不受影响，仍由关闭流程按停止意图收尾；没有 Run 身份的入口（Telegram、
  // 维护更新）也在同一处被拒绝。
  assertExecutionAdmissionOpen(
    'MAA_EXECUTION_SHUTTING_DOWN',
    '服务正在关闭，不再接受新的设备执行'
  );

  await mkdir(dirname(lockPath), { recursive: true });
  const metadata: MaaExecutionLeaseMetadata = {
    pid: process.pid,
    source: owner.source || 'maa-command',
    taskName: owner.taskName || null,
    command: owner.command || null,
    startedAt: new Date().toISOString()
  };

  for (let attempt = 0; attempt < 2; attempt += 1) {
    try {
      await publishLockFile(lockPath, metadata);
      try {
        if (deviceKey) await assertBaseLockClear();
        else await assertDeviceLocksClear();
      } catch (error) {
        await unlinkLock(lockPath).catch(cleanupError => {
          logger.warn('清理冲突租约失败', {
            lockPath,
            error: cleanupError instanceof Error ? cleanupError.message : String(cleanupError)
          });
        });
        throw error;
      }
      let released = false;
      const lease: MaaExecutionLease = {
        owner: metadata,
        lockPath,
        deviceKey,
        reentrant: false,
        get released() {
          return released;
        },
        release: async () => {
          if (released) return;
          released = true;
          const current = await readLeaseFile(lockPath);
          // 只删除仍由本进程持有的锁；无法解析的文件不能证明属于自己，保留以免
          // 误删其他进程的租约，由下一次获取按 unknown 拒绝并要求人工确认。
          if (current.state === 'present' && current.owner.pid === process.pid) {
            await unlink(lockPath).catch(error => {
              if (errorCodeOf(error) !== 'ENOENT') throw error;
            });
          }
        }
      };
      return lease;
    } catch (error) {
      if (errorCodeOf(error) !== 'EEXIST') throw error;
      const outcome = await reclaimLockIfStale(lockPath);
      if (outcome.status === 'live') throw new MaaExecutionBusyError(outcome.owner);
    }
  }

  const read = await readLeaseFile(lockPath);
  throw new MaaExecutionBusyError(read.state === 'present' ? read.owner : null);
}

export async function withMaaExecutionLease<T>(
  owner: MaaExecutionLeaseRequest,
  callback: (lease: MaaExecutionLease) => T | Promise<T>
): Promise<T> {
  const deviceKey = await resolveLeaseDeviceKey(owner);
  const active = executionContext.getStore()?.get(getLockPath(deviceKey));
  if (active) return callback(active.lease);

  const lease = await acquireLeaseForScope(owner, deviceKey);
  try {
    return await runWithMaaExecutionLeaseContext(lease, () => callback(lease));
  } finally {
    await lease.release();
  }
}

/**
 * 在已经取得的租约上下文中运行回调：嵌套执行器复用同一份租约，不再尝试加锁。
 * 释放责任属于取得租约的调用方；后台执行需要跨 HTTP 返回继续持锁时使用，
 * 使执行结束后的日志摘要仍在租约内采集。
 *
 * 回调可能是 async：`executionContext.run` 在第一个 await 处就会返回 Promise，
 * 因此不能在调用返回时立即清理 store，否则回调后半段的嵌套租约获取会被当成
 * 非重入并对同一把锁重复 publish（EEXIST → 409）。这里等回调真正结束后再摘除
 * 条目；迟到的异步资源仍会看到条目，但条目里的租约已带 `released` 标记，
 * `acquireLeaseForScope` 会据此重新走加锁流程，不会跳过互斥。
 */
export function runWithMaaExecutionLeaseContext<T>(lease: MaaExecutionLease, callback: () => T): T {
  const store = new Map(executionContext.getStore() ?? []);
  const entry: ExecutionContextEntry = { lease };
  store.set(lease.lockPath, entry);

  const cleanup = (): void => {
    // 只移除本次写入的条目：回调内可能已经用同名锁替换过条目（新租约），
    // 不能误删后来者的上下文。
    if (store.get(lease.lockPath) === entry) store.delete(lease.lockPath);
  };

  const run = (): T => executionContext.run(store, callback);
  const result = run();
  if (result instanceof Promise) {
    return result.finally(cleanup) as T;
  }
  cleanup();
  return result;
}
