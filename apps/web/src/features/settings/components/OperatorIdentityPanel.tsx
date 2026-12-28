import { useMemo } from 'react'
import { SETTINGS_CONFIG_IDENTITY_NOTICE_ID } from '@/shared/notifications'
import { Loading } from '@/shared/components'
import ConfigEditorCard from './ConfigEditorCard'
import { ConfigFieldInput, ConfigFieldSelect } from './ConfigFieldControls'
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

  const options = useMemo(
    () => [...operators]
      .sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'))
      .map(operator => ({ value: operator.id, label: operator.name || operator.id })),
    [operators],
  )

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
          <ConfigFieldInput
            id="settings-identity-display-name"
            label="名片名称"
            value={draft.displayName}
            onChange={event => { update({ displayName: event.target.value }) }}
            placeholder="是否输入一个代号称呼自己"
            disabled={!loaded}
          />
          <ConfigFieldSelect
            id="settings-operator-identity"
            label="名片形象"
            value={draft.operatorId}
            onValueChange={(value) => {
              if (!value) return
              updateNow({ operatorId: value })
            }}
            disabled={!loaded}
            items={options}
          />
          <ConfigFieldInput
            id="settings-operator-signature"
            label="个性签名"
            value={draft.signature}
            onChange={event => { update({ signature: event.target.value }) }}
            placeholder="是否输入一些东西证明自己存在过"
            disabled={!loaded}
          />
        </>
      )}
    </ConfigEditorCard>
  )
}
