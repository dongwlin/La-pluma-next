import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import { ConfigFieldCheckbox } from './ConfigFieldControls'
import SwitchSettingRow from './SwitchSettingRow'
import { notify } from '@/shared/notifications'
import { useSettingsAutoUpdate } from '../hooks/useSettingsAutoUpdate'
import type { AutoUpdateConfig } from '../types'

export default function AutoUpdateConfigPanel() {
  const shouldReduceMotion = useReducedMotion()
  const {
    draft: autoUpdate,
    update: updateAutoUpdate,
    flush,
  } = useSettingsAutoUpdate(notify)

  const applyUpdate = (patch: Partial<AutoUpdateConfig>) => {
    updateAutoUpdate(patch)
    flush()
  }

  return (
    <section className="min-w-0" onBlur={flush}>
      <SwitchSettingRow
        id="auto-update-enabled"
        label="自动更新"
        checked={autoUpdate.enabled}
        onCheckedChange={checked => applyUpdate({ enabled: checked })}
      />

      <AnimatePresence initial={false}>
        {autoUpdate.enabled && (
          <motion.div
            initial={shouldReduceMotion ? { opacity: 0 } : { opacity: 0, y: -6 }}
            animate={{ opacity: 1, y: 0 }}
            exit={shouldReduceMotion ? { opacity: 0 } : { opacity: 0, y: -6 }}
            transition={{ duration: shouldReduceMotion ? 0.12 : 0.2 }}
          >
            <div className="mt-3.5 flex flex-col gap-3.5">
              <ConfigFieldCheckbox
                id="auto-update-core"
                checked={autoUpdate.updateCore}
                onCheckedChange={(checked: boolean) => applyUpdate({ updateCore: checked })}
                label="更新 MaaCore"
              />
              <ConfigFieldCheckbox
                id="auto-update-resource"
                checked={autoUpdate.updateResource}
                onCheckedChange={(checked: boolean) => applyUpdate({ updateResource: checked })}
                label="更新游戏资源"
              />
              <SwitchSettingRow
                id="auto-update-warn-on-failure"
                label="更新失败时通知"
                checked={autoUpdate.warnOnFailure}
                onCheckedChange={(checked: boolean) => applyUpdate({ warnOnFailure: checked })}
              />
              <p className="text-xs leading-5 text-tertiary">
                自动更新由服务端每 6 小时检查一次，仅在设备空闲且没有活动 Run 时触发；更新 MaaCore 时会同步更新游戏资源。组件更新失败时，若开启“更新失败时通知”，会向已启用的通知渠道发送提醒。
              </p>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </section>
  )
}
