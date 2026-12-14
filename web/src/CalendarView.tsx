import FullCalendar from '@fullcalendar/react'
import dayGridPlugin from '@fullcalendar/daygrid'
import timeGridPlugin from '@fullcalendar/timegrid'
import listPlugin from '@fullcalendar/list'
import interactionPlugin from '@fullcalendar/interaction'
import type { DatesSetArg, DateSelectArg, EventApi, EventDropArg, EventInput } from '@fullcalendar/core'
import type { DateClickArg, EventResizeDoneArg } from '@fullcalendar/interaction'
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import type { CalEvent } from './api'
import { readableOn } from './colors'
import { DAY_MS, utcDay } from './dates'
import { useIsMobile } from './useMediaQuery'
import { Button } from './ui'

export interface Range { start: Date; end: Date }
export interface NewEventSlot { start: Date; allDay: boolean; days?: number; minutes?: number }
export interface EventChange { start: string; durationSeconds: number }

const VIEWS = [
  { type: 'dayGridMonth', label: 'Month' },
  { type: 'timeGridWeek', label: 'Week' },
  { type: 'timeGridDay', label: 'Day' },
  { type: 'listWeek', label: 'List' },
] as const

/** Our event -> FullCalendar input, colored with its calendar's color. All-day events are plain dates
 *  (no timezone shift); end is exclusive. */
function toInput(e: CalEvent, color: string, editable: boolean): EventInput {
  const kind = e.status === 'confirmed' ? 'confirmed' : e.projected ? 'projected' : 'pending'
  const endIso = new Date(Date.parse(e.start) + e.durationSeconds * 1000).toISOString()
  // pending/predicted events keep the calendar color but stay readable in light and dark themes
  const ink = `color-mix(in srgb, ${color} 72%, var(--fg))`
  return {
    id: e.id ?? `projected-${e.seriesId}-${e.start}`,
    title: e.title,
    start: e.allDay ? e.start.slice(0, 10) : e.start,
    end: e.allDay ? endIso.slice(0, 10) : endIso,
    allDay: e.allDay,
    editable: editable && kind === 'confirmed',
    display: 'block', // timed events too, so the pending/predicted styles apply in month view
    classNames: [`fc-${kind}`],
    backgroundColor: kind === 'confirmed' ? color : 'transparent',
    borderColor: kind === 'projected' ? `color-mix(in srgb, ${color} 55%, transparent)` : color,
    textColor: kind === 'confirmed' ? readableOn(color) : ink,
    extendedProps: { ev: e },
  }
}

/** FullCalendar event -> the patch the API understands. */
function toChange(ev: EventApi, original: CalEvent): EventChange {
  const s = ev.start!
  if (ev.allDay) {
    const start = utcDay(s)
    const end = ev.end ? utcDay(ev.end) : start + DAY_MS
    return { start: new Date(start).toISOString(), durationSeconds: Math.max(1, Math.round((end - start) / DAY_MS)) * 86400 }
  }
  const end = ev.end ?? new Date(s.getTime() + original.durationSeconds * 1000)
  return { start: s.toISOString(), durationSeconds: Math.max(60, Math.round((end.getTime() - s.getTime()) / 1000)) }
}

export default function CalendarView({ events, colorOf, isEditable, canCreate, loading, actions, onRange, onPick, onChange, onCreate }: {
  events: CalEvent[]
  colorOf: (calendarId: string) => string
  /** whether the signed-in user may change events of this calendar (viewers may not) */
  isEditable: (calendarId: string) => boolean
  /** whether at least one displayed calendar accepts new events */
  canCreate: boolean
  loading: boolean
  actions?: ReactNode
  onRange: (r: Range) => void
  onPick: (e: CalEvent) => void
  /** Persist a drag/resize. Rejecting reverts the move on screen. */
  onChange: (e: CalEvent, c: EventChange) => Promise<void>
  onCreate: (slot: NewEventSlot) => void
}) {
  const isMobile = useIsMobile()
  const ref = useRef<FullCalendar>(null)
  const [title, setTitle] = useState('')
  const [viewType, setViewType] = useState<string>(isMobile ? 'listWeek' : 'dayGridMonth')
  const inputs = useMemo(() => events.map((e) => toInput(e, colorOf(e.calendarId), isEditable(e.calendarId))), [events, colorOf, isEditable])

  // a week grid is unreadable on a phone: fall back to the day view when the screen shrinks
  useEffect(() => {
    if (isMobile && viewType === 'timeGridWeek') ref.current?.getApi().changeView('timeGridDay')
  }, [isMobile, viewType])

  // scrollTime only applies at first render; re-apply it once the grid has its final height
  useEffect(() => {
    if (!viewType.startsWith('timeGrid')) return
    const id = requestAnimationFrame(() => ref.current?.getApi().scrollToTime('07:00:00'))
    return () => cancelAnimationFrame(id)
  }, [viewType])

  const api = () => ref.current!.getApi()
  const original = (ev: EventApi) => ev.extendedProps.ev as CalEvent

  async function persist(info: EventDropArg | EventResizeDoneArg) {
    try { await onChange(original(info.event), toChange(info.event, original(info.event))) } catch { info.revert() }
  }

  // A tap/click on a day or slot fires dateClick (also on touch screens); dragging a range fires select.
  const SLOT_MS = 30 * 60000
  function dateClick(info: DateClickArg) {
    if (canCreate) onCreate({ start: info.date, allDay: info.allDay, days: 1, minutes: 60 })
  }

  function select(sel: DateSelectArg) {
    const span = sel.end.getTime() - sel.start.getTime()
    const single = sel.allDay ? span <= DAY_MS : span <= SLOT_MS // already handled by dateClick
    if (!single && canCreate) {
      if (sel.allDay) onCreate({ start: sel.start, allDay: true, days: Math.round(span / DAY_MS) })
      else onCreate({ start: sel.start, allDay: false, minutes: Math.round(span / 60000) })
    }
    sel.view.calendar.unselect()
  }

  const segment = 'px-3 py-1.5 text-sm text-muted transition aria-pressed:bg-accent aria-pressed:text-white'
  return (
    <div>
      <div className="mb-3 flex flex-wrap items-center gap-x-2 gap-y-2">
        <div className="order-2 flex items-center sm:order-1">
          <Button variant="ghost" className="px-3 text-xl leading-none" aria-label="Previous" onClick={() => api().prev()}>‹</Button>
          <Button variant="ghost" className="px-3 text-xl leading-none" aria-label="Next" onClick={() => api().next()}>›</Button>
        </div>
        <h2 className="order-1 min-w-0 flex-1 truncate text-lg font-semibold sm:order-2 sm:flex-none sm:text-xl">{title}</h2>
        <Button className="order-3 px-3" onClick={() => api().today()}>Today</Button>
        <span className="order-4 hidden flex-1 sm:block" />
        <span className="order-4 basis-full sm:hidden" />
        <div className="order-5 flex flex-1 overflow-hidden rounded-lg border border-line bg-card sm:flex-none" role="group" aria-label="View">
          {VIEWS.map((v) => (
            <button key={v.type} aria-pressed={viewType === v.type} className={segment + ' flex-1 sm:flex-none'} onClick={() => api().changeView(v.type)}>{v.label}</button>
          ))}
        </div>
        <div className="order-6 flex items-center gap-2">{actions}</div>
      </div>

      <div className={'rounded-xl border border-line bg-card p-1 shadow-sm transition-opacity sm:p-2 ' + (loading ? 'opacity-60' : '')}>
        <FullCalendar
          ref={ref}
          plugins={[dayGridPlugin, timeGridPlugin, listPlugin, interactionPlugin]}
          initialView={viewType}
          headerToolbar={false}
          firstDay={1}
          events={inputs}
          height={viewType.startsWith('timeGrid') ? 'max(30rem, calc(100dvh - 16rem))' : 'auto'}
          nowIndicator
          scrollTime="07:00:00"
          fixedWeekCount={false}
          dayMaxEvents={isMobile ? 2 : 4}
          dayHeaderFormat={isMobile && viewType === 'dayGridMonth' ? { weekday: 'narrow' } : { weekday: 'short' }}
          eventTimeFormat={{ hour: '2-digit', minute: '2-digit', meridiem: false, hour12: false }}
          listDayFormat={{ weekday: 'long', day: 'numeric', month: 'short' }}
          noEventsText="Nothing planned"
          // touch: a long press starts a drag/selection so that scrolling the page still works
          longPressDelay={350}
          eventLongPressDelay={350}
          selectLongPressDelay={350}
          selectable={canCreate}
          dateClick={dateClick}
          select={select}
          editable // each event decides: viewers' calendars are read-only
          eventAllow={(drop, dragged) => !dragged || drop.allDay === dragged.allDay}
          eventDrop={persist}
          eventResize={persist}
          eventClick={(info) => { info.jsEvent.preventDefault(); onPick(original(info.event)) }}
          datesSet={(arg: DatesSetArg) => { setTitle(arg.view.title); setViewType(arg.view.type); onRange({ start: arg.start, end: arg.end }) }}
        />
      </div>
    </div>
  )
}
