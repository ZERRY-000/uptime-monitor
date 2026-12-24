// Data access for the whole app: every call to the Go API goes through here. Requests use
// /api, which Vite (vite.config.ts) or nginx (nginx.conf) proxies to the API, so the page and
// the API share an origin and the httpOnly login cookie is sent with every call.
import type { History, Incident, Monitor, MonitorSettings, User } from '@/types'

const BASE = '/api'
const TIMEOUT_MS = 15_000 // without it, an API that hangs would never show as an error

/** A non-2xx answer, or no answer (status 0). `message` can be shown as it is. */
export class ApiError extends Error {
  readonly status: number
  /** From the Retry-After header of a 429, in seconds. */
  readonly retryAfter: number | null

  constructor(status: number, message: string, retryAfter: number | null = null) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.retryAfter = retryAfter
  }
}

export const isUnauthorized = (err: unknown) => err instanceof ApiError && err.status === 401
export const isNotFound = (err: unknown) => err instanceof ApiError && err.status === 404

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  try {
    const res = await fetch(BASE + path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(TIMEOUT_MS),
    })
    if (!res.ok) throw await toApiError(res)
    return res.status === 204 ? (undefined as T) : ((await res.json()) as T)
  } catch (err) {
    // fetch rejects when the network fails or the timeout passes
    throw err instanceof ApiError ? err : new ApiError(0, 'Cannot reach the server')
  }
}

async function toApiError(res: Response): Promise<ApiError> {
  // The API's errors are { message }. A proxy whose API is down answers without JSON.
  const data = (await res.json().catch(() => null)) as { message?: string } | null
  const fallback = res.status >= 500 ? 'The API is not answering' : `The request failed (HTTP ${res.status})`
  const retryAfter = Number(res.headers.get('Retry-After'))
  return new ApiError(res.status, data?.message || fallback, retryAfter > 0 ? retryAfter : null)
}

// --- query keys ---------------------------------------------------------------------------

export const ME_KEY = ['me'] as const
export const MONITORS_KEY = ['monitors'] as const
export const monitorKey = (id: string) => ['monitor', id] as const
export const checksKey = (id: string, hours: number) => ['monitor', id, 'checks', hours] as const
export const incidentsKey = (id: string) => ['monitor', id, 'incidents'] as const

// --- auth ---------------------------------------------------------------------------------

/** 401 wrong email or password; 429 after 10 tries in 15 minutes, with retryAfter. */
export const login = (input: { email: string; password: string }) => request<User>('POST', '/auth/login', input)
export const logout = () => request<void>('POST', '/auth/logout')
export const getMe = () => request<User>('GET', '/auth/me')

// --- monitors -----------------------------------------------------------------------------

export const listMonitors = () => request<Monitor[]>('GET', '/monitors')
export const getMonitor = (id: string) => request<Monitor>('GET', monitorPath(id))
export const createMonitor = (input: MonitorSettings) => request<Monitor>('POST', '/monitors', input)
export const updateMonitor = (id: string, input: MonitorSettings) => request<Monitor>('PUT', monitorPath(id), input)
export const deleteMonitor = (id: string) => request<void>('DELETE', monitorPath(id))
export const setMonitorPaused = (id: string, paused: boolean) =>
  request<Monitor>('POST', monitorPath(id, paused ? '/pause' : '/resume'))

/** The last `hours` (1 to 720), grouped into about 360 points at most. */
export const getHistory = (id: string, hours: number) => request<History>('GET', monitorPath(id, `/checks?hours=${hours}`))
/** The 100 latest, newest first. */
export const listIncidents = (id: string) => request<Incident[]>('GET', monitorPath(id, '/incidents'))

// the id can come from the address bar
const monitorPath = (id: string, rest = '') => `/monitors/${encodeURIComponent(id)}${rest}`
