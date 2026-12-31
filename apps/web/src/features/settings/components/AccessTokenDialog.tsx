import { useEffect, useState, type FormEvent } from 'react'
import { LoaderCircle } from 'lucide-react'
import { replaceAccessToken } from '@/features/auth'
import { DialogBody, DialogFrame, DialogFrameFooter, InlineAlert } from '@/shared/components'
import { notify, SETTINGS_ACCESS_TOKEN_NOTICE_ID } from '@/shared/notifications'
import { Button } from '@/shared/ui/button'
import { Input } from '@/shared/ui/input'
import { Label } from '@/shared/ui/label'

export interface AccessTokenDialogProps {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
}

const INPUT_ID = 'settings-access-token-replace'
const FORM_ID = 'settings-access-token-replace-form'
const ERROR_ID = 'settings-access-token-replace-error'

export default function AccessTokenDialog({ open, onOpenChange }: AccessTokenDialogProps) {
  const [token, setToken] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!open) return
    setToken('')
    setSubmitting(false)
    setError(null)
  }, [open])

  const handleSubmit = async (event?: FormEvent<HTMLFormElement>) => {
    event?.preventDefault()
    if (submitting || !token.trim()) return
    setSubmitting(true)
    setError(null)
    try {
      const result = await replaceAccessToken(token)
      if (result.ok) {
        notify('访问令牌已更换', 'success', { id: SETTINGS_ACCESS_TOKEN_NOTICE_ID })
        onOpenChange(false)
        return
      }
      setError(result.message)
    } catch {
      setError('访问令牌更换失败，请重试')
    }
    setSubmitting(false)
  }

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen && submitting) return
    onOpenChange(nextOpen)
  }

  return (
    <DialogFrame
      open={open}
      onOpenChange={handleOpenChange}
      title="更换访问令牌"
      closeDisabled={submitting}
    >
      <DialogBody className="flex flex-col gap-3">
        <form id={FORM_ID} onSubmit={event => void handleSubmit(event)} className="flex flex-col gap-2">
          <Label htmlFor={INPUT_ID}>访问令牌</Label>
          <Input
            id={INPUT_ID}
            type="password"
            autoComplete="off"
            autoFocus
            value={token}
            onChange={(event) => { setToken(event.target.value) }}
            disabled={submitting}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? ERROR_ID : undefined}
            placeholder="请输入访问令牌"
          />
        </form>
        {error && (
          <InlineAlert tone="error" id={ERROR_ID}>
            {error}
          </InlineAlert>
        )}
      </DialogBody>
      <DialogFrameFooter>
        <Button
          type="button"
          variant="secondary"
          size="sm"
          disabled={submitting}
          onClick={() => onOpenChange(false)}
        >
          取消
        </Button>
        <Button
          type="submit"
          form={FORM_ID}
          size="sm"
          disabled={!token.trim() || submitting}
          aria-busy={submitting || undefined}
        >
          {submitting
            ? <><LoaderCircle className="animate-spin" aria-hidden="true" />更换中</>
            : '确认更换'}
        </Button>
      </DialogFrameFooter>
    </DialogFrame>
  )
}
