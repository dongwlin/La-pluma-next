import { useCallback } from 'react'
import { ConfigFieldInput, ConfigFieldSelect } from './ConfigFieldControls'
import SwitchSettingRow from './SwitchSettingRow'
import { SETTINGS_CONFIG_CONNECTION_NOTICE_ID } from '@/shared/notifications'
import { useAutoSave } from '../hooks/useAutoSave'
import { useConfigDraftPanel } from '../hooks/useConfigDraftPanel'
import { useSettingsConnectionConfig } from '../hooks/useSettingsConnectionConfig'
import { useClearConnectionTestFeedback } from '../hooks/useSettingsDeviceConnection'
import ConfigEditorCard from './ConfigEditorCard'
import DeviceConnectionPanel from './DeviceConnectionPanel'
import { MAA_CONNECTION_PRESETS, MAA_RUNTIME_STARTS, MAA_RUNTIME_STOPS } from '../types'
import type { MaaConnectionConfig, MaaConnectionPreset, MaaRuntimeStart, MaaRuntimeStop } from '../types'

const PRESET_LABELS: Record<MaaConnectionPreset, string> = {
  ADB: 'ADB（通用）',
  MuMuPro: 'MuMuPro（MuMu 模拟器）',
  PlayCover: 'PlayCover（PlayTools）',
  Waydroid: 'Waydroid',
  Androws: 'Androws',
}

const PRESET_OPTIONS = MAA_CONNECTION_PRESETS.map(preset => ({
  value: preset,
  label: PRESET_LABELS[preset],
}))

const RUNTIME_STOP_LABELS: Record<MaaRuntimeStop, string> = {
  never: '不停止',
  onCloseDown: 'CloseDown 后停止',
}

const RUNTIME_STOP_OPTIONS = MAA_RUNTIME_STOPS.map(mode => ({
  value: mode,
  label: RUNTIME_STOP_LABELS[mode],
}))

const RUNTIME_START_LABELS: Record<MaaRuntimeStart, string> = {
  auto: '自动拉起',
  manual: '不自动拉起',
}

const RUNTIME_START_OPTIONS = MAA_RUNTIME_STARTS.map(mode => ({
  value: mode,
  label: RUNTIME_START_LABELS[mode],
}))

export default function ConnectionConfigPanel() {
  const {
    draft: configData,
    update: updateConnectionDraft,
    save: saveConnectionDraft,
    syncState: connectionSyncState,
    error: connectionError,
    dirty: connectionDirty,
    revision: connectionRevision,
    getState: getConnectionState,
    loadError: connectionLoadError,
    loaded: connectionLoaded,
    reload: reloadConnectionConfig,
  } = useSettingsConnectionConfig()
  const clearTestFeedback = useClearConnectionTestFeedback()
  const connectionSaving = connectionSyncState === 'saving'
  const {
    feedback: configFeedback,
    save: saveConnectionConfig,
  } = useConfigDraftPanel({
    label: '连接配置',
    noticeId: SETTINGS_CONFIG_CONNECTION_NOTICE_ID,
    loadError: connectionLoadError,
    syncState: connectionSyncState,
    error: connectionError,
    save: saveConnectionDraft,
  })
  const { flush } = useAutoSave({
    state: {
      loaded: connectionLoaded,
      dirty: connectionDirty,
      saving: connectionSaving,
      revision: connectionRevision,
    },
    getState: () => {
      const current = getConnectionState()
      return {
        loaded: current.loaded,
        dirty: current.dirty,
        saving: current.syncState === 'saving',
        revision: current.revision,
      }
    },
    save: saveConnectionConfig,
    saveBlocked: connectionSyncState === 'failed',
  })

  const updateConnectionConfig = (patch: Partial<MaaConnectionConfig>) => {
    updateConnectionDraft(patch)
  }

  const updateConnectionConfigNow = (patch: Partial<MaaConnectionConfig>) => {
    updateConnectionDraft(patch)
    flush()
  }

  const handleRetrySave = useCallback(() => {
    void saveConnectionConfig()
  }, [saveConnectionConfig])

  // 地址输入变更清除旧测试反馈；不取消在途测试，与迁移前一致。
  const handleAddressChange = (address: string) => {
    updateConnectionConfig({ address })
    clearTestFeedback()
  }

  const showRuntimeOptions = configData.preset === 'Waydroid' || configData.preset === 'PlayCover'

  return (
    <ConfigEditorCard
      feedback={configFeedback}
      onRetryLoad={connectionLoadError ? reloadConnectionConfig : undefined}
      onRetrySave={handleRetrySave}
      onFieldBlur={flush}
    >
      <ConfigFieldInput
        id="connection-adb-path"
        label="ADB 路径"
        value={configData.adb_path}
        onChange={(event) => {
          updateConnectionConfig({ adb_path: event.target.value })
        }}
        disabled={!connectionLoaded}
      />
      <ConfigFieldInput
        id="connection-address"
        label="连接地址"
        value={configData.address}
        onChange={(event) => {
          handleAddressChange(event.target.value)
        }}
        disabled={!connectionLoaded}
      />

      <DeviceConnectionPanel
        adbPath={configData.adb_path}
        address={configData.address}
        disabled={!connectionLoaded}
        onRetrySave={handleRetrySave}
      />

      <ConfigFieldSelect
        id="connection-preset"
        label="连接预设"
        value={configData.preset}
        onValueChange={(value) => {
          updateConnectionConfigNow({ preset: value as MaaConnectionPreset })
        }}
        disabled={!connectionLoaded}
        items={PRESET_OPTIONS}
      />
      {showRuntimeOptions && (
        <>
          <ConfigFieldSelect
            id="connection-runtime-start"
            label="运行时启动"
            value={configData.runtime_start}
            onValueChange={(value) => {
              updateConnectionConfigNow({ runtime_start: value as MaaRuntimeStart })
            }}
            disabled={!connectionLoaded}
            items={RUNTIME_START_OPTIONS}
          />
          <ConfigFieldSelect
            id="connection-runtime-stop"
            label="运行时停止"
            value={configData.runtime_stop}
            onValueChange={(value) => {
              updateConnectionConfigNow({ runtime_stop: value as MaaRuntimeStop })
            }}
            disabled={!connectionLoaded}
            items={RUNTIME_STOP_OPTIONS}
          />
        </>
      )}
      <ConfigFieldSelect
        id="connection-platform-config"
        label="平台配置"
        value={configData.config}
        onValueChange={(value) => {
          updateConnectionConfigNow({ config: value })
        }}
        disabled={!connectionLoaded}
        items={[
          { value: 'CompatMac', label: 'CompatMac (macOS)' },
          { value: 'CompatPOSIXShell', label: 'CompatPOSIXShell (Linux)' },
          { value: 'General', label: 'General (Windows)' },
        ]}
      />
      <SwitchSettingRow
        id="connection-auto-reconnect"
        label="自动重连"
        checked={configData.auto_reconnect !== false}
        onCheckedChange={(checked: boolean) => {
          updateConnectionConfigNow({ auto_reconnect: checked })
        }}
        disabled={!connectionLoaded}
      />
    </ConfigEditorCard>
  )
}
