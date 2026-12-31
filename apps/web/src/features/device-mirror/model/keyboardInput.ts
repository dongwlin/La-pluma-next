export interface KeyboardEventLike {
  key: string
  code: string
  altKey: boolean
  ctrlKey: boolean
  metaKey: boolean
  shiftKey: boolean
  altGraph?: boolean
}

export type KeyboardAction =
  | { type: 'keycode'; keycode: number; meta: number }
  | { type: 'text'; text: string }

const SPECIAL_KEYCODES: Record<string, number> = {
  Enter: 66,
  Backspace: 67,
  Delete: 112,
  Tab: 61,
  Escape: 111,
  ArrowUp: 19,
  ArrowDown: 20,
  ArrowLeft: 21,
  ArrowRight: 22,
  Home: 122,
  End: 123,
  PageUp: 92,
  PageDown: 93,
  Insert: 124,
  CapsLock: 115,
  NumLock: 143,
  ScrollLock: 116,
  F1: 131,
  F2: 132,
  F3: 133,
  F4: 134,
  F5: 135,
  F6: 136,
  F7: 137,
  F8: 138,
  F9: 139,
  F10: 140,
  F11: 141,
  F12: 142,
  ContextMenu: 82,
  PrintScreen: 120,
  Pause: 121,
  Help: 259,
  AudioVolumeUp: 24,
  AudioVolumeDown: 25,
  AudioVolumeMute: 164,
  MediaPlayPause: 85,
  MediaStop: 86,
  MediaTrackNext: 87,
  MediaTrackPrevious: 88,
}

const CODE_KEYCODES: Record<string, number> = {
  Backquote: 68,
  Minus: 69,
  Equal: 70,
  BracketLeft: 71,
  BracketRight: 72,
  Backslash: 73,
  Semicolon: 74,
  Quote: 75,
  Comma: 55,
  Period: 56,
  Slash: 76,
  Space: 62,
  NumpadSubtract: 156,
  NumpadAdd: 157,
  NumpadMultiply: 155,
  NumpadDivide: 154,
  NumpadDecimal: 158,
  NumpadEnter: 160,
}

const CHAR_KEYCODES: Record<string, number> = {
  ' ': 62,
  '-': 69,
  '=': 70,
  '[': 71,
  ']': 72,
  '\\': 73,
  ';': 74,
  "'": 75,
  '`': 68,
  ',': 55,
  '.': 56,
  '/': 76,
  '!': 8,
  '@': 9,
  '#': 10,
  '$': 11,
  '%': 12,
  '^': 13,
  '&': 14,
  '*': 15,
  '(': 16,
  ')': 7,
  '_': 69,
  '+': 70,
  '{': 71,
  '}': 72,
  '|': 73,
  ':': 74,
  '"': 75,
  '~': 68,
  '<': 55,
  '>': 56,
  '?': 76,
}

const LETTER_KEYCODE_BASE = 29
const DIGIT_KEYCODE_BASE = 7
const NUMPAD_KEYCODE_BASE = 144

function isPrintableAscii(value: string) {
  if (value.length !== 1) return false
  const code = value.charCodeAt(0)
  return code >= 0x20 && code <= 0x7e
}

function isSingleCharacter(value: string) {
  return Array.from(value).length === 1
}

function keycodeFromCode(code: string) {
  if (code.startsWith('Key') && code.length === 4) {
    const charCode = code.charCodeAt(3)
    if (charCode >= 65 && charCode <= 90) return LETTER_KEYCODE_BASE + charCode - 65
  }
  if (code.startsWith('Digit') && code.length === 6) {
    const charCode = code.charCodeAt(5)
    if (charCode >= 48 && charCode <= 57) return DIGIT_KEYCODE_BASE + charCode - 48
  }
  if (code.startsWith('Numpad') && code.length === 7) {
    const charCode = code.charCodeAt(6)
    if (charCode >= 48 && charCode <= 57) return NUMPAD_KEYCODE_BASE + charCode - 48
  }
  return CODE_KEYCODES[code] ?? null
}

function shortcutKeycode(key: string, code: string) {
  if (key.length === 1) {
    const lower = key.toLowerCase()
    if (lower >= 'a' && lower <= 'z') return LETTER_KEYCODE_BASE + lower.charCodeAt(0) - 97
    if (key >= '0' && key <= '9') return DIGIT_KEYCODE_BASE + key.charCodeAt(0) - 48
    const charKeycode = CHAR_KEYCODES[key]
    if (charKeycode !== undefined) return charKeycode
  }
  return keycodeFromCode(code)
}

export function androidMetaState(event: Pick<KeyboardEventLike, 'altKey' | 'ctrlKey' | 'metaKey' | 'shiftKey'>) {
  return (event.shiftKey ? 0x1 : 0)
    | (event.altKey ? 0x2 : 0)
    | (event.ctrlKey ? 0x1000 : 0)
    | (event.metaKey ? 0x10000 : 0)
}

export function resolveKeyboardEvent(event: KeyboardEventLike): KeyboardAction | null {
  const specialKeycode = SPECIAL_KEYCODES[event.key]
  if (specialKeycode !== undefined) {
    return { type: 'keycode', keycode: specialKeycode, meta: androidMetaState(event) }
  }
  if (isPrintableAscii(event.key)) {
    const hasShortcutModifier = event.ctrlKey || event.altKey || event.metaKey
    if (hasShortcutModifier && !event.altGraph) {
      const keycode = shortcutKeycode(event.key, event.code)
      if (keycode !== null) {
        return { type: 'keycode', keycode, meta: androidMetaState(event) }
      }
    }
    return { type: 'text', text: event.key }
  }
  if (isSingleCharacter(event.key) && !event.ctrlKey && !event.altKey && !event.metaKey) {
    return { type: 'text', text: event.key }
  }
  return null
}

export function isAsciiText(text: string) {
  for (let index = 0; index < text.length; index += 1) {
    if (text.charCodeAt(index) > 0x7f) return false
  }
  return true
}
