import { useEffect, useState } from 'react'
import { InlineAlert } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { describeMiniGameTips } from '../model/miniGameParams'
import type { MiniGameEntry, MiniGameParamsState, MiniGameTip } from '../types'

interface MiniGameTipsProps {
  entry: MiniGameEntry
  params: MiniGameParamsState
}

function isLongTip(content: string): boolean {
  return content.length > 220 || content.split('\n').length > 5
}

export default function MiniGameTips({ entry, params }: MiniGameTipsProps) {
  const tips: MiniGameTip[] = describeMiniGameTips(entry, params)
  const [expandedIndex, setExpandedIndex] = useState<number | null>(null)

  useEffect(() => {
    setExpandedIndex(null)
  }, [entry.id])

  if (tips.length === 0) return null

  return (
    <div className="minigame-tip-list" data-tip-entry={entry.id}>
      {tips.map((tip, index) => {
        const long = isLongTip(tip.content)
        const collapsed = long && expandedIndex !== index
        return (
          <div key={`${entry.id}-${index}`} className="minigame-tip-item">
            <InlineAlert tone={tip.tone} className="minigame-tip-alert">
              <div
                className={`minigame-tip-content${collapsed ? ' is-collapsed' : ''}`}
                data-tip-tone={tip.tone}
              >
                {tip.content}
              </div>
            </InlineAlert>
            {long && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="minigame-tip-toggle min-h-11 self-start"
                aria-expanded={!collapsed}
                onClick={() => setExpandedIndex(collapsed ? index : null)}
              >
                {collapsed ? '展开完整说明' : '收起说明'}
              </Button>
            )}
          </div>
        )
      })}
    </div>
  )
}
