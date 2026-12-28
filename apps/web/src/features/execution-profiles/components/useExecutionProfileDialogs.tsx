import { useState, type ReactNode } from 'react'
import { useNavigate } from 'react-router'
import { LoaderCircle } from 'lucide-react'
import { appTabRoute } from '@/shared/navigation'
import { notify } from '@/shared/notifications'
import { Button } from '@/shared/ui/button'
import { Checkbox } from '@/shared/ui/checkbox'
import { DialogBody, DialogFrame, DialogFrameFooter } from '@/shared/components'
import { Input } from '@/shared/ui/input'
import { Label } from '@/shared/ui/label'
import { useExecutionProfileActions } from '../hooks/useExecutionProfileActions'
import { nextDefaultName } from '../model/defaultNames'
import type { ExecutionProfile } from '../model/types'

const PROFILE_NOTICE_ID = 'execution-profile'

interface UseExecutionProfileDialogsOptions {
  profiles: readonly ExecutionProfile[]
  activeProfile: ExecutionProfile | null
}

export interface ExecutionProfileDialogsState {
  readonly dialogs: ReactNode
  readonly openCreate: () => void
  readonly openRename: () => void
  readonly openDelete: () => void
}

/** 新建、重命名与删除三个对话框；桌面下拉与移动抽屉共用同一份状态与文案。 */
export function useExecutionProfileDialogs({
  profiles,
  activeProfile,
}: UseExecutionProfileDialogsOptions): ExecutionProfileDialogsState {
  const navigate = useNavigate()
  const { creating, renaming, deleting, createProfile, renameProfile, deleteProfile } = useExecutionProfileActions()
  const [createOpen, setCreateOpen] = useState(false)
  const [renameOpen, setRenameOpen] = useState(false)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [deleteData, setDeleteData] = useState(false)
  const [name, setName] = useState('')

  const openCreate = () => {
    setName(nextDefaultName('默认配置', profiles.map(profile => profile.name)))
    setCreateOpen(true)
  }

  const openRename = () => {
    if (!activeProfile) return
    setName(activeProfile.name)
    setRenameOpen(true)
  }

  const openDelete = () => {
    setDeleteData(false)
    setDeleteOpen(true)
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

  const dialogs = (
    <>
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
                包括仓库、干员、掉落、训练队列、每日标记、识别与作业进度及 data/profiles/&lt;id&gt;/ 旧文件，无法撤销。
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
    </>
  )

  return { dialogs, openCreate, openRename, openDelete }
}
