export type ChipKind = 'confirmed' | 'pending' | 'projected'

/** Event pill styles. The series color comes from the inline `--h` hue variable. */
export function chipClass(kind: ChipKind, opts: { allDay?: boolean; movable?: boolean } = {}): string {
  const base = 'block w-full truncate rounded px-1.5 py-0.5 text-left text-xs transition duration-150 animate-appear ' +
    'enabled:hover:-translate-y-px enabled:hover:shadow-md disabled:cursor-default'
  const byKind: Record<ChipKind, string> = {
    confirmed: 'border border-[hsl(var(--h)_55%_40%)] bg-[hsl(var(--h)_55%_40%)] text-white',
    pending: 'border-2 border-dashed border-[hsl(var(--h)_80%_50%)] font-semibold text-[hsl(var(--h)_75%_45%)] ' +
      '[animation:appear_.25s_ease-out_backwards,pulse-ring_2.4s_ease-in-out_.25s_infinite]',
    projected: 'border border-dashed border-[hsl(var(--h)_40%_60%/.6)] text-[hsl(var(--h)_25%_50%)]',
  }
  return [base, byKind[kind], opts.allDay && 'font-semibold', opts.movable && 'cursor-grab active:cursor-grabbing'].filter(Boolean).join(' ')
}
