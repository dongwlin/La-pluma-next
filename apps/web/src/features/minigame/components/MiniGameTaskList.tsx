import { Check } from 'lucide-react'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from '@/shared/ui/select'
import { groupMiniGameEntries } from '../model/miniGameCatalog'
import type { MiniGameEntry } from '../types'

interface MiniGameTaskListProps {
  entries: readonly MiniGameEntry[]
  selectedEntryId: string
  locked: boolean
  onSelect: (entryId: string) => void
}

export default function MiniGameTaskList({
  entries,
  selectedEntryId,
  locked,
  onSelect,
}: MiniGameTaskListProps) {
  const groups = groupMiniGameEntries(entries)
  const flatItems = entries.map(entry => ({
    value: entry.id,
    label: entry.display,
  }))

  return (
    <>
      <div className="minigame-task-mobile">
        <label htmlFor="minigame-task-select" className="minigame-task-mobile-label">任务</label>
        <Select
          items={flatItems}
          value={selectedEntryId}
          disabled={locked}
          onValueChange={(next, details) => {
            if (locked || details.reason === 'none' || next === null) return
            onSelect(next)
          }}
        >
          <SelectTrigger id="minigame-task-select" className="w-full" aria-label="选择牛杂任务">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {groups.map(group => (
              <SelectGroup key={group.category}>
                <SelectLabel>{group.label}</SelectLabel>
                {group.entries.map(entry => (
                  <SelectItem key={entry.id} value={entry.id}>{entry.display}</SelectItem>
                ))}
              </SelectGroup>
            ))}
          </SelectContent>
        </Select>
      </div>

      <aside className="minigame-task-sidebar" aria-label="牛杂任务列表">
        <nav aria-label="牛杂任务列表" className="minigame-task-nav">
          {groups.map(group => (
            <div key={group.category} className="minigame-task-group">
              <div className="minigame-task-group-label">{group.label}</div>
              <ul className="minigame-task-list">
                {group.entries.map(entry => {
                  const active = entry.id === selectedEntryId
                  return (
                    <li key={entry.id}>
                      <button
                        type="button"
                        disabled={locked}
                        aria-current={active ? 'true' : undefined}
                        className={`minigame-task-item min-h-11${active ? ' is-active' : ''}`}
                        onClick={() => {
                          if (locked || active) return
                          onSelect(entry.id)
                        }}
                      >
                        <span className="minigame-task-item-label">{entry.display}</span>
                        {active && <Check size={15} strokeWidth={2.4} aria-hidden="true" />}
                      </button>
                    </li>
                  )
                })}
              </ul>
            </div>
          ))}
        </nav>
      </aside>
    </>
  )
}
