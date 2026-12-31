/** The strip of closes you pick a day on. */
import { svgPath, type Point } from '../stage/geometry'

const DAY = 86_400_000
export const isoDay = (t: number) => new Date(t).toISOString().slice(0, 10)

/** Every day of the last three years, for an asset we hold no prices for. */
export const plainDays = (today: string, count = 1096) => Array.from({ length: count }, (_, i) => isoDay(Date.parse(today) - (count - i) * DAY))

/** The last day at or before this one; −1 when they all come later. */
export function dayIndex(days: string[], day: string): number {
  let lo = 0, hi = days.length
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if (days[mid] <= day) lo = mid + 1
    else hi = mid
  }
  return lo - 1
}

export interface DialLayout { points: Point[]; years: { label: string; x: number }[] }

/** Closes on a ratio scale, so equal moves look equal. With no closes the strip is a level line. */
export function dialLayout(days: string[], closes: number[], width: number, height: number): DialLayout {
  const last = Math.max(1, days.length - 1), x = (i: number) => (i / last) * width
  const logs = closes.map(Math.log), lo = Math.min(...logs), span = Math.max(...logs) - lo || 1
  const points = days.map((_, i): Point => [x(i), closes.length ? 14 + (1 - (logs[i] - lo) / span) * (height - 28) : height / 2])
  const years = days.flatMap((d, i) => (i && d.slice(0, 4) !== days[i - 1].slice(0, 4) ? [{ label: d.slice(0, 4), x: x(i) }] : []))
  return { points, years: years.filter((y) => y.x < width - 40) }
}

export const split = (points: Point[], at: number) => [svgPath(points.slice(0, at + 1)), svgPath(points.slice(Math.max(0, at)))]
