/**
 * THE RULE: a claim is crossed out if, and only if, the price line touches its
 * letters, and that always agrees with the numbers.
 *
 * It holds by construction. `breaks` alone decides whether a claim is wrong at
 * a price. The vertical scale is then built round the words: a price that
 * leaves a claim standing is drawn clear of its letters, one that breaks it is
 * drawn inside them, and there is a small step between the two. A plain scale
 * can't do that, because a price one cent past a limit would sit in the gap
 * between the limit and the word.
 *
 * Values are per cent from today's price. Pixels are measured from today's
 * price too, and grow upwards.
 */
import { ink, type Weight } from './ink'

/** high: "not above this" · low: "not below this" · calm: "it won't stay this still" */
export type Side = 'high' | 'low' | 'calm'

export interface Claim {
  id: string
  side: Side
  text: string
  weight: Weight // 500 when the claim's model passed its test, 400 when it wasn't tested
  size: number // px
  at: number // the last value at which a limit holds; for calm, the first move that is big enough
  step?: number // the smallest move past `at` that breaks a limit (0.01 if not given)
  breaks?: (value: number) => boolean // for limits decided on a rounded price
  dig?: number // how far below the baseline the line may first enter a high claim, px
  note?: string
  x?: number // px; otherwise the stage's own column
}

/** Moves are compared to a hundredth of a per cent, which is what gets written. */
export const round2 = (v: number) => Math.round(v * 100) / 100

/** Whether the claim is wrong at this value. Nothing else decides it. */
export function breaks(c: Claim, value: number): boolean {
  if (c.breaks) return c.breaks(value)
  if (c.side === 'calm') return round2(Math.abs(value)) <= c.at
  return c.side === 'high' ? round2(value) > round2(c.at) : round2(value) < round2(c.at)
}

export const above = (c: Claim) => ink(c.text, c.weight).above * c.size
export const below = (c: Claim) => ink(c.text, c.weight).below * c.size

/** Space kept between a standing claim's letters and the middle of the line. */
export const clearance = (stroke: number) => stroke / 2 + 2
/** How far into the letters the line is drawn when it breaks a claim. */
export const BITE = 1.5

/** Turns a distance from today's price into pixels and back. */
export interface Curve { px(value: number): number; value(px: number): number }

/** Distance in the asset's own usual moves, with far-off prices pulled in. */
export const logCurve = (usual: number, size: number): Curve => ({
  px: (v) => Math.sign(v) * size * Math.log1p(Math.abs(v) / usual),
  value: (y) => Math.sign(y) * usual * Math.expm1(Math.abs(y) / size),
})

export interface Scale extends Curve {
  edge(c: Claim): number // where a claim's ink starts, px from today's price
  tip(c: Claim): number // and where it ends
}

/**
 * Builds the stepped scale from a plain one. `outside` stretches or squeezes
 * what lies past the limits, so the past can use the room the words leave.
 */
export function buildScale(claims: Claim[], plain: Curve, stroke: number, outside = 1): Scale {
  const clear = clearance(stroke)
  const calm = claims.find((c) => c.side === 'calm')
  const high = claims.find((c) => c.side === 'high'), low = claims.find((c) => c.side === 'low')
  const limit = (v: number) => (v > 0 ? high : low)
  // The calm claim sits across today's price: half its ink above, half below.
  const half = calm ? (above(calm) + below(calm)) / 2 : 0
  const inside = half - BITE, outsideCalm = half + clear
  const calmPx = calm ? plain.px(calm.at) : 0
  // The step taken at a limit: over the gap, and into the letters.
  const step = (c: Claim) => clear + BITE + (c.side === 'high' ? Math.min(below(c), c.dig ?? 4) : 0)

  const px = (v: number): number => {
    if (!v) return 0
    const far = Math.abs(plain.px(v))
    let y = !calm ? far : breaks(calm, v) ? (Math.min(far, calmPx) * inside) / calmPx : outsideCalm + Math.max(0, far - calmPx)
    const c = limit(v)
    if (c && breaks(c, v)) {
      const held = Math.abs(px(c.at))
      y = held + step(c) + Math.max(0, y - held) * outside
    }
    return Math.sign(v) * y
  }

  const value = (y: number): number => {
    if (!y) return 0
    const sign = Math.sign(y), c = limit(y)
    let left = Math.abs(y)
    if (c) {
      const held = Math.abs(px(c.at)), jump = step(c)
      // Nothing is drawn within the step, so take the nearer side of it.
      if (left > held) {
        if (left < held + jump / 2) return c.at
        if (left <= held + jump) return c.at + sign * (c.step ?? 0.01)
        left = held + (left - held - jump) / outside
      }
    }
    if (!calm) return sign * plain.value(left)
    if (left <= inside) return sign * plain.value((left * calmPx) / inside)
    if (left < outsideCalm) return sign * (left - inside < outsideCalm - left ? calm.at : calm.at + 0.01)
    return sign * plain.value(left - outsideCalm + calmPx)
  }

  const edge = (c: Claim) => (c.side === 'calm' ? half : Math.abs(px(c.at)) + clear)
  const tip = (c: Claim) => (c.side === 'calm' ? half : edge(c) + above(c) + below(c))
  return { px, value, edge, tip }
}

/** How far a price can be pulled: well into the letters of each limit, or a little past the calm claim. */
export function reachOf(claims: Claim[], s: Scale): { min: number; max: number } {
  const find = (side: Side) => claims.find((c) => c.side === side)
  const high = find('high'), low = find('low'), calm = find('calm')
  const beyond = calm ? s.edge(calm) * 2.4 : 40
  return {
    max: s.value(high ? s.edge(high) + below(high) + high.size * 0.42 : beyond),
    min: s.value(low ? -s.edge(low) - low.size * 0.42 : -beyond),
  }
}

/** The largest x in lo–hi that still passes, assuming smaller ones do too. */
function largest(lo: number, hi: number, passes: (x: number) => boolean): number {
  for (let i = 0; i < 22; i++) {
    const mid = (lo + hi) / 2
    if (passes(mid)) lo = mid
    else hi = mid
  }
  return lo
}

const extremes = (values: number[]) => ({ max: Math.max(0, ...values), min: Math.min(0, ...values) })

/** The smallest gap between the calm claim and a limit, px. */
function gap(s: Scale, claims: Claim[]): number {
  const calm = claims.find((c) => c.side === 'calm')
  if (!calm) return Infinity
  return Math.min(Infinity, ...claims.filter((c) => c !== calm).map((c) => s.edge(c) - s.edge(calm)))
}

export interface Fit extends Scale {
  up: number // px needed above today's price
  down: number // and below it
  gap: number
}

/** The biggest scale at which the past and the words fit in this height. */
export function fitScale(claims: Claim[], usual: number, stroke: number, past: number[], height: number, atLeast = 0): Fit {
  const { max, min } = extremes(past)
  const tip = (s: Scale, side: Side) => Math.max(0, ...claims.filter((c) => c.side === side).map(s.tip))
  const at = (size: number) => {
    const s = buildScale(claims, logCurve(usual, size), stroke)
    const calm = tip(s, 'calm')
    return {
      ...s,
      up: Math.max(atLeast, s.px(max) + stroke / 2, tip(s, 'high'), calm),
      down: Math.max(atLeast, -s.px(min) + stroke / 2, tip(s, 'low'), calm),
    }
  }
  const s = at(largest(0.5, 400, (size) => { const f = at(size); return f.up + f.down <= height }))
  return { ...s, gap: gap(s, claims) }
}

export interface RowFit extends Scale { y0: number; gap: number }

/**
 * The scale for a list row. The words sit in the middle with clear space above
 * and below, the two limits never drift further apart than `apart`, and the
 * past is squeezed to fit round them.
 */
export function fitRow(claims: Claim[], usual: number, stroke: number, past: number[], height: number, room: { clear: number; apart: number; pad: number }): RowFit {
  const { max, min } = extremes(past)
  const find = (side: Side) => claims.find((c) => c.side === side)
  const high = find('high'), low = find('low'), calm = find('calm')
  const inner = height - 1 // the row's hairline
  const make = (size: number, outside: number) => buildScale(claims, logCurve(usual, size), stroke, outside)
  const tip = (s: Scale, c?: Claim) => (c ? s.tip(c) : calm ? s.tip(calm) : 0)
  const middle = (s: Scale) => Math.round((inner + tip(s, high) - tip(s, low)) / 2)
  const pastFits = (s: Scale, y0: number) => s.px(max) + stroke / 2 <= y0 - room.pad && -s.px(min) + stroke / 2 <= inner - y0 - room.pad
  const wordsFit = (s: Scale) =>
    tip(s, high) + tip(s, low) <= inner - 2 * room.clear && (!!calm || !high || !low || s.edge(high) + s.edge(low) <= room.apart)

  const limits = !!(high || low)
  const size = largest(0.5, 400, (n) => { const s = make(n, 1); return limits ? wordsFit(s) : pastFits(s, middle(s)) })
  const y0 = middle(make(size, 1))
  const s = make(size, limits ? largest(0.02, 3, (k) => pastFits(make(size, k), y0)) : 1)
  return { ...s, y0, gap: gap(s, claims) }
}
