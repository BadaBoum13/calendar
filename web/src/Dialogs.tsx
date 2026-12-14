import { useRef, useState, type FormEvent, type ReactNode } from 'react'
import type { NewEventSlot } from './CalendarView'
import ColorSwatches from './ColorSwatches'
import { calendarColor, pickFreeColor } from './colors'
import { Button, Check, ErrorText, Field, Hint, inputCls } from './ui'
import { api, DAY_SECONDS, formatStart, fromDateInput, fromLocalInput, strategyLabel, toDateInput, toLocalInput, type CalEvent, type Calendar, type Frequency, type Strategy } from './api'

export function Modal({ title, onClose, children, wide }: { title: string; onClose: () => void; children: ReactNode; wide?: boolean }) {
  return (
    <div className="fixed inset-0 z-40 grid animate-fade items-end justify-items-center bg-black/45 backdrop-blur-xs sm:items-center sm:p-4" onMouseDown={onClose}>
      <div role="dialog" aria-modal="true" aria-label={title}
        className={'max-h-[92dvh] w-full animate-sheet overflow-auto rounded-t-2xl border border-line bg-card p-4 pb-[max(1rem,env(safe-area-inset-bottom))] shadow-2xl sm:animate-pop sm:rounded-2xl sm:p-6 ' + (wide ? 'max-w-[940px]' : 'max-w-md')}
        onMouseDown={(e) => e.stopPropagation()}>
        <h2 className="mb-4 text-lg font-semibold">{title}</h2>
        {children}
      </div>
    </div>
  )
}

function useSubmit(action: () => Promise<unknown>, done: () => void) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  return {
    error,
    busy,
    submit: async (e?: FormEvent) => {
      e?.preventDefault()
      setError('')
      setBusy(true)
      try {
        await action()
        done()
      } catch (err) {
        setError((err as Error).message)
      } finally {
        setBusy(false)
      }
    },
  }
}

const minutes = (seconds: number) => Math.round(seconds / 60)
const days = (seconds: number) => Math.max(1, Math.round(seconds / DAY_SECONDS))

/** Start + duration inputs, switching between date/days (all-day) and date-time/minutes. */
function WhenFields({ allDay, start, setStart, dur, setDur, prefix = '' }: {
  allDay: boolean; start: string; setStart: (v: string) => void; dur: number; setDur: (v: number) => void; prefix?: string
}) {
  return (
    <>
      <Field label={prefix + (allDay ? 'Date' : 'Start')}>
        <input className={inputCls} type={allDay ? 'date' : 'datetime-local'} required value={start} onChange={(e) => setStart(e.target.value)} />
      </Field>
      <Field label={`${prefix}Duration (${allDay ? 'days' : 'minutes'})`}>
        <input className={inputCls} type="number" min={1} required value={dur} onChange={(e) => setDur(+e.target.value)} />
      </Field>
    </>
  )
}

/** Which calendar an event belongs to, shown with the calendar's color. */
function CalendarTag({ calendar }: { calendar?: Calendar }) {
  if (!calendar) return null
  return (
    <p className="flex items-center gap-2 text-sm text-muted">
      <span aria-hidden className="size-3 rounded-full" style={{ background: calendarColor(calendar) }} />
      {calendar.name}
    </p>
  )
}

/** Name a new calendar. */
export function NewCalendarDialog({ usedColors, onClose, onCreated }: {
  /** the colors the user's calendars show today: the default is one of the presets nobody uses yet */
  usedColors: readonly string[]; onClose: () => void; onCreated: (c: Calendar) => void
}) {
  const [name, setName] = useState('')
  const [color, setColor] = useState(() => pickFreeColor(usedColors))
  const created = useRef<Calendar>(null)
  const { error, busy, submit } = useSubmit(
    async () => {
      created.current = await api.createCalendar(name.trim())
      created.current = await api.setCalendarColor(created.current.id, color)
    },
    () => onCreated(created.current!))

  return (
    <Modal title="New calendar" onClose={onClose}>
      <form onSubmit={submit} className="space-y-3">
        <Field label="Name"><input className={inputCls} autoFocus required maxLength={80} placeholder="Family, Work, Sport…" value={name} onChange={(e) => setName(e.target.value)} /></Field>
        <Field label="Color"><ColorSwatches value={color} onChange={setColor} className="pt-1" /></Field>
        <Hint>You will be the owner. You can share it with other users afterwards, and change the color at any time.</Hint>
        {error && <ErrorText>{error}</ErrorText>}
        <div className="flex justify-end gap-2 pt-2"><Button onClick={onClose}>Cancel</Button><Button type="submit" variant="primary" disabled={busy || !name.trim()}>Create</Button></div>
      </form>
    </Modal>
  )
}

/** Create a simple event, or a periodic one. */
export function NewEventDialog({ calendars, defaultCalendarId, slot, periodicOnly, onClose, onSaved }: {
  /** calendars the user may add events to */
  calendars: Calendar[]; defaultCalendarId: string; slot?: NewEventSlot;
  /** creating a periodic event: the "Periodic" choice is implied and not shown */
  periodicOnly?: boolean; onClose: () => void; onSaved: () => void
}) {
  const [calendarId, setCalendarId] = useState(defaultCalendarId)
  const [title, setTitle] = useState('')
  // a multi-day selection in the month view means an all-day event; a single day defaults to 09:00
  const multiDay = !!slot?.allDay && (slot.days ?? 1) > 1
  const [allDay, setAllDay] = useState(multiDay)
  const [start, setStart] = useState(() => {
    if (!slot) return toLocalInput(new Date().toISOString())
    const d = slot.start
    if (multiDay) return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
    return toLocalInput(slot.allDay ? new Date(d.getFullYear(), d.getMonth(), d.getDate(), 9).toISOString() : d.toISOString())
  })
  const [dur, setDur] = useState(multiDay ? slot!.days! : slot?.minutes ?? 60)
  const [periodic, setPeriodic] = useState(!!periodicOnly)
  const [frequency, setFrequency] = useState<Frequency>('weekly')
  const [interval, setInterval] = useState(1)
  const [strategy, setStrategy] = useState<Strategy>('ema')
  const [alpha, setAlpha] = useState(0.3)

  function toggleAllDay(on: boolean) {
    // keep the chosen day when switching input kinds; sensible default duration for each
    setStart(on ? start.slice(0, 10) : start.slice(0, 10) + 'T09:00')
    setDur(on ? 1 : 60)
    setAllDay(on)
  }

  const { error, busy, submit } = useSubmit(async () => {
    const startIso = allDay ? fromDateInput(start) : fromLocalInput(start)
    const seconds = allDay ? dur * DAY_SECONDS : dur * 60
    if (!periodic) return api.createEvent(calendarId, title, startIso, seconds, allDay)
    return api.createSeries(calendarId, { title, start: startIso, durationSeconds: seconds, allDay, recurrence: { frequency, interval }, strategy, alpha })
  }, onSaved)

  return (
    <Modal title={periodicOnly ? 'New periodic event' : 'New event'} onClose={onClose}>
      <form onSubmit={submit} className="space-y-3">
        <Field label="Title"><input className={inputCls} autoFocus required value={title} onChange={(e) => setTitle(e.target.value)} /></Field>
        {calendars.length === 1 && <CalendarTag calendar={calendars[0]} />}
        {calendars.length > 1 && (
          <Field label="Calendar">
            <select className={inputCls} value={calendarId} onChange={(e) => setCalendarId(e.target.value)}>
              {calendars.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
            </select>
          </Field>
        )}
        <Check label="All day" checked={allDay} onChange={(e) => toggleAllDay(e.target.checked)} />
        <WhenFields allDay={allDay} start={start} setStart={setStart} dur={dur} setDur={setDur} />
        {!periodicOnly && <Check label="Periodic" checked={periodic} onChange={(e) => setPeriodic(e.target.checked)} />}
        {periodic && (
          <div className="animate-appear space-y-3 rounded-xl border border-line bg-bg/60 p-3">
            <div className="flex items-end gap-2">
              <Field label="Every" className="flex-1"><input className={inputCls} type="number" min={1} value={interval} onChange={(e) => setInterval(+e.target.value)} /></Field>
              <select className={inputCls + ' flex-1'} value={frequency} onChange={(e) => setFrequency(e.target.value as Frequency)} aria-label="Frequency">
                <option value="daily">day(s)</option><option value="weekly">week(s)</option>
                <option value="monthly">month(s)</option><option value="yearly">year(s)</option>
              </select>
            </div>
            <Field label="Prediction">
              <select className={inputCls} value={strategy} onChange={(e) => setStrategy(e.target.value as Strategy)}>
                {(Object.keys(strategyLabel) as Strategy[]).map((s) => <option key={s} value={s}>{strategyLabel[s]}{s === 'ema' ? ' (default)' : ''}</option>)}
              </select>
            </Field>
            {strategy === 'ema' && (
              <Field label={`Reactivity (${alpha}): higher follows recent reality faster`}>
                <input className="w-full accent-accent" type="range" min={0.05} max={1} step={0.05} value={alpha} onChange={(e) => setAlpha(+e.target.value)} />
              </Field>
            )}
            <Hint>Occurrences are added as <em>to be confirmed</em> until you confirm what really happened.</Hint>
          </div>
        )}
        {error && <ErrorText>{error}</ErrorText>}
        <div className="flex justify-end gap-2 pt-2"><Button onClick={onClose}>Cancel</Button><Button type="submit" variant="primary" disabled={busy}>Create</Button></div>
      </form>
    </Modal>
  )
}

/** Confirm a pending occurrence, replacing planned values by what really happened. */
export function ConfirmDialog({ event, calendar, onClose, onSaved }: { event: CalEvent; calendar?: Calendar; onClose: () => void; onSaved: () => void }) {
  const allDay = event.allDay
  const [start, setStart] = useState(allDay ? toDateInput(event.start) : toLocalInput(event.start))
  const [dur, setDur] = useState(allDay ? days(event.durationSeconds) : minutes(event.durationSeconds))
  const { error, busy, submit } = useSubmit(
    () => allDay ? api.confirm(event.id!, fromDateInput(start), dur * DAY_SECONDS) : api.confirm(event.id!, fromLocalInput(start), dur * 60), onSaved)

  return (
    <Modal title={`Confirm “${event.title}”`} onClose={onClose}>
      <form onSubmit={submit} className="space-y-3">
        <CalendarTag calendar={calendar} />
        <p className="rounded-lg bg-warn/10 px-3 py-2 text-sm text-warn">Planned: {formatStart(event.start, allDay)}{allDay ? ` for ${days(event.durationSeconds)} day(s)` : ` for ${minutes(event.durationSeconds)} min`}. Adjust to match reality; the next occurrence is recalculated from it.</p>
        <WhenFields allDay={allDay} prefix="Actual " start={start} setStart={setStart} dur={dur} setDur={setDur} />
        {error && <ErrorText>{error}</ErrorText>}
        <div className="flex justify-end gap-2 pt-2"><Button onClick={onClose}>Cancel</Button><Button type="submit" variant="primary" disabled={busy}>Confirm</Button></div>
      </form>
    </Modal>
  )
}

/** Edit or delete an existing confirmed event (simple or part of a series). */
export function EditDialog({ event, calendar, canEdit, onClose, onSaved }: { event: CalEvent; calendar?: Calendar; canEdit: boolean; onClose: () => void; onSaved: () => void }) {
  const [title, setTitle] = useState(event.title)
  const [allDay, setAllDay] = useState(event.allDay)
  const [start, setStart] = useState(event.allDay ? toDateInput(event.start) : toLocalInput(event.start))
  const [dur, setDur] = useState(event.allDay ? days(event.durationSeconds) : minutes(event.durationSeconds))
  const inSeries = !!event.seriesId
  function toggleAllDay(on: boolean) {
    setStart(on ? start.slice(0, 10) : start.slice(0, 10) + 'T09:00')
    setDur(on ? 1 : 60)
    setAllDay(on)
  }
  const save = useSubmit(() => api.updateEvent(event.id!, allDay
    ? { title, start: fromDateInput(start), durationSeconds: dur * DAY_SECONDS, allDay }
    : { title, start: fromLocalInput(start), durationSeconds: dur * 60, allDay }), onSaved)
  const del = useSubmit(() => api.deleteEvent(event.id!), onSaved)

  return (
    <Modal title="Event" onClose={onClose}>
      <form onSubmit={save.submit} className="space-y-3">
        <CalendarTag calendar={calendar} />
        <fieldset disabled={!canEdit} className="space-y-3">
          <Field label="Title"><input className={inputCls} required value={title} onChange={(e) => setTitle(e.target.value)} /></Field>
          {!inSeries && <Check label="All day" checked={allDay} onChange={(e) => toggleAllDay(e.target.checked)} />}
          <WhenFields allDay={allDay} start={start} setStart={setStart} dur={dur} setDur={setDur} />
        </fieldset>
        {event.seriesId && <Hint>Part of a periodic event: changing it recalculates the next occurrence.</Hint>}
        {(save.error || del.error) && <ErrorText>{save.error || del.error}</ErrorText>}
        <div className="flex gap-2 pt-2">
          {canEdit && <Button variant="danger" onClick={() => del.submit()}>Delete</Button>}
          <span className="flex-1" />
          <Button onClick={onClose}>Close</Button>
          {canEdit && <Button type="submit" variant="primary" disabled={save.busy}>Save</Button>}
        </div>
      </form>
    </Modal>
  )
}
