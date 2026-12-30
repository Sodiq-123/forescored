import type { HorizonKey } from '../stage/forecast'

/** Naming days from a plain date (YYYY-MM-DD) and the reader's clock. */
const DAY = 86_400_000
const at = (date: string) => Date.parse(date + 'T00:00:00Z')
const plain = (t: number) => new Date(t).toISOString().slice(0, 10)
/** Today where the reader is. */
export const localDate = (now: Date) => plain(now.getTime() - now.getTimezoneOffset() * 60_000)
/** Whole days from one date to another. */
export const daysBetween = (from: string, to: string) => Math.round((at(to) - at(from)) / DAY)

const named = (date: string, options: Intl.DateTimeFormatOptions) => new Date(at(date)).toLocaleDateString('en-GB', { timeZone: 'UTC', ...options })
export const weekday = (date: string) => named(date, { weekday: 'long' })
export const dayMonth = (date: string) => named(date, { day: 'numeric', month: 'long' })
export const fullDay = (date: string) => named(date, { day: 'numeric', month: 'long', year: 'numeric' })
export const shortDay = (date: string) => named(date, { day: 'numeric', month: 'short' })
/** A day to come, with its year once "30 Dec" could be taken for this one. */
export const dayToCome = (date: string, today: string) => named(date, { day: 'numeric', month: 'short', ...(daysBetween(today, date) > 300 && { year: 'numeric' }) })

/** A day that has been: "today", "on Wednesday", "on 28 December". */
export function pastDay(date: string, now: Date): string {
  const ago = daysBetween(date, localDate(now))
  return ago <= 0 ? 'today' : ago < 7 ? `on ${weekday(date)}` : `on ${dayMonth(date)}`
}
/** The same for a narrow column: "today", "Wed", "28 Dec". */
export function pastDayShort(date: string, now: Date): string {
  const ago = daysBetween(date, localDate(now))
  return ago <= 0 ? 'today' : ago < 7 ? named(date, { weekday: 'short' }) : shortDay(date)
}

/** The next day this trades, not counting public holidays. */
export function nextTradingDay(date: string, everyDay: boolean): string {
  let t = at(date) + DAY
  while (!everyDay && [0, 6].includes(new Date(t).getUTCDay())) t += DAY
  return plain(t)
}

export interface Ahead { label: string; when: string; Start: string }
const NEXT: Ahead = { label: 'Next day', when: 'by the next close', Start: 'By the next close' }

/** What to call the day a day-ahead forecast is for. */
export function dayAhead(targets: string[], now: Date): Ahead {
  const one = new Set(targets).size === 1 ? targets[0] : undefined
  const away = one ? daysBetween(localDate(now), one) : -1
  if (!one || away < 0 || away > 6) return NEXT
  if (away === 0) return { label: 'Today', when: 'today', Start: 'Today' }
  if (away === 1) return { label: 'Tomorrow', when: 'tomorrow', Start: 'Tomorrow' }
  return { label: weekday(one), when: `on ${weekday(one)}`, Start: `On ${weekday(one)}` }
}

const AFTER_A_DAY = { '1w': 'Next week', '1m': 'Next month', '1y': 'Next year' }
export const horizonLabel = (h: HorizonKey, day: string) => (h === '1d' ? day : AFTER_A_DAY[h])
