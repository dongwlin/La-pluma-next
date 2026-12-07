import { useCallback, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  createExecutionProfileForName,
  switchExecutionProfile,
  type ExecutionProfileCommandResult,
} from '../model/commands'

export interface ExecutionProfileActions {
  readonly switchingProfileId: string | null
  readonly creating: boolean
  readonly switchProfile: (profileId: string) => Promise<ExecutionProfileCommandResult>
  readonly createProfile: (name: string) => Promise<ExecutionProfileCommandResult>
}

export function useExecutionProfileActions(): ExecutionProfileActions {
  const client = useQueryClient()
  const [switchingProfileId, setSwitchingProfileId] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)

  const switchProfile = useCallback(async (profileId: string) => {
    setSwitchingProfileId(profileId)
    try {
      return await switchExecutionProfile(client, profileId)
    } finally {
      setSwitchingProfileId(null)
    }
  }, [client])

  const createProfile = useCallback(async (name: string) => {
    setCreating(true)
    try {
      return await createExecutionProfileForName(client, name)
    } finally {
      setCreating(false)
    }
  }, [client])

  return { switchingProfileId, creating, switchProfile, createProfile }
}
