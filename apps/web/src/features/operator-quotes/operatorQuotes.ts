import {
  API_BASE_URL,
  fetchWithAuth,
  isRecord,
  parseJsonResponse,
} from '@/shared/api'

export interface OperatorQuote {
  operatorId: string
  operator: string
  quote: string
}

export const DEFAULT_OPERATOR_QUOTE: OperatorQuote = {
  operatorId: 'char_002_amiya',
  operator: '阿米娅',
  quote: '今天也请多指教',
}

let cachedDailyQuote: OperatorQuote | null = null
let dailyQuoteRequest: Promise<OperatorQuote> | null = null

async function loadOperatorIdentityQuote(): Promise<OperatorQuote> {
  const [configResponse, operatorResponse] = await Promise.all([
    fetchWithAuth(`${API_BASE_URL}/config/ui`),
    fetchWithAuth(`${API_BASE_URL}/data/operators`),
  ])
  if (!configResponse.ok || !operatorResponse.ok) return DEFAULT_OPERATOR_QUOTE
  const configParsed = await parseJsonResponse<{ success: boolean; data?: { document?: unknown } }>(configResponse)
  const operatorsParsed = await parseJsonResponse<{ success: boolean; data?: { items?: unknown } }>(operatorResponse)
  if (!configParsed.success || !operatorsParsed.success) return DEFAULT_OPERATOR_QUOTE
  const document = isRecord(configParsed.data?.document) ? configParsed.data.document : {}
  const operatorId = typeof document.operatorId === 'string' && document.operatorId.trim()
    ? document.operatorId.trim()
    : DEFAULT_OPERATOR_QUOTE.operatorId
  const signature = typeof document.signature === 'string' ? document.signature.trim() : ''
  const items = Array.isArray(operatorsParsed.data?.items) ? operatorsParsed.data!.items! : []
  const matched = items.find(item => isRecord(item) && item.id === operatorId)
  if (!isRecord(matched)) return DEFAULT_OPERATOR_QUOTE
  const operator = typeof matched.name === 'string' && matched.name.trim() ? matched.name.trim() : operatorId
  const quote = signature || (typeof matched.quote === 'string' && matched.quote.trim() ? matched.quote.trim() : DEFAULT_OPERATOR_QUOTE.quote)
  return { operatorId, operator, quote }
}

export { getOperatorAvatarUrl } from '@/features/game-data'

export function invalidateDailyOperatorQuote(): void {
  cachedDailyQuote = null
  dailyQuoteRequest = null
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new Event('lpn-operator-quote-updated'))
  }
}

export function loadDailyOperatorQuote(): Promise<OperatorQuote> {
  if (cachedDailyQuote) return Promise.resolve(cachedDailyQuote)
  if (dailyQuoteRequest) return dailyQuoteRequest

  const request = loadOperatorIdentityQuote()
    .catch(() => DEFAULT_OPERATOR_QUOTE)
    .then((quote) => {
      cachedDailyQuote = quote
      return quote
    })

  dailyQuoteRequest = request
  request.finally(() => {
    dailyQuoteRequest = null
  })
  return request
}
