import { SETTINGS_CONFIG_PREVIEW_NOTICE_ID } from '@/shared/notifications'
import { Loading } from '@/shared/components'
import ConfigEditorCard from './ConfigEditorCard'
import { ConfigFieldInput, ConfigFieldSelect } from './ConfigFieldControls'
import { useAutoSave } from '../hooks/useAutoSave'
import { useConfigDraftPanel } from '../hooks/useConfigDraftPanel'
import { useSettingsPreviewConfig } from '../hooks/useSettingsPreviewConfig'
import { isPreviewMode, normalizePreviewSnapshotInterval } from '../model/configNormalization'
import type { PreviewConfigDraft, PreviewMode } from '../types'

const MODE_OPTIONS: ReadonlyArray<{ value: PreviewMode; label: string }> = [
  { value: 'off', label: '关闭' },
  { value: 'snapshot', label: '快照（默认）' },
  { value: 'live', label: '实时（WebRTC）' },
]

export default function PreviewConfigPanel() {
  const {
    draft,
    update,
    save: savePreviewDraft,
    syncState,
    error,
    dirty,
    revision,
    getState,
    loadError,
    loaded,
    reload,
  } = useSettingsPreviewConfig()
  const saving = syncState === 'saving'
  const {
    feedback: configFeedback,
    save: savePreviewConfig,
  } = useConfigDraftPanel({
    label: '预览默认配置',
    noticeId: SETTINGS_CONFIG_PREVIEW_NOTICE_ID,
    loadError,
    syncState,
    error,
    save: savePreviewDraft,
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
    save: savePreviewConfig,
    saveBlocked: syncState === 'failed',
  })

  const updateNow = (patch: Partial<PreviewConfigDraft>) => {
    update(patch)
    flush()
  }

  const handleRetrySave = () => {
    void savePreviewConfig()
  }

  return (
    <ConfigEditorCard
      feedback={configFeedback}
      onRetryLoad={loadError ? reload : undefined}
      onRetrySave={handleRetrySave}
      onFieldBlur={flush}
    >
      {!loaded ? (
        loadError ? null : <Loading size="sm" text="读取预览配置…" />
      ) : (
        <>
          <ConfigFieldSelect
            id="settings-preview-default-mode"
            label="默认预览模式"
            value={draft.defaultMode}
            onValueChange={(value) => {
              if (!isPreviewMode(value)) return
              updateNow({ defaultMode: value })
            }}
            disabled={!loaded}
            items={MODE_OPTIONS}
          />
          <ConfigFieldInput
            id="settings-preview-interval"
            label="快照间隔（秒）"
            type="number"
            min={1}
            max={60}
            value={draft.snapshotIntervalSeconds}
            onChange={(event) => {
              update({ snapshotIntervalSeconds: normalizePreviewSnapshotInterval(Number(event.target.value)) })
            }}
            disabled={!loaded}
          />
        </>
      )}
    </ConfigEditorCard>
  )
}
