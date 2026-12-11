import { LoaderCircle, MoreVertical } from 'lucide-react'
import { notify } from '@/shared/notifications'
import { Button } from '@/shared/ui/button'
import { Label } from '@/shared/ui/label'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/shared/ui/dropdown-menu'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/shared/ui/select'
import { useExecutionProfileActions } from '../hooks/useExecutionProfileActions'
import { useExecutionProfiles } from '../hooks/useExecutionProfiles'
import { useExecutionProfileDialogs } from './useExecutionProfileDialogs'

const PROFILE_NOTICE_ID = 'execution-profile'

export default function ExecutionProfileSwitcher() {
  const { profiles, activeProfile, loadState, loadError, reload } = useExecutionProfiles()
  const { switchingProfileId, switchProfile } = useExecutionProfileActions()
  const { dialogs, openCreate, openRename, openDelete } = useExecutionProfileDialogs({
    profiles,
    activeProfile,
  })

  const handleSwitch = async (profileId: string) => {
    const result = await switchProfile(profileId)
    if (!result.ok) notify(result.message, 'error', { id: PROFILE_NOTICE_ID })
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
  const profileItems = profiles.map(profile => ({
    value: profile.id,
    label: profile.name,
  }))

  return (
    <div className="flex min-w-0 items-center gap-1.5">
      <Label htmlFor="execution-profile-switcher" className="sr-only">当前执行配置</Label>
      <Select
        items={profileItems}
        value={activeProfile?.id ?? null}
        disabled={switching || loadState !== 'ready' || profiles.length === 0}
        onValueChange={(next, details) => {
          if (details.reason === 'none' || next === null) return
          void handleSwitch(next)
        }}
      >
        <SelectTrigger
          id="execution-profile-switcher"
          aria-label="当前执行配置"
          className="h-8 w-40 min-w-0"
        >
          <SelectValue>
            {activeProfile?.name ?? (loadState === 'ready' ? '未创建配置' : '加载配置…')}
          </SelectValue>
        </SelectTrigger>
        <SelectContent>
          {profileItems.map(item => (
            <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>
          ))}
        </SelectContent>
      </Select>
      {switching && <LoaderCircle className="size-4 animate-spin text-muted-foreground" aria-hidden="true" />}
      <DropdownMenu modal={false}>
        <DropdownMenuTrigger
          render={
            <Button
              type="button"
              size="icon"
              variant="ghost"
              className="size-8"
              aria-label="执行配置操作"
              title="执行配置操作"
              disabled={loadState !== 'ready'}
            />
          }
        >
          <MoreVertical className="size-4" aria-hidden="true" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" sideOffset={6} className="w-40">
          <DropdownMenuItem className="min-h-9" onClick={openCreate}>
            新建配置
          </DropdownMenuItem>
          <DropdownMenuItem
            className="min-h-9"
            disabled={!activeProfile}
            onClick={openRename}
          >
            修改名称
          </DropdownMenuItem>
          <DropdownMenuItem
            variant="destructive"
            className="min-h-9"
            disabled={!activeProfile || profiles.length <= 1}
            onClick={openDelete}
          >
            删除配置
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      {dialogs}
    </div>
  )
}
