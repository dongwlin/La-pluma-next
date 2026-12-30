import { ChevronDown } from 'lucide-react'
import { Button } from '@/shared/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/shared/ui/dropdown-menu'

export interface StatisticsExportOption {
  value: string
  label: string
  onSelect: () => void
}

interface StatisticsExportMenuProps {
  ariaLabel: string
  disabled: boolean
  options: readonly StatisticsExportOption[]
}

export default function StatisticsExportMenu({
  ariaLabel,
  disabled,
  options,
}: StatisticsExportMenuProps) {
  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger
        render={
          <Button
            type="button"
            variant="outline"
            disabled={disabled}
            aria-label={ariaLabel}
          />
        }
      >
        导出
        <ChevronDown aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" sideOffset={6} aria-label={ariaLabel} className="w-40">
        {options.map(option => (
          <DropdownMenuItem
            key={option.value}
            className="min-h-11"
            onClick={option.onSelect}
          >
            {option.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
