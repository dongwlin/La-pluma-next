import { useMemo } from 'react'
import { SETTINGS_CONFIG_IDENTITY_NOTICE_ID } from '@/shared/notifications'
import { Loading } from '@/shared/components'
import { Field, FieldLabel } from '@/shared/ui/field'
import { Input } from '@/shared/ui/input'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/shared/ui/select'
import { getOperatorAvatarUrl } from '@/features/game-data'
import { DEFAULT_OPERATOR_QUOTE } from '@/features/operator-quotes'
import ConfigEditorCard from './ConfigEditorCard'
import { useAutoSave } from '../hooks/useAutoSave'
import { useConfigDraftPanel } from '../hooks/useConfigDraftPanel'
import { useSettingsOperatorIdentity } from '../hooks/useSettingsOperatorIdentity'
import type { OperatorIdentityDraft } from '../types'

export default function OperatorIdentityPanel() {
  const {
    draft,
    operators,
    update,
    save: saveIdentityDraft,
    syncState,
    error,
    dirty,
    revision,
    getState,
    loadError,
    loaded,
    reload,
  } = useSettingsOperatorIdentity()
  const saving = syncState === 'saving'
  const {
    feedback: configFeedback,
    save: saveIdentity,
  } = useConfigDraftPanel({
    label: '个人名片',
    noticeId: SETTINGS_CONFIG_IDENTITY_NOTICE_ID,
    loadError,
    syncState,
    error,
    save: saveIdentityDraft,
  })
  const { flush } = useAutoSave({
    state: { loaded, dirty, saving, revision },
    getState: () => {
      const current = getState()
      return {
        loaded: current.loaded,
        dirty: current.dirty,
        saving: current.syncState === 'saving',
        revision: current.revision,
      }
    },
    save: saveIdentity,
    saveBlocked: syncState === 'failed',
  })

  const sorted = useMemo(() => [...operators].sort((a, b) => a.name.localeCompare(b.name, 'zh-CN')), [operators])
  const selected = sorted.find(operator => operator.id === draft.operatorId) ?? null
  const options = sorted.map(operator => ({ value: operator.id, label: operator.name || operator.id }))
  const previewName = draft.displayName.trim() || selected?.name || draft.operatorId
  const previewQuote = draft.signature.trim() || selected?.quote || DEFAULT_OPERATOR_QUOTE.quote

  const updateNow = (patch: Partial<OperatorIdentityDraft>) => {
    update(patch)
    flush()
  }

  const handleRetrySave = () => {
    void saveIdentity()
  }

  return (
    <ConfigEditorCard
      feedback={configFeedback}
      onRetryLoad={loadError ? reload : undefined}
      onRetrySave={handleRetrySave}
      onFieldBlur={flush}
    >
      {!loaded ? (
        loadError ? null : <Loading size="sm" text="读取干员目录…" />
      ) : (
        <>
          <div className="flex items-center gap-3">
            <img
              key={draft.operatorId}
              src={getOperatorAvatarUrl(draft.operatorId, 'base')}
              alt=""
              className="size-12 rounded-full border border-border object-cover"
              onError={(event) => {
                const target = event.currentTarget
                if (target.dataset.fallbackApplied === 'true') return
                target.dataset.fallbackApplied = 'true'
                target.src = `${import.meta.env.BASE_URL}logo-graphite.svg?v=1`
              }}
            />
            <div className="min-w-0">
              <p className="truncate text-sm font-medium text-foreground">{previewName}</p>
              <p className="truncate text-xs text-muted-foreground">{previewQuote}</p>
            </div>
          </div>
          <Field>
            <FieldLabel htmlFor="settings-identity-display-name">名片名称</FieldLabel>
            <Input
              id="settings-identity-display-name"
              value={draft.displayName}
              onChange={event => { update({ displayName: event.target.value }) }}
              placeholder="是否输入一个代号称呼自己"
              autoComplete="off"
              disabled={!loaded}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="settings-operator-identity">名片形象</FieldLabel>
            <Select
              items={options}
              value={draft.operatorId}
              onValueChange={(value) => {
                if (!value) return
                updateNow({ operatorId: value })
              }}
              disabled={!loaded}
            >
              <SelectTrigger id="settings-operator-identity"><SelectValue /></SelectTrigger>
              <SelectContent>
                {options.map(item => <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>)}
              </SelectContent>
            </Select>
          </Field>
          <Field>
            <FieldLabel htmlFor="settings-operator-signature">个性签名</FieldLabel>
            <Input
              id="settings-operator-signature"
              value={draft.signature}
              onChange={event => { update({ signature: event.target.value }) }}
              placeholder="是否输入一些东西证明自己存在过"
              autoComplete="off"
              disabled={!loaded}
            />
          </Field>
        </>
      )}
    </ConfigEditorCard>
  )
}
