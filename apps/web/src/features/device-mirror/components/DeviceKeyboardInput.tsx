import { useEffect, type RefObject } from 'react'
import type { useScrcpyKeyboardInput } from '../hooks/useScrcpyKeyboardInput'

type TextInputHandlers = ReturnType<typeof useScrcpyKeyboardInput>['textInputHandlers']

interface DeviceKeyboardInputProps {
  inputRef: RefObject<HTMLInputElement | null>
  enabled: boolean
  handlers: TextInputHandlers
  onBeforeInput: (event: InputEvent) => void
}

export function DeviceKeyboardInput({ inputRef, enabled, handlers, onBeforeInput }: DeviceKeyboardInputProps) {
  useEffect(() => {
    const input = inputRef.current
    if (!input) return undefined
    const listener = (event: Event) => onBeforeInput(event as InputEvent)
    input.addEventListener('beforeinput', listener)
    return () => input.removeEventListener('beforeinput', listener)
  }, [inputRef, onBeforeInput])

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
