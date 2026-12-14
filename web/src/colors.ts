import type { Calendar } from './api'

/** Presets offered in the color picker (a custom color can also be chosen). */
export const PALETTE = ['#3b6cf0', '#e5484d', '#f76808', '#30a46c', '#8e4ec6', '#12a594', '#e93d82', '#a16207'] as const

/** Stable default for a calendar whose owner never picked a color. */
export function defaultColor(calendarId: string): string {
  let h = 0
  for (const c of calendarId) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return PALETTE[h % PALETTE.length]
}

export const calendarColor = (c: Pick<Calendar, 'id' | 'color'>): string => c.color || defaultColor(c.id)

/** Black or white, whichever reads better on the given #rrggbb background. */
export function readableOn(hex: string): string {
  const n = parseInt(hex.slice(1), 16)
  const luminance = (0.299 * ((n >> 16) & 255) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255
  return luminance > 0.62 ? '#111827' : '#ffffff'
}

/**
 * Color for a new calendar: the first preset nobody uses yet. When every preset is taken, the least
 * used one, so colors stay as varied as possible.
 */
export function pickFreeColor(used: readonly string[]): string {
  const counts = new Map<string, number>(PALETTE.map((c) => [c, 0]))
  for (const u of used) {
    const key = u.toLowerCase()
    if (counts.has(key)) counts.set(key, counts.get(key)! + 1)
  }
  let best: string = PALETTE[0]
  for (const c of PALETTE) if (counts.get(c)! < counts.get(best)!) best = c // strict <: ties keep the earliest preset
  return best
}
