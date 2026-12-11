/**
 * 关闭游戏步骤始终排在流程最后，其余任务保持原顺序。
 *
 * `commandId` 缺失时回退到 id 前缀，兼容旧本地草稿中只在 id 上带命令的条目。
 */
export function placeClosedownLast<T extends { id: string; commandId?: string }>(tasks: T[]): T[] {
  return [
    ...tasks.filter(task => task.commandId !== 'closedown' && !task.id.startsWith('closedown-')),
    ...tasks.filter(task => task.commandId === 'closedown' || task.id.startsWith('closedown-')),
  ]
}
