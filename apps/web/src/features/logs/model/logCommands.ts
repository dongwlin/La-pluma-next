import { isAbortError, type ApiResponse } from '@/shared/api'
import { cleanupLogFiles } from '../api'
import type { LogCleanupResult } from '../types'
import { formatLogFileSize } from './logFileSize'

export type LogCommandOutcome =
  | { readonly status: 'succeeded'; readonly message: string; readonly result: LogCleanupResult }
  | { readonly status: 'failed'; readonly message: string }
  | { readonly status: 'cancelled' }
  | { readonly status: 'ignored' }

export interface HistoryLogCommandPort {
  readonly reloadFiles: () => Promise<'ready' | 'error' | 'cancelled'>
  readonly reconcileSelection: () => boolean
}

function resolveCleanupErrorMessage(response: ApiResponse<LogCleanupResult>): string {
  if (response.errorInfo?.status === 403 || response.errorInfo?.code === 'auth.forbidden') {
    return '需要管理员权限才能清理日志文件'
  }
  const message = response.message || response.errorInfo?.message || response.error
  return typeof message === 'string' && message.trim() ? message : '清理历史日志失败'
}

export async function cleanupHistoryLogsCommand(
  history: HistoryLogCommandPort,
  signal?: AbortSignal,
): Promise<LogCommandOutcome> {
  if (signal?.aborted) return { status: 'cancelled' }
  try {
    const response = await cleanupLogFiles(undefined, signal)
    if (signal?.aborted) return { status: 'cancelled' }
    if (!response.success || !response.data) {
      return { status: 'failed', message: resolveCleanupErrorMessage(response) }
    }
    const { removedFiles, freedBytes } = response.data
    const filesOutcome = await history.reloadFiles()
    if (filesOutcome === 'ready') history.reconcileSelection()
    const message = removedFiles > 0
      ? `已清理 ${removedFiles} 个日志文件，释放 ${formatLogFileSize(freedBytes)}`
      : '没有符合清理条件的旧日志文件'
    return { status: 'succeeded', message, result: response.data }
  } catch (error) {
    if (isAbortError(error)) return { status: 'cancelled' }
    return {
      status: 'failed',
      message: error instanceof Error && error.message ? error.message : '清理历史日志失败',
    }
  }
}
