/**
 * One trade as a drawing: the stop and the target written at their prices, and the price from where it was bought.
 * The scale is the forecasts' own (stage/scale.ts), so the line touches the words if, and only if, the price got there.
 */
import type { Point } from '../stage/geometry'
import { above, below, fitScale, type Claim } from '../stage/scale'
import { crosses, placeAcross, WEIGHT, wordsWidth } from './letters'

export interface Plan {
  entry: number
  stop?: number
  target?: number
  end?: number // the price it was sold at, or today's; not given while a trade is only planned
  past?: number[] // real closes before it, oldest first
}
export interface PlanWords { id: 'stop' | 'target'; text: string; x: number; baseline: number; size: number; crossed: boolean; ghost: boolean }
export interface PlanLayout { words: PlanWords[]; line: Point[]; past: Point[]; start: Point; end?: Point; stroke: number; dot: number }

const PAD = 12
const LABEL = 34 // px kept above and below the start, for its price
const PLAIN = 12 // per cent
const GHOST = { stop: 0.08, target: 0.15 } // where the words wait before there's a price to write

/** `texts` are what stands at the stop and the target; a planned trade without one yet still shows where it will go. */
export function planLayout(p: Plan, texts: { stop: string; target: string }, width: number, height: number, narrow: boolean): PlanLayout {
  const planned = p.end == null
  const percent = (price: number) => (price / p.entry - 1) * 100
  const stroke = narrow ? 5 : 7, dot = narrow ? 7 : 10
  const stop = p.stop && p.stop < p.entry ? percent(p.stop) : planned ? -GHOST.stop * 100 : undefined
  const target = p.target && p.target > p.entry ? percent(p.target) : planned ? GHOST.target * 100 : undefined
  const end = p.end == null ? undefined : percent(p.end)
  const past = (p.past ?? []).map(percent)

  const start = past.length ? Math.round(width * (narrow ? 0.3 : 0.4)) : dot + 2
  const xEnd = planned ? width : width - (narrow ? dot + 2 : 150)
  const left = past.length || planned ? start + dot + (narrow ? 14 : 26) : Math.round(width * 0.28)
  const widest = Math.max(wordsWidth(texts.stop, 1), wordsWidth(texts.target, 1))
  const size = Math.min(height * 0.26, narrow ? 40 : 120, (xEnd - left) / widest)

  const claims: Claim[] = []
  // `at` is the last price that leaves the words standing: a hair before the limit, because reaching it is enough.
  if (target != null) claims.push({ id: 'target', side: 'high', text: texts.target, weight: WEIGHT, size, dig: Infinity, at: target * 0.999, breaks: (v) => v >= target - 1e-9 })
  if (stop != null) claims.push({ id: 'stop', side: 'low', text: texts.stop, weight: WEIGHT, size, at: stop * 0.999, breaks: (v) => v <= stop + 1e-9 })
  const usual = Math.max(0.5, Math.max(Math.abs(stop ?? 0), Math.abs(target ?? 0), Math.abs(end ?? 0) / 3) / 2)
  // Without words to measure against, a small move still has to look small.
  const values = [...past, ...(end == null ? [] : [end]), ...(claims.length ? [] : [-PLAIN, PLAIN])]
  const scale = fitScale(claims, usual, stroke, values, height - PAD * 2, LABEL)
  const y0 = Math.round(PAD + scale.up + (height - PAD * 2 - scale.up - scale.down) / 2)
  const y = (v: number) => y0 - scale.px(v)

  const from: Point = [start, y0]
  const to: Point | undefined = end == null ? undefined : [xEnd, y(end)]
  const line = to ? [from, to] : []
  const baselineOf = (c: Claim) => (c.side === 'high' ? y0 - scale.edge(c) - below(c) : y0 + scale.edge(c) + above(c))
  // A price that only just got there is drawn well into the letters, so nobody has to look twice.
  const reached = to && claims.find((c) => c.breaks!(end!))
  if (to && reached) to[1] = reached.side === 'high' ? Math.min(to[1], baselineOf(reached) - size * 0.35) : Math.max(to[1], baselineOf(reached) - size * 0.35)
  const words = claims.map((c): PlanWords => {
    const high = c.side === 'high'
    const baseline = baselineOf(c)
    let x = left
    if (to && c === reached) {
      // Centred where the line goes through their band.
      const share = (level: number) => Math.min(1, (level - y0) / (to[1] - y0))
      const middle = (share(high ? baseline : baseline - above(c)) + share(high ? baseline - above(c) : baseline)) / 2
      const w = wordsWidth(c.text, size)
      x = placeAcross(line, stroke, c.text, baseline, size, start + middle * (xEnd - start) - w / 2, start + 16, xEnd + 6 - w)
    }
    return { id: c.id as PlanWords['id'], text: c.text, x, baseline, size, ghost: planned && !(high ? p.target : p.stop), crossed: !!to && crosses(line, stroke, c.text, x, baseline, size) }
  })
  return { words, line, start: from, end: to, stroke, dot, past: past.map((v, i): Point => [-8 + (i / past.length) * (start + 8), y(v)]).concat(past.length ? [from] : []) }
}

/** Stands in until a trade has a price: the drawing shows only where the words will go. */
export const UNPRICED: Plan = { entry: 100 }
