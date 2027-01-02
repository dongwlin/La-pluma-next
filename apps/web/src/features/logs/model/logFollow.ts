import type { LogRecord } from '../types'
import { getRecordKey } from './logModel'

export interface LogFollowState {
  readonly paused: boolean
  readonly pendingCount: number
}

export type LogFollowAction =
  | { readonly type: 'leave-bottom' }
  | { readonly type: 'reach-bottom' }
  | { readonly type: 'append'; readonly count: number }
  | { readonly type: 'reset' }

export const initialLogFollowState: LogFollowState = { paused: false, pendingCount: 0 }

export function countAppendedRows(
  previous: readonly LogRecord[],
  next: readonly LogRecord[],
): number {
  const remaining = new Map<string, number>()
  for (let i = 0; i < previous.length; i++) {
    const key = getRecordKey(previous[i]!, i)
    remaining.set(key, (remaining.get(key) ?? 0) + 1)
  }
  let appended = 0
  for (let i = 0; i < next.length; i++) {
    const key = getRecordKey(next[i]!, i)
    const count = remaining.get(key) ?? 0
    if (count > 0) remaining.set(key, count - 1)
    else appended += 1
  }
  return appended
}

export function reduceLogFollow(state: LogFollowState, action: LogFollowAction): LogFollowState {
  switch (action.type) {
    case 'leave-bottom':
      return state.paused ? state : { paused: true, pendingCount: 0 }
    case 'reach-bottom':
      return state.paused || state.pendingCount > 0 ? initialLogFollowState : state
    case 'append':
      if (!state.paused || action.count <= 0) return state
      return { ...state, pendingCount: state.pendingCount + action.count }
    case 'reset':
      return initialLogFollowState
  }
}
