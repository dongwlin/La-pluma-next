import { useEffect, useState } from 'react'
import { Field, FieldDescription, FieldError, FieldLabel } from '@/shared/ui/field'
import { Textarea } from '@/shared/ui/textarea'

const HEADERS_HINT = '每行一条，格式 Header-Name: Value'

const formatNotificationHeaders = (headers: Record<string, string>): string => (
  Object.entries(headers)
    .map(([key, value]) => (value ? `${key}: ${value}` : `${key}:`))
    .join('\n')
)

const parseNotificationHeaders = (text: string): Record<string, string> | null => {
  const headers: Record<string, string> = {}
  for (const line of text.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed) continue
    const separator = trimmed.indexOf(':')
    if (separator <= 0) return null
    const key = trimmed.slice(0, separator).trim()
    if (!key) return null
    headers[key] = trimmed.slice(separator + 1).trim()
  }
  return headers
}

export interface NotificationHeadersFieldProps {
  readonly id: string
  readonly label: string
  readonly value: Record<string, string>
  readonly disabled?: boolean
  readonly onChange: (headers: Record<string, string>) => void
}

export default function NotificationHeadersField({
  id,
  label,
  value,
  disabled = false,
  onChange,
}: NotificationHeadersFieldProps) {
  const serialized = formatNotificationHeaders(value)
  const [text, setText] = useState(serialized)
  const [invalid, setInvalid] = useState(false)
  const hintId = `${id}-hint`

  useEffect(() => {
    setText(serialized)
    setInvalid(false)
  }, [serialized])

  const handleBlur = () => {
    const parsed = parseNotificationHeaders(text)
    if (!parsed) {
      setInvalid(true)
      return
    }
    setInvalid(false)
    const formatted = formatNotificationHeaders(parsed)
    setText(formatted)
    if (formatted !== serialized) {
      onChange(parsed)
    }
  }

  return (
    <Field orientation="horizontal" className="min-h-11 items-start gap-3.5">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5 pt-2">
        <FieldLabel htmlFor={id} className="text-sm font-medium whitespace-nowrap text-foreground">{label}</FieldLabel>
        <FieldDescription id={hintId} className="text-xs leading-5 text-muted-foreground">{HEADERS_HINT}</FieldDescription>
      </div>
      <div className="flex min-w-0 flex-1 flex-col gap-1 sm:max-w-72">
        <Textarea
          id={id}
          value={text}
          onChange={(event) => {
            setText(event.target.value)
            if (invalid) setInvalid(false)
          }}
          onBlur={handleBlur}
          disabled={disabled}
          aria-invalid={invalid || undefined}
          aria-describedby={hintId}
          placeholder="X-Token: abc"
          className="min-h-20"
        />
        {invalid && <FieldError className="text-xs">请求头格式不正确</FieldError>}
      </div>
    </Field>
  )
}
