import type { RefObject } from 'react'
import { Check, LoaderCircle } from 'lucide-react'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import { Field, FieldError, FieldLabel } from '@/shared/ui/field'
import { Input } from '@/shared/ui/input'
import { UnavailableAction } from '@/shared/components'
import { ROGUELIKE_THEME_PRESETS } from '../model/roguelikeTasks'
import type { RoguelikeTask } from '../types'

interface RoguelikeStartAction {
  isRunning: boolean
  isSubmitting: boolean
  automationAvailable: boolean
  unavailableMessage: string
  buttonRef: RefObject<HTMLButtonElement | null>
  onExecute: () => void
}

interface RoguelikeThemePanelProps {
  task: RoguelikeTask
  theme: string
  disabled?: boolean
  error?: string
  onThemeChange: (value: string) => void
  startAction: RoguelikeStartAction
}

export default function RoguelikeThemePanel({
  task,
  theme,
  disabled,
  error,
  onThemeChange,
  startAction,
}: RoguelikeThemePanelProps) {
  const presets = ROGUELIKE_THEME_PRESETS[task.id]
  const inputId = `roguelike-${task.id}-theme`
  const errorId = `${inputId}-error`
  const handleThemeChange = (value: string) => {
    if (disabled) return
    onThemeChange(value)
  }
  const handleExecuteClick = () => {
    if (disabled || !startAction.automationAvailable) return
    startAction.onExecute()
  }
  const executeButton = (
    <Button
      ref={startAction.buttonRef}
      onClick={handleExecuteClick}
      disabled={disabled || !startAction.automationAvailable}
      aria-busy={startAction.isSubmitting || undefined}
      className="roguelike-run-button min-h-11"
    >
      {startAction.isSubmitting
        ? <><LoaderCircle className="animate-spin" data-icon="inline-start" aria-hidden="true" />正在启动</>
        : '开始'}
    </Button>
  )

  return (
    <Card className="roguelike-panel gap-0 p-0!">
      <div className="roguelike-panel-heading">
        <h2>主题</h2>
        <Badge variant="ghost" className="surface-soft text-tertiary pointer-events-none">
          {presets.length} 个可用
        </Badge>
      </div>
      <div className="roguelike-panel-body">
        <div className="roguelike-theme-grid" role="group" aria-label="主题预设">
          {presets.map(preset => {
            const selected = theme === preset.value
            return (
              <button
                key={preset.value}
                type="button"
                onClick={() => handleThemeChange(preset.value)}
                disabled={disabled}
                aria-pressed={selected}
                className="roguelike-theme-option min-h-11 disabled:cursor-not-allowed disabled:opacity-50"
              >
                <span className="roguelike-theme-copy">
                  <strong>{preset.label}</strong>
                  <small>{preset.value}</small>
                </span>
                {selected && <Check size={15} strokeWidth={2.4} aria-hidden="true" />}
              </button>
            )
          })}
        </div>
        <Field
          className="roguelike-custom-theme"
          data-invalid={error ? true : undefined}
          data-disabled={disabled ? true : undefined}
        >
          <FieldLabel htmlFor={inputId} className="text-muted-foreground">
            自定义主题代号
          </FieldLabel>
          <Input
            id={inputId}
            name={`maa-${task.id}-theme`}
            type="text"
            autoComplete="off"
            placeholder={task.placeholder}
            value={theme}
            disabled={disabled}
            aria-invalid={error ? true : undefined}
            aria-errormessage={error ? errorId : undefined}
            onChange={event => handleThemeChange(event.target.value)}
          />
          {error && <FieldError id={errorId} className="text-xs text-destructive-text">{error}</FieldError>}
        </Field>
      </div>
      {!startAction.isRunning && (
        <div className="roguelike-panel-footer">
          {startAction.automationAvailable ? (
            executeButton
          ) : (
            <UnavailableAction
              action="开始"
              reason={startAction.unavailableMessage}
              className="flex w-full min-w-0"
            >
              {executeButton}
            </UnavailableAction>
          )}
        </div>
      )}
    </Card>
  )
}
