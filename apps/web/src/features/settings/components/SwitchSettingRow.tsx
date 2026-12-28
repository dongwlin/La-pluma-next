import { Field, FieldLabel } from '@/shared/ui/field'
import { Switch } from '@/shared/ui/switch'

export interface SwitchSettingRowProps {
  readonly id: string
  readonly label: string
  readonly checked: boolean
  readonly onCheckedChange: (checked: boolean) => void
  readonly disabled?: boolean
  readonly alignRightColumn?: boolean
}

export default function SwitchSettingRow({
  id,
  label,
  checked,
  onCheckedChange,
  disabled = false,
  alignRightColumn = false,
}: SwitchSettingRowProps) {
  const labelNode = (
    <FieldLabel htmlFor={id} className="text-sm font-medium whitespace-nowrap text-foreground">{label}</FieldLabel>
  )
  const switchNode = (
    <Switch
      id={id}
      aria-label={label}
      checked={checked}
      onCheckedChange={onCheckedChange}
      disabled={disabled}
    />
  )

  if (alignRightColumn) {
    return (
      <Field orientation="horizontal" className="min-h-11 gap-3.5">
        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          {labelNode}
        </div>
        <div className="flex min-w-0 flex-1 items-center sm:max-w-72">
          {switchNode}
        </div>
      </Field>
    )
  }

  return (
    <Field orientation="horizontal" className="min-h-11 gap-3.5">
      {labelNode}
      {switchNode}
    </Field>
  )
}
