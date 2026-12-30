/**
 * Rounding limits to prices people can read, in any currency and at any scale.
 *
 * A limit is written in whole units when it is at least two units from today's
 * price ("not above $164"), otherwise in cents, otherwise in as many decimals
 * as it takes. So it never reads the same as today's price or the other limit,
 * and rounding never moves it more than a quarter of the way back.
 */
import { priceDigits } from '../format'

export interface Limits {
  decimals: number // the limits are written with this many
  tick: number // and prices being tried move in 10^-tick
  low?: number // rounded prices; left out when it isn't on its own side of today's price
  high?: number
}

const MAX_DECIMALS = 14
const round = (x: number, decimals: number) => Number(x.toFixed(decimals))

export function roundLimits(price: number, low?: number, high?: number): Limits {
  const distances = [low == null ? 0 : price - low, high == null ? 0 : high - price].filter((d) => d > 0)
  const nearest = Math.min(...distances)
  let decimals = 0
  // Nobody quotes one decimal, so whole units are followed by cents.
  if (distances.length) while (nearest < 2 * 10 ** -decimals && decimals < MAX_DECIMALS) decimals += decimals ? 1 : 2
  const limits: Limits = { decimals, tick: Math.max(decimals, priceDigits(price)) }
  if (low != null && low > 0 && round(low, decimals) < price) limits.low = round(low, decimals)
  if (high != null && round(high, decimals) > price) limits.high = round(high, decimals)
  return limits
}

/** A price moved by this per cent, as a whole number of ticks: exact to compare. */
export const inTicks = (price: number, percent: number, tick: number) => Math.round(price * (1 + percent / 100) * 10 ** tick)
