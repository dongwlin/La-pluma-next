import { Download, Pause, Play, Search, Trash2, X } from 'lucide-react'
import { Button } from '@/shared/ui/button'
import { Card, CardContent } from '@/shared/ui/card'
import { Field, FieldLabel } from '@/shared/ui/field'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from '@/shared/ui/input-group'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/shared/ui/select'
import { Switch } from '@/shared/ui/switch'
import { UnavailableAction } from '@/shared/components'
import { LOG_LEVEL_OPTIONS } from '../model/logModel'
import type { LogLevelFilter, LogViewMode } from '../types'

interface LogsToolbarProps {
  readonly viewMode: LogViewMode
  readonly onViewModeChange: (mode: LogViewMode) => void
  readonly runId: string
  readonly runIds: readonly string[]
  readonly onRunIdChange: (value: string) => void
  readonly levelFilter: LogLevelFilter
  readonly onLevelFilterChange: (level: LogLevelFilter) => void
  readonly search: string
  readonly onSearchChange: (value: string) => void
  readonly collapseRepeats: boolean
  readonly onCollapseRepeatsChange: (value: boolean) => void
  readonly viewingHistory: boolean
  readonly paused: boolean
  readonly onTogglePause: () => void
  readonly canExport: boolean
  readonly onClear: () => void
  readonly onExport: () => void
}

export default function LogsToolbar({
  viewMode,
  onViewModeChange,
  runId,
  runIds,
  onRunIdChange,
  levelFilter,
  onLevelFilterChange,
  search,
  onSearchChange,
  collapseRepeats,
  onCollapseRepeatsChange,
  viewingHistory,
  paused,
  onTogglePause,
  canExport,
  onClear,
  onExport,
}: LogsToolbarProps) {
  const runOptions = viewingHistory
    ? [{ value: '', label: '当前历史 Run' }]
    : [
        { value: '', label: '全部执行与系统日志' },
        ...runIds.map(id => ({ value: id, label: `Run · ${id}` })),
      ]

  const exportButton = (
    <Button onClick={onExport} size="sm" disabled={!canExport}>
      <Download className="h-4 w-4" aria-hidden="true" />
      导出筛选结果
    </Button>
  )

  return (
    <Card className="log-card log-toolbar-card gap-0 p-0!" data-region="toolbar">
      <CardContent className="log-toolbar">
        <div className="log-toolbar-top">
          <div className="log-view-switch" role="group" aria-label="日志视图模式">
            <button
              type="button"
              className={viewMode === 'readable' ? 'log-view-switch-btn is-active' : 'log-view-switch-btn'}
              aria-pressed={viewMode === 'readable'}
              onClick={() => onViewModeChange('readable')}
            >
              可读视图
            </button>
            <button
              type="button"
              className={viewMode === 'debug' ? 'log-view-switch-btn is-active' : 'log-view-switch-btn'}
              aria-pressed={viewMode === 'debug'}
              onClick={() => onViewModeChange('debug')}
            >
              调试视图
            </button>
          </div>
          <div className="log-toolbar-controls">
            <Select
              value={viewingHistory ? '' : runId}
              onValueChange={(next, details) => {
                if (details.reason !== 'none' && next !== null) onRunIdChange(next)
              }}
              disabled={viewingHistory}
              items={runOptions}
            >
              <SelectTrigger aria-label="执行范围" className="w-full sm:w-48">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {runOptions.map(item => (
                  <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select
              value={levelFilter}
              onValueChange={(next, details) => {
                if (details.reason !== 'none' && next !== null) {
                  onLevelFilterChange(next as LogLevelFilter)
                }
              }}
              items={LOG_LEVEL_OPTIONS}
            >
              <SelectTrigger aria-label="日志级别" className="w-full sm:w-32">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {LOG_LEVEL_OPTIONS.map(item => (
                  <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>
                ))}
              </SelectContent>
            </Select>
            <InputGroup className="col-span-2 sm:col-auto sm:min-w-40 sm:flex-1">
              <InputGroupAddon align="inline-start">
                <Search className="h-4 w-4" aria-hidden="true" />
              </InputGroupAddon>
              <InputGroupInput
                value={search}
                autoComplete="off"
                onChange={event => onSearchChange(event.target.value)}
                placeholder="搜索摘要、任务或载荷"
                aria-label="搜索日志内容"
              />
              {search && (
                <InputGroupAddon align="inline-end">
                  <InputGroupButton
                    size="icon-xs"
                    aria-label="清除搜索"
                    title="清除搜索"
                    onClick={() => onSearchChange('')}
                  >
                    <X className="h-3.5 w-3.5" aria-hidden="true" />
                  </InputGroupButton>
                </InputGroupAddon>
              )}
            </InputGroup>
          </div>
        </div>
        <div className="log-toolbar-footer">
          <div className="log-toolbar-toggles">
            <Field orientation="horizontal" className="log-toggle-control min-h-9 w-auto shrink-0 gap-2.5">
              <FieldLabel htmlFor="logs-collapse-repeats" className="truncate text-xs font-medium text-muted-foreground">
                折叠重复
              </FieldLabel>
              <Switch
                id="logs-collapse-repeats"
                size="sm"
                checked={collapseRepeats}
                onCheckedChange={onCollapseRepeatsChange}
                aria-label="折叠重复日志"
              />
            </Field>
          </div>
          <div className="log-toolbar-actions">
            {!viewingHistory && (
              <Button
                onClick={onTogglePause}
                variant="outline"
                size="sm"
                aria-label={paused ? '继续读取日志' : '暂停读取日志'}
              >
                {paused
                  ? <Play className="h-4 w-4" aria-hidden="true" />
                  : <Pause className="h-4 w-4" aria-hidden="true" />}
                {paused ? '继续' : '暂停'}
              </Button>
            )}
            {!viewingHistory && (
              <Button onClick={onClear} variant="outline" size="sm">
                <Trash2 className="h-4 w-4" aria-hidden="true" />
                清屏
              </Button>
            )}
            {canExport ? exportButton : (
              <UnavailableAction
                action="导出筛选结果"
                reason="当前筛选没有可导出的日志"
              >
                {exportButton}
              </UnavailableAction>
            )}
          </div>
        </div>
      </CardContent>
    </Card>
  )
}
