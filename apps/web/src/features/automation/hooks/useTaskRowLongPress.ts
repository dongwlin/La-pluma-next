// 行手势：触屏长按进入多选；桌面右键由调用方的受控菜单处理。
// 长按期间允许滚动，手指移动超过容差即取消，避免滑动列表误触发。

import { useCallback, useEffect, useRef } from 'react'
import type { PointerEvent as ReactPointerEvent } from 'react'

const LONG_PRESS_MS = 500
const LONG_PRESS_MOVE_TOLERANCE_PX = 10

interface UseTaskRowLongPressOptions {
  disabled: boolean
  onLongPress: () => void
}

export interface TaskRowLongPress {
  onPointerDown: (event: ReactPointerEvent<HTMLElement>) => void
  onPointerMove: (event: ReactPointerEvent<HTMLElement>) => void
  onPointerUp: (event: ReactPointerEvent<HTMLElement>) => void
  onPointerCancel: (event: ReactPointerEvent<HTMLElement>) => void
}

export function useTaskRowLongPress({
  disabled,
  onLongPress,
}: UseTaskRowLongPressOptions): TaskRowLongPress {
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const originRef = useRef<{ pointerId: number; x: number; y: number } | null>(null)
  const disabledRef = useRef(disabled)
  const onLongPressRef = useRef(onLongPress)

  useEffect(() => {
    disabledRef.current = disabled
    onLongPressRef.current = onLongPress
  }, [disabled, onLongPress])

  const clear = useCallback(() => {
    if (timerRef.current !== null) clearTimeout(timerRef.current)
    timerRef.current = null
    originRef.current = null
  }, [])

  useEffect(() => clear, [clear])

  const onPointerDown = useCallback((event: ReactPointerEvent<HTMLElement>) => {
    if (disabledRef.current || event.pointerType === 'mouse') return
    clear()
    originRef.current = { pointerId: event.pointerId, x: event.clientX, y: event.clientY }
    timerRef.current = setTimeout(() => {
      timerRef.current = null
      if (disabledRef.current || !originRef.current) return
      onLongPressRef.current()
    }, LONG_PRESS_MS)
  }, [clear])

  const onPointerMove = useCallback((event: ReactPointerEvent<HTMLElement>) => {
    const origin = originRef.current
    if (!origin || origin.pointerId !== event.pointerId) return
    if (Math.abs(event.clientX - origin.x) <= LONG_PRESS_MOVE_TOLERANCE_PX
      && Math.abs(event.clientY - origin.y) <= LONG_PRESS_MOVE_TOLERANCE_PX) return
    clear()
  }, [clear])

  const onPointerUp = useCallback((event: ReactPointerEvent<HTMLElement>) => {
    if (originRef.current?.pointerId === event.pointerId) clear()
  }, [clear])

  const onPointerCancel = useCallback(() => clear(), [clear])

  return { onPointerDown, onPointerMove, onPointerUp, onPointerCancel }
}
