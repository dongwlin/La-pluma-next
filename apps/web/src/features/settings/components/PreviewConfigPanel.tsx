import { useEffect, useState } from 'react'
import { Save } from 'lucide-react'
import { notify } from '@/shared/notifications'
import { Loading } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { Card, CardContent } from '@/shared/ui/card'
import { Field, FieldDescription, FieldLabel } from '@/shared/ui/field'
import { Input } from '@/shared/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/shared/ui/select'
import { getPreviewSettings, savePreviewSettings, type PreviewSettings } from '../api'

const MODE_OPTIONS = [
  { value: 'off', label: '关闭' },
  { value: 'snapshot', label: '快照（默认）' },
  { value: 'live', label: '实时（WebRTC）' },
]

export default function PreviewConfigPanel() {
  const [mode, setMode] = useState<PreviewSettings['defaultMode']>('snapshot')
  const [interval, setInterval] = useState(10)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [dirty, setDirty] = useState(false)

  useEffect(() => {
    let active = true
    void getPreviewSettings().then(result => {
      if (!active) return
      if (result.success && result.data) {
        setMode(result.data.defaultMode)
        setInterval(result.data.snapshotIntervalSeconds)
      } else {
        notify(result.message || '读取预览默认配置失败', 'error')
      }
      setLoading(false)
    }).catch(() => {
      if (active) setLoading(false)
    })
    return () => { active = false }
  }, [])

  const handleSave = async () => {
    const seconds = Math.min(60, Math.max(1, Math.trunc(Number(interval) || 10)))
    setSaving(true)
    try {
      const result = await savePreviewSettings(mode, seconds)
      if (!result.success) {
        notify(result.message || '保存预览默认配置失败', 'error')
        return
      }
      setInterval(seconds)
      setDirty(false)
      notify('预览默认配置已保存', 'success')
    } finally {
      setSaving(false)
    }
  }

  if (loading) return <Card><CardContent><Loading size="sm" text="读取预览配置…" /></CardContent></Card>

  return (
    <Card>
      <CardContent className="flex flex-col gap-3.5">
        <Field>
          <FieldLabel htmlFor="settings-preview-default-mode">默认预览模式</FieldLabel>
          <Select
            items={MODE_OPTIONS}
            value={mode}
            onValueChange={(value) => {
              if (value === 'off' || value === 'snapshot' || value === 'live') {
                setMode(value)
                setDirty(true)
              }
            }}
          >
            <SelectTrigger id="settings-preview-default-mode"><SelectValue /></SelectTrigger>
            <SelectContent>
              {MODE_OPTIONS.map(item => <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>)}
            </SelectContent>
          </Select>
        </Field>
        <Field>
          <FieldLabel htmlFor="settings-preview-interval">快照间隔（秒）</FieldLabel>
          <Input
            id="settings-preview-interval"
            type="number"
            min={1}
            max={60}
            value={interval}
            onChange={event => { setInterval(Number(event.target.value)); setDirty(true) }}
          />
          <FieldDescription>服务端按该间隔抓取设备快照；范围 1–60 秒。浏览器本地保存的预览偏好优先于这里的默认值。</FieldDescription>
        </Field>
        <div className="flex justify-end">
          <Button size="sm" onClick={() => void handleSave()} disabled={!dirty || saving} aria-busy={saving || undefined}>
            <Save size={14} aria-hidden="true" />
            {saving ? '保存中' : '保存预览配置'}
          </Button>
        </div>
      </CardContent>
    </Card>
  )
}
