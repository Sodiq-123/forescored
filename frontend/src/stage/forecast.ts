/** A forecast as claims a price can cross out, and as words. */
import { money, priceDigits } from '../format'
import { textWidth } from './ink'
import { inTicks, roundLimits } from './prices'
import type { Claim } from './scale'

export type HorizonKey = '1d' | '1w' | '1m' | '1y'
export const HORIZONS: HorizonKey[] = ['1d', '1w', '1m', '1y']

/** What is said about one asset at one distance ahead. Moves are in per cent, chances from 0 to 1. */
export interface Outlook {
  low?: number // we expect it to end between these two
  high?: number
  often?: number // how often such a range held in testing, and each of its ends; 8 in 10 and 9 in 10 when missing
  highHolds?: number
  lowHolds?: number
  usual?: number // the size of its usual move
  limit?: number // the size of a big move for it, one in five
  chance?: number // of a move over the limit, or over the usual one when there is no limit; missing when the model hasn't passed its test
  usualChance?: number
  bigger: boolean // we say to expect a bigger move than usual
  up?: number // chance it ends higher
  usualUp?: number
  call?: 'up' | 'down' // only with a tested model
}

/** When there is no forecast at all. */
export const NOTHING_SAID: Outlook = { bigger: false }

export interface Quote { price: number; currency: string }

export const CALM = 'not this calm'
const CALM_SPACING = -0.022 // em, as in stage.css
const LIMIT_SPACING = -0.01
/** How wide the claims come out at 1px, to choose their size by. */
export const calmWidth = () => textWidth(CALM, 500, CALM_SPACING)
export const claimWidth = (c: Claim) => textWidth(c.text, c.weight, c.weight === 500 ? CALM_SPACING : LIMIT_SPACING)

const HIGH = { id: 'high', side: 'high', weight: 400 } as const
const LOW = { id: 'low', side: 'low', weight: 400 } as const

const moved = (price: number, percent?: number) => (percent == null ? undefined : price * (1 + percent / 100))
const limitsOf = ({ price }: Quote, o: Outlook) => roundLimits(price, moved(price, o.low), moved(price, o.high))

/** The claims for real prices. A limit is the number you can read: "not above $164" is wrong at $164.01. */
export function priceClaims(quote: Quote, o: Outlook, size: number, calmSize: number): Claim[] {
  const { price, currency } = quote
  const { low, high, tick, decimals } = limitsOf(quote, o)
  const limit = (base: typeof HIGH | typeof LOW, value: number): Claim => {
    const at = Math.round(value * 10 ** tick)
    return {
      ...base, size,
      text: `not ${base.side === 'high' ? 'above' : 'below'} ${money(value, currency, decimals)}`,
      at: (value / price - 1) * 100,
      step: 101 / (price * 10 ** tick), // just over one tick
      breaks: (v) => (base.side === 'high' ? inTicks(price, v, tick) > at : inTicks(price, v, tick) < at),
    }
  }
  const claims: Claim[] = []
  // A call takes the place of the limit on the side it rules out. When we also
  // expect a big move, that claim is already there and the call is only listed.
  const call = o.bigger ? undefined : o.call
  if (call === 'down') claims.push({ ...HIGH, id: 'call', weight: 500, size, at: 0, text: 'not higher' })
  else if (high != null) claims.push(limit(HIGH, high))
  if (o.bigger && o.usual) claims.push({ id: 'calm', side: 'calm', weight: 500, size: calmSize, at: o.usual, text: CALM })
  if (call === 'up') claims.push({ ...LOW, id: 'call', weight: 500, size, at: 0, text: 'not lower' })
  else if (low != null) claims.push(limit(LOW, low))
  return claims
}

/** The claims for a made-up example: no prices, so the words point at the place instead. */
export function exampleClaims(o: Outlook, size: number, calmSize: number): Claim[] {
  const claims: Claim[] = []
  if (o.high != null) claims.push({ ...HIGH, size, at: o.high, text: 'not above here' })
  if (o.bigger && o.usual) claims.push({ id: 'calm', side: 'calm', weight: 500, size: calmSize, at: o.usual, text: CALM })
  if (o.low != null) claims.push({ ...LOW, size, at: o.low, text: 'not below here' })
  return claims
}

/** How the prices in one forecast are written. */
export function pricing(quote: Quote, o: Outlook) {
  const { price, currency } = quote
  const { low, high, tick, decimals } = limitsOf(quote, o)
  const exact = (percent: number) => inTicks(price, percent, tick) / 10 ** tick
  return {
    low: low == null ? '' : money(low, currency, decimals),
    high: high == null ? '' : money(high, currency, decimals),
    /** The nearest move that ends on a price it can really have. */
    snap: (percent: number) => (percent ? (exact(percent) / price - 1) * 100 : 0),
    /** A price being tried: as short as the limits, unless that would read the same as one of them or as today's price. */
    tried(percent: number) {
      const p = exact(percent), short = Number(p.toFixed(decimals))
      const same = short === low || short === high || short === Number(price.toFixed(decimals))
      return money(p, currency, same ? Math.max(tick, priceDigits(price)) : decimals)
    },
  }
}

/** Closes as per cent from the latest one, which is today's price, without it. */
export function history(closes: number[], count = Infinity): number[] {
  const latest = closes[closes.length - 1]
  return closes.slice(-count, -1).map((c) => (c / latest - 1) * 100)
}

/** The move the scale is measured in: this distance's usual move, or a stand-in from the past. */
export function usualMove(o: Outlook, others: Outlook[], past: number[]): number {
  const known = o.usual ?? others.findLast((x) => x.usual)?.usual
  if (known) return known
  const steps = past.slice(1).map((v, i) => Math.abs(v - past[i])).sort((a, b) => a - b)
  return Math.max(0.05, steps[steps.length >> 1] ?? 1)
}

const UNITS: Record<HorizonKey, string> = { '1d': 'day', '1w': 'week', '1m': 'month', '1y': 'year' }
export const unitName = (h: HorizonKey) => UNITS[h]
