import type { HorizonForecast, ReplayOutcome, Report } from '../api'
import { fullDay } from '../forecasts/days'
import { hasRange } from '../forecasts/subject'
import { HORIZONS, type HorizonKey } from '../stage/forecast'

export const AHEAD: Record<string, string> = { '1d': 'Next day', '1w': 'Next week', '1m': 'Next month', '1y': 'Next year' }
export const SHORT: Record<string, string> = { '1d': 'Day', '1w': 'Week', '1m': 'Month', '1y': 'Year' }

export const byKey = (rep: Report, key: string) => rep.horizons.find((h) => h.key === key)
/** The horizon to open on: the one asked for, or the first with a forecast. */
export const openOn = (rep: Report, key: HorizonKey) => (byKey(rep, key)?.available ? key : HORIZONS.find((k) => byKey(rep, k)?.available) ?? key)

const moved = (r: number) => (Math.abs(r) < 0.0005 ? 'was flat' : `${r > 0 ? 'rose' : 'fell'} ${Math.abs(r * 100).toFixed(1)}%`)

/** What happened to one forecast: a short verdict and the sentence behind it. */
export function outcomeWords(h: HorizonForecast, o: ReplayOutcome | undefined): { verdict: string; happened: string } {
  if (!o) return { verdict: 'Nothing to compare.', happened: 'No prices since that day.' }
  const range = !hasRange(h) ? '. It gave no price range we could show' : `, ${o.inRange ? 'inside' : 'outside'} the range it gave`
  const call = o.correct === undefined ? '' : o.correct ? ', and its call was right' : ', and its call was wrong'
  const happened = `${o.complete ? 'By' : 'So far, to'} ${fullDay(o.exitDate)} the price ${moved(o.return)}${range}${call}.`
  const failed = (hasRange(h) && !o.inRange) || o.correct === false
  const verdict = !o.complete ? 'Not due yet.' : !hasRange(h) && o.correct === undefined ? 'It wrote nothing.' : failed ? 'Crossed out.' : 'It stands.'
  return { verdict, happened }
}

const DAY = 86_400_000
const iso = (t: number) => new Date(t).toISOString().slice(0, 10)
export const daysAgo = (n: number, now = Date.now()) => iso(now - n * DAY)
export const presets = (): [label: string, day: string][] => [
  ['1 month ago', daysAgo(31)], ['3 months ago', daysAgo(92)], ['6 months ago', daysAgo(183)], ['1 year ago', daysAgo(366)],
  ['Start of 2024', '2024-01-02'], ['2022 bear-market low', '2022-10-12'], ['COVID crash low', '2020-03-16'],
]
