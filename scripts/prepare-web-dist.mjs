#!/usr/bin/env node
import { cp, mkdir, readdir, rm, stat } from 'node:fs/promises'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const source = path.join(root, 'apps', 'web', 'dist')
const target = path.join(root, 'apps', 'server', 'internal', 'httpapi', 'web', 'dist')

try {
  const info = await stat(path.join(source, 'index.html'))
  if (!info.isFile()) throw new Error('index.html is not a regular file')
} catch {
  console.error('前端产物缺失：请先运行 pnpm --filter la-pluma-next-client build')
  process.exit(1)
}

await mkdir(target, { recursive: true })
for (const entry of await readdir(target)) {
  if (entry === '.keep') continue
  await rm(path.join(target, entry), { recursive: true, force: true })
}
for (const entry of await readdir(source)) {
  await cp(path.join(source, entry), path.join(target, entry), { recursive: true })
}
console.log(`已同步前端产物到 ${path.relative(root, target)}`)
