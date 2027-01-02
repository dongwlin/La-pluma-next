import { useState, type RefObject } from 'react'
import { useVirtualizer } from '@tanstack/react-virtual'
import { Badge } from '@/shared/ui/badge'
import {
  formatLogTime,
  LOG_LEVEL_LABEL,
  type CollapsedLogItem,
} from '../model/logModel'
import type { LogLevel } from '../types'
import LogRecordDetails from './LogRecordDetails'

const VIRTUAL_THRESHOLD = 100

const DEBUG_LEVEL_BADGE: Record<LogLevel, string> = {
  error: 'log-level-badge is-error',
  warn: 'log-level-badge is-warn',
  info: 'log-level-badge is-info',
  debug: 'log-level-badge is-debug',
}

function buildScopeTag(item: CollapsedLogItem): string {
  const { taskChain, what, subTask } = item.record
  const parts = [taskChain, what, subTask].filter(Boolean)
  return parts.join(' / ')
}

function DebugLogRow({
  item,
  expanded,
  onToggle,
}: {
  readonly item: CollapsedLogItem
  readonly expanded: boolean
  readonly onToggle: (key: string) => void
}) {
  const { record, count, members } = item
  const timeText = formatLogTime(record.ts)
  const scopeTag = buildScopeTag(item)

  return (
    <div
      className={`log-debug-row is-level-${record.level}${expanded ? ' is-expanded' : ''}`}
      data-log-debug-row
    >
      <button
        type="button"
        className="log-debug-row-trigger"
        onClick={() => onToggle(item.key)}
        aria-expanded={expanded}
      >
        <time className="log-debug-time">{timeText || '--:--:--'}</time>
        <Badge variant="secondary" className={DEBUG_LEVEL_BADGE[record.level]}>
          {LOG_LEVEL_LABEL[record.level]}
        </Badge>
        {scopeTag && (
          <span className="log-debug-scope" title={scopeTag}>
            {`[${scopeTag}]`}
          </span>
        )}
        <span className="log-debug-summary">
          {record.summary}
          {count > 1 && <span className="log-debug-repeat">{` ×${count}`}</span>}
        </span>
      </button>
      {expanded && (
        <div className="log-debug-detail">
          {members.map((member, idx) => (
            <LogRecordDetails
              key={`${member.seq}:${idx}`}
              record={member}
              index={idx}
              total={count}
            />
          ))}
        </div>
      )}
    </div>
  )
}

function VirtualDebugRows({
  items,
  scrollRef,
  expandedKeys,
  onToggle,
}: {
  readonly items: readonly CollapsedLogItem[]
  readonly scrollRef: RefObject<HTMLDivElement | null>
  readonly expandedKeys: ReadonlySet<string>
  readonly onToggle: (key: string) => void
}) {
  const virtualizer = useVirtualizer({
    count: items.length,
    getScrollElement: () => scrollRef.current,
    estimateSize: () => 30,
    overscan: 16,
    getItemKey: index => items[index]?.key ?? index,
  })

  return (
    <div
      data-log-virtualized="true"
      style={{ height: `${virtualizer.getTotalSize()}px`, position: 'relative' }}
    >
      {virtualizer.getVirtualItems().map(virtualItem => {
        const item = items[virtualItem.index]!
        return (
          <div
            key={virtualItem.key}
            data-index={virtualItem.index}
            ref={virtualizer.measureElement}
            style={{
              position: 'absolute',
              top: 0,
              left: 0,
              width: '100%',
              transform: `translateY(${virtualItem.start}px)`,
            }}
          >
            <DebugLogRow
              item={item}
              expanded={expandedKeys.has(item.key)}
              onToggle={onToggle}
            />
          </div>
        )
      })}
    </div>
  )
}

interface DebugLogStreamProps {
  readonly items: readonly CollapsedLogItem[]
  readonly scrollRef: RefObject<HTMLDivElement | null>
}

export default function DebugLogStream({ items, scrollRef }: DebugLogStreamProps) {
  const [expandedKeys, setExpandedKeys] = useState<ReadonlySet<string>>(() => new Set())

  const toggleKey = (key: string) => {
    setExpandedKeys(prev => {
      const next = new Set(prev)
      if (next.has(key)) next.delete(key)
      else next.add(key)
      return next
    })
  }

  return (
    <div className="log-debug-stream" data-log-mode="debug">
      {items.length > VIRTUAL_THRESHOLD ? (
        <VirtualDebugRows
          items={items}
          scrollRef={scrollRef}
          expandedKeys={expandedKeys}
          onToggle={toggleKey}
        />
      ) : items.map(item => (
        <DebugLogRow
          key={item.key}
          item={item}
          expanded={expandedKeys.has(item.key)}
          onToggle={toggleKey}
        />
      ))}
    </div>
  )
}
