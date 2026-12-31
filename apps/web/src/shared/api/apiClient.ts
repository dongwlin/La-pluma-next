import createClient from 'openapi-fetch'
import type {
  Client,
  ClientPathsWithMethod,
  FetchResponse,
  MaybeOptionalInit,
} from 'openapi-fetch'
import { API_BASE_URL, fetchWithAuth, type AuthOverride } from './client'
import {
  createProblemFailure,
  parseSuccessText,
} from './apiResponse'
import type { paths } from './openapi'
import type { ApiResponse } from './types/api'

type JsonMethod = 'get' | 'post' | 'put' | 'delete'
type LaPlumaClient = Client<paths>

type RequiredKeysOf<T> = { [K in keyof T]-?: {} extends Pick<T, K> ? never : K }[keyof T]

type PathFor<Method extends JsonMethod> = ClientPathsWithMethod<LaPlumaClient, Method>

type OperationFor<Path extends keyof paths, Method extends JsonMethod> =
  Method extends keyof paths[Path] ? NonNullable<paths[Path][Method]> : never

type JsonSuccessData<Path extends keyof paths, Method extends JsonMethod> =
  OperationFor<Path, Method> extends infer Operation
    ? Operation extends Record<string | number, any>
      ? NonNullable<FetchResponse<Operation, { parseAs: 'json' }, 'application/json'>['data']> extends infer Data
        ? [Data] extends [never] ? null : Data
        : never
      : never
    : never

export interface ApiRequestAuthInit {
  readonly auth?: AuthOverride
  readonly notifyUnauthorized?: boolean
}

type InitFor<Path extends keyof paths, Method extends JsonMethod> =
  MaybeOptionalInit<paths[Path], Method & keyof paths[Path]>

type AuthInitParam<Init> = RequiredKeysOf<Init> extends never
  ? [(Init & ApiRequestAuthInit & { [key: string]: unknown })?]
  : [Init & ApiRequestAuthInit & { [key: string]: unknown }]

type TypedMethod<Method extends JsonMethod> = <
  Path extends PathFor<Method>,
  Init extends InitFor<Path, Method>,
>(
  path: Path,
  ...init: AuthInitParam<Init>
) => Promise<ApiResponse<JsonSuccessData<Path, Method>>>

interface RawJsonResult {
  data?: unknown
  error?: unknown
  response: Response
}

const rawClient = createClient<paths>({
  baseUrl: new URL(API_BASE_URL).origin,
  fetch: request => fetchWithAuth(request),
})

function finalizeJsonResult<T>(result: RawJsonResult): ApiResponse<T> {
  if (!result.response.ok) return createProblemFailure<T>(result.response, result.error)
  return parseSuccessText<T>(result.response, typeof result.data === 'string' ? result.data : '')
}

type RawCall = (path: string, init: Record<string, unknown>) => Promise<RawJsonResult>

const rawCalls: Record<JsonMethod, RawCall> = {
  get: (path, init) => rawClient.GET(path as never, init as never),
  post: (path, init) => rawClient.POST(path as never, init as never),
  put: (path, init) => rawClient.PUT(path as never, init as never),
  delete: (path, init) => rawClient.DELETE(path as never, init as never),
}

async function requestJson<Path extends keyof paths, Method extends JsonMethod>(
  method: Method,
  path: Path,
  init: Record<string, unknown> | undefined,
): Promise<ApiResponse<JsonSuccessData<Path, Method>>> {
  const { auth, notifyUnauthorized, ...requestInit } = (
    init ?? {}
  ) as Record<string, unknown> & ApiRequestAuthInit
  const callInit = auth === undefined && notifyUnauthorized === undefined
    ? requestInit
    : {
        ...requestInit,
        fetch: (request: Request) => fetchWithAuth(request, undefined, {
          ...(auth === undefined ? {} : { auth }),
          ...(notifyUnauthorized === undefined ? {} : { notifyUnauthorized }),
        }),
      }
  const result = await rawCalls[method](path, { ...callInit, parseAs: 'text' })
  return finalizeJsonResult<JsonSuccessData<Path, Method>>(result)
}

const apiGet: TypedMethod<'get'> = (path, ...init) => requestJson('get', path, init[0])
const apiPost: TypedMethod<'post'> = (path, ...init) => requestJson('post', path, init[0])
const apiPut: TypedMethod<'put'> = (path, ...init) => requestJson('put', path, init[0])
const apiDelete: TypedMethod<'delete'> = (path, ...init) => requestJson('delete', path, init[0])

export const apiClient = {
  GET: apiGet,
  POST: apiPost,
  PUT: apiPut,
  DELETE: apiDelete,
}
