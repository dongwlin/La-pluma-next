import { useState } from 'react'
import { ChevronRight, Clock, Sparkles } from 'lucide-react'
import { Badge } from '@/shared/ui/badge'
import { Disclosure } from '@/shared/components'
import {
  extractDropItems,
  extractStringArray,
  formatElapsedMs,
  formatLogTime,
  resolveRecordTone,
  type CollapsedLogItem,
  type LogCardGroup,
  type TaskSectionStatus,
  type TaskTimelineSection,
} from '../model/logModel'
import type { LogRecord } from '../types'
import LogRecordDetails from './LogRecordDetails'

const SECTION_STATUS_LABELS: Record<TaskSectionStatus, string> = {
  running: '进行中',
  completed: '已完成',
  error: '失败',
  stopped: '已停止',
}

function DropContent({ record }: { readonly record: LogRecord }) {
  const drops = extractDropItems(record.data)
  const stage = typeof record.data?.stage === 'string' ? record.data.stage : ''
  const curTimes = typeof record.data?.curTimes === 'number' ? record.data.curTimes : null

  if (drops.length === 0) {
    return <span className="log-card-summary">{record.summary}</span>
  }

  return (
    <div className="log-rich-block">
      <div className="log-rich-subtitle">
        {stage ? `关卡 ${stage}` : '掉落结算'}
        {curTimes !== null ? ` · 第 ${curTimes} 次` : ''}
      </div>
      <div className="log-chip-flow">
        {drops.map(item => (
          <span
            key={`${item.itemId}:${item.name}`}
            className={item.add > 0 ? 'log-drop-chip has-add' : 'log-drop-chip'}
          >
            <span className="log-drop-name">{item.name}</span>
            <span className="log-drop-total">{`×${item.total}`}</span>
            {item.add > 0 && (
              <span className="log-drop-add">{`+${item.add}`}</span>
            )}
          </span>
        ))}
      </div>
    </div>
  )
}

function RecruitContent({ record }: { readonly record: LogRecord }) {
  const tags = extractStringArray(record.data, 'tags')
  const operators = extractStringArray(record.data, 'operators')
  const level = typeof record.data?.level === 'number' ? record.data.level : 0
  const isRare = record.tone === 'rare' || level >= 5

  return (
    <div className="log-rich-block">
      <div className="log-recruit-heading">
        {isRare && <Sparkles className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />}
        <span className="log-card-summary">{record.summary}</span>
        {level > 0 && (
          <span className={isRare ? 'log-star-badge is-rare' : 'log-star-badge'}>
            {`${level}★`}
          </span>
        )}
      </div>
      {tags.length > 0 && (
        <div className="log-chip-flow">
          {tags.map(tag => (
            <span
              key={tag}
              className={isRare ? 'log-tag-capsule is-rare' : 'log-tag-capsule'}
            >
              {tag}
            </span>
          ))}
        </div>
      )}
      {operators.length > 0 && (
        <div className="log-recruit-opers">
          {`可能干员：${operators.join('、')}`}
        </div>
      )}
    </div>
  )
}

function CopilotContent({ record }: { readonly record: LogRecord }) {
  const action = typeof record.data?.action === 'string' ? record.data.action : ''
  const target = typeof record.data?.target === 'string' ? record.data.target : ''
  const elapsedTime = typeof record.data?.elapsedTime === 'number' ? record.data.elapsedTime : null

  return (
    <div className="log-copilot-line">
      <span className="log-card-summary">{record.summary}</span>
      {(action || target || elapsedTime !== null) && (
        <span className="log-copilot-meta">
          {action && <span className="log-meta-pill">{action}</span>}
          {target && <span className="log-meta-pill">{target}</span>}
          {elapsedTime !== null && (
            <span className="log-meta-time">
              <Clock className="h-3 w-3" aria-hidden="true" />
              {formatElapsedMs(elapsedTime)}
            </span>
          )}
        </span>
      )}
    </div>
  )
}

function LogItemBody({ record }: { readonly record: LogRecord }) {
  if (record.kind === 'drop') return <DropContent record={record} />
  if (record.kind === 'recruit') return <RecruitContent record={record} />
  if (record.kind === 'copilot') return <CopilotContent record={record} />
  return <span className="log-card-summary">{record.summary}</span>
}

function LogCardItemRow({ item }: { readonly item: CollapsedLogItem }) {
  const { record, count, members } = item
  const tone = resolveRecordTone(record)
  const isError = record.level === 'error' || tone === 'error'
  const hasDetails = isError || Boolean(record.raw) || count > 1

  return (
    <div className={`log-card-item is-tone-${tone}${isError ? ' is-error-item' : ''}`}>
      <div className="log-card-item-main">
        <div className="log-card-item-content">
          <LogItemBody record={record} />
        </div>
        {count > 1 && (
          <Badge variant="secondary" className="log-repeat-badge">
            {`×${count}`}
          </Badge>
        )}
      </div>
      {hasDetails && (
        <Disclosure
          className="log-detail-disclosure"
          label={count > 1 ? `查看 ${count} 条详情` : '查看详情'}
          summaryClassName="log-detail-trigger"
          contentClassName="mt-1 gap-2 border-t-0 p-0"
        >
          {members.map((member, idx) => (
            <LogRecordDetails
              key={`${member.seq}:${idx}`}
              record={member}
              index={idx}
              total={count}
            />
          ))}
        </Disclosure>
      )}
    </div>
  )
}

function LogCardBlock({ card }: { readonly card: LogCardGroup }) {
  const startLabel = formatLogTime(card.startTs)
  const endLabel = formatLogTime(card.endTs)
  const showRange = Boolean(startLabel && endLabel && startLabel !== endLabel)

  return (
    <article
      className={`log-timeline-card is-tone-${card.tone}${card.hasError ? ' is-error' : ''}`}
      data-log-card
    >
      <div className="log-timeline-card-time">
        <time>{startLabel || '--:--:--'}</time>
        {showRange && <time className="log-timeline-card-time-end">{endLabel}</time>}
      </div>
      <div className="log-timeline-card-body">
        {card.items.map(item => (
          <LogCardItemRow key={item.key} item={item} />
        ))}
      </div>
    </article>
  )
}

function TaskSectionBlock({
  section,
  collapsed,
  onToggle,
}: {
  readonly section: TaskTimelineSection
  readonly collapsed: boolean
  readonly onToggle: (id: string) => void
}) {
  const startLabel = formatLogTime(section.startTs)

  return (
    <section className="log-section" data-log-section={section.status}>
      <button
        type="button"
        className={`log-section-header is-status-${section.status}`}
        onClick={() => onToggle(section.id)}
        aria-expanded={!collapsed}
      >
        <ChevronRight
          className={`log-section-chevron h-4 w-4 shrink-0${collapsed ? '' : ' is-open'}`}
          aria-hidden="true"
        />
        <span className={`log-status-dot is-${section.status}`} aria-hidden="true" />
        <span className="log-section-title">{section.title}</span>
        {startLabel && <time className="log-section-time">{startLabel}</time>}
        <span className="log-section-meta">
          <span className={`log-section-status is-${section.status}`}>
            {SECTION_STATUS_LABELS[section.status]}
          </span>
          {section.elapsedMs !== undefined && (
            <span className="log-section-elapsed">{formatElapsedMs(section.elapsedMs)}</span>
          )}
          {collapsed && (
            <span className="log-section-count">{`${section.recordCount} 条`}</span>
          )}
        </span>
      </button>
      {!collapsed && (
        <div className="log-section-cards">
          {section.cards.length > 0 ? (
            section.cards.map(card => <LogCardBlock key={card.id} card={card} />)
          ) : (
            <div className="log-section-empty">等待任务输出…</div>
          )}
        </div>
      )}
    </section>
  )
}

interface ReadableLogTimelineProps {
  readonly sections: readonly TaskTimelineSection[]
}

export default function ReadableLogTimeline({ sections }: ReadableLogTimelineProps) {
  const [collapsedIds, setCollapsedIds] = useState<ReadonlySet<string>>(() => new Set())

  const toggleSection = (id: string) => {
    setCollapsedIds(prev => {
      const next = new Set(prev)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  return (
    <div className="log-timeline" data-log-mode="readable">
      {sections.map(section => section.isGlobal ? (
        <div key={section.id} className="log-section-cards is-global">
          {section.cards.map(card => <LogCardBlock key={card.id} card={card} />)}
        </div>
      ) : (
        <TaskSectionBlock
          key={section.id}
          section={section}
          collapsed={collapsedIds.has(section.id)}
          onToggle={toggleSection}
        />
      ))}
    </div>
  )
}
