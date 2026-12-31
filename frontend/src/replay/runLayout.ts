/**
 * What we'd have written on a past day, and the closes that followed.
 *
 * The words stand at the day the forecast was for. The closes run up to them, and the last one is carried on
 * through the words as a flat line, so a claim is crossed out exactly when that close proves it wrong.
 * A forecast that isn't due yet has a line that stops short of the words.
 */
import { claimWidth, exampleClaims, NOTHING_SAID, priceClaims, usualMove, type HorizonKey } from '../stage/forecast'
import type { Point } from '../stage/geometry'
import { above, below, breaks, buildScale, logCurve, type Claim, type Scale } from '../stage/scale'
import type { Subject } from '../forecasts/subject'

const BEFORE: Record<HorizonKey, number> = { '1d': 30, '1w': 45, '1m': 90, '1y': 250 } // closes shown before the day
const RUN: Record<HorizonKey, number> = { '1d': 0.1, '1w': 0.17, '1m': 0.27, '1y': 0.32 } // share of the width from the day to the day it was for

export interface RunLayout {
  claims: Claim[]
  baselines: number[] // one for each claim
  scale: Scale
  stroke: number
  height: number
  x0: number // the day
  xDue: number // the day the forecast was for
  xWords: number
  y0: number
  line: Point[] // every close, then the flat end when it's due
  end: Point // the last close
}

/** The largest value from lo to hi that passes, if every smaller one does. */
function largest(lo: number, hi: number, passes: (v: number) => boolean) {
  for (let i = 0; i < 24; i++) {
    const mid = (lo + hi) / 2
    if (passes(mid)) lo = mid
    else hi = mid
  }
  return lo
}

/** Where the words start and how far before them the day is, as shares of the width. */
export interface Place { words: number; run: number }

/** `after` are the closes since, in per cent from the day's own; `bars` is how many the forecast was for. */
export function runLayout(s: Subject, h: HorizonKey, after: number[], bars: number, width: number, height: number, phone: boolean, place: Place = { words: phone ? 0.47 : 0.55, run: RUN[h] * (phone ? 0.9 : 1) }): RunLayout {
  const o = s.outlooks[h] ?? NOTHING_SAID, past = s.past.slice(-BEFORE[h])
  const run = after.slice(0, bars), due = after.length >= bars, last = run.at(-1) ?? 0
  const stroke = phone ? 3 : 5, pad = phone ? 14 : 22
  const xWords = Math.round(width * place.words), xDue = xWords - (phone ? 10 : 26)
  const x0 = Math.round(xDue - width * place.run)

  const room = width - xWords - (phone ? 6 : 24), write = (size: number) => (s.example ? exampleClaims(o, size, size) : priceClaims(s.quote, o, size, size)), one = write(1)
  const size = Math.min(phone ? 40 : 76, height * 0.17, ...one.map((c) => room / (claimWidth(c) + 0.03)))
  const claims = write(size)
  const unit = usualMove(o, Object.values(s.outlooks), past)
  const values = [0, ...past, ...run]
  const wrong = claims.find((c) => c.side !== 'calm' && due && breaks(c, last))

  const make = (n: number, outside: number) => buildScale(claims, logCurve(unit, n), stroke, outside)
  const tip = (z: Scale, side: 'high' | 'low') => Math.max(0, ...claims.filter((c) => c.side === side || c.side === 'calm').map(z.tip))
  const reach = (z: Scale) => ({
    up: Math.max(tip(z, 'high'), z.px(Math.max(...values)) + stroke / 2),
    down: Math.max(tip(z, 'low'), -z.px(Math.min(...values)) + stroke / 2),
  })
  // Past a limit the scale is squeezed, so the close that broke it lands in the letters however far it went.
  const inWords = (z: Scale) => !wrong || Math.abs(z.px(last)) <= z.edge(wrong) + (wrong.side === 'high' ? below(wrong) + above(wrong) * 0.36 : above(wrong) * 0.62)
  const fits = (z: Scale) => { const r = reach(z); return r.up + r.down <= height - 2 * pad }
  const apart = height * (phone ? 0.34 : 0.4)
  const wordsFit = (z: Scale) => fits({ ...z, px: () => 0 }) && claims.filter((c) => c.side !== 'calm').reduce((sum, c) => sum + z.edge(c), 0) <= apart
  const limits = claims.some((c) => c.side !== 'calm')
  const n = largest(0.5, 400, (v) => (limits ? wordsFit(make(v, 0.02)) : fits(make(v, 1))))
  const scale = make(n, limits ? largest(0.004, 1.6, (k) => { const z = make(n, k); return fits(z) && inWords(z) }) : 1)

  const r = reach(scale), y0 = Math.round(pad + r.up + (height - 2 * pad - r.up - r.down) / 2)
  const y = (v: number) => y0 - scale.px(v)
  const line: Point[] = past.map((v, i): Point => [(x0 * i) / past.length, y(v)])
  line.push([x0, y0], ...run.map((v, i): Point => [x0 + ((xDue - x0) * (i + 1)) / bars, y(v)]))
  const end = line[line.length - 1]
  if (due) line.push([width, end[1]])
  const baselines = claims.map((c) => Math.round(c.side === 'calm' ? y0 + (above(c) - below(c)) / 2 : c.side === 'high' ? y0 - scale.edge(c) - below(c) : y0 + scale.edge(c) + above(c)))
  return { claims, baselines, scale, stroke, height, x0, xDue, xWords, y0, line, end }
}
