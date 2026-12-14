import { formatStart, type CalEvent } from './api'
import { ClockIcon } from './icons'
import { Button } from './ui'

/** Occurrences waiting for confirmation whose date has come: one click to confirm as planned. */
export default function DueStrip({ due, colorOf, onConfirm, onAdjust }: {
  due: CalEvent[]
  colorOf: (calendarId: string) => string
  onConfirm: (e: CalEvent) => void
  onAdjust: (e: CalEvent) => void
}) {
  if (due.length === 0) return null
  return (
    <div className="mb-3 flex animate-appear flex-col gap-1 rounded-xl border border-warn/70 bg-warn/10 px-3 py-3 sm:flex-row sm:items-start sm:gap-4 sm:px-4">
      <strong className="flex items-center gap-1.5 whitespace-nowrap text-sm text-warn sm:pt-1.5"><ClockIcon />{due.length} to confirm</strong>
      <div className="flex flex-1 flex-col gap-1.5">
        {due.slice(0, 4).map((e) => (
          <div key={e.id} style={{ borderLeftColor: colorOf(e.calendarId) }}
            className="flex flex-wrap items-center gap-2 border-l-4 pl-2.5">
            <span className="min-w-32 flex-1 truncate text-sm"><b>{e.title}</b> <small className="text-muted">{formatStart(e.start, e.allDay)}</small></span>
            <span className="flex gap-2">
              <Button variant="primary" className="px-3 py-1.5 text-xs" onClick={() => onConfirm(e)}>As planned</Button>
              <Button className="px-3 py-1.5 text-xs" onClick={() => onAdjust(e)}>Adjust…</Button>
            </span>
          </div>
        ))}
        {due.length > 4 && <small className="text-muted">+{due.length - 4} more (click them in the calendar)</small>}
      </div>
    </div>
  )
}
