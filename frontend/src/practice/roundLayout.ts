/**
 * A practice round as a drawing: six months of prices, then the month that was hidden, with the plan written across it.
 * Uses the forecasts' own scale, so the price touches the words if, and only if, it reached that price.
 */
import { crosses, placeAcross, WEIGHT, wordsWidth } from '../journal/letters'
import type { Point } from '../stage/geometry'
import { above, below, buildScale, logCurve, type Claim } from '../stage/scale'

export interface RoundPlan { stop: number; target: number } // shares of the price: 0.08 is 8%
export interface RoundPrices {
  before: number[] // closes ÷ the day's close, ending with the day itself
  hold: number // days in the hidden month
  after?: number[] // the closes that followed, once decided
  exitBar?: number // the day the stop or target was reached
  exit?: number // and the price it was sold at, ÷ the day's close
}
export interface Room { width: number; height: number; stops: number[]; targets: number[]; narrow?: boolean; small?: boolean }
export interface RoundWords { id: 'stop' | 'target'; text: string; x: number; baseline: number; size: number; width: number; crossed: boolean }
export interface RoundLayout {
  past: Point[] // ends at the day
  month: Point[] // from the day until the trade was over
  rest: Point[] // what happened once it was
  words: RoundWords[]
  day: Point
  stroke: number
  dot: number
  /** The option nearest to a height, for dragging. */
  nearest(id: 'stop' | 'target', y: number): number
}

const USUAL = 6 // per cent; further than this is pulled in
const percent = (x: number) => (x - 1) * 100
const whole = (x: number) => Math.round(x * 100)
export const stopWords = (x: number) => `Not below −${whole(x)}%`
export const targetWords = (x: number) => `Enough at +${whole(x)}%`

export function roundLayout(p: RoundPrices, plan: RoundPlan, room: Room): RoundLayout {
  const { width, height, narrow, small } = room
  const stroke = small ? 3 : narrow ? 4 : 6, dot = small ? 4 : narrow ? 7 : 10
  const pad = small ? 4 : 14, foot = small ? 4 : 38 // the foot holds the labels
  const xDay = Math.round(width * (small ? 0.4 : narrow ? 0.44 : 0.56)), xEnd = width - (small ? 2 : narrow ? 12 : 48)
  const month = xEnd - xDay
  const texts = small ? { stop: `−${whole(plan.stop)}%`, target: `+${whole(plan.target)}%` } : { stop: stopWords(plan.stop), target: targetWords(plan.target) }
  // The words are as wide as the month, so whichever day the price gets there, they are in its way.
  const gap = small ? 3 : dot + 4
  const size = Math.min(height * (small ? 0.24 : 0.2), ...Object.values(texts).map((t) => (month - gap) / wordsWidth(t, 1)))

  const claim = (id: 'stop' | 'target', share: number): Claim => {
    const at = whole(share) * (id === 'stop' ? -1 : 1)
    return { id, side: id === 'stop' ? 'low' : 'high', text: texts[id], weight: WEIGHT, size, dig: Infinity, at: at * 0.999, breaks: (v) => (id === 'stop' ? v <= at + 1e-6 : v >= at - 1e-6) }
  }
  const over = p.exitBar || 0
  const after = p.after ?? []
  const run = over ? [...after.slice(0, over - 1), p.exit ?? after[over - 1]] : after
  const rest = over ? after.slice(over - 1) : []
  const values = [...p.before, ...run, ...rest].map(percent)
  // The scale has room for every choice, so the picture stays still while the plan changes.
  const widest = [claim('stop', Math.max(...room.stops, plan.stop)), claim('target', Math.max(...room.targets, plan.target))]
  const reach = (n: number) => {
    const s = buildScale(widest, logCurve(USUAL, n), stroke)
    const slack = stroke + size * 0.3 // the step into the letters, whichever plan it's drawn for
    return { up: Math.max(s.tip(widest[1]), s.px(Math.max(0, ...values)) + slack), down: Math.max(s.tip(widest[0]), slack - s.px(Math.min(0, ...values))) }
  }
  let lo = 0.5, hi = 600
  for (let i = 0; i < 24; i++) {
    const mid = (lo + hi) / 2, r = reach(mid)
    if (r.up + r.down <= height - pad - foot) lo = mid
    else hi = mid
  }
  const { up } = reach(lo)
  const curve = logCurve(USUAL, lo), y0 = Math.round(pad + up)
  const claims = [claim('target', plan.target), claim('stop', plan.stop)]
  const scale = buildScale(claims, curve, stroke)
  const y = (v: number) => y0 - scale.px(percent(v))
  const day: Point = [xDay, y0]
  const x = (bar: number) => xDay + (bar / p.hold) * month
  const line = [day, ...run.map((v, i): Point => [x(i + 1), y(v)])]
  const final = run.length ? percent(run[run.length - 1]) : 0
  const baselineOf = (c: Claim) => (c.side === 'high' ? y0 - scale.edge(c) - below(c) : y0 + scale.edge(c) + above(c))
  // A price that only just got there is drawn well into the letters, so it can't slip past the short ones.
  const reached = run.length ? claims.find((c) => c.breaks!(final)) : undefined
  const end = line[line.length - 1]
  if (reached) end[1] = reached.side === 'high' ? Math.min(end[1], baselineOf(reached) - size * 0.25) : Math.max(end[1], baselineOf(reached) - size * 0.25)

  return {
    day, stroke, dot, month: run.length ? line : [],
    past: p.before.map((v, i, all): Point => [(i / (all.length - 1)) * xDay, i === all.length - 1 ? y0 : y(v)]),
    rest: rest.length > 1 ? [end, ...rest.slice(1).map((v, i): Point => [x(over + 1 + i), y(v)])] : [],
    words: claims.map((c): RoundWords => {
      const w = wordsWidth(c.text, size)
      const baseline = baselineOf(c)
      let at = xDay + gap
      if (c === reached) {
        at = placeAcross(line, stroke, c.text, baseline, size, Math.max(at, end[0] - w * 0.9), xDay + 1, Math.max(at, xEnd - w) + (small ? 0 : size * 0.6))
      }
      return { id: c.id as RoundWords['id'], text: c.text, x: at, baseline, size, width: w, crossed: run.length > 0 && crosses(line, stroke, c.text, at, baseline, size) }
    }),
    nearest(id, py) {
      const c = claims.find((k) => k.id === id)!
      const options = id === 'stop' ? room.stops : room.targets
      const level = (o: number) => curve.px(whole(o)) + (id === 'stop' ? 0 : below(c)) + above(c) / 2
      const far = Math.abs(py - y0)
      return options.reduce((a, b) => (Math.abs(level(b) - far) < Math.abs(level(a) - far) ? b : a))
    },
  }
}

/** The line drawn as far as this share of the way, by days. */
export function partOf(line: Point[], share: number): Point[] {
  const at = (line.length - 1) * share, i = Math.floor(at)
  if (i >= line.length - 1) return line
  const [a, b] = [line[i], line[i + 1]]
  return [...line.slice(0, i + 1), [a[0] + (b[0] - a[0]) * (at - i), a[1] + (b[1] - a[1]) * (at - i)]]
}
