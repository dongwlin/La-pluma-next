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
        alignRightColumn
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
              <p className="text-xs leading-5 text-tertiary">
                自动更新由服务端每 6 小时检查一次，仅在设备空闲且没有活动 Run 时触发；不再支持自定义时间与 MAA CLI 更新。
              </p>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </section>
  )
}
