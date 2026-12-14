export const DAY_MS = 86400000

/** Local calendar date of `d` as a UTC-midnight timestamp (all-day events are anchored on UTC dates). */
export const utcDay = (d: Date) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate())
