import type { DropItem } from './dropRecordService.ts';

export interface FightStructuredStatistics {
  stage: string;
  battles: number;
  sanity?: number;
  drops: DropItem[];
  cumulativeDrops: DropItem[];
  sanityBeforeStage?: number;
  maxSanity?: number;
  observed: {
    stageDrops: boolean;
    fightTimes: boolean;
    sanityBeforeStage: boolean;
  };
}

export interface FightTaskSummary {
  stage?: unknown;
  times?: unknown;
  drops?: unknown;
  dropItems?: unknown;
  medicine?: unknown;
  stone?: unknown;
  duration?: unknown;
  [extension: string]: unknown;
}

export interface FightActionOptions {
  summary?: FightTaskSummary | null;
  output?: string | null;
  error?: unknown;
  skipReason?: string | null;
  statistics?: FightStructuredStatistics | null;
}

export interface FightExecutionAction {
  task: string;
  action: 'fight';
  status: 'success' | 'failed' | 'skipped';
  message: string;
  stage: string;
  times: number;
  dropCount: number;
  drops: string;
  medicine: number;
  stone: number;
  duration: string;
  sanityDepleted: boolean;
}

function getErrorText(error: unknown): string {
  if (!error) return '';
  if (typeof error === 'string') return error;
  if (typeof error !== 'object') return '';
  const record = error as Record<string, unknown>;
  return [record.message, record.stdout, record.stderr].filter(Boolean).join('\n');
}

export function isFightSanityDepleted(
  output: string | null | undefined,
  statistics: FightStructuredStatistics | null = null
): boolean {
  const text = String(output || '');
  const lowerOutput = text.toLowerCase();
  const sanityPatterns = [
    'sanity is not enough',
    '理智不足',
    '理智已耗尽',
    'not enough sanity',
    'insufficient sanity',
    'no sanity',
    'sanity depleted'
  ];

  if (sanityPatterns.some(pattern => lowerOutput.includes(pattern))) return true;
  return statistics !== null && statistics.battles === 0 && statistics.sanityBeforeStage === 0;
}

/** 结构化摘要与回调都没有记录任何一局作战时，判定为未真正开战。 */
function observedNoBattle(
  output: string | null | undefined,
  stage: string,
  statistics: FightStructuredStatistics | null
): boolean {
  if (statistics) return statistics.battles === 0;
  const text = String(output || '');
  if (!text) return false;
  if (text.includes('Summary') && text.includes('[Fight]') && text.includes('Completed')) {
    const hasFightRecord = /Fight\s+[A-Z0-9-]+\s+[1-9]\d*\s+times?/i.test(text);
    const isAnnihilation = stage.toLowerCase().includes('annihilation') || stage.includes('剿灭');
    return !hasFightRecord && !isAnnihilation;
  }
  return false;
}

export function createFightExecutionAction(
  taskName: string,
  requestedStage: string | null | undefined,
  options: FightActionOptions = {}
): FightExecutionAction {
  const summary = options.summary || null;
  const statistics = options.statistics || null;
  const stage = String(statistics?.stage || summary?.stage || requestedStage || '').trim();
  const structuredDrops = statistics?.drops;
  const summaryDrops = Array.isArray(summary?.dropItems) ? summary.dropItems : [];
  const dropItems = statistics ? structuredDrops || [] : summaryDrops;
  const times = Math.max(0, statistics ? statistics.battles : Number(summary?.times) || 0);
  const dropCount = dropItems.length;
  const dropsText = dropItems.map(item => `${item.name} × ${item.count}`).join(', ');
  const output = String(options.output || '');
  const errorText = getErrorText(options.error);
  const combinedOutput = [output, errorText].filter(Boolean).join('\n');
  const sanityDepleted = isFightSanityDepleted(combinedOutput, statistics);
  const noBattle = times === 0 && observedNoBattle(combinedOutput, stage, statistics);
  const baseAction: Omit<FightExecutionAction, 'status' | 'message'> = {
    task: taskName,
    action: 'fight',
    stage,
    times,
    dropCount,
    drops: statistics ? dropsText : typeof summary?.drops === 'string' ? summary.drops : '',
    medicine: Math.max(0, Number(summary?.medicine) || 0),
    stone: Math.max(0, Number(summary?.stone) || 0),
    duration: typeof summary?.duration === 'string' ? summary.duration : '',
    sanityDepleted
  };

  if (options.skipReason) {
    return {
      ...baseAction,
      status: 'skipped',
      message: `${stage || '当前关卡'}已跳过：${options.skipReason}`
    };
  }

  if (errorText) {
    if (sanityDepleted) {
      return {
        ...baseAction,
        status: 'skipped',
        message: `${stage || '当前关卡'}未继续作战：理智已耗尽`
      };
    }

    if (/stage not open|关卡未开放/i.test(errorText)) {
      return {
        ...baseAction,
        status: 'skipped',
        message: `${stage || '当前关卡'}已跳过：关卡未开放或不存在`
      };
    }

    if (/annihilation|剿灭/i.test(stage)) {
      return {
        ...baseAction,
        status: 'skipped',
        message: `${stage || '剿灭关卡'}已跳过：奖励可能已领完或未找到入口`
      };
    }

    return {
      ...baseAction,
      status: 'failed',
      message: `${stage || '当前关卡'}作战失败：${errorText.split('\n')[0]}`
    };
  }

  if (noBattle) {
    return {
      ...baseAction,
      status: 'skipped',
      message: `${stage || '当前关卡'}未执行作战：${sanityDepleted ? '理智已耗尽' : '未观察到作战记录'}`
    };
  }

  if (times === 0 && /annihilation|剿灭/i.test(stage)) {
    return {
      ...baseAction,
      status: 'skipped',
      message: `${stage || '剿灭关卡'}未执行作战，奖励可能已领完`
    };
  }

  const details: string[] = [];
  if (times > 0) details.push(`${stage || '当前关卡'} × ${times}`);
  else if (stage) details.push(stage);
  if (dropCount > 0) details.push(`获得 ${dropCount} 种掉落`);
  if (sanityDepleted) details.push('理智已耗尽');

  return {
    ...baseAction,
    status: 'success',
    message: details.length > 0 ? `作战完成：${details.join('；')}` : '理智作战已完成'
  };
}
