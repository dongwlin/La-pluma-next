import { useState } from 'react'
import { useNavigate } from 'react-router'
import { LoaderCircle, Plus } from 'lucide-react'
import { appTabRoute } from '@/shared/navigation'
import { notify } from '@/shared/notifications'
import { Button } from '@/shared/ui/button'
import { Input } from '@/shared/ui/input'
import { Label } from '@/shared/ui/label'
import { DialogBody, DialogFrame, DialogFrameFooter } from '@/shared/components'
import { useExecutionProfileActions } from '../hooks/useExecutionProfileActions'
import { useExecutionProfiles } from '../hooks/useExecutionProfiles'

const PROFILE_NOTICE_ID = 'execution-profile'

export default function ExecutionProfileSwitcher() {
  const navigate = useNavigate()
  const { profiles, activeProfile, loadState, loadError, reload } = useExecutionProfiles()
  const { switchingProfileId, creating, switchProfile, createProfile } = useExecutionProfileActions()
  const [createOpen, setCreateOpen] = useState(false)
  const [name, setName] = useState('')

  const handleSwitch = async (profileId: string) => {
    const result = await switchProfile(profileId)
    if (!result.ok) notify(result.message, 'error', { id: PROFILE_NOTICE_ID })
  }

  const handleCreate = async () => {
    const trimmed = name.trim()
    if (!trimmed || creating) return
    const result = await createProfile(trimmed)
    if (!result.ok) {
      notify(result.message, 'error', { id: PROFILE_NOTICE_ID })
      return
    }
    setCreateOpen(false)
    setName('')
    notify(`已创建执行配置「${trimmed}」`, 'success', { id: PROFILE_NOTICE_ID })
    navigate(appTabRoute('config'))
  }

  if (loadState === 'failed') {
    return (
      <Button
        type="button"
        variant="ghost"
        size="sm"
        title={loadError ?? undefined}
        onClick={reload}
      >
        配置加载失败
      </Button>
    )
  }

  const switching = switchingProfileId !== null

  return (
    <div className="flex min-w-0 items-center gap-1.5">
      <label className="sr-only" htmlFor="execution-profile-switcher">当前执行配置</label>
      <select
        id="execution-profile-switcher"
        aria-label="当前执行配置"
        className="h-8 max-w-40 min-w-0 truncate rounded-md border border-border bg-background px-2 text-sm text-foreground"
        value={activeProfile?.id ?? ''}
        disabled={switching || loadState !== 'ready'}
        onChange={(event) => {
          void handleSwitch(event.target.value)
        }}
      >
        {profiles.length === 0 && <option value="">{loadState === 'ready' ? '未创建配置' : '加载配置…'}</option>}
        {profiles.map(profile => (
          <option key={profile.id} value={profile.id}>{profile.name}</option>
        ))}
      </select>
      {switching && <LoaderCircle className="size-4 animate-spin text-muted-foreground" aria-hidden="true" />}
      <Button
        type="button"
        size="icon"
        variant="ghost"
        className="size-8"
        aria-label="新建执行配置"
        disabled={loadState !== 'ready'}
        onClick={() => setCreateOpen(true)}
      >
        <Plus className="size-4" aria-hidden="true" />
      </Button>

      <DialogFrame
        open={createOpen}
        onOpenChange={setCreateOpen}
        title="新建执行配置"
        description="创建后可前往配置页完善该配置的连接与实例选项。"
      >
        <DialogBody className="flex flex-col gap-2">
          <Label htmlFor="execution-profile-name">配置名称</Label>
          <Input
            id="execution-profile-name"
            value={name}
            maxLength={64}
            autoFocus
            onChange={(event) => setName(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Enter') return
              event.preventDefault()
              void handleCreate()
            }}
          />
        </DialogBody>
        <DialogFrameFooter>
          <Button type="button" variant="secondary" size="sm" onClick={() => setCreateOpen(false)}>
            取消
          </Button>
          <Button
            type="button"
            size="sm"
            disabled={!name.trim() || creating}
            aria-busy={creating || undefined}
            onClick={() => {
              void handleCreate()
            }}
          >
            {creating ? <><LoaderCircle className="animate-spin" aria-hidden="true" />创建中</> : '创建并完善连接'}
          </Button>
        </DialogFrameFooter>
      </DialogFrame>
    </div>
  )
}
