/** How often tomorrow's range would have held on the days gone by. */
import { DAYS } from './heldLayout'

const YEAR = 250 // days compared with, if there are that many

export interface Held { moves: number[]; dates: [first: string, last: string]; low: number; high: number; decimals: number; title: string; text: string }

const middle = (values: number[]) => {
  const v = values.map(Math.abs).sort((a, b) => a - b), n = v.length
  return n % 2 ? v[n >> 1] : (v[n / 2 - 1] + v[n / 2]) / 2
}

/** Null when the range is one-sided or there are too few days to compare it with. */
export function held(name: string, closes: number[], dates: string[], range: { low?: number; high?: number }): Held | null {
  const moves = closes.slice(1).map((c, i) => (c / closes[i] - 1) * 100).slice(-YEAR)
  if (moves.length < DAYS || !((range.low ?? 0) < 0 && (range.high ?? 0) > 0)) return null
  let decimals = 1
  while (Math.min(-range.low!, range.high!) < 2 * 10 ** -decimals && decimals < 4) decimals++
  const [low, high] = [range.low!, range.high!].map((v) => Number(v.toFixed(decimals)))
  const inside = (list: number[]) => list.filter((v) => v >= low && v <= high).length

  const recent = moves.slice(-DAYS), kept = inside(recent)
  const verdict = kept < 16 ? 'We aim for 8 in 10, so lately it would have been too narrow.' : kept > 18 ? 'We aim for 8 in 10, so it may be too wide.' : 'We aim for 8 in 10, so that’s about right.'
  let longer = ''
  if (moves.length >= 100) {
    const was = middle(moves.slice(0, -DAYS)), late = middle(recent)
    longer = ` Over the last ${moves.length} days it would have held on ${inside(moves)}.`
    const calmer = late > was * 1.4
    if (calmer || was > late * 1.4) longer += ` ${name} was ${calmer ? 'calmer' : 'less calm'} before that: its typical day was ${was.toFixed(1)}%, and lately it’s ${late.toFixed(1)}%.`
  }
  return { moves: recent, dates: [dates[dates.length - DAYS], dates[dates.length - 1]], low, high, decimals, title: `This range would have held on ${kept} of the last ${DAYS} days.`, text: verdict + longer }
}
