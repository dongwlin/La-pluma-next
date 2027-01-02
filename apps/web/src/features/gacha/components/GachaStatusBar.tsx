import { LoaderCircle } from 'lucide-react'
import { Badge } from '@/shared/ui/badge'
import { Card } from '@/shared/ui/card'
import type { GachaDeviceStatus } from '../types'

interface GachaStatusBarProps {
  tip: string
  pullCount: number
  device: GachaDeviceStatus | null
  deviceLoading: boolean
  deviceError: string | null
  isRunning: boolean
  isStopping: boolean
}

function describeDevice({
  device,
  loading,
  error,
}: {
  device: GachaDeviceStatus | null
  loading: boolean
  error: string | null
}) {
  if (loading && !device) {
    return { tone: 'unknown', text: '正在读取设备状态' }
  }
  if (!device) {
    return { tone: 'unknown', text: error ? '设备状态未知' : '设备未连接' }
  }
  if (device.corePoisoned || error) {
    return { tone: 'danger', text: '设备连接异常' }
  }
  if (device.connected && device.coreConnected) {
    return { tone: 'connected', text: '设备已连接' }
  }
  if (!device.coreAvailable) {
    return { tone: 'danger', text: 'Core 不可用' }
  }
  return { tone: 'disconnected', text: '设备未连接' }
}

export default function GachaStatusBar({
  tip,
  pullCount,
  device,
  deviceLoading,
  deviceError,
  isRunning,
  isStopping,
}: GachaStatusBarProps) {
  const deviceStatus = describeDevice({ device, loading: deviceLoading, error: deviceError })
  const runLabel = isRunning ? (isStopping ? '正在停止' : '运行中') : null

  return (
    <Card className="gacha-statusbar gap-0 p-0!">
      <div className="gacha-statusbar-inner">
        <div className="gacha-status-device" title={device?.address || undefined}>
          <span className={`gacha-status-dot is-${deviceStatus.tone}`} aria-hidden="true" />
          <span role="status">{deviceStatus.text}</span>
          {deviceLoading && device && (
            <LoaderCircle size={14} className="animate-spin text-muted-foreground" aria-hidden="true" />
          )}
        </div>

        <p className="gacha-status-tip">{tip}</p>

        <div className="gacha-status-meta">
          {runLabel && <Badge variant="ghost" className="brand-chip">{runLabel}</Badge>}
          <span className="gacha-meta">本次会话抽卡计数 {pullCount}</span>
        </div>
      </div>
    </Card>
  )
}
