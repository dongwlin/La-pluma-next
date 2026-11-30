import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { useAutomationAvailability } from '@/features/runtime-status'
import { PreviewSessionContext } from '../hooks/previewSessionContext'
import { usePreviewSessionOwner } from '../hooks/usePreviewSessionOwner'
import { usePreviewSnapshotOwner } from '../hooks/usePreviewSnapshotOwner'
import { usePreviewInfrastructure } from '../hooks/usePreviewInfrastructure'

/** Keeps media and snapshot sampling alive while workspace views change. */
export function PreviewSessionProvider({ children }: { children: ReactNode }) {
  const { isAvailable } = useAutomationAvailability()
  const activeVideoRef = useRef<HTMLVideoElement | null>(null)
  const [previewPoster, setPreviewPoster] = useState<string | null>(null)
  const infrastructure = usePreviewInfrastructure()
  const session = usePreviewSessionOwner({
    videoRef: activeVideoRef,
    deviceId: 'mumu-la-pluma',
    signalingUrl: '/webrtc-signaling',
    automationAvailable: isAvailable,
    infrastructureBusy: infrastructure.view.infrastructureLoading !== null && infrastructure.view.infrastructureLoading !== 'preview',
    connectionPath: 'auto',
    ipPreference: 'ipv4',
    startInfrastructure: infrastructure.start,
    cancelInfrastructure: infrastructure.cancel,
  })
  const snapshot = usePreviewSnapshotOwner(isAvailable)
  const mediaStream = session.mediaStream

  useEffect(() => {
    setPreviewPoster(null)
  }, [mediaStream])

  const capturePreviewPoster = useCallback((video: HTMLVideoElement) => {
    if (video.readyState < 2 || !video.videoWidth || !video.videoHeight) return
    const canvas = document.createElement('canvas')
    canvas.width = video.videoWidth
    canvas.height = video.videoHeight
    const context = canvas.getContext('2d')
    if (!context) return
    try {
      context.drawImage(video, 0, 0)
      setPreviewPoster(canvas.toDataURL('image/jpeg', 0.85))
    } catch {
      return
    }
  }, [])

  return (
    <PreviewSessionContext value={{ session, snapshot, activeVideoRef, infrastructure, previewPoster, capturePreviewPoster }}>
      {children}
    </PreviewSessionContext>
  )
}
