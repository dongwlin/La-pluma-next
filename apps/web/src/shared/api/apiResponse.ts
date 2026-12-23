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

const readProblemErrors = (body: ProblemBody): unknown => {
  if (!Array.isArray(body.errors)) return undefined
  const errors = body.errors
    .filter(isRecord)
    .map(entry => ({
      pointer: typeof entry.pointer === 'string' ? entry.pointer : undefined,
      code: typeof entry.code === 'string' ? entry.code : undefined,
      message: typeof entry.message === 'string' ? entry.message : undefined,
    }))
  return errors.length > 0 ? { errors } : undefined
}

const fallbackFailureMessage = (status: number): string => {
  if (status >= 500) return '后端服务暂不可用，请确认服务已启动'
  if (status === 401 || status === 403) return '访问验证失败，请检查连接配置'
  if (status === 404) return '请求的接口不存在，请刷新页面后重试'
  return `请求失败（HTTP ${status}）`
}

const createProblemFailure = (response: Response, body: ProblemBody | null): ApiResponse => {
  const status = response.status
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
  const details = body ? readProblemErrors(body) : undefined
  if (details !== undefined) failure.details = details
  return {
    success: false,
    error: message,
    message,
    errorInfo: failure,
  }
}

const createInvalidFailure = (status: number, hasBody: boolean): ApiResponse => {
  const message = hasBody ? '服务返回了无法识别的数据' : '服务返回了空响应，请稍后重试'
  return {
    success: false,
    error: message,
    message,
    errorInfo: {
      code: hasBody ? 'INVALID_API_RESPONSE' : 'EMPTY_API_RESPONSE',
      message,
      details: { status },
      retryable: status >= 500,
      kind: 'contract',
      status,
    },
  }
}

const isLegacyEnvelope = (value: Record<string, unknown>): boolean => (
  typeof value.success === 'boolean'
  && ('data' in value || 'errorInfo' in value || 'message' in value || 'error' in value)
)

/**
 * 统一解析服务端响应：2xx 裸资源包装为 `ApiResponse` 成功信封，RFC 9457
 * problem+json 包装为带 `errorInfo` 的失败信封；错误响应不回显请求值。
 */
export async function parseJsonResponse<T = ApiResponse>(response: Response): Promise<T> {
  const body = await response.text()
  const trimmedBody = body.trim()
  let parsed: unknown = undefined
  let parseFailed = false
  if (trimmedBody) {
    try {
      parsed = JSON.parse(trimmedBody)
    } catch {
      parseFailed = true
    }
  }

  if (!response.ok) {
    const problem = isRecord(parsed) ? parsed as ProblemBody : null
    return createProblemFailure(response, parseFailed ? null : problem) as T
  }

  if (!trimmedBody) {
    const result: ApiResponse = { success: true, data: null, meta: { requestId: response.headers.get('X-Request-Id') } }
    return result as T
  }
  if (parseFailed) {
    return createInvalidFailure(response.status, true) as T
  }
  if (!isRecord(parsed)) {
    const result: ApiResponse = { success: true, data: parsed, meta: { requestId: response.headers.get('X-Request-Id') } }
    return result as T
  }
  if (isLegacyEnvelope(parsed)) return parsed as T
  const result: ApiResponse = {
    success: true,
    data: parsed,
    meta: { requestId: response.headers.get('X-Request-Id') },
  }
  return result as T
}
