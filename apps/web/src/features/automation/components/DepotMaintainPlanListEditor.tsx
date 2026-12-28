import { Plus, Trash2 } from 'lucide-react'
import { Button } from '@/shared/ui/button'
import { Checkbox } from '@/shared/ui/checkbox'
import { Input } from '@/shared/ui/input'

export interface DepotMaintainPlanItem {
  stage: string
  dropId: string
  dropCount: number
  useMedicine?: boolean
  medicineCount?: number
  useStone?: boolean
  stoneCount?: number
}

interface DepotMaintainPlanListEditorProps {
  plans: DepotMaintainPlanItem[]
  disabled?: boolean
  onChange: (plans: DepotMaintainPlanItem[]) => void
}

export default function DepotMaintainPlanListEditor({
  plans,
  disabled = false,
  onChange,
}: DepotMaintainPlanListEditorProps) {
  const update = (index: number, patch: Partial<DepotMaintainPlanItem>) => {
    onChange(plans.map((plan, current) => current === index ? { ...plan, ...patch } : plan))
  }
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between">
        <span className="text-sm text-muted-foreground">库存目标计划</span>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={disabled}
          onClick={() => onChange([...plans, { stage: '1-7', dropId: '', dropCount: 0, useMedicine: false, medicineCount: 0, useStone: false, stoneCount: 0 }])}
        >
          <Plus size={14} aria-hidden="true" />添加目标
        </Button>
      </div>
      {plans.length === 0 && (
        <p className="text-xs text-tertiary">尚未设置库存目标；至少配置一个目标或先更新仓库。</p>
      )}
      {plans.map((plan, index) => (
        <div key={index} className="flex flex-col gap-2 rounded-lg border border-border p-2">
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
            <Input aria-label={`第 ${index + 1} 项关卡`} placeholder="关卡 1-7" value={plan.stage} disabled={disabled} onChange={event => update(index, { stage: event.target.value })} />
            <Input aria-label={`第 ${index + 1} 项物品 ID`} placeholder="物品 ID" value={plan.dropId} disabled={disabled} onChange={event => update(index, { dropId: event.target.value })} />
            <Input aria-label={`第 ${index + 1} 项目标数量`} type="number" placeholder="目标数量" value={plan.dropCount || ''} disabled={disabled} onChange={event => update(index, { dropCount: Number(event.target.value) || 0 })} />
          </div>
          <div className="flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
            <label className="flex items-center gap-1.5">
              <Checkbox checked={plan.useMedicine === true} disabled={disabled} onCheckedChange={checked => update(index, { useMedicine: checked === true })} />理智药
              <Input className="w-16" type="number" aria-label="理智药数量" value={plan.medicineCount ?? ''} disabled={disabled || plan.useMedicine !== true} onChange={event => update(index, { medicineCount: Number(event.target.value) || 0 })} />
            </label>
            <label className="flex items-center gap-1.5">
              <Checkbox checked={plan.useStone === true} disabled={disabled} onCheckedChange={checked => update(index, { useStone: checked === true })} />源石
              <Input className="w-16" type="number" aria-label="源石数量" value={plan.stoneCount ?? ''} disabled={disabled || plan.useStone !== true} onChange={event => update(index, { stoneCount: Number(event.target.value) || 0 })} />
            </label>
            <Button type="button" variant="ghost" size="icon" aria-label={`删除第 ${index + 1} 项目标`} disabled={disabled} onClick={() => onChange(plans.filter((_, current) => current !== index))}>
              <Trash2 size={14} aria-hidden="true" />
            </Button>
          </div>
        </div>
      ))}
    </div>
  )
}
