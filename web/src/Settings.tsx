import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import {
  api, DAY_SECONDS, formatDuration, formatStart, strategyLabel,
  type Calendar, type Frequency, type Role, type Series, type Stats, type Strategy,
} from './api'
import { Modal } from './Dialogs'
import { PlusIcon } from './icons'
import { Button, Check, ErrorText, Field, Hint, inputCls } from './ui'

type Tab = 'sharing' | 'series'

export default function SettingsDialog({ calendars, initialCalendarId, userId, initialTab = 'sharing', version, onAddSeries, onClose, onChanged }: {
  calendars: Calendar[]; initialCalendarId: string; userId: string; initialTab?: Tab
  /** bumped by the app after any change, so lists reload (e.g. after a periodic event was added) */
  version: number
  onAddSeries: (calendarId: string) => void
  onClose: () => void; onChanged: () => void
}) {
  const [tab, setTab] = useState<Tab>(initialTab)
  const [calId, setCalId] = useState(initialCalendarId)
  const calendar = calendars.find((c) => c.id === calId) ?? calendars[0]
  // the calendar can vanish while the dialog is open (the user just left it)
  useEffect(() => { if (!calendar) onClose() }, [calendar, onClose])
  if (!calendar) return null

  const tabCls = 'border-b-2 border-transparent px-4 py-2 text-sm text-muted transition hover:text-fg aria-selected:border-accent aria-selected:font-semibold aria-selected:text-accent'
  return (
    <Modal title="Settings" onClose={onClose} wide>
      {calendars.length > 1 ? (
        <Field label="Calendar" className="mb-4">
          <select className={inputCls} value={calendar.id} onChange={(e) => setCalId(e.target.value)}>
            {calendars.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </Field>
      ) : <p className="-mt-2 mb-4 text-sm text-muted">{calendar.name}</p>}
      <div className="mb-5 flex gap-1 overflow-x-auto border-b border-line" role="tablist">
        <button role="tab" className={tabCls} aria-selected={tab === 'sharing'} onClick={() => setTab('sharing')}>Sharing</button>
        <button role="tab" className={tabCls} aria-selected={tab === 'series'} onClick={() => setTab('series')}>Periodic events</button>
      </div>
      {tab === 'sharing'
        ? <SharingSettings key={calendar.id} calendar={calendar} userId={userId} onChanged={onChanged} />
        : <SeriesSettings key={calendar.id} calendar={calendar} version={version} onAdd={() => onAddSeries(calendar.id)} onChanged={onChanged} />}
      <div className="mt-5 flex justify-end"><Button onClick={onClose}>Close</Button></div>
    </Modal>
  )
}

// ---------------------------------------------------------------- sharing

const roleBadge: Record<Role, string> = {
  owner: 'bg-accent/15 text-accent',
  editor: 'bg-ok/15 text-ok',
  viewer: 'bg-fg/10 text-muted',
}

function SharingSettings({ calendar, userId, onChanged }: { calendar: Calendar; userId: string; onChanged: () => void }) {
  const [email, setEmail] = useState('')
  const [role, setRole] = useState<Role>('viewer')
  const [error, setError] = useState('')
  const isOwner = calendar.role === 'owner'

  async function run(action: () => Promise<unknown>) {
    setError('')
    try { await action(); onChanged() } catch (e) { setError((e as Error).message) }
  }
  const share = (e: FormEvent) => { e.preventDefault(); run(async () => { await api.share(calendar.id, email, role); setEmail('') }) }

  return (
    <section className="space-y-4">
      <ul className="divide-y divide-line rounded-xl border border-line">
        {calendar.members.map((m) => (
          <li key={m.userId} className="flex flex-wrap items-center gap-x-3 gap-y-2 px-3 py-3 sm:px-4">
            <span className="grid size-9 place-items-center rounded-full bg-accent/15 text-sm font-semibold text-accent">{m.name.slice(0, 1).toUpperCase()}</span>
            <span className="min-w-0 flex-1 basis-40">
              <span className="block truncate text-sm font-medium">{m.name}{m.userId === userId && <span className="text-muted"> (you)</span>}</span>
              <span className="block truncate text-xs text-muted">{m.email}</span>
            </span>
            {isOwner && m.role !== 'owner' ? (
              <select className={inputCls + ' w-auto'} value={m.role} aria-label={`Role of ${m.name}`} onChange={(e) => run(() => api.share(calendar.id, m.email, e.target.value as Role))}>
                <option value="viewer">viewer</option><option value="editor">editor</option>
              </select>
            ) : <span className={'rounded-full px-2.5 py-0.5 text-xs font-medium ' + roleBadge[m.role]}>{m.role}</span>}
            {isOwner && m.role !== 'owner' && <Button variant="danger" className="px-3 py-1.5 text-xs" onClick={() => run(() => api.unshare(calendar.id, m.userId))}>Remove</Button>}
          </li>
        ))}
      </ul>
      <Hint>Viewer: read only · Editor: can add, change and confirm events · Owner: full control, including sharing.</Hint>
      {isOwner ? (
        <form onSubmit={share} className="flex flex-wrap items-end gap-3 rounded-xl border border-line bg-bg/60 p-4">
          <Field label="Share with" className="min-w-56 flex-1">
            <input className={inputCls} type="email" required placeholder="email of a registered user" value={email} onChange={(e) => setEmail(e.target.value)} />
          </Field>
          <Field label="Role">
            <select className={inputCls} value={role} onChange={(e) => setRole(e.target.value as Role)}><option value="viewer">viewer</option><option value="editor">editor</option></select>
          </Field>
          <Button type="submit" variant="primary">Share</Button>
        </form>
      ) : (
        <div className="space-y-2">
          <Hint>Only the owner can change who has access.</Hint>
          <Button variant="danger" onClick={() => run(() => api.unshare(calendar.id, userId))}>Leave this calendar</Button>
        </div>
      )}
      {error && <ErrorText>{error}</ErrorText>}
    </section>
  )
}

// ------------------------------------------------------- periodic events

function SeriesSettings({ calendar, version, onAdd, onChanged }: { calendar: Calendar; version: number; onAdd: () => void; onChanged: () => void }) {
  const [list, setList] = useState<Series[]>()
  const [selected, setSelected] = useState<string>()
  const known = useRef<Set<string>>(null)
  const canEdit = calendar.role !== 'viewer'

  const load = useCallback(() => {
    api.series(calendar.id).then((l) => {
      setList(l)
      // a series that was not there before has just been added: show it
      const fresh = known.current ? l.find((s) => !known.current!.has(s.id)) : undefined
      known.current = new Set(l.map((s) => s.id))
      setSelected((cur) => fresh?.id ?? (l.some((x) => x.id === cur) ? cur : l[0]?.id))
    }).catch(() => setList([]))
  }, [calendar.id])
  useEffect(load, [load, version])

  const changed = () => { load(); onChanged() }
  const series = list?.find((s) => s.id === selected)
  const addButton = canEdit && <Button variant="primary" className="w-full" onClick={onAdd}><PlusIcon />Add</Button>

  if (!list) return null
  if (list.length === 0) {
    return (
      <div className="space-y-4 py-8 text-center">
        <Hint className="text-sm">No periodic event yet in this calendar.</Hint>
        {canEdit && <Button variant="primary" onClick={onAdd}><PlusIcon />Add a periodic event</Button>}
      </div>
    )
  }

  return (
    <div className="grid gap-4 md:grid-cols-[220px_1fr] md:gap-6">
      <div className="min-w-0 space-y-2">
        {addButton}
        <ul className="flex gap-1.5 overflow-x-auto pb-1 md:flex-col md:overflow-visible md:pb-0">
          {list.map((s) => (
            <li key={s.id} className="shrink-0 md:shrink">
              <button onClick={() => setSelected(s.id)}
                className={'w-full min-w-40 rounded-lg border px-3 py-2 text-left text-sm transition ' + (s.id === selected ? 'border-accent bg-accent/10' : 'border-line hover:border-accent/60')}>
                <span className="block font-medium">{s.title}</span>
                <span className="block text-xs text-muted">{describe(s)}</span>
              </button>
            </li>
          ))}
        </ul>
      </div>
      {series && (
        <div className="grid gap-8 lg:grid-cols-2">
          <SeriesForm key={series.id} series={series} canEdit={canEdit} onChanged={changed} />
          <SeriesStats series={series} />
        </div>
      )}
    </div>
  )
}

const unit = (f: Frequency, n: number) => ({ daily: 'day', weekly: 'week', monthly: 'month', yearly: 'year' })[f] + (n > 1 ? 's' : '')
const describe = (s: Series) => `every ${s.recurrence.interval > 1 ? s.recurrence.interval + ' ' : ''}${unit(s.recurrence.frequency, s.recurrence.interval)}${s.allDay ? ' · all day' : ''} · ${s.confirmed} confirmed`

function SeriesForm({ series, canEdit, onChanged }: { series: Series; canEdit: boolean; onChanged: () => void }) {
  const [title, setTitle] = useState(series.title)
  const [allDay, setAllDay] = useState(series.allDay)
  const [dur, setDur] = useState(series.allDay ? Math.max(1, Math.round(series.durationSeconds / DAY_SECONDS)) : Math.round(series.durationSeconds / 60))
  const [interval, setInterval] = useState(series.recurrence.interval)
  const [frequency, setFrequency] = useState<Frequency>(series.recurrence.frequency)
  const [strategy, setStrategy] = useState<Strategy>(series.strategy)
  const [alpha, setAlpha] = useState(series.alpha)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)
  const [busy, setBusy] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)

  async function run(action: () => Promise<unknown>, after?: () => void) {
    setError(''); setSaved(false); setBusy(true)
    try { await action(); after?.(); onChanged() } catch (e) { setError((e as Error).message) } finally { setBusy(false) }
  }
  const save = (e: FormEvent) => {
    e.preventDefault()
    run(() => api.updateSeries(series.id, {
      title, strategy, alpha, recurrence: { frequency, interval },
      durationSeconds: allDay ? dur * DAY_SECONDS : dur * 60, allDay,
    }), () => setSaved(true))
  }

  return (
    <form onSubmit={save} className="space-y-3">
      <h3 className="text-base font-semibold">Settings</h3>
      <fieldset disabled={!canEdit} className="space-y-3">
        <Field label="Title"><input className={inputCls} required value={title} onChange={(e) => setTitle(e.target.value)} /></Field>
        <Check label={<>All day{series.confirmed > 0 && <small className="text-muted"> (locked once an occurrence is confirmed)</small>}</>}
          checked={allDay} disabled={series.confirmed > 0} onChange={(e) => { setAllDay(e.target.checked); setDur(e.target.checked ? 1 : 60) }} />
        <Field label={`Planned duration (${allDay ? 'days' : 'minutes'})`}><input className={inputCls} type="number" min={1} required value={dur} onChange={(e) => setDur(+e.target.value)} /></Field>
        <div className="flex items-end gap-2">
          <Field label="Repeats every" className="flex-1"><input className={inputCls} type="number" min={1} value={interval} onChange={(e) => setInterval(+e.target.value)} /></Field>
          <select className={inputCls + ' flex-1'} value={frequency} aria-label="Frequency" onChange={(e) => setFrequency(e.target.value as Frequency)}>
            <option value="daily">day(s)</option><option value="weekly">week(s)</option><option value="monthly">month(s)</option><option value="yearly">year(s)</option>
          </select>
        </div>
        <Field label="Prediction method">
          <select className={inputCls} value={strategy} onChange={(e) => setStrategy(e.target.value as Strategy)}>
            {(Object.keys(strategyLabel) as Strategy[]).map((s) => <option key={s} value={s}>{strategyLabel[s]}{s === 'ema' ? ' (default)' : ''}</option>)}
          </select>
        </Field>
        {strategy === 'ema' && (
          <Field label={`Reactivity (${alpha}): higher follows recent reality faster`}>
            <input className="w-full accent-accent" type="range" min={0.05} max={1} step={0.05} value={alpha} onChange={(e) => setAlpha(+e.target.value)} />
          </Field>
        )}
      </fieldset>
      <Hint>Saving recalculates the next “to be confirmed” occurrence. Confirmed occurrences are never moved.</Hint>
      {error && <ErrorText>{error}</ErrorText>}
      {saved && <p className="text-sm text-ok">✓ Saved.</p>}
      {canEdit && (
        <div className="flex flex-wrap items-center gap-2 pt-1">
          {confirmDelete ? (
            <>
              <span className="text-sm text-bad">Delete the series and all its occurrences?</span>
              <Button variant="danger" onClick={() => run(() => api.deleteSeries(series.id))}>Yes, delete</Button>
              <Button onClick={() => setConfirmDelete(false)}>No</Button>
            </>
          ) : <Button variant="danger" onClick={() => setConfirmDelete(true)}>Delete series</Button>}
          <span className="flex-1" />
          <Button type="submit" variant="primary" disabled={busy}>Save</Button>
        </div>
      )}
    </form>
  )
}

function SeriesStats({ series }: { series: Series }) {
  const [stats, setStats] = useState<Stats>()
  useEffect(() => { api.stats(series.id).then(setStats).catch(() => setStats(undefined)) }, [series])

  if (!stats) return null
  const drift = stats.meanStartDriftSeconds
  const durErr = stats.meanDurationErrorSeconds
  const errors = (Object.entries(stats.strategyErrorSeconds) as [Strategy, number][]).sort((a, b) => a[1] - b[1])
  const worst = Math.max(1, ...errors.map(([, v]) => v))

  const rows: [string, string][] = [
    ['Confirmed occurrences', String(stats.confirmed)],
    ['Start vs plan', drift === 0 ? 'on time' : `${formatDuration(Math.abs(drift))} ${drift > 0 ? 'later' : 'earlier'} on average`],
    ['Start error (absolute)', formatDuration(stats.meanAbsStartDriftSeconds)],
    ['Duration vs plan', durErr === 0 ? 'as planned' : `${formatDuration(Math.abs(durErr))} ${durErr > 0 ? 'longer' : 'shorter'} on average`],
    ['Predicted interval', formatDuration(stats.predictedIntervalSeconds)],
  ]

  return (
    <div className="space-y-3">
      <h3 className="text-base font-semibold">Statistics</h3>
      <div className="rounded-xl border border-accent/40 bg-accent/10 px-4 py-3 text-sm">
        Next: <strong>{formatStart(stats.nextStart, series.allDay)}</strong>{series.allDay ? '' : `, ${formatDuration(stats.nextDurationSeconds)}`}
      </div>
      {stats.confirmed === 0 ? (
        <Hint>Nothing confirmed yet. Confirm an occurrence in the calendar to start comparing plan and reality.</Hint>
      ) : (
        <dl className="divide-y divide-line rounded-xl border border-line text-sm">
          {rows.map(([k, v]) => <div key={k} className="flex justify-between gap-4 px-3 py-2"><dt className="text-muted">{k}</dt><dd className="text-right font-medium">{v}</dd></div>)}
        </dl>
      )}
      {errors.length > 0 && (
        <div>
          <h4 className="mt-4 text-sm font-semibold">Which method fits your habits?</h4>
          <Hint>Average error on past dates when replaying your history with each method (lower is better).</Hint>
          {errors.map(([k, v], i) => (
            <div key={k} className="mt-2.5 grid grid-cols-[1fr_auto] items-center gap-x-3 gap-y-1 text-sm">
              <span>{strategyLabel[k]}{k === series.strategy && <em className="text-muted"> · in use</em>}{i === 0 && <em className="text-ok"> · best</em>}</span>
              <b className="row-span-2 text-right">{formatDuration(v)}</b>
              <div className="h-2 overflow-hidden rounded-full bg-fg/10">
                <i className={'block h-full rounded-full transition-all duration-500 ' + (i === 0 ? 'bg-ok' : 'bg-muted')} style={{ width: `${Math.max(3, (v / worst) * 100)}%` }} />
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
