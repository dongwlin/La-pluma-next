import { useState } from 'react'
import { ShieldAlert } from 'lucide-react'
import { InlineAlert } from '@/shared/components'
import { Button } from '@/shared/ui/button'
import { Card } from '@/shared/ui/card'
import { Checkbox } from '@/shared/ui/checkbox'
import { Label } from '@/shared/ui/label'

interface GachaGateProps {
  automationAvailable: boolean
  unavailableMessage: string
  onUnlock: () => void
}

export default function GachaGate({
  automationAvailable,
  unavailableMessage,
  onUnlock,
}: GachaGateProps) {
  const [confirmed, setConfirmed] = useState(false)

  return (
    <div className="gacha-gate-wrap">
      <Card className="gacha-gate gap-0 p-0!">
        <div className="gacha-gate-body">
          <div className="gacha-gate-title">
            <ShieldAlert size={20} aria-hidden="true" />
            <h2>抽卡功能需要确认</h2>
          </div>

          <InlineAlert tone="error" title="高风险操作">
            该操作会直接控制当前账号消耗合成玉或寻访凭证进行寻访，可能造成资源消耗且无法撤销。
            请确认已在游戏内选中目标卡池，并自行承担操作风险。
          </InlineAlert>

          <ul className="gacha-gate-list">
            <li>单抽与十连都会真实执行游戏内寻访，不会提供二次游戏内确认。</li>
            <li>MAA 仅执行寻访动作，不会替玩家判断卡池、保底或资源余量。</li>
            <li>执行期间可随时停止，但已经完成的寻访无法撤回。</li>
          </ul>

          <div className="flex min-h-11 items-start gap-2.5">
            <Checkbox
              id="gacha-confirm"
              checked={confirmed}
              disabled={!automationAvailable}
              onCheckedChange={next => setConfirmed(next === true)}
            />
            <Label htmlFor="gacha-confirm" className="min-w-0 text-sm leading-5 font-normal text-foreground">
              我已了解上述风险，确认允许此页面控制当前账号执行抽卡
            </Label>
          </div>

          <div className="gacha-gate-footer">
            <p className="gacha-gate-note">确认仅在当前会话内有效，刷新页面后会重新提示。</p>
            <Button
              type="button"
              className="gacha-primary-action min-h-11"
              disabled={!confirmed || !automationAvailable}
              title={!automationAvailable ? unavailableMessage : undefined}
              onClick={onUnlock}
            >
              同意并解锁
            </Button>
          </div>
        </div>
      </Card>
    </div>
  )
}
