import { ChevronRight, FileText, LoaderCircle, RefreshCw, Trash2, X } from 'lucide-react'
import { cn } from 'cn'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Item, ItemActions, ItemContent, ItemDescription, ItemMedia, ItemTitle } from '@/shared/ui/item'
import { ScrollArea } from '@/shared/ui/scroll-area'
import { SheetClose, SheetDescription, SheetHeader, SheetTitle } from '@/shared/ui/sheet'
import { EmptyState, InlineAlert, Loading, UnavailableAction } from '@/shared/components'
import type { HistoryFilesPhase } from '../model/historyLogsStore'
import { formatLogFileSize } from '../model/logFileSize'
import type { LogFileItem } from '../types'

interface HistoryLogPickerProps {
  readonly files: readonly LogFileItem[]
  readonly filesPhase: HistoryFilesPhase
  readonly filesError: string | null
  readonly selectedFile: LogFileItem | null
  readonly cleanupDisabled: boolean
  readonly cleanupReason: string | null
  readonly onSelect: (file: LogFileItem) => void
  readonly onCleanup: () => void
  readonly onReload: () => void
}

function formatUpdatedAt(iso: string): string {
  if (!iso) return '时间未知'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return date.toLocaleString('zh-CN')
}

export default function HistoryLogPicker({
  files,
  filesPhase,
  filesError,
  selectedFile,
  cleanupDisabled,
  cleanupReason,
  onSelect,
  onCleanup,
  onReload,
}: HistoryLogPickerProps) {
  const loading = filesPhase === 'loading' || filesPhase === 'idle'
  const cleanupButton = (
    <Button onClick={onCleanup} variant="outline" size="sm" disabled={cleanupDisabled}>
      <Trash2 className="h-4 w-4" aria-hidden="true" />
      清理旧日志
    </Button>
  )

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <SheetHeader className="flex-col items-start gap-3 border-b p-4 pr-12 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0">
          <SheetTitle>历史日志文件</SheetTitle>
          <SheetDescription className="sr-only">选择历史日志文件查看或清理旧日志</SheetDescription>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="secondary" className="bg-primary-soft font-semibold tabular-nums text-primary-strong">
            {files.length} 个
          </Badge>
          <Button
            onClick={onReload}
            variant="ghost"
            size="icon-sm"
            disabled={filesPhase === 'loading'}
            aria-label="刷新历史日志列表"
            title="刷新历史日志列表"
            aria-busy={filesPhase === 'loading' || undefined}
          >
            {filesPhase === 'loading'
              ? <LoaderCircle className="h-4 w-4 animate-spin" aria-hidden="true" />
              : <RefreshCw className="h-4 w-4" aria-hidden="true" />}
          </Button>
          {cleanupDisabled && cleanupReason ? (
            <UnavailableAction action="清理旧日志" reason={cleanupReason}>
              {cleanupButton}
            </UnavailableAction>
          ) : cleanupButton}
        </div>
        <SheetClose
          render={<Button variant="ghost" size="icon-sm" className="absolute top-3 right-3" aria-label="关闭历史日志" />}
        >
          <X className="h-4 w-4" aria-hidden="true" />
        </SheetClose>
      </SheetHeader>
      <ScrollArea className="min-h-0 flex-1">
        <div className="space-y-3 p-4">
          {filesError && (
            <InlineAlert
              tone="error"
              title="历史日志列表读取失败"
              action={(
                <Button type="button" variant="outline" size="sm" onClick={onReload}>
                  重新加载
                </Button>
              )}
            >
              {filesError}
            </InlineAlert>
          )}
          {loading && files.length === 0 && (
            <div className="log-history-state" aria-busy="true">
              <Loading text="正在读取历史日志..." />
            </div>
          )}
          {!loading && !filesError && files.length === 0 && (
            <EmptyState
              compact
              icon={<FileText className="h-5 w-5" aria-hidden="true" />}
              title="暂无历史日志文件"
              description="执行任务后会自动生成"
            />
          )}
          {files.length > 0 && (
            <div className="log-history-list">
              {files.map(file => (
                <Item
                  key={file.runId}
                  render={(
                    <button
                      type="button"
                      onClick={() => onSelect(file)}
                      aria-current={selectedFile?.runId === file.runId ? 'true' : undefined}
                    />
                  )}
                  className={cn(
                    'log-history-row grid w-full grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-3 rounded-none border-0 border-b border-border px-3.5 py-3 text-left last:border-b-0 sm:px-4 sm:py-3.5',
                    selectedFile?.runId === file.runId && 'is-active',
                  )}
                >
                  <ItemMedia variant="icon" className="log-history-icon">
                    <FileText aria-hidden="true" />
                  </ItemMedia>
                  <ItemContent className="log-history-copy grid min-w-0 gap-0.5">
                    <ItemTitle className="w-full text-xs font-semibold text-foreground" title={file.filename}>
                      {file.filename}
                    </ItemTitle>
                    <ItemDescription className="line-clamp-1 text-xs tabular-nums">
                      {formatUpdatedAt(file.updatedAt)} · {formatLogFileSize(file.sizeBytes)}
                    </ItemDescription>
                  </ItemContent>
                  <ItemActions>
                    <ChevronRight className="size-4" aria-hidden="true" />
                  </ItemActions>
                </Item>
              ))}
            </div>
          )}
        </div>
      </ScrollArea>
    </div>
  )
}
