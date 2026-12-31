import { useEffect, useState, type FormEvent } from 'react'
import { LoaderCircle } from 'lucide-react'
import { normalizeToken } from '@/shared/api'
import { InlineAlert, Loading } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { Card, CardContent } from '@/shared/ui/card'
import { Input } from '@/shared/ui/input'
import { Label } from '@/shared/ui/label'
import { useAuthStore } from '../store/authStore'

const TOKEN_INPUT_ID = 'auth-access-token'
const ERROR_ID = 'auth-access-token-error'

export default function AuthGate() {
  const status = useAuthStore(state => state.status)
  const gateReason = useAuthStore(state => state.gateReason)
  const connectionMessage = useAuthStore(state => state.connectionMessage)
  const tokenMode = useAuthStore(state => state.tokenMode)
  const submitting = useAuthStore(state => state.submitting)
  const submitToken = useAuthStore(state => state.submitToken)
  const retryResolution = useAuthStore(state => state.retryResolution)
  const [token, setToken] = useState('')
  const normalizedToken = normalizeToken(token)
  const invalid = status === 'gate' && gateReason === 'invalid'
  const connection = status === 'gate' && gateReason === 'connection'
  const canSubmit = tokenMode && !submitting && Boolean(normalizedToken)

  useEffect(() => {
    if (status === 'gate' && tokenMode && !submitting) {
      document.getElementById(TOKEN_INPUT_ID)?.focus()
    }
  }, [status, submitting, tokenMode])

  if (status === 'resolving') {
    return (
      <main
        data-region="auth-gate"
        className="flex h-(--layout-viewport-height) items-center justify-center overflow-y-auto bg-background px-3.5 py-6 text-foreground sm:px-5"
      >
        <Loading size="md" text="正在验证访问状态…" />
      </main>
    )
  }

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!canSubmit) return
    void submitToken(token)
  }

  const handleRetry = () => {
    if (tokenMode && normalizedToken) {
      void submitToken(token)
      return
    }
    void retryResolution()
  }

  return (
    <main
      data-region="auth-gate"
      className="flex h-(--layout-viewport-height) flex-col items-center overflow-y-auto bg-background px-3.5 py-6 text-foreground sm:px-5"
    >
      <div className="my-auto w-full max-w-sm">
        <Card>
          <CardContent className="app-stack-card">
            <h1 className="text-lg font-semibold text-foreground">
              {tokenMode ? '需要访问令牌' : '无法连接后端服务'}
            </h1>
            {tokenMode && (
              <p className="text-sm leading-5 text-muted-foreground">
                此服务已启用访问令牌保护，请输入访问令牌以继续。
              </p>
            )}
            {invalid && (
              <InlineAlert tone="error" id={ERROR_ID}>
                访问令牌无效，请重新输入。
              </InlineAlert>
            )}
            {connection && (
              <InlineAlert
                tone="error"
                id={ERROR_ID}
                onRetry={handleRetry}
                retrying={submitting}
                retryLabel="重试"
              >
                {connectionMessage || '无法连接后端服务，请确认服务已启动'}
              </InlineAlert>
            )}
            {tokenMode && (
              <form onSubmit={handleSubmit} className="flex flex-col gap-3.5">
                <div className="flex flex-col gap-2">
                  <Label htmlFor={TOKEN_INPUT_ID}>访问令牌</Label>
                  <Input
                    id={TOKEN_INPUT_ID}
                    type="password"
                    autoComplete="off"
                    value={token}
                    onChange={(event) => { setToken(event.target.value) }}
                    aria-invalid={invalid || undefined}
                    aria-describedby={invalid || connection ? ERROR_ID : undefined}
                    disabled={submitting}
                    placeholder="请输入访问令牌"
                  />
                </div>
                <Button
                  type="submit"
                  size="lg"
                  className="w-full"
                  disabled={!canSubmit}
                  aria-busy={submitting || undefined}
                >
                  {submitting
                    ? <><LoaderCircle className="animate-spin" data-icon="inline-start" aria-hidden="true" />验证中</>
                    : '进入'}
                </Button>
              </form>
            )}
          </CardContent>
        </Card>
      </div>
    </main>
  )
}
