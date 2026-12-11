import { useEffect, useState } from 'react'
import { Input } from '@/shared/ui/input'

interface AutomationScheduleTimeFieldProps {
  index: number
  time: string
  disabled: boolean
  onCommit: (time: string) => boolean
  ariaLabel?: string
}

const scheduleTimeDigits = (value: string) => value.replace(/\D/g, '').slice(0, 4)

const maskScheduleTime = (digits: string) => (
  digits.length <= 2 ? digits : `${digits.slice(0, 2)}:${digits.slice(2)}`
)

const normalizeScheduleTimeDraft = (draft: string) => {
  const digits = scheduleTimeDigits(draft)
  if (digits.length === 0) return null
  if (digits.length <= 2) return `${digits.padStart(2, '0')}:00`
  const padded = digits.padStart(4, '0')
  return `${padded.slice(0, 2)}:${padded.slice(2)}`
}

export default function AutomationScheduleTimeField({
  index,
  time,
  disabled,
  onCommit,
  ariaLabel,
}: AutomationScheduleTimeFieldProps) {
  const [draft, setDraft] = useState(time)

  useEffect(() => {
    setDraft(time)
  }, [time])

  const commit = (candidate: string) => {
    if (candidate === time) {
      setDraft(time)
      return
    }

    if (!onCommit(candidate)) setDraft(time)
  }

  const handleChange = (value: string) => {
    const digits = scheduleTimeDigits(value)
    setDraft(maskScheduleTime(digits))
    if (digits.length === 4) commit(`${digits.slice(0, 2)}:${digits.slice(2)}`)
  }

  const handleBlur = () => {
    const candidate = normalizeScheduleTimeDraft(draft)
    if (!candidate) {
      setDraft(time)
      return
    }

    commit(candidate)
  }

  return (
    <Input
      type="text"
      inputMode="numeric"
      autoComplete="off"
      maxLength={5}
      placeholder="HH:MM"
      id={`automation-schedule-time-${index}`}
      value={draft}
      disabled={disabled}
      aria-label={ariaLabel ?? `第 ${index + 1} 个执行时间`}
      className="automation-time-input"
      onChange={(event) => handleChange(event.target.value)}
      onBlur={handleBlur}
      onKeyDown={(event) => {
        if (event.key === 'Enter') event.currentTarget.blur()
      }}
    />
  )
}
