import type { PracticeRound } from '../api'
import { fmtDate, price } from '../format'
import type { RoundPrices } from './roundLayout'

export const HOLD = 21 // trading days in the hidden month, until the round says otherwise
export const percent = (x: number) => `${Math.round(x * 100)}%`
export const dollars = (x: number) => '$' + price(x)
export const longDate = (d?: string) => (d ? fmtDate(d, { day: 'numeric', month: 'long', year: 'numeric' }) : '')
/** Keeps a minus sign on the same line as its dollars. */
export const joined = (t: string) => t.replace(/([−+])\$/g, '$1\u2060$$')
export const gain = (x: number) => joined(`${x < 0 ? '−' : '+'}$${Math.abs(x).toLocaleString(undefined, { maximumFractionDigits: 0 })}`)

export const MISSING = 'Most companies that went bust or were bought out are missing, because free price data drops them, so real life has more disasters than these rounds. Rising and falling months come up about equally often here, unlike in real markets, so your practice win rate isn’t a forecast of real results.'

/** The prices of a round. What came after is there only once it's decided. */
export function pricesOf(r: PracticeRound): RoundPrices {
  const plan = { stop: r.stopPct ?? 0, target: r.targetPct ?? 0 }
  if (!r.decided) return { before: r.before, hold: r.hold ?? HOLD }
  const reached = r.result === 'stop' || r.result === 'target'
  // The price it was sold at, never short of the stop or target it's said to have reached.
  const sold = r.exitPrice && r.entry ? r.exitPrice / r.entry : undefined
  const exit = r.result === 'stop' ? Math.min(sold ?? 9, 1 - plan.stop) : Math.max(sold ?? 0, 1 + plan.target)
  return { before: r.before, hold: r.hold ?? HOLD, after: r.after ?? [], ...(reached && r.exitBar && { exitBar: r.exitBar, exit }) }
}

export function describe(r: PracticeRound): string {
  if (!r.decided) return 'Six months of daily prices up to the day. What came after is hidden. Your stop and target are written on it.'
  const how = r.result === 'target' ? 'It reached the target' : r.result === 'stop' ? 'It fell to the stop' : 'It reached neither the stop nor the target'
  return `Six months of prices up to the day, then the month after. ${how}${r.exitBar && r.result !== 'time' ? ` on day ${r.exitBar}` : ''}.`
}
