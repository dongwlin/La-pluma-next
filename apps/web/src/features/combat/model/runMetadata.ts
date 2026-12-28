export interface CopilotRunMetaEntry {
  key?: string | null
  itemIndex: number | null
  copilotId?: number | null
  clientId?: string | null
  stage?: string | null
  mode?: string | null
}

export interface CopilotRunMeta {
  kind: 'set' | 'queue'
  setId?: string | null
  queueId?: string | null
  name?: string | null
  mode?: string | null
  raid?: string | null
  failurePolicy?: 'stop' | 'continue' | null
  entries: CopilotRunMetaEntry[]
}

const STORAGE_KEY = 'la-pluma-combat-run-meta-v1'
const cache = new Map<string, CopilotRunMeta>()

type Stored = Record<string, CopilotRunMeta>

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value)
}

function readStore(): Stored {
  if (typeof window === 'undefined') return {}
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return {}
    const parsed: unknown = JSON.parse(raw)
    if (!isRecord(parsed)) return {}
    const out: Stored = {}
    for (const [key, value] of Object.entries(parsed)) {
      if (isRecord(value) && (value.kind === 'set' || value.kind === 'queue')) {
        out[key] = value as unknown as CopilotRunMeta
      }
    }
    return out
  } catch {
    return {}
  }
}

function writeStore(store: Stored): void {
  if (typeof window === 'undefined') return
  try {
    const entries = Object.entries(store).slice(-60)
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(Object.fromEntries(entries)))
  } catch {
    // 本地存储不可用时仍保留内存映射。
  }
}

export function rememberCopilotRunMeta(runId: string, meta: CopilotRunMeta): void {
  if (!runId) return
  cache.set(runId, meta)
  const store = readStore()
  store[runId] = meta
  writeStore(store)
}

export function readCopilotRunMeta(runId: string | null | undefined): CopilotRunMeta | null {
  if (!runId) return null
  const cached = cache.get(runId)
  if (cached) return cached
  const meta = readStore()[runId]
  if (meta) cache.set(runId, meta)
  return meta ?? null
}
