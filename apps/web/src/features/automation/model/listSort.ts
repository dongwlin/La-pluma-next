export const POINTER_SORT_ACTIVATION_PX = 10

export const hasPointerSortActivated = (
  startX: number,
  startY: number,
  clientX: number,
  clientY: number,
) => Math.hypot(clientX - startX, clientY - startY) >= POINTER_SORT_ACTIVATION_PX

/**
 * 把当前指针位置换算成“移除被拖拽项后的插入槽位”。
 *
 * 只比较其余项的中线：指针在某个中线之上就插入到该项之前，否则落到末尾。
 * 无法读取中线的项会被跳过，不影响其余项的相对顺序。被拖拽项不在列表时返回 -1。
 */
export function getPointerSortTargetIndex<T extends { id: string }>(
  items: readonly T[],
  itemId: string,
  clientY: number,
  getItemMidpoint: (itemId: string) => number | null,
): number {
  const currentIndex = items.findIndex(item => item.id === itemId)
  if (currentIndex < 0) return -1

  const remainingItems = items.filter(item => item.id !== itemId)
  let insertionIndex = remainingItems.length
  for (let index = 0; index < remainingItems.length; index += 1) {
    const item = remainingItems[index]
    if (!item) continue
    const midpoint = getItemMidpoint(item.id)
    if (midpoint !== null && clientY < midpoint) {
      insertionIndex = index
      break
    }
  }
  return insertionIndex
}

/**
 * 返回重排后的新数组；同位置、越界或缺失源项时原样返回输入引用。
 *
 * 索引语义与 `Array#splice` 一致：先把源项移出，再插入到目标槽位。因此向下移动时
 * 目标索引是“移除后”的位置，与 `getPointerSortTargetIndex` 的输出可直接配合。
 */
export const moveListItem = <T extends { id: string },>(
  items: T[],
  fromIndex: number,
  toIndex: number,
): T[] => {
  if (fromIndex === toIndex || fromIndex < 0 || toIndex < 0 || fromIndex >= items.length || toIndex >= items.length) return items
  const nextItems = [...items]
  const [movedItem] = nextItems.splice(fromIndex, 1)
  if (!movedItem) return items
  nextItems.splice(toIndex, 0, movedItem)
  return nextItems
}
