import { useEffect, useRef, useState } from 'react'
import type { Calendar } from './api'
import ColorSwatches from './ColorSwatches'
import { calendarColor } from './colors'
import { CheckIcon, ChevronDownIcon, PlusIcon, SettingsIcon } from './icons'
import { Button, inputCls } from './ui'

/** Multi-select dropdown: tick the calendars to display, pick each one's color. */
export default function CalendarPicker({ calendars, hidden, onToggle, onColor, onSettings, onNew }: {
  calendars: Calendar[]
  hidden: ReadonlySet<string>
  onToggle: (id: string) => void
  /** color "" resets to the default */
  onColor: (id: string, color: string) => void
  onSettings: (id: string) => void
  onNew: () => void
}) {
  const [open, setOpen] = useState(false)
  const [coloring, setColoring] = useState<string>()
  const root = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const outside = (e: PointerEvent) => { if (!root.current?.contains(e.target as Node)) setOpen(false) }
    const escape = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false) }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', escape)
    return () => { document.removeEventListener('pointerdown', outside); document.removeEventListener('keydown', escape) }
  }, [open])

  const visible = calendars.filter((c) => !hidden.has(c.id))
  const label = visible.length === 0 ? 'No calendar selected' : visible.length === 1 ? visible[0].name : `${visible.length} of ${calendars.length} calendars`

  return (
    <div ref={root} className="relative min-w-0 flex-1 sm:flex-none">
      <button type="button" aria-haspopup="true" aria-expanded={open} aria-label="Choose the calendars to display"
        onClick={() => setOpen((o) => !o)}
        className={inputCls + ' flex items-center gap-2 text-left font-medium sm:min-w-60'}>
        <span className="flex shrink-0 -space-x-1.5" aria-hidden>
          {visible.slice(0, 4).map((c) => <span key={c.id} className="size-3.5 rounded-full ring-2 ring-card" style={{ background: calendarColor(c) }} />)}
        </span>
        <span className="min-w-0 flex-1 truncate">{label}</span>
        <ChevronDownIcon className={'shrink-0 text-muted transition-transform ' + (open ? 'rotate-180' : '')} />
      </button>

      {/* phone: the panel spans the screen width (one anchored to the button would overflow it); larger screens: below the button */}
      {open && (
        <div className="fixed inset-x-3 top-14 z-40 animate-pop rounded-xl border border-line bg-card p-2 shadow-2xl sm:absolute sm:inset-x-auto sm:top-full sm:left-0 sm:mt-2 sm:w-96">
          <ul className="max-h-[60vh] space-y-0.5 overflow-y-auto">
            {calendars.map((c) => {
              const color = calendarColor(c)
              const shown = !hidden.has(c.id)
              return (
                <li key={c.id} className="rounded-lg">
                  <div className="flex items-center gap-1 rounded-lg px-1.5 py-1 hover:bg-fg/5">
                    <label className="flex min-h-9 min-w-0 flex-1 cursor-pointer items-center gap-2.5">
                      <input type="checkbox" className="peer sr-only" checked={shown} onChange={() => onToggle(c.id)} />
                      <span aria-hidden style={{ borderColor: color, background: shown ? color : 'transparent' }}
                        className="grid size-5 shrink-0 place-items-center rounded border-2 text-white transition peer-focus-visible:ring-2 peer-focus-visible:ring-accent peer-focus-visible:ring-offset-2 peer-focus-visible:ring-offset-card">
                        {shown && <CheckIcon className="size-3.5" />}
                      </span>
                      <span className="min-w-0 flex-1 truncate text-sm">{c.name}</span>
                      {c.role !== 'owner' && <span className="shrink-0 rounded-full bg-fg/10 px-2 py-0.5 text-[11px] text-muted">{c.role}</span>}
                    </label>
                    <button type="button" aria-label={`Color of ${c.name}`} aria-expanded={coloring === c.id}
                      onClick={() => setColoring(coloring === c.id ? undefined : c.id)}
                      className="grid size-9 shrink-0 place-items-center rounded-full hover:bg-fg/5">
                      <span className="size-5 rounded-full border border-fg/20 shadow-sm" style={{ background: color }} />
                    </button>
                    <button type="button" aria-label={`Settings of ${c.name}`} title="Sharing and periodic events"
                      onClick={() => { setOpen(false); onSettings(c.id) }}
                      className="grid size-9 shrink-0 place-items-center rounded-full text-muted hover:bg-fg/5 hover:text-fg">
                      <SettingsIcon />
                    </button>
                  </div>
                  {coloring === c.id && (
                    <ColorSwatches value={color} onChange={(v) => onColor(c.id, v)} onReset={c.color ? () => onColor(c.id, '') : undefined} className="px-2 pt-1 pb-2.5 pl-9" />
                  )}
                </li>
              )
            })}
          </ul>
          <div className="mt-1 border-t border-line pt-2">
            <Button variant="ghost" className="w-full justify-start text-accent" onClick={() => { setOpen(false); onNew() }}><PlusIcon />New calendar</Button>
          </div>
        </div>
      )}
    </div>
  )
}
