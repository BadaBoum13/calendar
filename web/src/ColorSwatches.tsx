import { PALETTE } from './colors'

/** Preset colors plus a custom one. `onReset` (optional) adds a "Reset" link back to the default. */
export default function ColorSwatches({ value, onChange, onReset, className = '' }: {
  value: string
  onChange: (color: string) => void
  onReset?: () => void
  className?: string
}) {
  const current = value.toLowerCase()
  return (
    <div className={'flex flex-wrap items-center gap-2 ' + className}>
      {PALETTE.map((p) => (
        <button key={p} type="button" aria-label={`Use ${p}`} aria-pressed={current === p} onClick={() => onChange(p)}
          className="size-7 rounded-full border-2 border-transparent transition hover:scale-110 aria-pressed:border-fg aria-pressed:ring-2 aria-pressed:ring-card"
          style={{ background: p }} />
      ))}
      <label className="relative grid size-7 cursor-pointer place-items-center overflow-hidden rounded-full border border-dashed border-muted text-xs text-muted" title="Custom color">
        <span aria-hidden>+</span>
        <input type="color" aria-label="Custom color" value={value} onChange={(e) => onChange(e.target.value)} className="absolute inset-0 cursor-pointer opacity-0" />
      </label>
      {onReset && <button type="button" className="text-xs text-accent hover:underline" onClick={onReset}>Reset</button>}
    </div>
  )
}
