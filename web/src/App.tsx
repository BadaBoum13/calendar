import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import { useAuth } from 'react-oidc-context'
import { api, formatStart, setTokenProvider, type PublicConfig, type CalEvent, type Calendar, type User } from './api'
import Login from './Login'
import type { EventChange, NewEventSlot, Range } from './CalendarView'
import CalendarPicker from './CalendarPicker'
import DueStrip from './DueStrip'
import { calendarColor, defaultColor } from './colors'
import { chipClass } from './chip'
import { Toasts } from './Toasts'
import { Button } from './ui'
import { useToasts } from './useToasts'
import { CalendarIcon, LogoutIcon, PlusIcon, RepeatIcon, UsersIcon } from './icons'
import { ConfirmDialog, EditDialog, NewCalendarDialog, NewEventDialog } from './Dialogs'


// FullCalendar and the settings screens are the heavy parts: load them on demand (faster first paint on mobile)
const CalendarView = lazy(() => import('./CalendarView'))
const SettingsDialog = lazy(() => import('./Settings'))

export default function App({ config }: { config: PublicConfig }) {
  const auth = useAuth()
  const [user, setUser] = useState<User>()
  const [meError, setMeError] = useState('')

  // every API call carries the current access token (a JWT for this API)
  setTokenProvider(async () => {
    const token = auth.user?.access_token
    if (!token || auth.user?.expired) throw new Error('no valid token')
    return token
  })

  useEffect(() => {
    if (!auth.isAuthenticated) return
    // the first call also creates the local account for a new identity
    api.me().then(setUser).catch((e: Error) => setMeError(e.message))
  }, [auth.isAuthenticated])

  async function signOut() {
    if (config.provider === 'auth0') {
      // Auth0's logout endpoint is not the standard OIDC one
      await auth.removeUser()
      const q = new URLSearchParams({ client_id: config.clientId, returnTo: window.location.origin })
      window.location.href = `${config.authority.replace(/\/$/, '')}/v2/logout?${q}`
    } else {
      await auth.signoutRedirect()
    }
  }

  if (auth.isLoading) return null
  if (!auth.isAuthenticated) return <Login onLogin={() => auth.signinRedirect()} error={auth.error?.message} />
  if (meError) return <Login onLogin={signOut} error={`${meError}. Log out and try again.`} />
  if (!user) return null
  return <Main user={user} onLogout={signOut} />
}

type Dialog =
  | { kind: 'calendar' }
  | { kind: 'new'; slot?: NewEventSlot }
  | { kind: 'settings'; tab: 'sharing' | 'series'; calId: string }
  | { kind: 'confirm'; event: CalEvent }
  | { kind: 'edit'; event: CalEvent }

/** Which calendars the user switched off on this device. Storing the hidden ones means a new calendar shows up by default. */
function useHiddenCalendars(userId: string) {
  const key = `calendar.hidden.${userId}`
  const [hidden, setHidden] = useState<ReadonlySet<string>>(() => {
    try { return new Set<string>(JSON.parse(localStorage.getItem(key) ?? '[]')) } catch { return new Set<string>() }
  })
  const toggle = useCallback((id: string) => setHidden((cur) => {
    const next = new Set(cur)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    try { localStorage.setItem(key, JSON.stringify([...next])) } catch { /* storage unavailable (private mode): keep it in memory */ }
    return next
  }), [key])
  return [hidden, toggle] as const
}

function Main({ user, onLogout }: { user: User; onLogout: () => void }) {
  const [calendars, setCalendars] = useState<Calendar[]>([])
  const [hidden, toggleHidden] = useHiddenCalendars(user.id)
  const [range, setRange] = useState<Range>()
  const [events, setEvents] = useState<CalEvent[]>([])
  const [dialog, setDialog] = useState<Dialog>()
  const [version, setVersion] = useState(0)
  const [due, setDue] = useState<CalEvent[]>([])
  const [loadedKey, setLoadedKey] = useState('')
  const [addSeriesFor, setAddSeriesFor] = useState<string>() // calendar a periodic event is being added to (from the settings)
  const colorTimers = useRef<Record<string, number>>({})
  const { toasts, push, dismiss } = useToasts()
  const fail = useCallback((e: Error) => push(e.message, 'error'), [push])
  const reload = useCallback(() => setVersion((v) => v + 1), [])

  const byId = useMemo(() => new Map(calendars.map((c) => [c.id, c])), [calendars])
  const visible = useMemo(() => calendars.filter((c) => !hidden.has(c.id)), [calendars, hidden])
  const canWrite = (c: Calendar) => c.role !== 'viewer'
  const editable = calendars.filter(canWrite)
  const visibleEditable = visible.filter(canWrite)
  const colorOf = useCallback((id: string) => { const c = byId.get(id); return c ? calendarColor(c) : defaultColor(id) }, [byId])
  const isEditable = useCallback((id: string) => { const c = byId.get(id); return !!c && c.role !== 'viewer' }, [byId])
  const canCreate = visibleEditable.length > 0

  const visibleKey = visible.map((c) => c.id).join(',')
  const editableKey = visibleEditable.map((c) => c.id).join(',')
  const viewKey = `${visibleKey}|${range?.start.getTime()}|${range?.end.getTime()}|${version}`
  const loading = loadedKey !== viewKey
  const changeRange = useCallback((r: Range) => setRange((cur) => (cur && cur.start.getTime() === r.start.getTime() && cur.end.getTime() === r.end.getTime() ? cur : r)), [])

  useEffect(() => { api.calendars().then(setCalendars).catch(fail) }, [version, fail])

  // the events of every displayed calendar, merged
  useEffect(() => {
    if (!range) return
    const ids = visibleKey ? visibleKey.split(',') : []
    let stale = false
    Promise.all(ids.map((id) => api.events(id, range.start, range.end)))
      .then((all) => { if (!stale) { setEvents(all.flat()); setLoadedKey(viewKey) } })
      .catch(fail)
    return () => { stale = true }
  }, [visibleKey, range, version, viewKey, fail])

  // occurrences waiting for confirmation whose date has come, wherever they are in time
  useEffect(() => {
    const ids = editableKey ? editableKey.split(',') : []
    const now = new Date()
    const from = new Date(now.getFullYear() - 1, now.getMonth(), 1)
    const to = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1)
    let stale = false
    Promise.all(ids.map((id) => api.events(id, from, to)))
      .then((all) => { if (!stale) setDue(all.flat().filter((e) => e.status === 'to_be_confirmed' && !e.projected)) })
      .catch(() => {})
    return () => { stale = true }
  }, [editableKey, version])

  function pick(e: CalEvent) {
    if (e.status === 'to_be_confirmed' && isEditable(e.calendarId)) setDialog({ kind: 'confirm', event: e })
    else if (e.status === 'confirmed') setDialog({ kind: 'edit', event: e })
  }

  const done = (msg: string) => () => { setDialog(undefined); reload(); push(msg) }

  async function confirmAsPlanned(e: CalEvent) {
    try {
      const { next } = await api.confirm(e.id!)
      reload()
      push(`“${e.title}” confirmed. Next: ${formatStart(next.start, next.allDay)}`)
    } catch (err) { fail(err as Error) }
  }

  async function change(e: CalEvent, c: EventChange) {
    try {
      await api.updateEvent(e.id!, { start: c.start, durationSeconds: c.durationSeconds })
      push(`“${e.title}” updated`)
      reload()
    } catch (err) {
      fail(err as Error)
      throw err // lets the calendar put the event back
    }
  }

  // the color changes on screen at once; the save is debounced so dragging a color wheel sends one request
  function setColor(id: string, color: string) {
    setCalendars((cs) => cs.map((c) => (c.id === id ? { ...c, color } : c)))
    window.clearTimeout(colorTimers.current[id])
    colorTimers.current[id] = window.setTimeout(() => {
      api.setCalendarColor(id, color).catch((e: Error) => { fail(e); reload() })
    }, 300)
  }

  const settingsCalendarId = visible[0]?.id ?? calendars[0]?.id
  const openSettings = (tab: 'sharing' | 'series', calId = settingsCalendarId) => { if (calId) setDialog({ kind: 'settings', tab, calId }) }
  const newEvent = () => setDialog({ kind: 'new' })

  return (
    <div className="min-h-dvh pb-24 sm:pb-6">
      <header className="sticky top-0 z-30 flex items-center gap-2 border-b border-line bg-card/85 px-3 py-2 pt-[max(0.5rem,env(safe-area-inset-top))] backdrop-blur sm:px-4">
        <CalendarIcon className="size-6 shrink-0 text-accent" />
        <CalendarPicker calendars={calendars} hidden={hidden} onToggle={toggleHidden} onColor={setColor}
          onSettings={(id) => openSettings('sharing', id)} onNew={() => setDialog({ kind: 'calendar' })} />
        <span className="hidden flex-1 sm:block" />
        <span className="hidden items-center gap-2 text-sm md:flex">
          <span className="grid size-8 place-items-center rounded-full bg-accent/15 text-sm font-semibold text-accent">{user.name.slice(0, 1).toUpperCase()}</span>
          {user.name}
        </span>
        <Button variant="ghost" onClick={onLogout} aria-label="Log out" title="Log out"><LogoutIcon /><span className="hidden sm:inline">Log out</span></Button>
      </header>

      {calendars.length > 0 && (
        <main className="mx-auto max-w-6xl px-2 py-3 sm:p-4">
          {due.length > 0 && <DueStrip due={due} colorOf={colorOf} onConfirm={confirmAsPlanned} onAdjust={(e) => setDialog({ kind: 'confirm', event: e })} />}
          {visible.length === 0 && (
            <p className="mb-3 rounded-xl border border-line bg-card px-4 py-3 text-sm text-muted">No calendar selected: open the list at the top and tick the calendars you want to see.</p>
          )}
          <Suspense fallback={<div className="grid h-64 place-items-center text-sm text-muted">Loading calendar…</div>}>
            <CalendarView
              events={events}
              colorOf={colorOf}
              isEditable={isEditable}
              canCreate={canCreate}
              loading={loading}
              onRange={changeRange}
              onPick={pick}
              onChange={change}
              onCreate={(slot) => setDialog({ kind: 'new', slot })}
              actions={
                <>
                  <Button onClick={() => openSettings('series')} aria-label="Periodic events" title="Periodic events"><RepeatIcon /><span className="hidden lg:inline">Periodic events</span></Button>
                  <Button onClick={() => openSettings('sharing')} aria-label="Sharing" title="Sharing"><UsersIcon /><span className="hidden lg:inline">Sharing</span></Button>
                  {canCreate && <Button variant="primary" className="max-sm:hidden" onClick={newEvent}><PlusIcon />Event</Button>}
                </>
              }
            />
          </Suspense>
          <p className="mt-3 flex flex-wrap items-center gap-2 px-1 text-xs text-muted">
            {(['confirmed', 'pending', 'projected'] as const).map((k) => (
              <span key={k} style={{ '--h': 215 } as CSSProperties} className={chipClass(k) + ' !w-auto !animate-none'}>
                {{ confirmed: 'confirmed', pending: 'to be confirmed', projected: 'predicted' }[k]}
              </span>
            ))}
            <span className="hidden sm:inline">Tap or drag on the calendar to add an event · drag an event to move it</span>
            <span className="sm:hidden">Tap a day to add · long-press an event to move it</span>
          </p>
        </main>
      )}

      {canCreate && (
        <button aria-label="New event" onClick={newEvent}
          className="fixed right-4 bottom-[max(1rem,env(safe-area-inset-bottom))] z-30 grid size-14 place-items-center rounded-full bg-accent text-white shadow-xl shadow-accent/40 transition active:scale-90 sm:hidden"><PlusIcon className="size-7" strokeWidth={2.5} /></button>
      )}

      {dialog?.kind === 'calendar' && <NewCalendarDialog usedColors={calendars.map(calendarColor)} onClose={() => setDialog(undefined)} onCreated={() => { setDialog(undefined); reload(); push('Calendar created') }} />}
      {dialog?.kind === 'new' && editable.length > 0 && (
        <NewEventDialog calendars={editable} defaultCalendarId={(visibleEditable[0] ?? editable[0]).id} slot={dialog.slot}
          onClose={() => setDialog(undefined)} onSaved={done('Event created')} />
      )}
      {dialog?.kind === 'settings' && calendars.length > 0 && (
        <Suspense fallback={null}>
          <SettingsDialog calendars={calendars} initialCalendarId={dialog.calId} userId={user.id} initialTab={dialog.tab}
            version={version} onAddSeries={setAddSeriesFor}
            onClose={() => setDialog(undefined)} onChanged={() => { reload(); push('Settings saved') }} />
        </Suspense>
      )}
      {/* after the settings in the DOM, so it opens on top of them */}
      {addSeriesFor && byId.get(addSeriesFor) && (
        <NewEventDialog calendars={[byId.get(addSeriesFor)!]} defaultCalendarId={addSeriesFor} periodicOnly
          onClose={() => setAddSeriesFor(undefined)} onSaved={() => { setAddSeriesFor(undefined); reload(); push('Periodic event created') }} />
      )}
      {dialog?.kind === 'confirm' && <ConfirmDialog event={dialog.event} calendar={byId.get(dialog.event.calendarId)} onClose={() => setDialog(undefined)} onSaved={done('Confirmed. The next occurrence was recalculated')} />}
      {dialog?.kind === 'edit' && <EditDialog event={dialog.event} calendar={byId.get(dialog.event.calendarId)} canEdit={isEditable(dialog.event.calendarId)} onClose={() => setDialog(undefined)} onSaved={done('Event updated')} />}
      <Toasts toasts={toasts} dismiss={dismiss} />
    </div>
  )
}
