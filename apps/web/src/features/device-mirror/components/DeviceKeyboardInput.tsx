import type { RefObject } from 'react'
import type { useScrcpyKeyboardInput } from '../hooks/useScrcpyKeyboardInput'

type TextInputHandlers = ReturnType<typeof useScrcpyKeyboardInput>['textInputHandlers']

interface DeviceKeyboardInputProps {
  inputRef: RefObject<HTMLInputElement | null>
  enabled: boolean
  handlers: TextInputHandlers
}

export function DeviceKeyboardInput({ inputRef, enabled, handlers }: DeviceKeyboardInputProps) {
  return (
    <input
      ref={inputRef}
      type="text"
      inputMode="text"
      autoComplete="off"
      autoCorrect="off"
      autoCapitalize="off"
      spellCheck={false}
      tabIndex={-1}
      disabled={!enabled}
      aria-label="设备键盘输入"
      className="sr-only text-base"
      {...handlers}
    />
  )
}
