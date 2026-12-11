const escapeRegExp = (value: string): string => value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')

/**
 * 下一批默认名称：`名称`、`名称 2`、`名称 3`……
 * 计数只看已经采用该默认名称的条目，不把用户自定义名称算进去；
 * 没有任何条目使用默认名称时返回不带编号的名称。
 */
export function nextDefaultName(baseName: string, existingNames: readonly string[]): string {
  const pattern = new RegExp(`^${escapeRegExp(baseName)}(?: (\\d+))?$`)
  let maxIndex = 0
  for (const name of existingNames) {
    const match = pattern.exec(name.trim())
    if (!match) continue
    const index = match[1] ? Number(match[1]) : 1
    if (Number.isInteger(index) && index > maxIndex) maxIndex = index
  }
  return maxIndex === 0 ? baseName : `${baseName} ${maxIndex + 1}`
}
