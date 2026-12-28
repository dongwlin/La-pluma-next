import type { ApiErrorPayload, ApiResponse } from './types/api'

interface ProblemBody {
  type?: unknown
  title?: unknown
  status?: unknown
  detail?: unknown
  code?: unknown
  retryable?: unknown
  requestId?: unknown
  errors?: unknown
  details?: unknown
}

const isRecord = (value: unknown): value is Record<string, unknown> => (
  Boolean(value) && typeof value === 'object' && !Array.isArray(value)
)

const readNonEmptyString = (value: unknown): string => (
  typeof value === 'string' && value.trim() ? value.trim() : ''
)

const readProblemMessage = (body: ProblemBody): string => {
  const detail = readNonEmptyString(body.detail)
  if (detail) return detail
  if (Array.isArray(body.errors)) {
    for (const entry of body.errors) {
      if (!isRecord(entry)) continue
      const message = readNonEmptyString(entry.message)
      if (message) return message
    }
  }
  const title = readNonEmptyString(body.title)
  return title || '请求失败'
}

const readProblemDetails = (body: ProblemBody): unknown => {
  const details: Record<string, unknown> = isRecord(body.details) ? { ...body.details } : {}
  if (Array.isArray(body.errors)) {
    const errors = body.errors
      .filter(isRecord)
      .map(entry => ({
        pointer: typeof entry.pointer === 'string' ? entry.pointer : undefined,
        code: typeof entry.code === 'string' ? entry.code : undefined,
        message: typeof entry.message === 'string' ? entry.message : undefined,
      }))
    if (errors.length > 0) details.errors = errors
  }
  return Object.keys(details).length > 0 ? details : undefined
}

const fallbackFailureMessage = (status: number): string => {
  if (status >= 500) return '后端服务暂不可用，请确认服务已启动'
  if (status === 401 || status === 403) return '访问验证失败，请检查连接配置'
  if (status === 404) return '请求的接口不存在，请刷新页面后重试'
  return `请求失败（HTTP ${status}）`
}

export const createProblemFailure = <T = unknown>(response: Response, rawBody: unknown): ApiResponse<T> => {
  const status = response.status
  const body = isRecord(rawBody) ? rawBody as ProblemBody : null
  const message = body ? readProblemMessage(body) : fallbackFailureMessage(status)
  const code = body && readNonEmptyString(body.code)
    ? readNonEmptyString(body.code)
    : `HTTP_${status}`
  const failure: ApiErrorPayload = {
    code,
    message,
    retryable: body && typeof body.retryable === 'boolean' ? body.retryable : status >= 500,
    kind: 'api',
    status,
  }
  const details = body ? readProblemDetails(body) : undefined
  if (details !== undefined) failure.details = details
  return {
    success: false,
    error: message,
    message,
    errorInfo: failure,
  }
}

export const createInvalidFailure = <T = unknown>(status: number): ApiResponse<T> => {
  const message = '服务返回了无法识别的数据'
  return {
    success: false,
    error: message,
    message,
    errorInfo: {
      code: 'INVALID_API_RESPONSE',
      message,
      details: { status },
      retryable: status >= 500,
      kind: 'contract',
      status,
    },
  }
}

export const createSuccessResponse = <T>(response: Response, data: T): ApiResponse<T> => ({
  success: true,
  data,
  meta: { requestId: response.headers.get('X-Request-Id') },
})

const parseJsonText = (text: string): { parsed: unknown; parseFailed: boolean; empty: boolean } => {
  const trimmedBody = text.trim()
  if (!trimmedBody) return { parsed: undefined, parseFailed: false, empty: true }
  try {
    return { parsed: JSON.parse(trimmedBody), parseFailed: false, empty: false }
  } catch {
    return { parsed: undefined, parseFailed: true, empty: false }
  }
}

export const parseSuccessText = <T>(response: Response, text: string): ApiResponse<T> => {
  const { parsed, parseFailed, empty } = parseJsonText(text)
  if (parseFailed) return createInvalidFailure<T>(response.status)
  return createSuccessResponse(response, (empty ? null : parsed) as T)
}

/**
 * 统一解析服务端响应：2xx 裸资源包装为 `ApiResponse` 成功结果，RFC 9457
 * problem+json 包装为带 `errorInfo` 的失败结果；错误响应不回显请求值。
 */
export async function parseJsonResponse<T = ApiResponse>(response: Response): Promise<T> {
  const body = await response.text()
  if (!response.ok) {
    const { parsed, parseFailed } = parseJsonText(body)
    return createProblemFailure<unknown>(response, parseFailed ? null : parsed) as T
  }
  return parseSuccessText<unknown>(response, body) as T
}
