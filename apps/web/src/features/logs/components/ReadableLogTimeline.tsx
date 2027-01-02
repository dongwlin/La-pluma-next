import { useState } from 'react'
import { ChevronRight, Clock, Sparkles } from 'lucide-react'
import { Badge } from '@/shared/ui/badge'
import {
  extractDropItems,
  extractStringArray,
  formatElapsedMs,
  formatLogTime,
  hasMeaningfulDetails,
  resolveRecordTone,
  type CollapsedLogItem,
  type LogCardGroup,
  type TaskSectionStatus,
  type TaskTimelineSection,
} from '../model/logModel'
import type { LogRecord } from '../types'
import LogRecordDetails from './LogRecordDetails'

const RECRUIT_OPER_PREVIEW_LIMIT = 8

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
        {drops.map(item => {
          const showDelta = item.add > 0 && item.total > item.add
          return (
            <span
              key={`${item.itemId}:${item.name}`}
              className={showDelta ? 'log-drop-chip has-add' : 'log-drop-chip'}
            >
              <span className="log-drop-name">{item.name}</span>
              <span className="log-drop-total">{`×${item.total}`}</span>
              {showDelta && (
                <span className="log-drop-add">{`+${item.add}`}</span>
              )}
            </span>
          )
        })}
      </div>
    </div>
  )
}

function RecruitContent({ record }: { readonly record: LogRecord }) {
  const [opersExpanded, setOpersExpanded] = useState(false)
  const tags = extractStringArray(record.data, 'tags')
  const operators = extractStringArray(record.data, 'operators')
  const level = typeof record.data?.level === 'number' ? record.data.level : 0
  const isRare = record.tone === 'rare' || level >= 5

  const title = record.what === 'RecruitTagsDetected'
    ? '识别到公招标签'
    : record.what === 'RecruitPreservedTag'
      ? '保留公招标签'
      : record.what === 'RecruitResult'
        ? '公招结果'
        : record.summary
  const hasMoreOpers = operators.length > RECRUIT_OPER_PREVIEW_LIMIT
  const shownOpers = opersExpanded || !hasMoreOpers
    ? operators
    : operators.slice(0, RECRUIT_OPER_PREVIEW_LIMIT)

  return (
    <div className="log-rich-block">
      <div className="log-recruit-heading">
        {isRare && <Sparkles className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />}
        <span className="log-card-summary">{tags.length > 0 || operators.length > 0 || level > 0 ? title : record.summary}</span>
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
          <span>
            {`可能干员：${shownOpers.join('、')}`}
            {!opersExpanded && hasMoreOpers ? ` 等 ${operators.length} 名` : ''}
          </span>
          {hasMoreOpers && (
            <button
              type="button"
              className="log-inline-link"
              onClick={() => setOpersExpanded(value => !value)}
            >
              {opersExpanded ? '收起' : `展开全部 ${operators.length} 名`}
            </button>
          )}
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
  const [expanded, setExpanded] = useState(false)
  const { record, count, members } = item
  const tone = resolveRecordTone(record)
  const isError = record.level === 'error' || tone === 'error'
  const showDetailsToggle = hasMeaningfulDetails(record, count)

  return (
    <div className={`log-card-item is-tone-${tone}${isError ? ' is-error-item' : ''}`}>
      <div className="log-card-item-main">
        <div className="log-card-item-content">
          <LogItemBody record={record} />
        </div>
        <div className="log-card-item-actions">
          {count > 1 && (
            <Badge variant="secondary" className="log-repeat-badge">
              {`×${count}`}
            </Badge>
          )}
          {showDetailsToggle && (
            <button
              type="button"
              className="log-detail-toggle"
              aria-expanded={expanded}
              onClick={() => setExpanded(value => !value)}
            >
              <ChevronRight
                className={`log-detail-toggle-icon h-3 w-3 shrink-0${expanded ? ' is-open' : ''}`}
                aria-hidden="true"
              />
              {count > 1 ? `${count} 条详情` : '详情'}
            </button>
          )}
        </div>
      </div>
      {expanded && (
        <div className="log-card-item-details">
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

function LogCardBlock({ card }: { readonly card: LogCardGroup }) {
  const startLabel = formatLogTime(card.startTs)
  const endLabel = formatLogTime(card.endTs)
  const showRange = Boolean(startLabel && endLabel && startLabel !== endLabel)

  return (
    <article
      className={`log-timeline-card is-tone-${card.tone}`}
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
      {!collapsed && section.cards.length > 0 && (
        <div className="log-section-cards">
          {section.cards.map(card => <LogCardBlock key={card.id} card={card} />)}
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
