import { useCallback, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import {
  createExecutionProfileForName,
  deleteExecutionProfileForId,
  renameExecutionProfile,
  switchExecutionProfile,
  type DeleteExecutionProfileCommandOptions,
  type ExecutionProfileCommandResult,
} from '../model/commands'

export interface ExecutionProfileActions {
  readonly switchingProfileId: string | null
  readonly creating: boolean
  readonly renaming: boolean
  readonly deleting: boolean
  readonly switchProfile: (profileId: string) => Promise<ExecutionProfileCommandResult>
  readonly createProfile: (name: string) => Promise<ExecutionProfileCommandResult>
  readonly renameProfile: (profileId: string, name: string) => Promise<ExecutionProfileCommandResult>
  readonly deleteProfile: (
    profileId: string,
    options?: DeleteExecutionProfileCommandOptions,
  ) => Promise<ExecutionProfileCommandResult>
}

export function useExecutionProfileActions(): ExecutionProfileActions {
  const client = useQueryClient()
  const [switchingProfileId, setSwitchingProfileId] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)
  const [renaming, setRenaming] = useState(false)
  const [deleting, setDeleting] = useState(false)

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

  const renameProfile = useCallback(async (profileId: string, name: string) => {
    setRenaming(true)
    try {
      return await renameExecutionProfile(client, profileId, name)
    } finally {
      setRenaming(false)
    }
  }, [client])

  const deleteProfile = useCallback(async (
    profileId: string,
    options: DeleteExecutionProfileCommandOptions = {},
  ) => {
    setDeleting(true)
    try {
      return await deleteExecutionProfileForId(client, profileId, options)
    } finally {
      setDeleting(false)
    }
  }, [client])

  return {
    switchingProfileId,
    creating,
    renaming,
    deleting,
    switchProfile,
    createProfile,
    renameProfile,
    deleteProfile,
  }
}
