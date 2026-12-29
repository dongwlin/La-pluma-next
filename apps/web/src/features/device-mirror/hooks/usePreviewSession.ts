import { useCallback, useLayoutEffect, useRef, useState, type RefObject } from 'react'
import { usePreviewSessionContext } from './previewSessionContext'

interface Options {
  videoRef: RefObject<HTMLVideoElement | null>
}

/** Workspace views attach media; the provider alone owns connection lifetime. */
export function usePreviewSession({ videoRef }: Options) {
  const { session, activeVideoRef, previewPoster, capturePreviewPoster } = usePreviewSessionContext()
  const stream = session.mediaStream
  const currentStreamRef = useRef(stream)
  currentStreamRef.current = stream
  const [posterVisible, setPosterVisible] = useState(false)

  useLayoutEffect(() => {
    const video = videoRef.current
    if (!video) return
    activeVideoRef.current = video
    video.srcObject = stream
    if (!stream) {
      setPosterVisible(false)
      return () => {
        if (activeVideoRef.current === video) activeVideoRef.current = null
        video.srcObject = null
      }
    }
    setPosterVisible(video.readyState < 2 || video.videoWidth === 0)
    void video.play().catch(() => {})
    const markFrameReady = () => setPosterVisible(false)
    video.addEventListener('loadeddata', markFrameReady)
    const frameCallback = video.requestVideoFrameCallback?.(markFrameReady)
    return () => {
      video.removeEventListener('loadeddata', markFrameReady)
      if (frameCallback !== undefined) video.cancelVideoFrameCallback?.(frameCallback)
      if (video.srcObject === currentStreamRef.current) capturePreviewPoster(video)
      if (activeVideoRef.current === video) activeVideoRef.current = null
      video.srcObject = null
    }
  }, [activeVideoRef, capturePreviewPoster, stream, videoRef])

  const capturePoster = useCallback(() => {
    if (videoRef.current) capturePreviewPoster(videoRef.current)
  }, [capturePreviewPoster, videoRef])

  return {
    ...session,
    poster: session.mode === 'live' && stream && posterVisible ? previewPoster : null,
    capturedPoster: previewPoster,
    capturePoster,
  }
}
