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
import { notify, PREVIEW_INPUT_NOTICE_ID } from '@/shared/notifications'
import {
  ANDROID_KEYCODE,
  isAsciiText,
  MAX_CLIPBOARD_TEXT_BYTES,
  MAX_INJECT_TEXT_BYTES,
  resolveKeyboardEvent,
  truncateUtf8Text,
  utf8ByteLength,
} from '../model/keyboardInput'

interface Options {
  enabled: boolean
  exitOnEscape?: boolean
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

function notifyInputFailure() {
  notify('键盘文本发送失败，请稍后重试', 'warning', { id: PREVIEW_INPUT_NOTICE_ID })
}

function keyIdentity(key: string, code: string) {
  if (code) return code
  return key.length === 1 ? key.toLowerCase() : key
}

function isComposingNativeEvent(event: Event) {
  return 'isComposing' in event && Boolean((event as Event & { isComposing?: boolean }).isComposing)
}

export function useScrcpyKeyboardInput({
  enabled,
  exitOnEscape = false,
  sendKey,
  sendText,
  sendClipboardPaste,
}: Options) {
  const mainInputRef = useRef<HTMLInputElement | null>(null)
  const immersiveInputRef = useRef<HTMLInputElement | null>(null)
  const pressedKeysRef = useRef(new Map<string, PressedKey>())
  const pendingReleasesRef = useRef(new Map<string, { keycode: number; meta: number }>())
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
    if (isAsciiText(text) && utf8ByteLength(text) <= MAX_INJECT_TEXT_BYTES) {
      if (sendTextRef.current(text)) return true
      notifyInputFailure()
      return false
    }
    const truncated = utf8ByteLength(text) > MAX_CLIPBOARD_TEXT_BYTES
    const limited = truncateUtf8Text(text, MAX_CLIPBOARD_TEXT_BYTES)
    if (!sendClipboardPasteRef.current(limited)) {
      notifyInputFailure()
      return false
    }
    if (truncated) {
      notify('文本超过粘贴上限，已截断后发送', 'warning', { id: PREVIEW_INPUT_NOTICE_ID })
    }
    return true
  }, [])

  const sendKeyRelease = useCallback((keycode: number, meta: number) => {
    const id = `${keycode}:${meta}`
    if (sendKeyRef.current(1, keycode, 0, meta)) {
      pendingReleasesRef.current.delete(id)
      return true
    }
    pendingReleasesRef.current.set(id, { keycode, meta })
    return false
  }, [])

  const flushPendingReleases = useCallback(() => {
    const pending = pendingReleasesRef.current
    for (const [id, entry] of pending) {
      if (sendKeyRef.current(1, entry.keycode, 0, entry.meta)) pending.delete(id)
    }
  }, [])

  const tapKeycode = useCallback((keycode: number) => {
    if (!sendKeyRef.current(0, keycode, 0, 0)) {
      notifyInputFailure()
      return false
    }
    sendKeyRelease(keycode, 0)
    return true
  }, [sendKeyRelease])

  const releasePressedKeys = useCallback(() => {
    const pressed = pressedKeysRef.current
    if (pressed.size > 0) {
      const entries = Array.from(pressed.values())
      pressed.clear()
      entries.forEach(({ keycode, meta }) => {
        sendKeyRelease(keycode, meta)
      })
    }
    flushPendingReleases()
  }, [flushPendingReleases, sendKeyRelease])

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
    if (!enabled) return undefined
    const timer = window.setInterval(flushPendingReleases, 300)
    return () => window.clearInterval(timer)
  }, [enabled, flushPendingReleases])

  useEffect(() => {
    const handleWindowBlur = () => resetKeyboardState({ blur: true })
    window.addEventListener('blur', handleWindowBlur)
    return () => window.removeEventListener('blur', handleWindowBlur)
  }, [resetKeyboardState])

  useEffect(() => {
    const handlePageHide = () => {
      releasePressedKeys()
      clearTextInputs()
    }
    window.addEventListener('pagehide', handlePageHide)
    return () => window.removeEventListener('pagehide', handlePageHide)
  }, [clearTextInputs, releasePressedKeys])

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
    if (native.isComposing || composingRef.current) return
    if (exitOnEscape && native.key === 'Escape') return
    if (event.currentTarget.tagName === 'INPUT' && (native.ctrlKey || native.metaKey) && !native.altKey && native.key.toLowerCase() === 'v') {
      return
    }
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
    if (native.keyCode === 229 && resolved.type === 'text') return
    event.preventDefault()
    if (resolved.type === 'text') {
      sendTextInput(resolved.text)
      return
    }
    const identity = keyIdentity(native.key, native.code)
    const previous = pressedKeysRef.current.get(identity)
    const repeat = previous ? Math.min(previous.repeat + 1, MAX_REPEAT) : 0
    if (!sendKeyRef.current(0, resolved.keycode, repeat, resolved.meta)) return
    pendingReleasesRef.current.delete(`${resolved.keycode}:${resolved.meta}`)
    pressedKeysRef.current.set(identity, { keycode: resolved.keycode, meta: resolved.meta, repeat })
  }, [enabled, exitOnEscape, sendTextInput])

  const handleKeyUp = useCallback((event: KeyboardEvent<HTMLElement>) => {
    if (!enabled) return
    const native = event.nativeEvent
    const identity = keyIdentity(native.key, native.code)
    const pressed = pressedKeysRef.current.get(identity)
    if (!pressed) return
    pressedKeysRef.current.delete(identity)
    sendKeyRelease(pressed.keycode, pressed.meta)
    event.preventDefault()
  }, [enabled, sendKeyRelease])

  const handleBlur = useCallback((_event: FocusEvent<HTMLElement>) => {
    resetKeyboardState()
  }, [resetKeyboardState])

  const handleTextInputFocus = useCallback((event: FocusEvent<HTMLInputElement>) => {
    if (!enabled) return
    event.currentTarget.value = ''
    composingRef.current = false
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
    const input = event.currentTarget
    const active = composingRef.current && !suppressCompositionEndRef.current
    composingRef.current = false
    suppressCompositionEndRef.current = false
    const text = input.value || event.data || ''
    input.value = ''
    if (!active || !enabled || document.activeElement !== input) return
    sendTextInput(text)
  }, [enabled, sendTextInput])

  const handleNativeBeforeInput = useCallback((event: InputEvent) => {
    if (!enabled || composingRef.current) return
    const inputType = event.inputType
    let keycode: number | null = null
    if (inputType === 'deleteContentBackward' || inputType === 'deleteSoftLineBackward' || inputType === 'deleteWordBackward') {
      keycode = ANDROID_KEYCODE.DEL
    } else if (inputType === 'deleteContentForward' || inputType === 'deleteHardLineForward' || inputType === 'deleteWordForward') {
      keycode = ANDROID_KEYCODE.FORWARD_DEL
    } else if (inputType === 'insertLineBreak' || inputType === 'insertParagraph') {
      keycode = ANDROID_KEYCODE.ENTER
    }
    if (keycode === null) return
    event.preventDefault()
    tapKeycode(keycode)
  }, [enabled, tapKeycode])

  return {
    mainInputRef,
    immersiveInputRef,
    textInputActive,
    openTextInput,
    closeTextInput,
    handleNativeBeforeInput,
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
