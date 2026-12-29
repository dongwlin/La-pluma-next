import type {
  RoguelikeAdvancedOption,
  RoguelikeAdvancedParams,
  RoguelikeTaskInputs,
} from '../types'
import { getBlackflowRewardChoices, getRoguelikeAdvancedOptions } from './roguelikeOptions'
import {
  getTaskDefinition,
  pickAdvancedValue,
  readActiveRoguelikeOptions,
  resolveListChoice,
  resolveModeValue,
  splitRoguelikeListValue,
} from './roguelikeTasks'

export interface RoguelikeDynamicTaskConfig {
  name: string
  type: 'Roguelike' | 'Reclamation'
  params: Record<string, unknown>
}

const BLACKFLOW_ANIMAL_PARAM = 'blackflow_start_animals'
const BLACKFLOW_REWARD_PARAM = 'blackflow_start_rewards'

function toCoreNumber(value: string | number | boolean): number {
  return Number(String(value).trim())
}

function toCoreStringList(option: RoguelikeAdvancedOption, value: string | number | boolean): string[] {
  const items = splitRoguelikeListValue(value)
  if (option.listChoices) {
    return items.map(item => resolveListChoice(option, item) ?? item)
  }
  return items
}

function toRewardBitmask(option: RoguelikeAdvancedOption, value: string | number | boolean): number {
  const rewards = getBlackflowRewardChoices()
  let mask = 0
  for (const item of splitRoguelikeListValue(value)) {
    const token = resolveListChoice(option, item)
    const index = rewards.findIndex(reward => reward.value === token)
    if (index >= 0) mask |= 1 << index
  }
  return mask
}

function toCoreValue(
  option: RoguelikeAdvancedOption,
  value: string | number | boolean,
): unknown {
  const coreType = option.coreType
    ?? (option.type === 'number'
      ? 'number'
      : option.type === 'checkbox'
        ? 'boolean'
        : option.type === 'list'
          ? 'string-list'
          : 'string')

  switch (coreType) {
    case 'number':
      return toCoreNumber(value)
    case 'boolean': {
      const enabled = Boolean(value)
      return option.coreInvert ? !enabled : enabled
    }
    case 'string-list':
      return toCoreStringList(option, value)
    case 'reward-bitmask':
      return toRewardBitmask(option, value)
    default:
      return String(value).trim()
  }
}

/**
 * 构造 Core 动态任务参数：与选项表使用同一份字段口径，生效字段按 Core 键写入。
 * 投资满时默认停止（禁用投资时除外），刷开局模式的两个必填项即使为空也写入。
 */
export function buildRoguelikeDynamicTaskConfig(
  taskId: string,
  taskInputs: RoguelikeTaskInputs,
  advancedParams: RoguelikeAdvancedParams,
): RoguelikeDynamicTaskConfig {
  const task = getTaskDefinition(taskId)
  const theme = (taskInputs[taskId] || '').trim()
  const advanced = advancedParams[taskId] ?? {}
  const mode = resolveModeValue(taskId, theme, advanced)
  const params: Record<string, unknown> = { theme }

  for (const { option, value } of readActiveRoguelikeOptions(taskId, theme, advanced)) {
    params[option.coreParam] = toCoreValue(option, value)
  }

  if (taskId === 'roguelike' && params.stop_when_investment_full === undefined) {
    const disableInvestment = getRoguelikeAdvancedOptions(taskId)
      .find(option => option.key === 'disableInvestment')
    if (disableInvestment && pickAdvancedValue(disableInvestment, advanced, theme, taskId) !== true) {
      params.stop_when_investment_full = true
    }
  }

  if (taskId === 'roguelike' && theme === 'BlackFlow' && mode === '30003') {
    if (params[BLACKFLOW_ANIMAL_PARAM] === undefined) params[BLACKFLOW_ANIMAL_PARAM] = []
    if (params[BLACKFLOW_REWARD_PARAM] === undefined) params[BLACKFLOW_REWARD_PARAM] = 0
  }

  return {
    name: task.name,
    type: taskId === 'reclamation' ? 'Reclamation' : 'Roguelike',
    params,
  }
}
