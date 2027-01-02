import { useEffect, useRef, useState } from 'react'
import { Button } from '@/shared/ui/button'
import {
  dismissNotice,
  notify,
  SETTINGS_CONFIG_CONNECTION_NOTICE_ID,
  SETTINGS_CONNECTION_TEST_NOTICE_ID,
} from '@/shared/notifications'
import DeviceConnectionDialog from './DeviceConnectionDialog'
import { useSettingsDeviceConnection } from '../hooks/useSettingsDeviceConnection'
import type { ConnectionTestState, DiscoveredDevice } from '../model/deviceConnection'

export interface DeviceConnectionPanelProps {
  /** 点击时取最新草稿，而不是面板挂载时的副本。 */
  readonly adbPath: string
  readonly address: string
  /** 首次读取被采纳前不写入草稿，选择设备入口保持禁用。 */
  readonly disabled?: boolean
  readonly onRetrySave?: () => void
}

export default function DeviceConnectionPanel({
  adbPath,
  address,
  disabled = false,
  onRetrySave,
}: DeviceConnectionPanelProps) {
  const {
    discovery: deviceDiscovery,
    test: connectionTest,
    discover: discoverDevices,
    cancelDiscovery,
    testConnection,
    selectDevice: selectDiscoveredDevice,
  } = useSettingsDeviceConnection()
  const [discoveryOpen, setDiscoveryOpen] = useState(false)
  const lastNotifiedTestRef = useRef<ConnectionTestState | null>(null)
  const retrySaveRef = useRef<(() => void) | null>(null)
  const hasRetrySave = Boolean(onRetrySave)
  const discoveringDevices = deviceDiscovery.phase === 'running'
  const testingConnection = connectionTest.phase === 'running'

  useEffect(() => {
    retrySaveRef.current = onRetrySave ?? null
  }, [onRetrySave])

  useEffect(() => {
    if (connectionTest.phase === 'running') {
      if (connectionTest.draftSaved) dismissNotice(SETTINGS_CONFIG_CONNECTION_NOTICE_ID)
      return
    }
    if (connectionTest.phase === 'cancelled') {
      dismissNotice(SETTINGS_CONNECTION_TEST_NOTICE_ID)
      if (connectionTest.draftSaved) dismissNotice(SETTINGS_CONFIG_CONNECTION_NOTICE_ID)
      return
    }
    if (connectionTest.phase !== 'succeeded' && connectionTest.phase !== 'failed') return
    if (lastNotifiedTestRef.current === connectionTest) return
    lastNotifiedTestRef.current = connectionTest
    if (!connectionTest.message) return
    if (connectionTest.failureStage === 'save') {
      dismissNotice(SETTINGS_CONNECTION_TEST_NOTICE_ID)
      notify(
        connectionTest.message,
        'error',
        {
          id: SETTINGS_CONFIG_CONNECTION_NOTICE_ID,
          ...(hasRetrySave
            ? {
                action: {
                  label: '重试保存',
                  onClick: () => {
                    retrySaveRef.current?.()
                  },
                },
              }
            : {}),
        },
      )
      return
    }
    if (connectionTest.draftSaved) dismissNotice(SETTINGS_CONFIG_CONNECTION_NOTICE_ID)
    notify(
      connectionTest.message,
      connectionTest.success ? 'success' : 'error',
      { id: SETTINGS_CONNECTION_TEST_NOTICE_ID },
    )
  }, [connectionTest, hasRetrySave])

  const dismissConnectionTestNotice = () => {
    dismissNotice(SETTINGS_CONNECTION_TEST_NOTICE_ID)
  }

  const openDiscovery = () => {
    setDiscoveryOpen(true)
    discoverDevices(adbPath)
  }

  const closeDiscovery = () => {
    cancelDiscovery()
    setDiscoveryOpen(false)
  }

  const handleUseDiscoveredDevice = (device: DiscoveredDevice) => {
    dismissConnectionTestNotice()
    selectDiscoveredDevice(device)
    closeDiscovery()
  }

  const handleTestConnection = () => {
    dismissConnectionTestNotice()
    testConnection(adbPath, address)
  }

  return (
    <section className="min-w-0" aria-label="设备查找与连接测试">
      <div className="flex min-h-11 flex-wrap items-center justify-between gap-3.5">
        <div className="min-w-0">
          <h3 className="text-sm font-medium whitespace-nowrap text-foreground">设备连接</h3>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="secondary"
            size="sm"
            disabled={disabled || discoveringDevices}
            aria-busy={discoveringDevices || undefined}
            onClick={openDiscovery}
            className="shrink-0"
          >
            查找设备
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={disabled || testingConnection}
            aria-busy={testingConnection || undefined}
            onClick={handleTestConnection}
            className="shrink-0"
          >
            测试连接
          </Button>
        </div>
      </div>

      <DeviceConnectionDialog
        open={discoveryOpen}
        onOpenChange={(open) => {
          if (!open) closeDiscovery()
        }}
        discovery={deviceDiscovery}
        disabled={disabled}
        testing={testingConnection}
        onDiscover={() => discoverDevices(adbPath)}
        onSelectDevice={handleUseDiscoveredDevice}
      />
    </section>
  )
}
