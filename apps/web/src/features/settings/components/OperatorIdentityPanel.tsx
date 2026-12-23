import { useEffect, useMemo, useState } from 'react'
import { Save } from 'lucide-react'
import { notify } from '@/shared/notifications'
import { InlineAlert, Loading } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { Card, CardContent } from '@/shared/ui/card'
import { Field, FieldDescription, FieldLabel } from '@/shared/ui/field'
import { Input } from '@/shared/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/shared/ui/select'
import { getOperatorAvatarUrl } from '@/features/game-data'
import { invalidateDailyOperatorQuote } from '@/features/operator-quotes'
import { getOperatorIdentitySnapshot, saveOperatorIdentity } from '../api'
import type { OperatorDirectoryEntry } from '../api'

export default function OperatorIdentityPanel() {
  const [operators, setOperators] = useState<OperatorDirectoryEntry[]>([])
  const [operatorId, setOperatorId] = useState('char_002_amiya')
  const [signature, setSignature] = useState('')
  const [loadState, setLoadState] = useState<'loading' | 'ready' | 'error'>('loading')
  const [loadError, setLoadError] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const [dirty, setDirty] = useState(false)

  useEffect(() => {
    let active = true
    setLoadState('loading')
    void getOperatorIdentitySnapshot().then(result => {
      if (!active) return
      if (!result.success || !result.data) {
        setLoadState('error')
        setLoadError(result.message || '读取干员身份设置失败')
        return
      }
      setOperators(result.data.operators)
      setOperatorId(result.data.operatorId)
      setSignature(result.data.signature)
      setDirty(false)
      setLoadState('ready')
    }).catch(error => {
      if (!active) return
      setLoadState('error')
      setLoadError(error instanceof Error ? error.message : '读取干员身份设置失败')
    })
    return () => { active = false }
  }, [])

  const sorted = useMemo(() => [...operators].sort((a, b) => a.name.localeCompare(b.name, 'zh-CN')), [operators])
  const selected = sorted.find(operator => operator.id === operatorId) ?? null
  const options = sorted.map(operator => ({ value: operator.id, label: operator.name || operator.id }))
  const previewQuote = signature.trim() || selected?.quote || ''

  const handleSave = async () => {
    if (!operatorId.trim() || saving) return
    setSaving(true)
    try {
      const result = await saveOperatorIdentity(operatorId, signature)
      if (!result.success) {
        notify(`保存失败: ${result.message || '未知错误'}`, 'error')
        return
      }
      setDirty(false)
      invalidateDailyOperatorQuote()
      notify('干员身份设置已保存', 'success')
    } catch (error) {
      notify(`保存失败: ${error instanceof Error ? error.message : '未知错误'}`, 'error')
    } finally {
      setSaving(false)
    }
  }

  return (
    <Card>
      <CardContent className="flex flex-col gap-3.5">
        {loadState === 'loading' ? (
          <Loading size="sm" text="读取干员目录…" />
        ) : loadState === 'error' ? (
          <InlineAlert tone="error">{loadError ?? '读取干员身份设置失败'}</InlineAlert>
        ) : (
          <>
            <div className="flex items-center gap-3">
              <img
                src={getOperatorAvatarUrl(operatorId, 'base')}
                alt=""
                className="size-12 rounded-full border border-border object-cover"
                onError={event => { event.currentTarget.style.display = 'none' }}
              />
              <div className="min-w-0">
                <p className="truncate text-sm font-medium text-foreground">{selected?.name ?? operatorId}</p>
                <p className="truncate text-xs text-muted-foreground">{previewQuote || '台词将在选择干员后显示'}</p>
              </div>
            </div>
            <Field>
              <FieldLabel htmlFor="settings-operator-identity">侧栏干员</FieldLabel>
              <Select
                items={options}
                value={operatorId}
                onValueChange={(value) => {
                  if (!value) return
                  setOperatorId(value)
                  setDirty(true)
                }}
              >
                <SelectTrigger id="settings-operator-identity"><SelectValue /></SelectTrigger>
                <SelectContent>
                  {options.map(item => <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>)}
                </SelectContent>
              </Select>
              <FieldDescription>头像与默认台词来自只读干员目录；默认阿米娅。</FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor="settings-operator-signature">个性签名（可选）</FieldLabel>
              <Input
                id="settings-operator-signature"
                value={signature}
                onChange={event => { setSignature(event.target.value); setDirty(true) }}
                placeholder="留空时回退为所选干员台词"
                autoComplete="off"
              />
            </Field>
            <div className="flex justify-end">
              <Button size="sm" onClick={() => void handleSave()} disabled={!dirty || saving} aria-busy={saving || undefined}>
                <Save size={14} aria-hidden="true" />
                {saving ? '保存中' : '保存身份设置'}
              </Button>
            </div>
          </>
        )}
      </CardContent>
    </Card>
  )
}
