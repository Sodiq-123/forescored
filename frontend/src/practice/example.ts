import { random } from '../stage/noise'
import type { RoundPrices } from './roundLayout'

/** A made-up six months, for the first screen. */
export const EXAMPLE: RoundPrices = (() => {
  const next = random(2027)
  let v = 0
  const wander = Array.from({ length: 126 }, (_, i) => (v += (next() - 0.5) * 0.036 + (i > 78 && i < 100 ? -0.011 : 0.0028)))
  return { before: wander.map((x) => Math.exp(x - v)), hold: 21 }
})()
