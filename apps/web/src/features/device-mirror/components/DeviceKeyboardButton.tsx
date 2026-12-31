import { useRef } from 'react'
import { Keyboard } from 'lucide-react'
import { Button } from '@/shared/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/shared/ui/tooltip'

interface DeviceKeyboardButtonProps {
  enabled: boolean
  active: boolean
  disabledReason: string
  immersive?: boolean
  onOpen: () => void
  onClose: () => void
}

export function DeviceKeyboardButton({
  enabled,
  active,
  disabledReason,
  immersive = false,
  onOpen,
  onClose,
}: DeviceKeyboardButtonProps) {
  const activeBeforePointerRef = useRef(false)
  const tooltip = !enabled ? disabledReason || '键盘输入' : active ? '收起键盘' : '键盘输入'
  return (
    <Tooltip>
      <TooltipTrigger render={<span className="inline-flex" />}>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          disabled={!enabled}
          aria-label="键盘输入"
          aria-pressed={active}
          onPointerDown={() => {
            activeBeforePointerRef.current = active
          }}
          onClick={(event) => {
            const shouldClose = event.detail === 0 ? active : activeBeforePointerRef.current
            activeBeforePointerRef.current = false
            if (shouldClose) onClose()
            else onOpen()
          }}
          className={immersive
            ? 'size-11 rounded-full border border-white/30 bg-black/50 text-white hover:bg-black/70 aria-pressed:bg-white/20'
            : 'size-11 rounded-full text-muted-foreground hover:text-primary aria-pressed:bg-muted aria-pressed:text-primary'}
        >
          <Keyboard aria-hidden="true" strokeWidth={1.8} />
        </Button>
      </TooltipTrigger>
      <TooltipContent>{tooltip}</TooltipContent>
    </Tooltip>
  )
}
