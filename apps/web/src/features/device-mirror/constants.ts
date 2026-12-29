import type { PreviewScrcpyOptions } from './types'

export const qualityPresets = {
  smooth: { label: '流畅', fps: 30, maxSize: 640, bitrateMbps: 4, maxBitrateMbps: 8 },
  hd: { label: '高清', fps: 60, maxSize: 1280, bitrateMbps: 12, maxBitrateMbps: 16 },
  ultra: { label: '超清', fps: 60, maxSize: 1920, bitrateMbps: 20, maxBitrateMbps: 32 },
} as const

export function maxSizeToShortSide(maxSize: number): number {
  return Math.round(maxSize * 9 / 16)
}

export const fpsOptions = [10, 15, 30, 45, 60, 90, 120, 240] as const

export const SNAPSHOT_INTERVAL_SECONDS = 10
export const DEFAULT_PREVIEW_DEVICE_ID = 'mumu-la-pluma'
export const DEFAULT_SCRCPY_OPTIONS: PreviewScrcpyOptions = { maxFps: 30, maxSize: 1280, bitrate: 4000000 }

export type QualityPreset = keyof typeof qualityPresets
export type QualitySelection = QualityPreset | 'custom'
