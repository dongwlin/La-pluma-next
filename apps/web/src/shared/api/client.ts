import { isAbortError } from './abort'
import { isRecord } from './validation'
import type { ApiResponse } from './types/api'

export { parseJsonResponse } from './apiResponse'

const getApiBaseUrl = (): string => {
  return `${window.location.origin}/api`
}

export const API_BASE_URL = getApiBaseUrl()

export const AUTH_TOKEN_STORAGE_KEY = 'laPlumaToken'

export const normalizeToken = (value: string | null | undefined): string => {
  const token = (value ?? '').replace(/^Bearer\s+/i, '').trim()

  // Headers.set() throws "The string did not match the expected pattern" when
  // the value contains CR/LF or other control characters. Treat malformed
  // stored tokens as absent so API calls can return a normal 401 instead of
  // crashing the UI action.
  return /[\u0000-\u001f\u007f]/.test(token) ? '' : token
}

/**
 * 模块级 token 缓存：`localStorage.getItem` 是同步阻塞调用，不能在每个请求上重复执行；
 * 登录/登出/显式设置 token 的入口必须调用 `setAuthToken`。`null` 表示尚未从存储初始化。
 */
let cachedToken: string | null = null

const readStoredToken = (): string => {
  try {
    return normalizeToken(localStorage.getItem(AUTH_TOKEN_STORAGE_KEY))
  } catch {
    return ''
  }
}

export const getAuthToken = (): string => {
  if (cachedToken === null) cachedToken = readStoredToken()
  return cachedToken
}

export function setAuthToken(token: string | null): void {
  const normalized = normalizeToken(token)
  cachedToken = normalized
  try {
    if (normalized) localStorage.setItem(AUTH_TOKEN_STORAGE_KEY, normalized)
    else localStorage.removeItem(AUTH_TOKEN_STORAGE_KEY)
  } catch {
    // 隐私模式下存储可能不可用；本次会话仍使用内存中的令牌。
  }
}

export function clearAuthToken(): void {
  // 回到“尚未初始化”状态：下一次请求重新读取存储，避免登出后仍使用内存令牌。
  cachedToken = null
  try {
    localStorage.removeItem(AUTH_TOKEN_STORAGE_KEY)
  } catch {
    // 存储不可用时只需保证内存缓存已清空。
  }
}

// 其它标签页登录/登出时同步缓存；同标签页必须走 `setAuthToken`。
if (typeof window !== 'undefined') {
  window.addEventListener('storage', event => {
    if (event.key === AUTH_TOKEN_STORAGE_KEY) cachedToken = normalizeToken(event.newValue)
    else if (event.key === null) cachedToken = ''
  })
}

const getAuthHeaders = (): Record<string, string> => {
  const token = getAuthToken()
  return token ? { Authorization: `Bearer ${token}` } : {}
}

export type AuthOverride = 'default' | 'none' | { readonly token: string }

export interface FetchAuthOptions {
  readonly auth?: AuthOverride
  readonly notifyUnauthorized?: boolean
}

export type UnauthorizedReason = 'missing' | 'invalid'

export interface UnauthorizedEvent {
  readonly reason: UnauthorizedReason
  readonly token: string | null
}

type UnauthorizedListener = (event: UnauthorizedEvent) => void

const unauthorizedListeners = new Set<UnauthorizedListener>()

export function subscribeUnauthorized(listener: UnauthorizedListener): () => void {
  unauthorizedListeners.add(listener)
  return () => {
    unauthorizedListeners.delete(listener)
  }
}

export function resolveUnauthorizedReason(
  detail: string | null | undefined,
  hadCredential: boolean,
): UnauthorizedReason {
  const normalized = (detail ?? '').trim().toLowerCase()
  if (normalized.includes('缺少') || normalized.includes('missing')) return 'missing'
  if (normalized.includes('无效') || normalized.includes('invalid')) return 'invalid'
  return hadCredential ? 'invalid' : 'missing'
}

function publishUnauthorized(reason: UnauthorizedReason, token: string | null): void {
  for (const listener of [...unauthorizedListeners]) listener({ reason, token })
}

async function resolveResponseUnauthorizedReason(
  response: Response,
  hadCredential: boolean,
): Promise<UnauthorizedReason | null> {
  let body: unknown = null
  try {
    const text = await response.clone().text()
    body = text ? JSON.parse(text) : null
  } catch {
    body = null
  }
  const record = isRecord(body) ? body : null
  const code = record && typeof record.code === 'string' ? record.code : undefined
  if (response.status !== 401 && code !== 'auth.unauthorized') return null
  const detail = record && typeof record.detail === 'string' ? record.detail : undefined
  return resolveUnauthorizedReason(detail, hadCredential)
}

export const fetchWithAuth = async (
  input: RequestInfo | URL,
  init: RequestInit = {},
  options: FetchAuthOptions = {},
) => {
  const headers = new Headers(input instanceof Request ? input.headers : undefined)
  new Headers(init.headers || {}).forEach((value, key) => headers.set(key, value))
  const auth = options.auth ?? 'default'
  if (auth === 'none') {
    headers.delete('Authorization')
  } else if (typeof auth === 'object') {
    const normalized = normalizeToken(auth.token)
    if (normalized) headers.set('Authorization', `Bearer ${normalized}`)
    else headers.delete('Authorization')
  } else {
    Object.entries(getAuthHeaders()).forEach(([key, value]) => headers.set(key, value))
  }
  const requestToken = normalizeToken(headers.get('Authorization')) || null
  const hadCredential = Boolean(requestToken)

  try {
    const response = await fetch(input, { ...init, headers })
    if ((options.notifyUnauthorized ?? true) && response.status === 401) {
      const reason = await resolveResponseUnauthorizedReason(response, hadCredential)
      if (reason) publishUnauthorized(reason, requestToken)
    }
    return response
  } catch (error) {
    if (isAbortError(error)) throw error
    if (typeof navigator !== 'undefined' && !navigator.onLine) {
      throw new Error('当前网络已断开，请恢复连接后重试')
    }
    throw new Error('无法连接后端服务，请确认服务已启动')
  }
}

export function getErrorMessage(result?: Partial<ApiResponse> | null): string {
  return result?.message || result?.errorInfo?.message || result?.error || '未知错误'
}
