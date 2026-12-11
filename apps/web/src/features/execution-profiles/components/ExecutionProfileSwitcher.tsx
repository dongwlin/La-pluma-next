import { useState } from 'react'
import { useNavigate } from 'react-router'
import { LoaderCircle, MoreVertical } from 'lucide-react'
import { appTabRoute } from '@/shared/navigation'
import { notify } from '@/shared/notifications'
import { Button } from '@/shared/ui/button'
import { Checkbox } from '@/shared/ui/checkbox'
import { DialogBody, DialogFrame, DialogFrameFooter } from '@/shared/components'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/shared/ui/dropdown-menu'
import { Input } from '@/shared/ui/input'
import { Label } from '@/shared/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/shared/ui/select'
import { useExecutionProfileActions } from '../hooks/useExecutionProfileActions'
import { useExecutionProfiles } from '../hooks/useExecutionProfiles'
import { nextDefaultName } from '../model/defaultNames'

const PROFILE_NOTICE_ID = 'execution-profile'

export default function ExecutionProfileSwitcher() {
  const navigate = useNavigate()
  const { profiles, activeProfile, loadState, loadError, reload } = useExecutionProfiles()
  const {
    switchingProfileId,
    creating,
    renaming,
    deleting,
    switchProfile,
    createProfile,
    renameProfile,
    deleteProfile,
  } = useExecutionProfileActions()
  const [createOpen, setCreateOpen] = useState(false)
  const [renameOpen, setRenameOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [deleteData, setDeleteData] = useState(false)
  const [name, setName] = useState('')

  const handleSwitch = async (profileId: string) => {
    const result = await switchProfile(profileId)
    if (!result.ok) notify(result.message, 'error', { id: PROFILE_NOTICE_ID })
  }

  const openCreate = () => {
    setName(nextDefaultName('默认配置', profiles.map(profile => profile.name)))
    setCreateOpen(true)
  }

  const openDelete = () => {
    setDeleteData(false)
    setDeleteOpen(true)
  }

  const handleDelete = async () => {
    if (!activeProfile || deleting) return
    const result = await deleteProfile(activeProfile.id, {
      ...(deleteData ? { deleteData: true, confirmDeleteData: true } : {}),
    })
    if (!result.ok) {
      notify(result.message, 'error', { id: PROFILE_NOTICE_ID })
      return
    }
    setDeleteOpen(false)
    const baseMessage = deleteData
      ? `已删除执行配置「${activeProfile.name}」及其数据`
      : `已删除执行配置「${activeProfile.name}」，连接与账户数据保留`
    // 计划必须引用存在的配置，删除配置会连带删除引用它的计划；这里必须明说，
    // 不能让用户以为计划还在。
    const removedPlanCount = result.removedPlanCount ?? 0
    const pendingCleanupCount = result.pendingCleanupCount ?? 0
    const notes = [
      ...(removedPlanCount > 0 ? [`同时删除了 ${removedPlanCount} 个引用该配置的计划`] : []),
      ...(pendingCleanupCount > 0 ? [`${pendingCleanupCount} 项数据未能删除，需要手动清理`] : []),
    ]
    notify(
      notes.length > 0 ? `${baseMessage}；${notes.join('；')}` : baseMessage,
      notes.length > 0 ? 'warning' : 'success',
      { id: PROFILE_NOTICE_ID },
    )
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

  const openRename = () => {
    if (!activeProfile) return
    setName(activeProfile.name)
    setRenameOpen(true)
  }

  const handleRename = async () => {
    const trimmed = name.trim()
    if (!activeProfile || !trimmed || renaming) return
    const result = await renameProfile(activeProfile.id, trimmed)
    if (!result.ok) {
      notify(result.message, 'error', { id: PROFILE_NOTICE_ID })
      return
    }
    setRenameOpen(false)
    setName('')
    notify(`执行配置已重命名为「${trimmed}」`, 'success', { id: PROFILE_NOTICE_ID })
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

      <DialogFrame
        open={renameOpen}
        onOpenChange={setRenameOpen}
        title="重命名执行配置"
        description="只修改展示名称，配置 id、连接文件与账户数据不受影响。"
      >
        <DialogBody className="flex flex-col gap-2">
          <Label htmlFor="execution-profile-rename">配置名称</Label>
          <Input
            id="execution-profile-rename"
            value={name}
            maxLength={64}
            autoFocus
            onChange={(event) => setName(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Enter') return
              event.preventDefault()
              void handleRename()
            }}
          />
        </DialogBody>
        <DialogFrameFooter>
          <Button type="button" variant="secondary" size="sm" onClick={() => setRenameOpen(false)}>
            取消
          </Button>
          <Button
            type="button"
            size="sm"
            disabled={!name.trim() || renaming}
            aria-busy={renaming || undefined}
            onClick={() => {
              void handleRename()
            }}
          >
            {renaming ? <><LoaderCircle className="animate-spin" aria-hidden="true" />保存中</> : '保存名称'}
          </Button>
        </DialogFrameFooter>
      </DialogFrame>

      <DialogFrame
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title="删除执行配置"
        description={activeProfile ? `即将删除执行配置「${activeProfile.name}」。` : undefined}
      >
        <DialogBody className="flex flex-col gap-3">
          <p className="text-sm text-muted-foreground">
            默认只从配置文档移除，保留连接 TOML 与账户数据，之后可以重新导入。
          </p>
          <label htmlFor="execution-profile-delete-data" className="flex items-start gap-2 text-sm">
            <Checkbox
              id="execution-profile-delete-data"
              className="mt-0.5"
              checked={deleteData}
              onCheckedChange={(checked) => setDeleteData(checked)}
            />
            <span>
              同时删除连接 TOML 与账户数据
              <span className="block text-xs text-muted-foreground">
                包括 data/profiles/&lt;id&gt;/ 下的仓库、干员、训练队列与掉落记录，无法撤销。
              </span>
            </span>
          </label>
        </DialogBody>
        <DialogFrameFooter>
          <Button type="button" variant="secondary" size="sm" onClick={() => setDeleteOpen(false)}>
            取消
          </Button>
          <Button
            type="button"
            variant="destructive"
            size="sm"
            disabled={!activeProfile || deleting}
            aria-busy={deleting || undefined}
            onClick={() => {
              void handleDelete()
            }}
          >
            {deleting ? <><LoaderCircle className="animate-spin" aria-hidden="true" />删除中</> : '删除配置'}
          </Button>
        </DialogFrameFooter>
      </DialogFrame>
    </div>
  )
}
