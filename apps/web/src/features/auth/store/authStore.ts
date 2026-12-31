import { useEffect } from 'react'
import { create } from 'zustand'
import {
  AUTH_TOKEN_STORAGE_KEY,
  clearAuthToken,
  getAuthToken,
  normalizeToken,
  setAuthToken,
  subscribeUnauthorized,
  type UnauthorizedReason,
} from '@/shared/api'
import { setNotificationsSuspended } from '@/shared/notifications'
import { getQueryClient } from '@/shared/query'
import { probeConfigUi } from '../api'

export type AuthStatus = 'resolving' | 'local' | 'gate' | 'authenticated'
export type AuthGateReason = 'invalid' | 'connection'

export type ReplaceAccessTokenResult =
  | { readonly ok: true }
  | { readonly ok: false; readonly message: string }

export interface AuthState {
  readonly status: AuthStatus
  readonly gateReason: AuthGateReason | null
  readonly connectionMessage: string | null
  readonly tokenMode: boolean
  readonly submitting: boolean
}

interface AuthStore extends AuthState {
  readonly resolveStartup: () => Promise<void>
  readonly submitToken: (rawToken: string) => Promise<void>
  readonly retryResolution: () => Promise<void>
  readonly clearAccessToken: () => void
  readonly handleUnauthorized: (reason: UnauthorizedReason) => void
  readonly handleStorageChange: (event: StorageEvent) => void
  readonly adoptSyncedToken: (token: string) => Promise<void>
}

const initialAuthState: AuthState = {
  status: 'resolving',
  gateReason: null,
  connectionMessage: null,
  tokenMode: false,
  submitting: false,
}

let operationSequence = 0
let bootstrapRequested = false

const completeAuthentication = (token: string): void => {
  setAuthToken(token)
  getQueryClient().clear()
  setNotificationsSuspended(false)
  useAuthStore.setState({
    status: 'authenticated',
    gateReason: null,
    connectionMessage: null,
    tokenMode: true,
    submitting: false,
  })
}

const enterGate = (
  gateReason: AuthGateReason | null,
  options: {
    readonly tokenMode: boolean
    readonly connectionMessage?: string | null
    readonly submitting?: boolean
  },
): void => {
  setNotificationsSuspended(true)
  useAuthStore.setState({
    status: 'gate',
    gateReason,
    connectionMessage: options.connectionMessage ?? null,
    tokenMode: options.tokenMode,
    submitting: options.submitting ?? false,
  })
}

const resolveStartup = async (): Promise<void> => {
  const operation = ++operationSequence
  useAuthStore.setState({
    status: 'resolving',
    gateReason: null,
    connectionMessage: null,
    submitting: false,
  })

  const probe = await probeConfigUi()
  if (operation !== operationSequence) return
  if (probe.kind === 'unavailable') {
    enterGate('connection', { tokenMode: false, connectionMessage: probe.message })
    return
  }
  if (probe.kind === 'ok') {
    setNotificationsSuspended(false)
    useAuthStore.setState({
      status: 'local',
      gateReason: null,
      connectionMessage: null,
      tokenMode: false,
      submitting: false,
    })
    return
  }

  const storedToken = getAuthToken()
  if (!storedToken) {
    enterGate(null, { tokenMode: true })
    return
  }

  const verified = await probeConfigUi({ token: storedToken })
  if (operation !== operationSequence) return
  if (verified.kind === 'ok') {
    completeAuthentication(storedToken)
    return
  }
  if (verified.kind === 'unavailable') {
    enterGate('connection', { tokenMode: true, connectionMessage: verified.message })
    return
  }
  enterGate(verified.reason === 'invalid' ? 'invalid' : null, { tokenMode: true })
}

const submitToken = async (rawToken: string): Promise<void> => {
  const normalized = normalizeToken(rawToken)
  if (!normalized) {
    const current = useAuthStore.getState()
    if (current.status === 'gate' && current.tokenMode) {
      enterGate(null, { tokenMode: true })
    }
    return
  }
  if (useAuthStore.getState().submitting) return

  const operation = ++operationSequence
  useAuthStore.setState({
    status: 'gate',
    gateReason: null,
    connectionMessage: null,
    tokenMode: true,
    submitting: true,
  })

  const result = await probeConfigUi({ token: normalized })
  if (operation !== operationSequence) return
  if (result.kind === 'ok') {
    completeAuthentication(normalized)
    return
  }
  if (result.kind === 'unavailable') {
    enterGate('connection', { tokenMode: true, connectionMessage: result.message })
    return
  }
  enterGate(result.reason === 'invalid' ? 'invalid' : null, { tokenMode: true })
}

const adoptSyncedToken = async (token: string): Promise<void> => {
  const normalized = normalizeToken(token)
  if (!normalized) return
  const operation = ++operationSequence
  const result = await probeConfigUi({ token: normalized })
  if (operation !== operationSequence) return
  const current = useAuthStore.getState()
  if (current.status !== 'gate') return
  if (result.kind === 'ok') {
    completeAuthentication(normalized)
    return
  }
  if (result.kind === 'unavailable') {
    enterGate('connection', {
      tokenMode: current.tokenMode,
      connectionMessage: result.message,
    })
    return
  }
  enterGate(result.reason === 'invalid' ? 'invalid' : null, {
    tokenMode: current.tokenMode,
  })
}

export const useAuthStore = create<AuthStore>((_set, get) => ({
  ...initialAuthState,
  resolveStartup,
  submitToken,
  retryResolution: resolveStartup,
  clearAccessToken: () => {
    operationSequence += 1
    clearAuthToken()
    enterGate(null, { tokenMode: true })
  },
  handleUnauthorized: (reason) => {
    const current = get()
    if (current.status === 'resolving' || current.status === 'gate') return
    operationSequence += 1
    enterGate(reason === 'invalid' ? 'invalid' : null, { tokenMode: true })
  },
  handleStorageChange: (event) => {
    if (event.key !== AUTH_TOKEN_STORAGE_KEY) return
    const current = get()
    if (current.status === 'local' || current.status === 'resolving') return
    const nextToken = normalizeToken(event.newValue)
    if (!nextToken) {
      if (!current.tokenMode) return
      operationSequence += 1
      enterGate(null, { tokenMode: true })
      return
    }
    if (current.status === 'gate' && current.tokenMode) {
      void get().adoptSyncedToken(nextToken)
    }
  },
  adoptSyncedToken,
}))

subscribeUnauthorized(event => {
  useAuthStore.getState().handleUnauthorized(event.reason)
})

if (typeof window !== 'undefined') {
  window.addEventListener('storage', event => {
    useAuthStore.getState().handleStorageChange(event)
  })
}

export function bootstrapAuth(): void {
  if (bootstrapRequested) return
  bootstrapRequested = true
  void useAuthStore.getState().resolveStartup()
}

export function useAuthBootstrap(): void {
  useEffect(() => {
    bootstrapAuth()
  }, [])
}

export function useAuthStatus(): AuthStatus {
  return useAuthStore(state => state.status)
}

export function useAuthTokenMode(): boolean {
  return useAuthStore(state => state.tokenMode)
}

export function clearAccessToken(): void {
  useAuthStore.getState().clearAccessToken()
}

export async function replaceAccessToken(rawToken: string): Promise<ReplaceAccessTokenResult> {
  const normalized = normalizeToken(rawToken)
  if (!normalized) return { ok: false, message: '请输入访问令牌' }
  const current = useAuthStore.getState()
  if (current.status !== 'authenticated') {
    return { ok: false, message: '当前未处于已认证状态' }
  }

  const result = await probeConfigUi({ token: normalized })
  if (result.kind === 'ok') {
    const latest = useAuthStore.getState()
    if (latest.status === 'authenticated') {
      setAuthToken(normalized)
      return { ok: true }
    }
    if (latest.status === 'gate') {
      completeAuthentication(normalized)
      return { ok: true }
    }
    return { ok: false, message: '当前未处于已认证状态' }
  }
  if (result.kind === 'unavailable') {
    return { ok: false, message: result.message }
  }
  return { ok: false, message: '访问令牌无效，请重新输入' }
}
