import { useEffect, useState } from 'react'
import { LoaderCircle } from 'lucide-react'
import { notify } from '@/shared/notifications'
import { useCurrentExecutionProfileId } from '@/features/execution-profiles'
import { useAutomationAvailability } from '@/features/runtime-status'
import { DeviceMonitorPanel } from '@/features/device-mirror'
import { ConfirmAlertDialog, InlineAlert } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import { buildGachaSubmission, GACHA_INIT_TIP, gachaTipAt } from '../model/gachaContent'
import { useGachaExecution } from '../hooks/useGachaExecution'
import { useGachaDeviceStatus } from '../hooks/useGachaDeviceStatus'
import GachaGate from './GachaGate'
import GachaStatusBar from './GachaStatusBar'

type PendingPull = 'once' | 'ten' | null

export default function GachaWorkspace() {
  const profileId = useCurrentExecutionProfileId()
  const { isAvailable: automationAvailable, unavailableMessage } = useAutomationAvailability()
  const execution = useGachaExecution({ notify, profileId })
  const [unlocked, setUnlocked] = useState(false)
  const [pullCount, setPullCount] = useState(0)
  const [pendingPull, setPendingPull] = useState<PendingPull>(null)
  const [confirmTenOpen, setConfirmTenOpen] = useState(false)
  const [tipIndex, setTipIndex] = useState(0)

  const activeGachaRun = execution.isRunning
  const accessible = unlocked || activeGachaRun
  const device = useGachaDeviceStatus(accessible)

  useEffect(() => {
    setUnlocked(false)
  }, [profileId])

  useEffect(() => {
    if (!activeGachaRun) return
    const timer = window.setInterval(() => setTipIndex(index => index + 1), 5_000)
    return () => window.clearInterval(timer)
  }, [activeGachaRun])

  const runErrorMessage = execution.trackedRun
    && (execution.trackedRun.state === 'failed' || execution.trackedRun.state === 'interrupted')
    ? execution.trackedRun.error?.message ?? '抽卡执行失败'
    : null
  const currentTip = runErrorMessage
    ?? (!automationAvailable ? unavailableMessage : activeGachaRun ? gachaTipAt(tipIndex) : GACHA_INIT_TIP)

  const pullDisabled = !automationAvailable || execution.isRunning || execution.isSubmitting || pendingPull !== null
  const handlePull = async (once: boolean) => {
    if (pullDisabled) return false
    setPendingPull(once ? 'once' : 'ten')
    try {
      const submission = buildGachaSubmission(once)
      const accepted = await execution.execute({
        type: submission.type,
        params: submission.params,
        taskName: submission.name,
      })
      if (accepted) setPullCount(count => count + (once ? 1 : 10))
      return accepted
    } finally {
      setPendingPull(null)
    }
  }

  if (!accessible) {
    return (
      <GachaGate
        automationAvailable={automationAvailable}
        unavailableMessage={unavailableMessage}
        onUnlock={() => {
          if (automationAvailable) setUnlocked(true)
        }}
      />
    )
  }

  return (
    <div className="gacha-workspace">
      <GachaStatusBar
        tip={currentTip}
        pullCount={pullCount}
        device={device.device}
        deviceLoading={device.loading}
        deviceError={device.error}
        isRunning={execution.isRunning}
        isStopping={execution.isStopping}
      />

      {!automationAvailable && (
        <InlineAlert tone="warning" title="自动化服务不可用">{unavailableMessage}</InlineAlert>
      )}

      {runErrorMessage && (
        <InlineAlert tone="error" title="抽卡执行错误">{runErrorMessage}</InlineAlert>
      )}

      <div className="gacha-stage-row">
        <Card className="gacha-actions gap-0 p-0!">
          <div className="gacha-action-inner">
            <Button
              type="button"
              variant="secondary"
              className="gacha-action min-h-11"
              disabled={pullDisabled}
              aria-busy={pendingPull === 'once' || undefined}
              onClick={() => void handlePull(true)}
            >
              {pendingPull === 'once'
                ? <><LoaderCircle className="animate-spin" data-icon="inline-start" aria-hidden="true" />单抽中</>
                : '单抽'}
            </Button>
            <Button
              type="button"
              variant="default"
              className="gacha-action min-h-11"
              disabled={pullDisabled}
              aria-busy={pendingPull === 'ten' || undefined}
              onClick={() => setConfirmTenOpen(true)}
            >
              {pendingPull === 'ten'
                ? <><LoaderCircle className="animate-spin" data-icon="inline-start" aria-hidden="true" />十连中</>
                : '十连'}
            </Button>
            <Button
              type="button"
              variant={execution.isRunning ? 'destructive' : 'secondary'}
              className="gacha-action min-h-11"
              disabled={!execution.isRunning || execution.isStopping}
              aria-busy={execution.isStopping || undefined}
              onClick={() => void execution.stop()}
            >
              {execution.isStopping
                ? <><LoaderCircle className="animate-spin" data-icon="inline-start" aria-hidden="true" />正在停止</>
                : '停止'}
            </Button>
          </div>
        </Card>

        <div className="gacha-stage">
          <DeviceMonitorPanel className="gacha-monitor" />
        </div>
      </div>

      <ConfirmAlertDialog
        isOpen={confirmTenOpen}
        onClose={() => setConfirmTenOpen(false)}
        onConfirm={async () => { await handlePull(false) }}
        title="确认十连寻访"
        message="将执行一次十连寻访，直接消耗当前账号的合成玉或寻访凭证。操作不可撤销，请确认卡池与资源余量后继续。"
        confirmText="确认十连"
        cancelText="取消"
        variant="danger"
      />
    </div>
  )
}
