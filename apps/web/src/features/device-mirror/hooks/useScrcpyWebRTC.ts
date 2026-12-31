import { useCallback, useEffect, useRef, useState } from 'react'
import { getErrorMessage } from '@/shared/api'
import { closePreviewSession, createPreviewSession } from '../api'
import { createTouchInput } from '../model/touchInput'
export { getRenderedVideoGeometry, isPointInsideRenderedVideo, isTouchMoveBackpressured } from '../model/touchInput'
import { sampleWebRTCStats, type WebRTCStatsCounters, type WebRTCStatsMetrics } from '../model/webrtcStats'
import { DEFAULT_PREVIEW_DEVICE_ID, DEFAULT_SCRCPY_OPTIONS } from '../constants'
import type { PreviewScrcpyOptions, PreviewSessionAnswer } from '../types'

export type WebRTCStatus = 'idle' | 'connecting' | 'connecting_webrtc' | 'connected' | 'disconnected' | 'error'

const WEBRTC_MEDIA_TIMEOUT_MS = 20000
const ICE_GATHERING_TIMEOUT_MS = 4000
const DISCONNECT_GRACE_MS = 4000
const INPUT_CHANNEL_BACKPRESSURE_BYTES = 16 * 1024

interface UseScrcpyWebRTCOptions {
  deviceId?: string
  profileId?: string
  videoRef: React.RefObject<HTMLVideoElement | null>
  scrcpyOptions?: PreviewScrcpyOptions
  statsEnabled?: boolean
  startSession?: (offerSdp: string, options: PreviewScrcpyOptions, signal?: AbortSignal) => Promise<PreviewSessionAnswer>
}

interface VideoStats extends WebRTCStatsMetrics {
  width: number
  height: number
  videoReadyState: number
  videoLive: boolean
  iceState: RTCIceConnectionState | 'unknown'
  peerState: RTCPeerConnectionState | 'unknown'
  signalingState: RTCSignalingState | 'unknown'
  inputReady: boolean
}

function parseSessionErrorMessage(data: unknown): string | null {
  if (typeof data !== 'string') return null
  try {
    const parsed: unknown = JSON.parse(data)
    if (typeof parsed !== 'object' || parsed === null) return null
    const payload = parsed as { type?: unknown; message?: unknown }
    if (payload.type !== 'error') return null
    return typeof payload.message === 'string' && payload.message ? payload.message : '实时预览连接异常'
  } catch {
    return null
  }
}

function isSameVideoStats(previous: VideoStats | null, next: VideoStats): boolean {
  if (!previous) return false
  return previous.fps === next.fps
    && previous.bitrate === next.bitrate
    && previous.rtt === next.rtt
    && previous.connectionType === next.connectionType
    && previous.lostCount === next.lostCount
    && previous.jitterBufferMs === next.jitterBufferMs
    && previous.decodeMs === next.decodeMs
    && previous.width === next.width
    && previous.height === next.height
    && previous.videoReadyState === next.videoReadyState
    && previous.videoLive === next.videoLive
    && previous.iceState === next.iceState
    && previous.peerState === next.peerState
    && previous.signalingState === next.signalingState
    && previous.inputReady === next.inputReady
}

export function bindInputChannelReadiness(channel: RTCDataChannel, onChange: (ready: boolean) => void) {
  channel.bufferedAmountLowThreshold = INPUT_CHANNEL_BACKPRESSURE_BYTES / 2
  const update = () => onChange(channel.readyState === 'open')
  channel.onopen = update
  channel.onclose = update
  channel.onerror = update
  update()
  return () => {
    channel.onopen = null
    channel.onclose = null
    channel.onerror = null
  }
}

function waitForLocalCandidate(pc: RTCPeerConnection, signal: AbortSignal, timeoutMs: number) {
  if (pc.iceGatheringState === 'complete') return Promise.resolve()
  return new Promise<void>(resolve => {
    let settled = false
    const finish = () => {
      if (settled) return
      settled = true
      window.clearTimeout(timer)
      pc.removeEventListener('icecandidate', onCandidate)
      pc.removeEventListener('icegatheringstatechange', onStateChange)
      signal.removeEventListener('abort', finish)
      resolve()
    }
    const onCandidate = () => finish()
    const onStateChange = () => {
      if (pc.iceGatheringState === 'complete') finish()
    }
    const timer = window.setTimeout(finish, timeoutMs)
    pc.addEventListener('icecandidate', onCandidate)
    pc.addEventListener('icegatheringstatechange', onStateChange)
    signal.addEventListener('abort', finish, { once: true })
  })
}

export function useScrcpyWebRTC({
  deviceId = DEFAULT_PREVIEW_DEVICE_ID,
  profileId = '',
  videoRef,
  scrcpyOptions = DEFAULT_SCRCPY_OPTIONS,
  statsEnabled = true,
  startSession,
}: UseScrcpyWebRTCOptions) {
  const scrcpyOptionsRef = useRef(scrcpyOptions)
  useEffect(() => {
    scrcpyOptionsRef.current = scrcpyOptions
  }, [scrcpyOptions])
  const [status, setStatus] = useState<WebRTCStatus>('idle')
  const [error, setError] = useState<string | null>(null)
  const [stats, setStats] = useState<VideoStats | null>(null)
  const [channelReady, setChannelReady] = useState(false)
  const inputReady = channelReady
  const [touchInput] = useState(createTouchInput)
  const [mediaStream, setMediaStream] = useState<MediaStream | null>(null)
  const pcRef = useRef<RTCPeerConnection | null>(null)
  const inputChannelRef = useRef<RTCDataChannel | null>(null)
  const inputChannelCleanupRef = useRef<(() => void) | null>(null)
  const streamRef = useRef<MediaStream | null>(null)
  const attachedVideoRef = useRef<HTMLVideoElement | null>(null)
  const trackCleanupRef = useRef<(() => void)[]>([])
  const connectionGenerationRef = useRef(0)
  const connectionTimeoutRef = useRef<number | null>(null)
  const disconnectTimeoutRef = useRef<number | null>(null)
  const sessionAbortControllerRef = useRef<AbortController | null>(null)
  const sessionIdRef = useRef<string | null>(null)
  const prevStatsRef = useRef<WebRTCStatsCounters | null>(null)

  const teardownConnection = useCallback(() => {
    if (connectionTimeoutRef.current !== null) {
      window.clearTimeout(connectionTimeoutRef.current)
      connectionTimeoutRef.current = null
    }
    if (disconnectTimeoutRef.current !== null) {
      window.clearTimeout(disconnectTimeoutRef.current)
      disconnectTimeoutRef.current = null
    }
    sessionAbortControllerRef.current?.abort()
    sessionAbortControllerRef.current = null
    const sessionId = sessionIdRef.current
    sessionIdRef.current = null
    if (sessionId) closePreviewSession(sessionId)
    inputChannelCleanupRef.current?.()
    inputChannelCleanupRef.current = null
    touchInput.reset()
    const channel = inputChannelRef.current
    inputChannelRef.current = null
    channel?.close()
    setChannelReady(false)
    trackCleanupRef.current.forEach(cleanup => cleanup())
    trackCleanupRef.current = []
    const pc = pcRef.current
    pcRef.current = null
    const tracks = new Set(streamRef.current?.getTracks())
    if (pc) {
      pc.ontrack = null
      pc.onicecandidate = null
      pc.ondatachannel = null
      pc.oniceconnectionstatechange = null
      pc.onconnectionstatechange = null
      pc.getReceivers().forEach(receiver => {
        if (receiver.track) tracks.add(receiver.track)
      })
      pc.close()
    }
    tracks.forEach(track => track.stop())
    streamRef.current = null
    setMediaStream(null)
    if (attachedVideoRef.current) attachedVideoRef.current.srcObject = null
    attachedVideoRef.current = null
    if (videoRef.current) videoRef.current.srcObject = null
    prevStatsRef.current = null
    setStats(null)
  }, [touchInput, videoRef])

  const finishConnection = useCallback((generation: number, nextStatus: 'error' | 'disconnected', message: string | null) => {
    if (connectionGenerationRef.current !== generation) return
    connectionGenerationRef.current += 1
    teardownConnection()
    setError(message)
    setStatus(nextStatus)
  }, [teardownConnection])

  const armConnectionTimeout = useCallback((generation: number, delay: number, message: string) => {
    if (connectionTimeoutRef.current !== null) window.clearTimeout(connectionTimeoutRef.current)
    connectionTimeoutRef.current = window.setTimeout(() => {
      connectionTimeoutRef.current = null
      finishConnection(generation, 'error', message)
    }, delay)
  }, [finishConnection])

  const createPeerConnection = useCallback((generation: number) => {
    const pc = new RTCPeerConnection({ iceServers: [] })
    pcRef.current = pc
    const stream = new MediaStream()
    streamRef.current = stream
    setMediaStream(stream)
    pc.addTransceiver('video', { direction: 'recvonly' })
    const channel = pc.createDataChannel('input-channel')
    inputChannelRef.current = channel
    touchInput.setChannel(channel)
    let channelOpened = false
    const cleanupChannel = bindInputChannelReadiness(channel, ready => {
      if (connectionGenerationRef.current !== generation || pcRef.current !== pc || inputChannelRef.current !== channel) return
      if (ready) channelOpened = true
      else if (channelOpened) touchInput.reset()
      setChannelReady(ready)
    })
    inputChannelCleanupRef.current = () => {
      channel.onmessage = null
      cleanupChannel()
    }
    const isCurrentConnection = () => connectionGenerationRef.current === generation && pcRef.current === pc
    channel.onmessage = event => {
      if (!isCurrentConnection()) return
      const message = parseSessionErrorMessage(event.data)
      if (message !== null) finishConnection(generation, 'error', message)
    }
    const markConnected = () => {
      if (!isCurrentConnection()) return
      const peerConnected = pc.connectionState === 'connected' || ['connected', 'completed'].includes(pc.iceConnectionState)
      const hasLiveVideo = stream.getVideoTracks().some(track => track.readyState === 'live' && !track.muted)
      if (!peerConnected || !hasLiveVideo) return
      if (connectionTimeoutRef.current !== null) window.clearTimeout(connectionTimeoutRef.current)
      connectionTimeoutRef.current = null
      if (disconnectTimeoutRef.current !== null) {
        window.clearTimeout(disconnectTimeoutRef.current)
        disconnectTimeoutRef.current = null
      }
      setStatus('connected')
    }

    pc.ontrack = evt => {
      if (!isCurrentConnection() || evt.track.kind !== 'video') {
        evt.track.stop()
        return
      }
      if (!stream.getTracks().some(track => track.id === evt.track.id)) {
        stream.addTrack(evt.track)
        const onEnded = () => finishConnection(generation, 'error', '预览视频流已中断，请重新启动预览')
        evt.track.addEventListener('unmute', markConnected)
        evt.track.addEventListener('ended', onEnded)
        trackCleanupRef.current.push(() => {
          evt.track.removeEventListener('unmute', markConnected)
          evt.track.removeEventListener('ended', onEnded)
        })
      }
      const video = videoRef.current
      if (video) {
        attachedVideoRef.current = video
        video.srcObject = stream
        void video.play().catch(() => {})
      }
      markConnected()
    }

    pc.oniceconnectionstatechange = () => {
      if (!isCurrentConnection()) return
      if (pc.iceConnectionState === 'failed') {
        finishConnection(generation, 'error', 'ICE connection failed')
        return
      }
      markConnected()
    }
    pc.onconnectionstatechange = () => {
      if (!isCurrentConnection()) return
      if (pc.connectionState === 'failed') {
        finishConnection(generation, 'error', 'WebRTC connection failed')
        return
      }
      if (pc.connectionState === 'closed') {
        finishConnection(generation, 'disconnected', null)
        return
      }
      if (pc.connectionState === 'disconnected') {
        if (disconnectTimeoutRef.current === null) {
          disconnectTimeoutRef.current = window.setTimeout(() => {
            disconnectTimeoutRef.current = null
            if (!isCurrentConnection() || pc.connectionState === 'connected') return
            finishConnection(generation, 'disconnected', null)
          }, DISCONNECT_GRACE_MS)
        }
        return
      }
      markConnected()
    }
    return pc
  }, [finishConnection, touchInput, videoRef])

  const disconnect = useCallback(() => {
    connectionGenerationRef.current += 1
    teardownConnection()
    setError(null)
    setStatus('disconnected')
  }, [teardownConnection])

  const connect = useCallback((signal?: AbortSignal): Promise<void> => {
    connectionGenerationRef.current += 1
    const generation = connectionGenerationRef.current
    teardownConnection()
    setStatus('connecting')
    setError(null)
    const sessionAbort = new AbortController()
    sessionAbortControllerRef.current = sessionAbort
    const abortListener = () => sessionAbort.abort()
    if (signal) {
      if (signal.aborted) sessionAbort.abort()
      else signal.addEventListener('abort', abortListener, { once: true })
    }
    const cleanupSignal = () => signal?.removeEventListener('abort', abortListener)
    let pc: RTCPeerConnection
    try {
      pc = createPeerConnection(generation)
    } catch (err) {
      cleanupSignal()
      finishConnection(generation, 'error', `无法创建 WebRTC 连接: ${err instanceof Error ? err.message : String(err)}`)
      return Promise.reject(err)
    }
    const isCurrent = () => connectionGenerationRef.current === generation && pcRef.current === pc
    return (async () => {
      try {
        if (sessionAbort.signal.aborted) throw new DOMException('Aborted', 'AbortError')
        const offer = await pc.createOffer()
        if (!isCurrent()) return
        await pc.setLocalDescription(offer)
        if (!isCurrent()) return
        await waitForLocalCandidate(pc, sessionAbort.signal, ICE_GATHERING_TIMEOUT_MS)
        if (!isCurrent()) return
        if (sessionAbort.signal.aborted) throw new DOMException('Aborted', 'AbortError')
        const localSdp = pc.localDescription?.sdp || ''
        if (!localSdp) throw new Error('无法生成 WebRTC offer')
        const options = scrcpyOptionsRef.current
        let answer: PreviewSessionAnswer
        if (startSession) {
          answer = await startSession(localSdp, options, sessionAbort.signal)
        } else {
          const result = await createPreviewSession(profileId, deviceId, options, localSdp, sessionAbort.signal)
          if (!result.success || !result.data) throw new Error(getErrorMessage(result))
          answer = result.data
        }
        if (!isCurrent()) {
          closePreviewSession(answer.sessionId)
          return
        }
        sessionIdRef.current = answer.sessionId
        if (answer.answer.type.toLowerCase() !== 'answer' || !answer.answer.sdp.trim()) {
          throw new Error('实时预览服务返回了无效的 WebRTC 应答')
        }
        await pc.setRemoteDescription({ type: 'answer', sdp: answer.answer.sdp })
        if (!isCurrent()) return
        setStatus('connecting_webrtc')
        armConnectionTimeout(generation, WEBRTC_MEDIA_TIMEOUT_MS, '建立预览视频连接超时，请重新启动预览')
      } catch (err) {
        if (signal?.aborted || (err instanceof DOMException && err.name === 'AbortError')) {
          if (isCurrent()) finishConnection(generation, 'disconnected', null)
          throw err
        }
        if (!isCurrent()) return
        const message = err instanceof Error ? err.message : '无法启动实时预览'
        finishConnection(generation, 'error', message)
        throw err
      } finally {
        cleanupSignal()
      }
    })()
  }, [armConnectionTimeout, createPeerConnection, deviceId, finishConnection, profileId, startSession, teardownConnection])

  const sendTouch = useCallback((action: number, clientX: number, clientY: number, id = 0, targetVideo?: HTMLVideoElement | null) => {
    return touchInput.sendTouch(action, clientX, clientY, id, targetVideo || videoRef.current)
  }, [touchInput, videoRef])

  const requestKeyframe = useCallback(() => {
    const channel = inputChannelRef.current
    if (channel?.readyState !== 'open') return false
    try {
      channel.send(JSON.stringify({ type: 'request_keyframe' }))
      return true
    } catch {
      return false
    }
  }, [])

  const sendCommand = useCallback((command: string) => {
    const keycode = command === 'input keyevent 3' ? 3
      : command === 'input keyevent 4' ? 4
        : command === 'input keyevent 187' ? 187 : null
    const channel = inputChannelRef.current
    if (keycode === null || channel?.readyState !== 'open') return false
    const sendKey = (action: number) => channel.send(JSON.stringify({ type: 'inject_keycode', action, keycode, repeat: 0, meta: 0 }))
    let downSent = false
    try {
      sendKey(0)
      downSent = true
      sendKey(1)
      return true
    } catch {
      if (downSent) {
        try { sendKey(1) } catch { return false }
      }
      return false
    }
  }, [])

  const sendKey = useCallback((action: number, keycode: number, repeat = 0, meta = 0) => {
    const channel = inputChannelRef.current
    if (channel?.readyState !== 'open') return false
    try {
      channel.send(JSON.stringify({ type: 'inject_keycode', action, keycode, repeat, meta }))
      return true
    } catch {
      return false
    }
  }, [])

  const sendText = useCallback((text: string) => {
    if (!text) return false
    const channel = inputChannelRef.current
    if (channel?.readyState !== 'open') return false
    try {
      channel.send(JSON.stringify({ type: 'inject_text', text }))
      return true
    } catch {
      return false
    }
  }, [])

  const sendClipboardPaste = useCallback((text: string) => {
    if (!text) return false
    const channel = inputChannelRef.current
    if (channel?.readyState !== 'open' || channel.bufferedAmount > INPUT_CHANNEL_BACKPRESSURE_BYTES) return false
    try {
      channel.send(JSON.stringify({ type: 'set_clipboard', paste: true, text }))
      return true
    } catch {
      return false
    }
  }, [])
  useEffect(() => {
    if (!statsEnabled || !mediaStream) {
      prevStatsRef.current = null
      setStats(null)
      return
    }
    let cancelled = false
    let sampling = false
    const sample = async () => {
      const pc = pcRef.current
      if (!pc || sampling) return
      sampling = true
      const reports = await pc.getStats().catch(() => null)
      sampling = false
      if (!reports || cancelled || pcRef.current !== pc) return
      const video = videoRef.current
      const track = streamRef.current?.getVideoTracks()[0]
      const sample = sampleWebRTCStats(reports, prevStatsRef.current, track?.id)
      prevStatsRef.current = sample.counters
      const nextStats: VideoStats = {
        ...sample.metrics,
        width: video?.videoWidth || 0,
        height: video?.videoHeight || 0,
        videoReadyState: video?.readyState || 0,
        videoLive: track?.readyState === 'live' && !track.muted,
        iceState: pc.iceConnectionState || 'unknown',
        peerState: pc.connectionState || 'unknown',
        signalingState: pc.signalingState || 'unknown',
        inputReady
      }
      setStats(previous => isSameVideoStats(previous, nextStats) ? previous : nextStats)
    }
    const timer = window.setInterval(() => { void sample() }, 1000)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [inputReady, mediaStream, statsEnabled, videoRef])

  useEffect(() => disconnect, [disconnect])

  return { status, error, stats, inputReady, mediaStream, connect, disconnect, sendTouch, sendCommand, sendKey, sendText, sendClipboardPaste, requestKeyframe }
}
