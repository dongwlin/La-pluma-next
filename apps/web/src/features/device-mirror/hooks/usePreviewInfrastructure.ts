import { useState, useEffect, useCallback, useRef } from 'react'
import { getErrorMessage } from '@/shared/api'
import { closePreviewSession, createPreviewSession, getWebrtcStatus } from '../api'
import { DEFAULT_PREVIEW_DEVICE_ID } from '../constants'
import type { PreviewScrcpyOptions, PreviewSessionAnswer, WebrtcStatusData } from '../types'
import { useAutomationAvailability } from '@/features/runtime-status'
import { useCurrentExecutionProfileId } from '@/features/execution-profiles'
import { usePageVisible } from '@/shared/hooks/usePageVisible'

export function usePreviewInfrastructure() {
  const { isAvailable: automationAvailable, unavailableMessage } = useAutomationAvailability()
  const profileId = useCurrentExecutionProfileId()
  const pageVisible = usePageVisible()
  const [webrtcStatus, setWebrtcStatus] = useState<WebrtcStatusData | null>(null)
  const [webrtcStatusState, setWebrtcStatusState] = useState<'loading' | 'ready' | 'error'>('loading')
  const [webrtcStatusError, setWebrtcStatusError] = useState<string | null>(null)
  const [webrtcLoading, setWebrtcLoading] = useState<string | null>(null)
  const [webrtcActionError, setWebrtcActionError] = useState<string | null>(null)
  const operationInFlightRef = useRef<string | null>(null)
  const statusRequestRevisionRef = useRef(0)
  const mountedRef = useRef(true)
  const actionRevisionRef = useRef(0)
  const previousAvailabilityRef = useRef(automationAvailable)
  const previousVisibilityRef = useRef(pageVisible)

  const refreshWebrtcStatus = useCallback(async () => {
    const revision = ++statusRequestRevisionRef.current
    try {
      const result = await getWebrtcStatus(profileId || undefined)
      if (!result.success || !result.data) throw new Error(getErrorMessage(result))
      if (!mountedRef.current || revision !== statusRequestRevisionRef.current) return false
      setWebrtcStatus(result.data)
      setWebrtcStatusState('ready')
      setWebrtcStatusError(null)
      return true
    } catch (error) {
      if (!mountedRef.current || revision !== statusRequestRevisionRef.current) return false
      setWebrtcStatusState('error')
      setWebrtcStatusError(error instanceof Error ? error.message : '无法读取预览服务状态')
      return false
    }
  }, [profileId])

  useEffect(() => {
    mountedRef.current = true
    if (!operationInFlightRef.current) {
      setWebrtcLoading(null)
      void refreshWebrtcStatus()
    }
    return () => {
      mountedRef.current = false
      statusRequestRevisionRef.current += 1
      actionRevisionRef.current += 1
      operationInFlightRef.current = null
    }
  }, [refreshWebrtcStatus])

  useEffect(() => {
    const backendRecovered = !previousAvailabilityRef.current && automationAvailable
    const becameVisible = !previousVisibilityRef.current && pageVisible
    previousAvailabilityRef.current = automationAvailable
    previousVisibilityRef.current = pageVisible
    if (!pageVisible || (!backendRecovered && !becameVisible) || operationInFlightRef.current) return
    void refreshWebrtcStatus()
  }, [automationAvailable, pageVisible, refreshWebrtcStatus])

  const cancelWebrtcStartup = useCallback(() => {
    if (operationInFlightRef.current !== 'preview') return
    actionRevisionRef.current += 1
    statusRequestRevisionRef.current += 1
    operationInFlightRef.current = null
    if (mountedRef.current) setWebrtcLoading(null)
  }, [])

  const startPreviewSession = useCallback(async (
    offerSdp: string,
    options: PreviewScrcpyOptions,
    signal?: AbortSignal,
  ): Promise<PreviewSessionAnswer> => {
    if (operationInFlightRef.current) throw new Error('实时预览启动操作正在进行')
    if (!automationAvailable) {
      setWebrtcActionError(unavailableMessage)
      throw new Error(unavailableMessage)
    }
    if (!profileId) {
      const message = '请先创建并选择执行配置'
      setWebrtcActionError(message)
      throw new Error(message)
    }
    const actionRevision = ++actionRevisionRef.current
    operationInFlightRef.current = 'preview'
    statusRequestRevisionRef.current += 1
    setWebrtcLoading('preview')
    setWebrtcActionError(null)
    try {
      const result = await createPreviewSession(profileId, DEFAULT_PREVIEW_DEVICE_ID, options, offerSdp, signal)
      if (!result.success || !result.data) throw new Error(getErrorMessage(result))
      if (!mountedRef.current || signal?.aborted || actionRevision !== actionRevisionRef.current) {
        closePreviewSession(result.data.sessionId)
        throw new DOMException('Aborted', 'AbortError')
      }
      void refreshWebrtcStatus()
      return result.data
    } catch (error) {
      if (!mountedRef.current || signal?.aborted || actionRevision !== actionRevisionRef.current) throw error
      setWebrtcActionError(error instanceof Error ? error.message : '无法启动实时预览')
      throw error
    } finally {
      if (actionRevision === actionRevisionRef.current) {
        operationInFlightRef.current = null
        if (mountedRef.current) setWebrtcLoading(null)
      }
    }
  }, [automationAvailable, profileId, refreshWebrtcStatus, unavailableMessage])

  return {
    start: startPreviewSession,
    cancel: cancelWebrtcStartup,
    view: {
      automationAvailable,
      automationUnavailableMessage: unavailableMessage,
      infrastructureStatus: webrtcStatus,
      infrastructureStatusState: webrtcStatusState,
      infrastructureLoading: webrtcLoading,
      infrastructureError: webrtcActionError || webrtcStatusError,
      onRefreshInfrastructure: () => { void refreshWebrtcStatus() },
    },
  }
}
