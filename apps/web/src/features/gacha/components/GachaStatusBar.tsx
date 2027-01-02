import { Badge } from '@/shared/ui/badge'
import { Card } from '@/shared/ui/card'

interface GachaStatusBarProps {
  tip: string
  pullCount: number
  isRunning: boolean
  isStopping: boolean
}

export default function GachaStatusBar({
  tip,
  pullCount,
  isRunning,
  isStopping,
}: GachaStatusBarProps) {
  const runLabel = isRunning ? (isStopping ? '正在停止' : '运行中') : null

  return (
    <Card className="gacha-statusbar gap-0 p-0!">
      <div className="gacha-statusbar-inner">
        <p className="gacha-status-tip">{tip}</p>
        <div className="gacha-status-meta">
          {runLabel && <Badge variant="ghost" className="brand-chip">{runLabel}</Badge>}
          <span className="gacha-meta">本次会话抽卡计数 {pullCount}</span>
        </div>
      </div>
    </Card>
  )
}
