import {
  API_BASE_URL,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
  readApiResponse,
  type ApiResponse,
} from '@/shared/api'
import type { ExecutionProfilesDocument } from '../model/types'

const isExecutionProfilesPayload = (payload: unknown): boolean => isRecord(payload)

export async function getExecutionProfiles(signal?: AbortSignal): Promise<ApiResponse> {
  return readApiResponse(`${API_BASE_URL}/agent/execution-profiles`, {
    signal,
    validate: isExecutionProfilesPayload,
    invalidPayloadMessage: '执行配置格式不正确',
  })
}

export async function saveExecutionProfiles(
  document: ExecutionProfilesDocument,
  expectedRevision: number,
): Promise<ApiResponse> {
  const response = await fetchWithAuth(`${API_BASE_URL}/agent/execution-profiles`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ document, expectedRevision }),
  })
  return parseJsonResponse(response)
}

export async function setActiveExecutionProfile(
  profileId: string,
  expectedRevision: number,
): Promise<ApiResponse> {
  const response = await fetchWithAuth(`${API_BASE_URL}/agent/execution-profiles/active`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ profileId, expectedRevision }),
  })
  return parseJsonResponse(response)
}

export async function createExecutionProfile(
  name: string,
  expectedRevision: number,
): Promise<ApiResponse> {
  const response = await fetchWithAuth(`${API_BASE_URL}/agent/execution-profiles/profiles`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, expectedRevision }),
  })
  return parseJsonResponse(response)
}

export interface DeleteExecutionProfileOptions {
  deleteData?: boolean
  confirmDeleteData?: boolean
}

export async function deleteExecutionProfile(
  profileId: string,
  expectedRevision: number,
  options: DeleteExecutionProfileOptions = {},
): Promise<ApiResponse> {
  const response = await fetchWithAuth(
    `${API_BASE_URL}/agent/execution-profiles/profiles/${encodeURIComponent(profileId)}`,
    {
      method: 'DELETE',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        expectedRevision,
        ...(options.deleteData ? { deleteData: true } : {}),
        ...(options.confirmDeleteData ? { confirmDeleteData: true } : {}),
      }),
    },
  )
  return parseJsonResponse(response)
}

export interface ExecuteExecutionPlanOptions {
  idempotencyKey?: string
  signal?: AbortSignal
}

export async function executeExecutionPlan(
  planId: string,
  options: ExecuteExecutionPlanOptions = {},
): Promise<ApiResponse> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (options.idempotencyKey) headers['Idempotency-Key'] = options.idempotencyKey
  const response = await fetchWithAuth(
    `${API_BASE_URL}/agent/execution-profiles/plans/${encodeURIComponent(planId)}/execute`,
    {
      method: 'POST',
      headers,
      signal: options.signal,
    },
  )
  return parseJsonResponse(response)
}
