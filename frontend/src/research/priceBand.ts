/** The price since a report was made, as the edge between the case for and the case against. */
import type { ResearchReport, Report, TokenReport } from '../api'
import type { Point } from '../stage/geometry'

const DAY = 86_400_000
const NEAR = 5 * DAY // closes must start this soon after the report to stand for the whole time since

export interface Close { at: number; price: number }

/** Real closes from the report's day on, or nothing when we don't have them all the way. */
export function closesSince(made: string, closes: Close[]): Close[] {
  const from = Date.parse(made)
  const since = closes.filter((c) => c.at > from && c.price > 0)
  return since.length > 2 && since[0].at - from <= NEAR ? since : []
}
export const reportCloses = (r: Pick<Report, 'chart'>): Close[] => r.chart.dates.map((d, i) => ({ at: Date.parse(d), price: r.chart.close[i] }))
export const tokenCloses = (t: Pick<TokenReport, 'history'>): Close[] => (t.history?.candles ?? []).map((c) => ({ at: c.time * 1000, price: c.close }))

export interface Label { x: number; top: number; above: boolean }
export interface Band { line: Point[]; from: Label; to: Label; real: boolean }

export const LABEL = { width: 260, height: 60 }
const GAP = 14 // px between a label and the line

/** Laid out in px. Labels keep clear of the line: on the side it leaves empty, over or under it. */
export function priceBand(then: number, now: number, closes: Close[], made: ResearchReport['createdAt'], end: number, width: number, height: number, margin: number): Band {
  const start = Date.parse(made)
  const known: Close[] = [{ at: start, price: then }, ...closes, { at: Math.max(end, (closes[closes.length - 1]?.at ?? start) + 1), price: now }]
  const prices = known.map((k) => k.price), low = Math.min(...prices), high = Math.max(...prices)
  const pad = LABEL.height + GAP + 4, last = known[known.length - 1].at
  const line = known.map((k): Point => [
    margin + ((k.at - start) / (last - start)) * (width - 2 * margin),
    high === low ? height / 2 : pad + ((high - k.price) / (high - low)) * (height - 2 * pad),
  ])
  const room = Math.min(LABEL.width, (width - 2 * margin) / 2)
  const place = (x: number, above: boolean): Label => {
    const near = [...line.filter((p) => Math.abs(p[0] - x) <= room).map((p) => p[1]), across(line, x === margin ? x + room : x - room)]
    return { x, above, top: above ? Math.min(...near) - GAP - LABEL.height : Math.max(...near) + GAP }
  }
  const fell = now < then
  return { line, real: closes.length > 0, from: place(margin, !fell), to: place(width - margin, fell || now === then) }
}

/** The line's height at x. */
function across(line: Point[], x: number): number {
  const i = Math.max(1, line.findIndex((p) => p[0] >= x)), a = line[i - 1], b = line[i]
  return a[1] + ((b[1] - a[1]) * (x - a[0])) / (b[0] - a[0] || 1)
}

/** Everything under the line, out to both edges of the page. */
export const under = (line: Point[], width: number, height: number) => {
  const first = line[0], last = line[line.length - 1]
  return `M0 ${height + 1}V${first[1].toFixed(1)}${line.map((p) => `L${p[0].toFixed(1)} ${p[1].toFixed(1)}`).join('')}L${width} ${last[1].toFixed(1)}V${height + 1}Z`
}
