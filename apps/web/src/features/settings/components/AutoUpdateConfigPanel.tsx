import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import { ConfigFieldCheckbox, ConfigFieldInput } from './ConfigFieldControls'
import SwitchSettingRow from './SwitchSettingRow'
import { notify } from '@/shared/notifications'
import { useSettingsAutoUpdate } from '../hooks/useSettingsAutoUpdate'
import {
  AUTO_UPDATE_INTERVAL_MINUTES_MAX,
  AUTO_UPDATE_INTERVAL_MINUTES_MIN,
  normalizeAutoUpdateIntervalMinutes,
} from '../model/configNormalization'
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
              <ConfigFieldInput
                id="auto-update-interval"
                label="检查间隔（分钟）"
                type="number"
                min={AUTO_UPDATE_INTERVAL_MINUTES_MIN}
                max={AUTO_UPDATE_INTERVAL_MINUTES_MAX}
                step={1}
                value={autoUpdate.intervalMinutes}
                onChange={(event) => {
                  updateAutoUpdate({
                    intervalMinutes: normalizeAutoUpdateIntervalMinutes(Number.parseInt(event.target.value, 10)),
                  })
                }}
              />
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
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </section>
  )
}
