export type Role = 'owner' | 'editor' | 'viewer'
export type Strategy = 'ema' | 'sma' | 'anchor'
export type Frequency = 'daily' | 'weekly' | 'monthly' | 'yearly'

export interface User { id: string; email: string; name: string }
export interface Member { userId: string; name: string; email: string; role: Role }
/** `color` is the signed-in user's own choice for this calendar, "" when they never picked one. */
export interface Calendar { id: string; name: string; role: Role; color: string; members: Member[] }
export interface CalEvent {
  id?: string
  calendarId: string
  title: string
  start: string
  durationSeconds: number
  status: 'confirmed' | 'to_be_confirmed'
  seriesId?: string
  allDay: boolean
  projected?: boolean
}
export interface Series {
  id: string
  calendarId: string
  title: string
  start: string
  durationSeconds: number
  allDay: boolean
  recurrence: { frequency: Frequency; interval: number }
  strategy: Strategy
  alpha: number
  pendingEventId: string
  confirmed: number
}
export interface Stats {
  strategy: Strategy
  confirmed: number
  meanStartDriftSeconds: number
  meanAbsStartDriftSeconds: number
  meanDurationErrorSeconds: number
  meanAbsDurationErrorSeconds: number
  predictedIntervalSeconds: number
  nextStart: string
  nextDurationSeconds: number
  strategyErrorSeconds: Partial<Record<Strategy, number>>
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

/** Identity provider settings served by the backend: the same build works with Auth0, Keycloak... */
export interface PublicConfig { authority: string; clientId: string; audience: string; provider: 'auth0' | 'oidc' }

export async function loadConfig(): Promise<PublicConfig> {
  const res = await fetch('/api/config')
  if (!res.ok) throw new Error(`Cannot load the configuration (${res.status})`)
  return res.json()
}

type TokenProvider = () => Promise<string>
let getToken: TokenProvider = () => Promise.reject(new ApiError(401, 'Not signed in'))

/** Called by the login integration: every API request carries the current access token. */
export const setTokenProvider = (p: TokenProvider) => { getToken = p }

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  let token: string
  try { token = await getToken() } catch { throw new ApiError(401, 'Your session has expired, please log in again') }
  const headers: Record<string, string> = { Authorization: `Bearer ${token}` }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const res = await fetch('/api' + path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (!res.ok) {
    const msg = await res.json().then((j) => j.error as string).catch(() => res.statusText)
    throw new ApiError(res.status, msg)
  }
  return res.status === 204 ? (undefined as T) : res.json()
}

export const api = {
  me: () => call<User>('GET', '/me'),

  calendars: () => call<Calendar[]>('GET', '/calendars'),
  createCalendar: (name: string) => call<Calendar>('POST', '/calendars', { name }),
  setCalendarColor: (id: string, color: string) => call<Calendar>('PUT', `/calendars/${id}/color`, { color }),
  share: (id: string, email: string, role: Role) => call<Calendar>('POST', `/calendars/${id}/members`, { email, role }),
  unshare: (id: string, userId: string) => call<void>('DELETE', `/calendars/${id}/members/${userId}`),

  events: (cal: string, from: Date, to: Date) =>
    call<CalEvent[]>('GET', `/calendars/${cal}/events?from=${encodeURIComponent(from.toISOString())}&to=${encodeURIComponent(to.toISOString())}`),
  createEvent: (cal: string, title: string, start: string, durationSeconds: number, allDay: boolean) =>
    call<CalEvent>('POST', `/calendars/${cal}/events`, { title, start, durationSeconds, allDay }),
  updateEvent: (id: string, patch: { title?: string; start?: string; durationSeconds?: number; allDay?: boolean }) =>
    call<CalEvent>('PATCH', `/events/${id}`, patch),
  deleteEvent: (id: string) => call<void>('DELETE', `/events/${id}`),
  confirm: (id: string, start?: string, durationSeconds?: number) =>
    call<{ confirmed: CalEvent; next: CalEvent }>('POST', `/events/${id}/confirm`, { start, durationSeconds }),

  series: (cal: string) => call<Series[]>('GET', `/calendars/${cal}/series`),
  createSeries: (cal: string, s: { title: string; start: string; durationSeconds: number; allDay: boolean; recurrence: Series['recurrence']; strategy: Strategy; alpha: number }) =>
    call<Series>('POST', `/calendars/${cal}/series`, s),
  updateSeries: (id: string, patch: Partial<Pick<Series, 'title' | 'strategy' | 'alpha' | 'recurrence' | 'allDay'> & { durationSeconds: number }>) =>
    call<Series>('PATCH', `/series/${id}`, patch),
  deleteSeries: (id: string) => call<void>('DELETE', `/series/${id}`),
  stats: (id: string) => call<Stats>('GET', `/series/${id}/stats`),
}

// ---- formatting helpers ----

const pad = (n: number) => String(n).padStart(2, '0')

/** ISO string -> value for <input type="datetime-local"> (local time). */
export function toLocalInput(iso: string): string {
  const d = new Date(iso)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

export const fromLocalInput = (v: string): string => new Date(v).toISOString()

/** All-day events are anchored on a date, stored as 00:00 UTC: no timezone shift. */
export const toDateInput = (iso: string): string => iso.slice(0, 10)
export const fromDateInput = (v: string): string => v + 'T00:00:00Z'

export const DAY_SECONDS = 86400

/** Day-aware label for an event start. */
export function formatStart(iso: string, allDay: boolean): string {
  return allDay ? new Date(iso).toLocaleDateString([], { timeZone: 'UTC', dateStyle: 'medium' }) : new Date(iso).toLocaleString()
}

export function formatDuration(seconds: number): string {
  const sign = seconds < 0 ? '-' : ''
  let s = Math.abs(Math.round(seconds))
  if (s < 60) return `${sign}${s}s`
  const d = Math.floor(s / 86400); s -= d * 86400
  const h = Math.floor(s / 3600); s -= h * 3600
  const m = Math.floor(s / 60)
  return sign + [d && `${d}d`, h && `${h}h`, m && `${m}m`].filter(Boolean).join(' ')
}

export const strategyLabel: Record<Strategy, string> = {
  ema: 'Exponential moving average',
  sma: 'Simple average',
  anchor: 'Re-anchor on last confirmed',
}
