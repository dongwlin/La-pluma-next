import {
  apiClient,
  getErrorMessage,
  isAbortError,
  resolveUnauthorizedReason,
  type UnauthorizedReason,
} from '@/shared/api'

const PROBE_TIMEOUT_MS = 10_000

export type ConfigUiProbeResult =
  | { readonly kind: 'ok' }
  | { readonly kind: 'unauthorized'; readonly reason: UnauthorizedReason }
  | { readonly kind: 'unavailable'; readonly message: string }

export async function probeConfigUi(
  options: { readonly token?: string } = {},
): Promise<ConfigUiProbeResult> {
  const hasToken = options.token !== undefined
  const controller = new AbortController()
  let timedOut = false
  const timeout = setTimeout(() => {
    timedOut = true
    controller.abort()
  }, PROBE_TIMEOUT_MS)
  try {
    const result = await apiClient.GET('/api/config/{namespace}', {
      params: { path: { namespace: 'ui' } },
      auth: hasToken ? { token: options.token ?? '' } : 'none',
      notifyUnauthorized: false,
      signal: controller.signal,
    })
    if (result.success) return { kind: 'ok' }
    const status = result.errorInfo?.status
    if (status === 401 && result.errorInfo?.code === 'auth.unauthorized') {
      return {
        kind: 'unauthorized',
        reason: resolveUnauthorizedReason(
          result.errorInfo?.message ?? result.message,
          hasToken,
        ),
      }
    }
    return {
      kind: 'unavailable',
      message: getErrorMessage(result) || '后端服务暂不可用，请确认服务已启动',
    }
  } catch (error) {
    if (isAbortError(error)) {
      return {
        kind: 'unavailable',
        message: timedOut ? '验证访问状态超时，请重试' : '验证访问状态已中断，请重试',
      }
    }
    return {
      kind: 'unavailable',
      message: error instanceof Error && error.message
        ? error.message
        : '无法连接后端服务，请确认服务已启动',
    }
  } finally {
    clearTimeout(timeout)
  }
}
