import {
  apiClient,
  getErrorMessage,
  isAbortError,
  resolveUnauthorizedReason,
  type UnauthorizedReason,
} from '@/shared/api'

export type ConfigUiProbeResult =
  | { readonly kind: 'ok' }
  | { readonly kind: 'unauthorized'; readonly reason: UnauthorizedReason }
  | { readonly kind: 'unavailable'; readonly message: string }

export async function probeConfigUi(
  options: { readonly token?: string } = {},
): Promise<ConfigUiProbeResult> {
  const hasToken = options.token !== undefined
  try {
    const result = await apiClient.GET('/api/config/{namespace}', {
      params: { path: { namespace: 'ui' } },
      auth: hasToken ? { token: options.token ?? '' } : 'none',
      notifyUnauthorized: false,
    })
    if (result.success) return { kind: 'ok' }
    const status = result.errorInfo?.status
    if (status === 401 || result.errorInfo?.code === 'auth.unauthorized') {
      return {
        kind: 'unauthorized',
        reason: resolveUnauthorizedReason(
          result.errorInfo?.message ?? result.message,
          hasToken,
        ),
      }
    }
    if (status === undefined || status >= 500) {
      return {
        kind: 'unavailable',
        message: getErrorMessage(result) || '后端服务暂不可用，请确认服务已启动',
      }
    }
    return { kind: 'ok' }
  } catch (error) {
    if (isAbortError(error)) throw error
    return {
      kind: 'unavailable',
      message: error instanceof Error && error.message
        ? error.message
        : '无法连接后端服务，请确认服务已启动',
    }
  }
}
