import { getMaaExecutionDiagnostics } from './maaProcessService.ts';
import type { MaaExecutionDiagnostic } from './maaProcessService.ts';
import type { AwardExecutionAction } from './awardResultService.ts';
import type { RecruitExecutionAction } from './recruitResultService.ts';
import type { InfrastExecutionAction } from './infrastResultService.ts';
import type { MallExecutionAction } from './mallResultService.ts';
import type { FightExecutionAction, FightStructuredStatistics } from './fightResultService.ts';
import { getCallbackDetails, parseMaaCallbackEvents } from './maaCallbackService.ts';
import type { DropItem } from './dropRecordService.ts';
import type { ScheduleTaskProgressResult } from './scheduleTaskProgress.ts';
import type { GameTaskExecutionAction } from './gameTaskResultService.ts';

// 流程结果聚合：从命令输出与任务日志提炼执行结果，不读取设备、存储或通知配置。
// 外部文本解析结果逐字段可选、缺失不补占位值；步骤结果用有穷联合区分跳过/失败/成功，
// 取消由流程进度的 `stopped` 表达；完成消息优先级：停止 > 掉落汇报失败 > 任务失败 > 正常完成。

export interface FlowTaskSummary {
  task: string;
  [extension: string]: unknown;
  stage?: string;
  times?: string;
  drops?: string;
  dropItems?: DropItem[];
  medicine?: string;
  stone?: string;
  duration?: string;
  recruits?: Array<{ tags: string; stars: string }>;
  infrast?: string;
}

export interface FightReportResult {
  provider: 'penguin' | 'yituliu';
  stage: string;
  status: 'success' | 'failed';
  message: string;
}

/** 掉落汇报只看任务参数中的两个开关；其余字段由任务自己维护。 */
export interface FightReportTaskLike {
  params?: {
    report_to_penguin?: unknown;
    report_to_yituliu?: unknown;
    [extension: string]: unknown;
  };
}

export interface FightReportOutputLike {
  stdout?: unknown;
  stderr?: unknown;
}

/** `parseTaskSummary` 只使用 debug 级别；可传空实现。 */
export interface FlowSummaryLogger {
  debug?(message: string, data?: unknown): unknown;
}

export interface ScheduleBuiltinStepAction {
  task: string;
  action: 'startup' | 'closedown' | 'depot' | 'operbox';
  status: 'success' | 'failed';
  message: string;
}

/** 流程层记录的失败收尾：结果服务要求完整观测字段，失败只保留任务与消息。 */
export interface ScheduleFailureStepAction {
  task: string;
  action: 'award' | 'recruit' | 'infrast' | 'mall';
  status: 'failed';
  message: string;
}

/**
 * 步骤结果联合：领取、公招、基建、信用收支、作战来自各自的 `*ResultService`，
 * 启动/关闭/仓库识别由流程直接构造；`status` 不会同时表示两种结论。
 */
export type ScheduleStepAction =
  | AwardExecutionAction
  | RecruitExecutionAction
  | InfrastExecutionAction
  | MallExecutionAction
  | FightExecutionAction
  | GameTaskExecutionAction
  | ScheduleBuiltinStepAction
  | ScheduleFailureStepAction;

export interface FlowTaskError {
  task: string;
  error: string;
}

export interface FlowTaskSkip {
  task: string;
  reason: string;
}

export interface FlowExecutionSummary {
  successCount: number;
  failedCount: number;
  skippedCount: number;
  durationMs: number;
  summaries: FlowTaskSummary[];
  reports: FightReportResult[];
  actions: ScheduleStepAction[];
  errors: FlowTaskError[];
  warnings: string[];
  taskResults: ScheduleTaskProgressResult[];
  /** 本次流程所属执行配置；旧调用方不读该字段，跨配置展示必须按它过滤。 */
  profileId?: string;
}

export interface FlowExecutionOutcomeInput {
  successCount: number;
  failedCount: number;
  skippedCount: number;
  durationMs: number;
  wasStopped: boolean;
  summaries: FlowTaskSummary[];
  reports: FightReportResult[];
  actions: ScheduleStepAction[];
  errors: FlowTaskError[];
  warnings: string[];
  taskResults: ScheduleTaskProgressResult[];
  profileId?: string;
}

export interface FlowExecutionOutcome {
  completionMessage: string;
  executionSummary: FlowExecutionSummary;
}

export interface FightReportSummary {
  reportResults: FightReportResult[];
  diagnostics: MaaExecutionDiagnostic[];
}

export function getFightReportResults(
  task: FightReportTaskLike,
  stage: string,
  result: FightReportOutputLike | null | undefined
): FightReportSummary {
  const stderr = String(result?.stderr || '');
  const diagnostics = getMaaExecutionDiagnostics(stderr);
  const completedFight = /Fight\s+\S+\s+[1-9]\d*\s+times?/i.test(String(result?.stdout || ''));
  if (!completedFight && diagnostics.length === 0) {
    return { reportResults: [], diagnostics };
  }
  const hasUnknownDrops = diagnostics.some(diagnostic => diagnostic.code === 'UNKNOWN_DROPS');
  const reportResults: FightReportResult[] = [];

  const addReport = (
    provider: FightReportResult['provider'],
    enabled: unknown,
    failurePattern: RegExp,
    successMessage: string,
    failureMessage: string
  ) => {
    if (!enabled) return;
    const failed = hasUnknownDrops || failurePattern.test(stderr);
    reportResults.push({
      provider,
      stage,
      status: failed ? 'failed' : 'success',
      message: failed
        ? (hasUnknownDrops ? '存在未识别掉落，未发送汇报' : failureMessage)
        : successMessage
    });
  };

  addReport(
    'penguin',
    task.params?.report_to_penguin,
    /FailedToReportToPenguinStats/i,
    '已汇报至企鹅物流',
    '企鹅物流汇报失败'
  );
  addReport(
    'yituliu',
    task.params?.report_to_yituliu,
    /FailedToReportToYituliu/i,
    '已汇报至一图流',
    '一图流汇报失败'
  );

  return { reportResults, diagnostics };
}

export function parseTaskSummary(
  taskName: string,
  output: string,
  logger: FlowSummaryLogger | null = null
): FlowTaskSummary | null {
  const summary: FlowTaskSummary = { task: taskName };

  logger?.debug?.('解析任务总结', {
    taskName,
    outputLength: output.length
  });
  logger?.debug?.('任务总结完整输出', { output });

  const fightMatch = output.match(/Fight\s+([A-Z0-9-]+)\s+(\d+)\s+times?/i);
  if (fightMatch) {
    summary.stage = fightMatch[1];
    summary.times = fightMatch[2];
  }

  const totalDropsMatch = output.match(/total drops:\s*(.+?)(?:\n|$)/i);
  if (totalDropsMatch) {
    const dropsText = totalDropsMatch[1].trim();
    const itemMatches = dropsText.matchAll(/(?:"([^"]+)"|([^\s,×]+))\s*×\s*(\d+)/g);
    const drops: string[] = [];
    const dropItems: DropItem[] = [];
    for (const match of itemMatches) {
      const itemName = match[1] || match[2];
      const count = parseInt(match[3]);
      drops.push(`${itemName} × ${count}`);
      dropItems.push({ name: itemName, count });
    }
    if (drops.length > 0) {
      summary.drops = drops.join(', ');
      summary.dropItems = dropItems;
    }
  }

  const medicineMatch = output.match(/medicine[:\s]+(\d+)/i);
  if (medicineMatch) {
    summary.medicine = medicineMatch[1];
  }

  const stoneMatch = output.match(/stone[:\s]+(\d+)/i);
  if (stoneMatch) {
    summary.stone = stoneMatch[1];
  }

  const timeMatch = output.match(/\[Fight\]\s+([\d:]+)\s+-\s+([\d:]+)\s+\(([^)]+)\)/);
  if (timeMatch) {
    summary.duration = timeMatch[3];
  }

  if (output.includes('Recruit')) {
    const recruitMatches = output.matchAll(/Recruit[:\s]+\[([^\]]+)\]\s*->\s*(\d+)\*/gi);
    const recruits: Array<{ tags: string; stars: string }> = [];
    for (const match of recruitMatches) {
      recruits.push({
        tags: match[1],
        stars: match[2]
      });
    }
    if (recruits.length > 0) {
      summary.recruits = recruits;
    }
  }

  if (output.includes('Infrast')) {
    const infrastMatch = output.match(/Infrast[:\s]+([^\n]+)/i);
    if (infrastMatch) {
      summary.infrast = infrastMatch[1].trim();
    }
  }

  logger?.debug?.('任务总结解析结果', { summary });

  return Object.keys(summary).length > 1 ? summary : null;
}


function isRecordValue(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function readFiniteNumber(value: unknown): number | null {
  if (typeof value === 'number' && Number.isFinite(value)) return value;
  if (typeof value === 'string' && value.trim() !== '') {
    const parsed = Number(value);
    return Number.isFinite(parsed) ? parsed : null;
  }
  return null;
}

function readStageCode(details: Record<string, unknown>): string {
  const stage = details.stage;
  if (typeof stage === 'string') return stage.trim();
  if (!isRecordValue(stage)) return '';
  const code = stage.stageCode;
  if (typeof code === 'string' && code.trim() !== '') return code.trim();
  const id = stage.stageId;
  return typeof id === 'string' ? id.trim() : '';
}

function readItemId(value: unknown): string | undefined {
  if (typeof value !== 'string') return undefined;
  const itemId = value.trim();
  return itemId === '' ? undefined : itemId;
}

function readDropItems(value: unknown): DropItem[] {
  if (!Array.isArray(value)) return [];
  const items = new Map<string, DropItem>();
  for (const rawItem of value) {
    if (!isRecordValue(rawItem)) continue;
    const name = rawItem.itemName;
    const quantity = readFiniteNumber(rawItem.quantity);
    if (typeof name !== 'string' || name.trim() === '' || quantity === null || quantity <= 0) continue;
    const previous = items.get(name);
    const itemId = readItemId(rawItem.itemId) ?? previous?.itemId;
    const count = (previous?.count || 0) + quantity;
    items.set(name, itemId ? { name, count, itemId } : { name, count });
  }
  return [...items.values()];
}

/**
 * 将 fight 任务的结构化回调折算为本次执行的实际消耗与掉落。
 * MAA 的 `FightTimes.sanity_cost` 是当前连战批次的理智总量，`times_finished`
 * 按单场累计；消耗只在批次实际打完（出现下一批次计数推进或结算画面）后入账，
 * 选中但未开打的批次不计。`drops` 是每局增量，`stats` 是任务内累计；
 * 只累加增量事件，累计值单独返回用于核对，避免把同一批掉落重复入账。
 *
 * `logComplete: false` 表示增量日志被截断（只拿到尾部）：逐批累加的理智与
 * 每局增量掉落不再是整次执行的总量，改用任务内累计的 `stats`，并在截断后
 * 无法核对的字段（理智总量、开战前理智）保持缺失，不用尾部局部累加冒充。
 */
export interface ParseFightStatisticsOptions {
  logComplete?: boolean;
}

export function parseFightStatistics(
  logOutput: string | null | undefined,
  fallbackStage = '',
  options: ParseFightStatisticsOptions = {}
): FightStructuredStatistics | null {
  const logComplete = options.logComplete !== false;
  const events = parseMaaCallbackEvents(logOutput, 'Fight');
  if (events.length === 0) return null;

  let stage = '';
  let sanityTotal = 0;
  let sanityUnknown = false;
  let maxTimesFinished = 0;
  let stageDropBattles = 0;
  let pendingBatchSanity: number | null = null;
  let pendingBatchCounted = true;
  let sanityBeforeStage: number | null = null;
  let maxSanity: number | null = null;
  let cumulativeDrops: DropItem[] = [];
  let observedStageDrops = false;
  let observedFightTimes = false;
  let observedSanity = false;
  const incrementalDrops = new Map<string, DropItem>();

  const countPendingBatch = () => {
    if (pendingBatchCounted) return;
    pendingBatchCounted = true;
    if (pendingBatchSanity === null) {
      sanityUnknown = true;
      return;
    }
    sanityTotal += pendingBatchSanity;
  };

  for (const event of events) {
    const details = getCallbackDetails(event);
    if (!details) continue;

    if (event.what === 'StageDrops') {
      observedStageDrops = true;
      stage = readStageCode(details) || stage;
      const curTimes = readFiniteNumber(details.cur_times);
      stageDropBattles += curTimes !== null && curTimes >= 1 ? curTimes : 1;
      const drops = readDropItems(details.drops);
      for (const item of drops) {
        const previous = incrementalDrops.get(item.name);
        const itemId = item.itemId ?? previous?.itemId;
        const count = (previous?.count || 0) + item.count;
        incrementalDrops.set(item.name, itemId ? { name: item.name, count, itemId } : { name: item.name, count });
      }
      const stats = readDropItems(details.stats);
      if (stats.length > 0) cumulativeDrops = stats;
      countPendingBatch();
      continue;
    }

    if (event.what === 'FightTimes') {
      observedFightTimes = true;
      const finished = readFiniteNumber(details.times_finished);
      if (finished !== null && finished > maxTimesFinished) {
        countPendingBatch();
        maxTimesFinished = finished;
      }
      if (details.finished === true) continue;
      const cost = readFiniteNumber(details.sanity_cost);
      pendingBatchSanity = cost !== null && cost >= 0 ? cost : null;
      pendingBatchCounted = false;
      continue;
    }

    if (event.what === 'SanityBeforeStage') {
      observedSanity = true;
      const current = readFiniteNumber(details.current_sanity);
      const max = readFiniteNumber(details.max_sanity);
      if (current !== null) sanityBeforeStage = current;
      if (max !== null) maxSanity = max;
    }
  }

  if (!observedStageDrops && !observedFightTimes && !observedSanity) return null;
  const battles = Math.max(maxTimesFinished, stageDropBattles);
  const resolvedStage = stage || fallbackStage.trim();
  if (!resolvedStage) return null;

  const drops = logComplete ? [...incrementalDrops.values()] : cumulativeDrops;
  return {
    stage: resolvedStage,
    battles,
    ...((logComplete && !sanityUnknown) ? { sanity: sanityTotal } : {}),
    drops,
    cumulativeDrops,
    ...(logComplete && sanityBeforeStage !== null ? { sanityBeforeStage } : {}),
    ...(logComplete && maxSanity !== null ? { maxSanity } : {}),
    observed: {
      stageDrops: observedStageDrops,
      fightTimes: observedFightTimes,
      sanityBeforeStage: observedSanity
    }
  };
}

/**
 * 用完整 CLI 摘要修正截断日志解析出的统计：摘要覆盖整个执行且在命令结束时打印，
 * 局数与掉落以它为准；摘要缺失时回退到尾部仍可核对的累计回调。统计层已省略的
 * 不可确认字段（理智总量、开战前理智）保持缺失。
 */
export function reconcileTruncatedFightStatistics(
  statistics: FightStructuredStatistics,
  summary: FlowTaskSummary | null
): FightStructuredStatistics {
  const summaryTimes = readFiniteNumber(summary?.times);
  const summaryDrops = summary && Array.isArray(summary.dropItems) ? summary.dropItems : [];
  return {
    ...statistics,
    battles: summaryTimes !== null && summaryTimes > 0 ? summaryTimes : statistics.battles,
    drops: summaryDrops.length > 0 ? summaryDrops : statistics.drops
  };
}

/**
 * 一次流程执行是否应视为失败。与前端 `executionSummaryHasFailure` 同义：
 * 任务失败、错误条目、失败动作与掉落汇报失败都算；跳过与警告不算。
 * 单条任务流程沿用「跑完即完成」的历史终态，链式执行用它决定每个配置的
 * `failed` 状态与 `failurePolicy`，避免任务全失败仍被记成 `succeeded`。
 */
export function flowSummaryHasFailure(summary: FlowExecutionSummary | null | undefined): boolean {
  if (!summary) return false;
  return summary.failedCount > 0
    || summary.errors.length > 0
    || summary.actions.some(action => action.status === 'failed')
    || summary.reports.some(report => report.status === 'failed');
}

/**
 * 汇总一次流程执行的计数、明细与完成消息。停止优先于失败计数，
 * 掉落汇报失败优先于普通任务失败，保持既有通知文案。
 */
export function buildFlowExecutionOutcome({
  successCount,
  failedCount,
  skippedCount,
  durationMs,
  wasStopped,
  summaries,
  reports,
  actions,
  errors,
  warnings,
  taskResults,
  profileId
}: FlowExecutionOutcomeInput): FlowExecutionOutcome {
  const reportFailureCount = reports.filter(report => report.status === 'failed').length;
  const completionMessage = wasStopped
    ? '任务流程已被用户终止'
    : reportFailureCount > 0
      ? `任务流程执行完成，${reportFailureCount} 项掉落汇报失败`
      : failedCount > 0
        ? `任务流程执行完成，${failedCount} 项任务失败`
        : '任务流程执行完成';

  return {
    completionMessage,
    executionSummary: {
      successCount,
      failedCount,
      skippedCount,
      durationMs,
      summaries,
      reports,
      actions,
      errors,
      warnings,
      taskResults,
      profileId
    }
  };
}
