import type { Journal, Position } from '../api'
import { money, nameOf, rate, tradePrice } from './figures'

/** Plain observations from closed trades. Facts only; never advice on what to buy. */
export function lessonsFor(j: Journal): [string, string][] {
  const c = j.closed
  const out: [string, string][] = []
  const gaps = c.filter((p) => p.stop != null && p.exit != null && p.exit < p.stop)
  if (gaps.length === 1) {
    const g = gaps[0]
    out.push(['One loss gapped past its stop.', `${nameOf(g)}’s stop was ${tradePrice(g.stop)}, but it was closed at ${tradePrice(g.exit)}, ${Math.round((1 - g.exit! / g.stop!) * 100)}% lower. Prices can jump straight past a stop, so a stop limits a loss without guaranteeing it.`])
  } else if (gaps.length > 1) {
    out.push([`${gaps.length} losses gapped past their stops.`, 'Prices can jump straight past a stop, so a stop limits a loss without guaranteeing it. Smaller positions keep a gap affordable.'])
  }
  if (c.length >= 3 && j.realized > 0) {
    const best = c.reduce((a, b) => (b.pnl > a.pnl ? b : a))
    if (best.pnl > j.realized * 0.8) {
      const rest = j.realized - best.pnl
      out.push(['One trade made most of the profit.', `${nameOf(best)} made ${money(best.pnl)}. Without it you’d be ${rest < 0 ? 'down' : 'up'} ${money(Math.abs(rest))}. One big winner can hide a weak method, so judge the plan, not just the total.`])
    }
  }
  const wins = c.filter((p) => p.pnl > 0), losses = c.filter((p) => p.pnl < 0)
  if (wins.length >= 2 && losses.length >= 2) {
    const avg = (xs: Position[]) => xs.reduce((s, p) => s + p.days, 0) / xs.length
    if (avg(losses) > 1.5 * avg(wins)) out.push(['You held losers longer than winners.', `On average ${Math.round(avg(losses))} days for losses against ${Math.round(avg(wins))} for gains. Most people do this; the stop you set at the start is there to stop it.`])
  }
  const all = [...c, ...j.open]
  if (all.length >= 3 && all.every((p) => p.kind === 'token')) {
    out.push(['Every trade so far was a meme coin.', `They can lose most of their value in hours, and at ${rate(j.settings.feeToken)} each way the fees came to ${money(j.feesPaid)}. Try the same plan on a stock or a large coin to compare.`])
  }
  const gross = wins.reduce((s, p) => s + p.pnl + p.fees, 0)
  if (out.length < 3 && gross > 0 && j.feesPaid > 0.25 * gross) {
    out.push(['Fees ate a big share of the gains.', `${money(j.feesPaid)} in fees against ${money(gross)} of gains before fees. Fewer, larger-conviction trades keep more of it.`])
  }
  return out.slice(0, 3)
}
