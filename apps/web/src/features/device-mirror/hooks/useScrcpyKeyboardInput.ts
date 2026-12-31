import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ChangeEvent,
  type CompositionEvent,
  type FocusEvent,
  type KeyboardEvent,
} from 'react'
import { isAsciiText, resolveKeyboardEvent } from '../model/keyboardInput'

interface Options {
  enabled: boolean
  sendKey: (action: number, keycode: number, repeat?: number, meta?: number) => boolean
  sendText: (text: string) => boolean
  sendClipboardPaste: (text: string) => boolean
}

interface PressedKey {
  keycode: number
  meta: number
  repeat: number
}

const MAX_REPEAT = 0xffffffff

function keyIdentity(key: string, code: string) {
  if (code) return code
  return key.length === 1 ? key.toLowerCase() : key
}

function isComposingNativeEvent(event: Event) {
  return 'isComposing' in event && Boolean((event as Event & { isComposing?: boolean }).isComposing)
}

export function useScrcpyKeyboardInput({
  enabled,
  sendKey,
  sendText,
  sendClipboardPaste,
}: Options) {
  const mainInputRef = useRef<HTMLInputElement | null>(null)
  const immersiveInputRef = useRef<HTMLInputElement | null>(null)
  const pressedKeysRef = useRef(new Map<string, PressedKey>())
  const composingRef = useRef(false)
  const suppressCompositionEndRef = useRef(false)
  const [textInputActive, setTextInputActive] = useState(false)
  const sendKeyRef = useRef(sendKey)
  const sendTextRef = useRef(sendText)
  const sendClipboardPasteRef = useRef(sendClipboardPaste)

  useEffect(() => {
    sendKeyRef.current = sendKey
    sendTextRef.current = sendText
    sendClipboardPasteRef.current = sendClipboardPaste
  }, [sendKey, sendText, sendClipboardPaste])

  const sendTextInput = useCallback((text: string) => {
    if (!text) return false
    return isAsciiText(text) ? sendTextRef.current(text) : sendClipboardPasteRef.current(text)
  }, [])

  const releasePressedKeys = useCallback(() => {
    const pressed = pressedKeysRef.current
    if (pressed.size === 0) return
    const entries = Array.from(pressed.values())
    pressed.clear()
    entries.forEach(({ keycode, meta }) => {
      sendKeyRef.current(1, keycode, 0, meta)
    })
  }, [])

  const clearTextInputs = useCallback(() => {
    composingRef.current = false
    suppressCompositionEndRef.current = true
    if (mainInputRef.current) mainInputRef.current.value = ''
    if (immersiveInputRef.current) immersiveInputRef.current.value = ''
  }, [])

  const resetKeyboardState = useCallback((options?: { blur?: boolean }) => {
    releasePressedKeys()
    clearTextInputs()
    if (options?.blur) {
      mainInputRef.current?.blur()
      immersiveInputRef.current?.blur()
    }
    setTextInputActive(false)
  }, [clearTextInputs, releasePressedKeys])

  useEffect(() => {
    if (!enabled) resetKeyboardState({ blur: true })
  }, [enabled, resetKeyboardState])

  useEffect(() => {
    const handleWindowBlur = () => resetKeyboardState({ blur: true })
    window.addEventListener('blur', handleWindowBlur)
    return () => window.removeEventListener('blur', handleWindowBlur)
  }, [resetKeyboardState])

  useEffect(() => () => {
    releasePressedKeys()
    clearTextInputs()
    mainInputRef.current?.blur()
    immersiveInputRef.current?.blur()
    setTextInputActive(false)
  }, [clearTextInputs, releasePressedKeys])

  const openTextInput = useCallback((target: 'main' | 'immersive') => {
    if (!enabled) return
    const input = target === 'main' ? mainInputRef.current : immersiveInputRef.current
    input?.focus({ preventScroll: true })
  }, [enabled])

  const closeTextInput = useCallback(() => {
    mainInputRef.current?.blur()
    immersiveInputRef.current?.blur()
  }, [])

  const handleKeyDown = useCallback((event: KeyboardEvent<HTMLElement>) => {
    if (!enabled) return
    const native = event.nativeEvent
    if (native.isComposing || composingRef.current || native.keyCode === 229) return
    const resolved = resolveKeyboardEvent({
      key: native.key,
      code: native.code,
      altKey: native.altKey,
      ctrlKey: native.ctrlKey,
      metaKey: native.metaKey,
      shiftKey: native.shiftKey,
      altGraph: native.getModifierState('AltGraph'),
    })
    if (!resolved) return
    event.preventDefault()
    if (resolved.type === 'text') {
      sendTextInput(resolved.text)
      return
    }
    const identity = keyIdentity(native.key, native.code)
    const previous = pressedKeysRef.current.get(identity)
    const repeat = previous ? Math.min(previous.repeat + 1, MAX_REPEAT) : 0
    if (!sendKeyRef.current(0, resolved.keycode, repeat, resolved.meta)) return
    pressedKeysRef.current.set(identity, { keycode: resolved.keycode, meta: resolved.meta, repeat })
  }, [enabled, sendTextInput])

  const handleKeyUp = useCallback((event: KeyboardEvent<HTMLElement>) => {
    if (!enabled) return
    const native = event.nativeEvent
    const identity = keyIdentity(native.key, native.code)
    const pressed = pressedKeysRef.current.get(identity)
    if (!pressed) return
    pressedKeysRef.current.delete(identity)
    sendKeyRef.current(1, pressed.keycode, 0, pressed.meta)
    event.preventDefault()
  }, [enabled])

  const handleBlur = useCallback((_event: FocusEvent<HTMLElement>) => {
    resetKeyboardState()
  }, [resetKeyboardState])

  const handleTextInputFocus = useCallback((event: FocusEvent<HTMLInputElement>) => {
    if (!enabled) return
    event.currentTarget.value = ''
    composingRef.current = false
    suppressCompositionEndRef.current = false
    setTextInputActive(true)
  }, [enabled])

  const handleTextInputChange = useCallback((event: ChangeEvent<HTMLInputElement>) => {
    if (!enabled || composingRef.current || isComposingNativeEvent(event.nativeEvent)) return
    const input = event.currentTarget
    const text = input.value
    if (!text) return
    input.value = ''
    sendTextInput(text)
  }, [enabled, sendTextInput])

  const handleCompositionStart = useCallback(() => {
    if (!enabled) return
    suppressCompositionEndRef.current = false
    composingRef.current = true
  }, [enabled])

  const handleCompositionEnd = useCallback((event: CompositionEvent<HTMLInputElement>) => {
    composingRef.current = false
    const suppressed = suppressCompositionEndRef.current
    suppressCompositionEndRef.current = false
    const input = event.currentTarget
    const text = input.value || event.data || ''
    input.value = ''
    if (suppressed || !enabled) return
    sendTextInput(text)
  }, [enabled, sendTextInput])

  return {
    mainInputRef,
    immersiveInputRef,
    textInputActive,
    openTextInput,
    closeTextInput,
    resetKeyboardState,
    keyboardHandlers: {
      onKeyDown: handleKeyDown,
      onKeyUp: handleKeyUp,
      onBlur: handleBlur,
    },
    textInputHandlers: {
      onFocus: handleTextInputFocus,
      onBlur: handleBlur,
      onKeyDown: handleKeyDown,
      onKeyUp: handleKeyUp,
      onCompositionStart: handleCompositionStart,
      onCompositionEnd: handleCompositionEnd,
      onChange: handleTextInputChange,
    },
  }
}
