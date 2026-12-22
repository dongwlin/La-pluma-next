import createClient from 'openapi-fetch'
import type { paths } from './openapi'

export const createLaPlumaApiClient = (baseUrl = '') => createClient<paths>({ baseUrl })
