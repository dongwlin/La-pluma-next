// 浏览器在列表重新排序后可能释放 pointer capture：排序不依赖它，移动/抬起/
// 取消事件挂在 document 上，lostpointercapture 不等于取消；只有 Escape、显式
// pointercancel 或组件被 Activity 隐藏/卸载才恢复原顺序。

import { useCallback, useEffect, useRef, useState } from 'react'
import type {
  KeyboardEvent as ReactKeyboardEvent,
  PointerEvent as ReactPointerEvent,
} from 'react'
import {
  getPointerSortTargetIndex,
  hasPointerSortActivated,
  moveListItem,
} from '../model/listSort'

interface PointerSortSession<T> {
  pointerId: number
  startX: number
  startY: number
  itemId: string
  currentItems: T[]
  activated: boolean
  changed: boolean
}

interface UseListSortingOptions<T extends { id: string }> {
  items: T[]
  disabled: boolean
  onCommit: (items: T[]) => void
  describeItem: (item: T) => string
}

export interface ListSorting<T> {
  displayedItems: T[]
  draggedIndex: number | null
  announcement: string
  registerItem: (itemId: string, node: HTMLElement | null) => void
  handlePointerDown: (event: ReactPointerEvent<HTMLButtonElement>, itemId: string) => void
  handleKeyDown: (event: ReactKeyboardEvent<HTMLButtonElement>, itemId: string) => void
}

export function useListSorting<T extends { id: string }>({
  items,
  disabled,
  onCommit,
  describeItem,
}: UseListSortingOptions<T>): ListSorting<T> {
  const [dragItems, setDragItems] = useState<T[] | null>(null)
  const [draggedIndex, setDraggedIndex] = useState<number | null>(null)
  const [announcement, setAnnouncement] = useState('')
  const pointerSortRef = useRef<PointerSortSession<T> | null>(null)
  const itemRefs = useRef(new Map<string, HTMLElement>())
  // 事件监听只安装一次；每次渲染后把最新输入写进 ref，避免重新订阅。
  const itemsRef = useRef(items)
  const disabledRef = useRef(disabled)
  const commitRef = useRef(onCommit)
  const describeItemRef = useRef(describeItem)
  useEffect(() => {
    itemsRef.current = items
    disabledRef.current = disabled
    commitRef.current = onCommit
    describeItemRef.current = describeItem
  }, [describeItem, disabled, items, onCommit])

  const registerItem = useCallback((itemId: string, node: HTMLElement | null) => {
    if (node) itemRefs.current.set(itemId, node)
    else itemRefs.current.delete(itemId)
  }, [])

  const cancelSorting = useCallback(() => {
    const session = pointerSortRef.current
    if (!session) return
    pointerSortRef.current = null
    setDraggedIndex(null)
    setDragItems(null)
    if (session.changed) setAnnouncement('已取消排序')
  }, [])

  const handlePointerDown = useCallback((
    event: ReactPointerEvent<HTMLButtonElement>,
    itemId: string,
  ) => {
    if (disabledRef.current || event.button !== 0 || pointerSortRef.current) return
    pointerSortRef.current = {
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      itemId,
      currentItems: [...itemsRef.current],
      activated: false,
      changed: false,
    }
    try {
      event.currentTarget.setPointerCapture(event.pointerId)
    } catch {
      // Capture can fail if the pointer already ended.
    }
  }, [])

  const handleKeyDown = useCallback((
    event: ReactKeyboardEvent<HTMLButtonElement>,
    itemId: string,
  ) => {
    if (disabledRef.current || (event.key !== 'ArrowUp' && event.key !== 'ArrowDown')) return
    event.preventDefault()
    const currentItems = itemsRef.current
    const currentIndex = currentItems.findIndex(item => item.id === itemId)
    if (currentIndex < 0) return
    const targetIndex = event.key === 'ArrowUp' ? currentIndex - 1 : currentIndex + 1
    const nextItems = moveListItem(currentItems, currentIndex, targetIndex)
    if (nextItems === currentItems) return
    commitRef.current(nextItems)
    const moved = nextItems[targetIndex]
    setAnnouncement(`${moved ? describeItemRef.current(moved) : '项目'}已移动到第 ${targetIndex + 1} 位`)
  }, [])

  useEffect(() => {
    const handlePointerMove = (event: PointerEvent) => {
      const session = pointerSortRef.current
      if (!session || session.pointerId !== event.pointerId) return
      // 状态变化后不能继续排序：取消尚未结束的预览。
      if (disabledRef.current) {
        cancelSorting()
        return
      }

      if (!session.activated) {
        if (!hasPointerSortActivated(session.startX, session.startY, event.clientX, event.clientY)) return
        session.activated = true
      }

      const currentItems = session.currentItems
      const currentIndex = currentItems.findIndex(item => item.id === session.itemId)
      if (currentIndex < 0) return
      setDraggedIndex(currentIndex)

      const targetIndex = getPointerSortTargetIndex(currentItems, session.itemId, event.clientY, itemId => {
        const rect = itemRefs.current.get(itemId)?.getBoundingClientRect()
        return rect ? rect.top + rect.height / 2 : null
      })
      if (targetIndex === currentIndex) return

      const nextItems = moveListItem(currentItems, currentIndex, targetIndex)
      session.currentItems = nextItems
      session.changed = true
      setDragItems(nextItems)
      setDraggedIndex(targetIndex)
    }

    const handlePointerUp = (event: PointerEvent) => {
      const session = pointerSortRef.current
      if (!session || session.pointerId !== event.pointerId) return
      if (disabledRef.current) {
        cancelSorting()
        return
      }
      pointerSortRef.current = null
      setDraggedIndex(null)
      setDragItems(null)
      if (!session.activated || !session.changed) return

      const committedItems = session.currentItems
      const committedIndex = committedItems.findIndex(item => item.id === session.itemId)
      commitRef.current(committedItems)
      const moved = committedItems[committedIndex]
      setAnnouncement(`${moved ? describeItemRef.current(moved) : '项目'}已移动到第 ${committedIndex + 1} 位`)
    }

    const handlePointerCancel = (event: PointerEvent) => {
      const session = pointerSortRef.current
      if (!session || session.pointerId !== event.pointerId) return
      cancelSorting()
    }

    const handleEscape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || !pointerSortRef.current) return
      event.preventDefault()
      cancelSorting()
    }

    document.addEventListener('pointermove', handlePointerMove)
    document.addEventListener('pointerup', handlePointerUp)
    document.addEventListener('pointercancel', handlePointerCancel)
    document.addEventListener('keydown', handleEscape)

    return () => {
      document.removeEventListener('pointermove', handlePointerMove)
      document.removeEventListener('pointerup', handlePointerUp)
      document.removeEventListener('pointercancel', handlePointerCancel)
      document.removeEventListener('keydown', handleEscape)
      // Activity 隐藏或真正卸载时丢弃进行中的排序，避免恢复后残留预览。
      if (pointerSortRef.current) {
        pointerSortRef.current = null
        setDraggedIndex(null)
        setDragItems(null)
      }
    }
  }, [cancelSorting])

  return {
    displayedItems: dragItems ?? items,
    draggedIndex,
    announcement,
    registerItem,
    handlePointerDown,
    handleKeyDown,
  }
}
