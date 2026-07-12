import type { ApiError } from '~/types/inventory'

// ApiRequestError normalizes the backend's `{ error: { code, message } }`
// shape (error_mapper.go) into a typed error services/composables can branch
// on by `code` (e.g. INSUFFICIENT_STOCK, INVALID_STATUS_TRANSITION).
export class ApiRequestError extends Error {
  code: string
  status: number

  constructor(status: number, apiError: ApiError) {
    super(apiError.message)
    this.code = apiError.code
    this.status = status
  }
}

// Dual base URL (PRD.md §8): SSR/nitro runs inside the frontend container,
// where "localhost" would resolve to itself rather than the backend
// container, so the server side must use the Docker service name instead.
function resolveBaseURL(): string {
  const config = useRuntimeConfig()
  return import.meta.server ? config.apiBaseServer : config.public.apiBase
}

type HttpMethod = 'GET' | 'POST' | 'PUT' | 'DELETE'

async function request<T>(path: string, options: { method: HttpMethod; query?: Record<string, unknown>; body?: unknown }): Promise<T> {
  try {
    return await $fetch<T>(path, { baseURL: resolveBaseURL(), ...options } as Parameters<typeof $fetch<T>>[1])
  } catch (err) {
    const fetchErr = err as { data?: { error?: ApiError }; status?: number; statusCode?: number }
    if (fetchErr?.data?.error) {
      throw new ApiRequestError(fetchErr.status ?? fetchErr.statusCode ?? 500, fetchErr.data.error)
    }
    throw err
  }
}

export const http = {
  get: <T>(path: string, query?: Record<string, unknown>) => request<T>(path, { method: 'GET', query }),
  post: <T>(path: string, body?: unknown) => request<T>(path, { method: 'POST', body }),
  put: <T>(path: string, body?: unknown) => request<T>(path, { method: 'PUT', body }),
  del: <T>(path: string) => request<T>(path, { method: 'DELETE' }),
}

// wsURL builds the full realtime endpoint URL. Browser-only (SSR never opens
// a WebSocket), so it always uses the public (browser-facing) base.
export function wsURL(): string {
  const config = useRuntimeConfig()
  return `${config.public.wsUrl}/api/stock/realtime`
}
