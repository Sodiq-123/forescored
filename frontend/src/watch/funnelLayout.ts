/** Four forecasts for one asset on one drawing: the further ahead, the further apart the words stand. */
import type { Subject } from '../forecasts/subject'
import { clamp, type Point } from '../stage/geometry'
import { textWidth } from '../stage/ink'
import { HORIZONS, priceClaims, type HorizonKey } from '../stage/forecast'

/** One limit: a line of small words and, larger, the price. `edge` is where the price would prove it wrong. */
export interface Limit { words: string; price: string; edge: number }
export interface Column { key: HorizonKey; right: number; width: number; size: number; high?: Limit; low?: Limit; missing?: string; quiet?: boolean }
export interface FunnelLayout { y0: number; dot: number; past: Point[]; fan: Point[]; columns: Column[]; small: number; stroke: number }

export const NUMBER_SPACING = -0.035 // em, as in watch.css
const GROWS: Record<HorizonKey, number> = { '1d': 22, '1w': 27, '1m': 34, '1y': 46 } // px, before fitting
const LEAST: Record<HorizonKey, number> = { '1d': 13, '1w': 14, '1m': 15, '1y': 18 }

/** How far from the middle a move stands, from 0 to 1. Squeezed, so a day and a year fit on one drawing, but always in order. */
export const squeeze = (percent: number, unit: number, most: number) => (Math.sign(percent) * Math.log1p(Math.abs(percent) / unit)) / Math.log1p(most / unit)

export function funnelLayout(s: Subject, width: number, height: number, phone: boolean): FunnelLayout {
  const pad = phone ? 16 : 32, small = phone ? 13 : 15, gap = phone ? 9 : 16
  const said = HORIZONS.map((key) => {
    const o = s.outlooks[key]
    const claims = o ? priceClaims(s.quote, o, 1, 1).filter((c) => c.side !== 'calm') : []
    const part = (side: 'high' | 'low') => {
      const c = claims.find((x) => x.side === side)
      if (!c) return undefined
      const [, words, price = ''] = c.text.match(/^(not \w+) ?(.*)$/)!
      return { words, price, at: c.at }
    }
    return { key, high: part('high'), low: part('low'), missing: claims.length ? undefined : s.ranOut?.[key] != null ? 'run out' : o?.up == null ? 'no forecast' : 'no range' }
  })

  // A phone has no room to repeat "not above" four times: the furthest pair says it, and the prices get the space.
  const last = said.map((c) => !c.missing).lastIndexOf(true)
  const quiet = (i: number) => phone && i !== last

  // As large as leaves the past its share of the drawing.
  const widthsAt = (k: number) => said.map(({ key, high, low, missing }, i) => {
    const size = Math.max(LEAST[key], GROWS[key] * k)
    const price = Math.max(0, ...[high, low].map((l) => (l ? textWidth(l.price || l.words, 600, NUMBER_SPACING) * size : 0)))
    return { size, width: Math.ceil(Math.max(price, textWidth(missing ?? (quiet(i) ? 'a month' : 'not above'), 400) * small) + 2) }
  })
  const room = width - 2 * pad - width * (phone ? 0.13 : 0.25) - gap * 4
  let k = 1.7, cells = widthsAt(k)
  while (k > 0.3 && cells.reduce((t, c) => t + c.width, 0) > room) cells = widthsAt((k -= 0.04))
  const all = cells.reduce((t, c) => t + c.width + gap, 0)
  const dot = Math.round(width - pad - all)

  const past = [...s.past.slice(-29), 0]
  const limits = said.flatMap((c) => [c.high?.at, c.low?.at]).filter((v): v is number => v != null && v !== 0)
  const unit = Math.max(0.05, Math.min(...limits.map(Math.abs), 100)) || 1
  const most = Math.max(unit * 2, ...limits.map(Math.abs), ...past.map(Math.abs))
  // Today's price stands where the words above and below it both have room.
  const spread = [...limits, ...past].map((v) => squeeze(v, unit, most))
  const up = Math.max(0.15, ...spread), down = Math.max(0.15, ...spread.map((v) => -v))
  const block = Math.max(...cells.map((c) => c.size)) + small * 1.2 + 14, foot = small + 22
  const reach = Math.max(40, (height - 2 * block - foot) / (up + down))
  const y0 = Math.round(block + up * reach)
  const y = (percent: number) => y0 - squeeze(percent, unit, most) * reach

  let right = dot
  const columns = said.map(({ key, high, low, missing }, i): Column => {
    right += gap + cells[i].width
    const limit = (l: typeof high): Limit | undefined => l && { words: l.words, price: l.price, edge: y(l.at) }
    return { key, right, ...cells[i], high: limit(high), low: limit(low), missing, quiet: quiet(i) }
  })
  const drawn = columns.filter((c) => c.high || c.low)
  const fan: Point[] = drawn.length ? [
    [dot, y0], ...drawn.map((c): Point => [c.right, c.high?.edge ?? y0]),
    ...drawn.map((c): Point => [c.right, c.low?.edge ?? y0]).reverse(),
  ] : []
  return {
    y0, dot, fan, columns, small, stroke: phone ? 3.5 : 5,
    past: past.map((v, i): Point => [(-6 * (past.length - 1 - i) + dot * i) / Math.max(1, past.length - 1), clamp(y(v), 6, height - 6)]),
  }
}
