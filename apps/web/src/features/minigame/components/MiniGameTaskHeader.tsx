import type { RefObject } from 'react'
import { LoaderCircle } from 'lucide-react'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import { UnavailableAction } from '@/shared/components'
import type { MiniGameEntry } from '../types'

interface MiniGameTaskHeaderProps {
  entry: MiniGameEntry
  categoryLabel: string
  isRunning: boolean
  isStopping: boolean
  isSubmitting: boolean
  automationAvailable: boolean
  unavailableMessage: string
  buttonRef: RefObject<HTMLButtonElement | null>
  onExecute: () => void
  onStop: () => void
}

export default function MiniGameTaskHeader({
  entry,
  categoryLabel,
  isRunning,
  isStopping,
  isSubmitting,
  automationAvailable,
  unavailableMessage,
  buttonRef,
  onExecute,
  onStop,
}: MiniGameTaskHeaderProps) {
  const executeButton = (
    <Button
      ref={buttonRef}
      type="button"
      onClick={onExecute}
      disabled={!automationAvailable || isSubmitting}
      aria-busy={isSubmitting || undefined}
      className="minigame-primary-action min-h-11"
    >
      {isSubmitting
        ? <><LoaderCircle className="animate-spin" data-icon="inline-start" aria-hidden="true" />正在启动</>
        : '开始执行'}
    </Button>
  )

  return (
    <Card className="minigame-task-header gap-0 p-0!">
      <div className="minigame-task-header-body">
        <div className="minigame-task-header-copy">
          <h2>{entry.display}</h2>
          <Badge variant="secondary" className="minigame-category-badge">{categoryLabel}</Badge>
        </div>
        <div className="minigame-task-header-action">
          {isRunning ? (
            <Button
              ref={buttonRef}
              type="button"
              variant="destructive"
              className="minigame-primary-action min-h-11"
              disabled={isStopping}
              aria-busy={isStopping || undefined}
              onClick={onStop}
            >
              {isStopping
                ? <><LoaderCircle className="animate-spin" data-icon="inline-start" aria-hidden="true" />正在停止</>
                : '停止'}
            </Button>
          ) : automationAvailable ? executeButton : (
            <UnavailableAction
              action="开始执行"
              reason={unavailableMessage}
              className="flex w-full min-w-0"
            >
              {executeButton}
            </UnavailableAction>
          )}
        </div>
      </div>
    </Card>
  )
}
