import { useEffect, useMemo, useRef, useState } from 'react'
import { notify } from '@/shared/notifications'
import { useCurrentExecutionProfileId } from '@/features/execution-profiles'
import { useAutomationAvailability } from '@/features/runtime-status'
import { DeviceMonitorLayout } from '@/features/device-mirror'
import { InlineAlert } from '@/shared/components'
import { buildMiniGameSubmission, validateMiniGameParams, DEFAULT_MINI_GAME_PARAMS } from '../model/miniGameParams'
import { MINI_GAME_CATEGORY_LABELS } from '../model/miniGameCatalog'
import { readMiniGameEntryIdFromRun } from '../model/runTarget'
import { useMiniGameExecution } from '../hooks/useMiniGameExecution'
import { useMiniGameCatalog } from '../hooks/useMiniGameCatalog'
import type { MiniGameFieldError, MiniGameParamsState } from '../types'
import MiniGameParamsPanel from './MiniGameParamsPanel'
import MiniGameProgressPanel from './MiniGameProgressPanel'
import MiniGameTaskHeader from './MiniGameTaskHeader'
import MiniGameTaskList from './MiniGameTaskList'
import MiniGameTips from './MiniGameTips'

function createDefaultParams(): MiniGameParamsState {
  return {
    secretFront: { ...DEFAULT_MINI_GAME_PARAMS.secretFront },
    stronghold: { ...DEFAULT_MINI_GAME_PARAMS.stronghold },
    reclamation: { ...DEFAULT_MINI_GAME_PARAMS.reclamation },
    eventShop: { ...DEFAULT_MINI_GAME_PARAMS.eventShop },
    yellowTicket: { ...DEFAULT_MINI_GAME_PARAMS.yellowTicket },
    autoRaisePotential: { ...DEFAULT_MINI_GAME_PARAMS.autoRaisePotential },
  }
}

export default function MiniGameWorkspace() {
  const profileId = useCurrentExecutionProfileId()
  const { isAvailable: automationAvailable, unavailableMessage } = useAutomationAvailability()
  const execution = useMiniGameExecution({ notify, profileId })
  const { entries, clientType, failureMessage, loading, retry } = useMiniGameCatalog(profileId)
  const [selectedEntryId, setSelectedEntryId] = useState('MiniGame@SecretFront')
  const [params, setParams] = useState<MiniGameParamsState>(createDefaultParams)
  const [fieldError, setFieldError] = useState<MiniGameFieldError | null>(null)
  const buttonRef = useRef<HTMLButtonElement>(null)
  const locked = execution.isRunning || execution.isSubmitting

  const selectedEntry = useMemo(
    () => entries.find(entry => entry.id === selectedEntryId) ?? entries[0] ?? null,
    [entries, selectedEntryId],
  )

  useEffect(() => {
    if (!execution.isRunning || !execution.trackedRun) return
    const entryId = readMiniGameEntryIdFromRun(execution.trackedRun, entries)
    if (entryId) setSelectedEntryId(entryId)
  }, [entries, execution.isRunning, execution.trackedRun])

  useEffect(() => {
    if (fieldError) document.getElementById(`minigame-param-${fieldError.key}`)?.focus()
  }, [fieldError])

  if (!selectedEntry) {
    return (
      <div className="minigame-empty">
        <InlineAlert tone="warning" title="小游戏条目暂不可用" onRetry={retry} retrying={loading}>
          请稍后重试加载牛杂条目
        </InlineAlert>
      </div>
    )
  }

  const handleExecute = async () => {
    if (locked) return
    const error = validateMiniGameParams(selectedEntry, params)
    if (error) {
      setFieldError(error)
      return
    }
    setFieldError(null)
    const submission = buildMiniGameSubmission(selectedEntry, params, clientType)
    if (!submission) return
    await execution.execute({ type: submission.type, params: submission.params, taskName: submission.name })
  }

  return (
    <DeviceMonitorLayout variant="standard">
      <div className="minigame-layout">
        <MiniGameTaskList
          entries={entries}
          selectedEntryId={selectedEntry.id}
          locked={locked}
          onSelect={(entryId) => {
            if (locked) return
            setFieldError(null)
            setSelectedEntryId(entryId)
          }}
        />

        <div className="minigame-main" data-monitor-area="main">
          <MiniGameTaskHeader
            entry={selectedEntry}
            categoryLabel={MINI_GAME_CATEGORY_LABELS[selectedEntry.category]}
            isRunning={execution.isRunning}
            isStopping={execution.isStopping}
            isSubmitting={execution.isSubmitting}
            automationAvailable={automationAvailable}
            unavailableMessage={unavailableMessage}
            buttonRef={buttonRef}
            onExecute={() => void handleExecute()}
            onStop={() => void execution.stop()}
          />

          {failureMessage && (
            <InlineAlert tone="warning" title="当期活动条目可能不是最新" onRetry={retry} retrying={loading}>
              {failureMessage}
            </InlineAlert>
          )}

          <MiniGameParamsPanel
            entry={selectedEntry}
            params={params}
            clientType={clientType}
            disabled={locked}
            fieldError={fieldError}
            onChange={(next) => {
              setFieldError(null)
              setParams(next)
            }}
          />

          <MiniGameTips entry={selectedEntry} params={params} />

          <MiniGameProgressPanel
            run={execution.trackedRun}
            lastRun={execution.lastRun}
            hasSnapshot={execution.hasSnapshot}
            resolvingIdentity={execution.resolvingIdentity}
            taskName={execution.trackedRunLabel}
            onStop={() => void execution.stop()}
            isStopping={execution.isStopping}
          />
        </div>
      </div>
    </DeviceMonitorLayout>
  )
}
