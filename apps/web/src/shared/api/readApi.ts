import type { ApiFailureKind, ApiResponse } from './types/api'

export interface ApiRequestErrorOptions {
  kind: ApiFailureKind
  code: string
  message: string
  status?: number
  retryable?: boolean
  details?: unknown
}

/** 只读请求的类型化失败；取消读取保持抛出 `AbortError`，不会成为本错误。 */
export class ApiRequestError extends Error {
  readonly kind: ApiFailureKind
  readonly code: string
  readonly status?: number
  readonly retryable: boolean
  readonly details?: unknown

  constructor({ kind, code, message, status, retryable = false, details }: ApiRequestErrorOptions) {
    super(message)
    this.name = 'ApiRequestError'
    this.kind = kind
    this.code = code
    this.status = status
    this.retryable = retryable
    this.details = details
  }
}

export function apiFailureResponse<T = unknown>(error: ApiRequestError): ApiResponse<T> {
  return {
    success: false,
    error: error.message,
    message: error.message,
    errorInfo: {
      code: error.code,
      message: error.message,
      details: error.details,
      retryable: error.retryable,
      kind: error.kind,
      status: error.status,
    },
  }
}

export function apiFailureResult<T = unknown>(result: ApiResponse<unknown>): ApiResponse<T> {
  const failure: ApiResponse<T> = { success: false }
  if (result.error !== undefined) failure.error = result.error
  if (result.message !== undefined) failure.message = result.message
  if (result.meta !== undefined) failure.meta = result.meta
  if (result.errorInfo !== undefined) failure.errorInfo = result.errorInfo
  return failure
}

export function unwrapApiResponse<T>(result: ApiResponse<T>): T {
  if (result.success) return result.data as T

  throw new ApiRequestError({
    kind: result.errorInfo?.kind ?? 'api',
    code: result.errorInfo?.code ?? 'API_OPERATION_FAILED',
    message: result.errorInfo?.message || result.message || result.error || '操作失败',
    status: result.errorInfo?.status,
    retryable: result.errorInfo?.retryable ?? false,
    details: result.errorInfo?.details,
  })
}
