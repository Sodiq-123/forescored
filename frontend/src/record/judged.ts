/** What the server's judgement of a method means, in words. The rule is in
 * tracker/judge.go: error scores decide, and only a lead that luck can't explain
 * counts, over at least 20 periods that don't overlap. */
import type { Coverage, HorizonRecord, Judged, Lead, MethodRecord, RangeRecord, Verdict } from '../api'
import { dayMonth } from '../forecasts/days'

export const ENOUGH_PERIODS = 20 // evidence.MinPeriods

export const AHEAD: { [horizon: string]: { name: string; one: string; many: string } } = {
  '1d': { name: 'A day', one: 'day', many: 'days' },
  '1w': { name: 'A week', one: 'week', many: 'weeks' },
  '1m': { name: 'A month', one: 'month', many: 'months' },
  '1y': { name: 'A year', one: 'year', many: 'years' },
}

export const VERDICT: { [v in Verdict]: string } = { better: 'Better than guessing', level: 'No better than guessing', early: 'Too early to tell' }

/** One verdict for several distances: better once any is, early while none can be judged. */
export function overall(judged: (Judged | undefined)[]): Verdict {
  const all = judged.map((j) => j?.verdict)
  return all.includes('better') ? 'better' : all.includes('level') ? 'level' : 'early'
}

export const n = (x: number) => x.toLocaleString()
export const plural = (x: number, one: string, many = `${one}s`) => `${n(x)} ${x === 1 ? one : many}`

/** A stretch of days as people say it: "about 5 months". */
export function howLong(days: number): string {
  if (days < 14) return plural(days, 'day')
  if (days < 75) return `about ${plural(Math.round(days / 7), 'week')}`
  if (days < 700) return `about ${plural(Math.round(days / 30.4), 'month')}`
  return `about ${plural(Math.round(days / 365), 'year')}`
}

const minus = (s: string) => s.replace('-', '−')
const tenth = (x: number) => (100 * x).toFixed(1)
/** Signed, and never "−0.0". */
export const signed = (x: number) => (Number(tenth(x)) === 0 ? '0.0' : x > 0 ? `+${tenth(x)}` : minus(tenth(x)))

export const rightWords = (l: Lead) => `Right ${tenth(l.ours)}%, guessing ${tenth(l.guess)}%. The true lead could be from ${signed(l.low)} to ${signed(l.high)} points.`

export const warnedWords = (l: Lead) => `A big move followed ${tenth(l.ours)}% of ${plural(l.n, 'warning')}. It follows ${tenth(l.guess)}% of all days. The true gap could be from ${signed(l.low)} to ${signed(l.high)} points.`

export function chanceWords(l: Lead): string {
  const size = tenth(Math.abs(l.lead))
  const how = Number(size) === 0 ? 'Its chances were as accurate as guessing' : `Its chances were ${size}% ${l.lead > 0 ? 'more' : 'less'} accurate than guessing`
  return `${how}. The truth could be from ${signed(l.low)}% to ${signed(l.high)}%.`
}

/** What it rests on, and what is still needed. */
export function basis(j: Judged, horizon: string, inUse: boolean): string {
  const { one, many } = AHEAD[horizon]
  if (j.verdict === 'better') return `${plural(j.n, 'forecast')} over ${plural(j.periods, `separate ${one}`, `separate ${many}`)}.`
  const separate = `${plural(j.n, 'forecast')}, but only ${plural(j.periods, `separate ${one}`, `separate ${many}`)}.`
  if (!inUse) return j.periods < ENOUGH_PERIODS ? `${separate} It was replaced before it showed a lead.` : separate
  if (j.verdict === 'early') return `${separate} It takes ${ENOUGH_PERIODS} to judge: ${howLong(j.moreDays)} more.`
  if (j.verdict === 'level' && j.showDays > 0) return `${separate} If its small lead is real, proving it would take ${j.showDays > 3650 ? 'more than 10 years' : `${howLong(j.showDays)} more`}.`
  return separate
}

export function rangeWords(r: RangeRecord): string {
  const inside = `The price ended inside the range ${tenth(r.inside)}% of the time over ${plural(r.n, 'forecast')}. It should be 80%; the truth could be from ${tenth(r.low)}% to ${tenth(r.high)}%.`
  return { holds: `${inside} It holds.`, narrow: `${inside} The range is too narrow.`, wide: `${inside} The range is wider than it needs to be.`, early: `${inside} Too early to tell${r.moreDays ? `: ${howLong(r.moreDays)} more` : ''}.` }[r.verdict]
}

/** How far each side of the mark is drawn, as a share: wide enough for every range that means something. */
export function reach(rows: HorizonRecord[]): number {
  const judged = rows.flatMap((h) => [[h.chances, h.right], [h.size, h.sizeRight]].flatMap(([j, r]) => (j ? [j, r] : [])))
  const widest = Math.max(0, ...judged.flatMap((l) => (l ? [Math.abs(l.low), Math.abs(l.high)] : [])))
  return Math.min(0.2, Math.max(0.05, Math.ceil(widest * 20) / 20))
}

/** Where a range is drawn, in % of the width, and which ends run off the edge. */
export function drawn(l: Pick<Lead, 'lead' | 'low' | 'high'>, far: number) {
  const x = (v: number) => 50 + (50 * Math.max(-far, Math.min(far, v))) / far
  return { left: x(l.low), right: x(l.high), dot: x(l.lead), cutLeft: l.low < -far, cutRight: l.high > far }
}

/** A method with nothing marked yet: what it's waiting for. */
export function waiting(m: MethodRecord): string {
  const open = m.horizons.reduce((sum, h) => sum + h.open, 0)
  const now = `None marked yet. ${plural(open, 'forecast is', 'forecasts are')} waiting for ${open === 1 ? 'its' : 'their'} day.`
  return m.inUse ? `${now} It takes about 4 weeks of results to judge a day ahead, 5 months for a week and 20 months for a month.` : now
}

/** Whether every asset on the list really gets its forecast each trading day. */
export function dailyCount(c: Coverage): string {
  if (!c.since) return `All ${n(c.assets)} assets get a forecast each day they trade. The count starts with the next one.`
  const missed = c.days.filter((d) => d.made < d.expected)
  const lost = missed.reduce((sum, d) => sum + d.expected - d.made, 0)
  const now = `${n(c.current)} of ${n(c.assets)} assets have a forecast from their latest close.`
  const since = `Since ${dayMonth(c.since)}`
  if (!missed.length) return c.days.length === 1 ? `${now} Counting started on ${dayMonth(c.since)}.` : `${now} ${since}, none has been missed in ${plural(c.days.length, 'trading day')}.`
  return `${now} ${since}, ${plural(missed.length, 'day')} of ${n(c.days.length)} fell short, by ${plural(lost, 'forecast')} in all. We never fill them in afterwards.`
}
