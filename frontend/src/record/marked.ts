/** The forecasts that have been marked, and what they add up to. */
import type { PublicForecast } from '../api'
import { assetName } from './names'

/** Reads the public CSV. Columns are found by name, and no value has a comma in it. */
export function parseRecord(csv: string): PublicForecast[] {
  const [header, ...lines] = csv.trim().split(/\r?\n/)
  const columns = header.split(',')
  return lines.map((line) => {
    const cells = line.split(',')
    const get = (name: string) => cells[columns.indexOf(name)] ?? ''
    const optional = (name: string) => (get(name) === '' ? undefined : Number(get(name)))
    const yes = (name: string) => (get(name) === '' ? undefined : get(name) === 'true')
    return {
      symbol: get('symbol'), horizon: get('horizon'), madeOn: get('madeOn'), scoredOn: get('scoredOn'), signal: get('signal'), status: get('status'),
      pUp: Number(get('pUp')), return: Number(get('return')), right: get('right') === 'true', method: Number(get('method')), called: get('called') === 'true',
      sizeChance: optional('sizeChance'), sizeLimit: optional('sizeLimit'), sizeWarned: yes('sizeWarned'), sizePassed: yes('sizePassed'),
    }
  })
}

/** Which way a forecast leaned; the server marks it by the same rule. */
export const saidUp = (f: Pick<PublicForecast, 'signal' | 'pUp'>) => (f.signal.includes('BUY') ? true : f.signal.includes('SELL') ? false : f.pUp > 0.5)
/** The chance it gave to the way it leaned, in per cent. */
export const leaned = (f: Pick<PublicForecast, 'signal' | 'pUp'>) => `${(100 * (saidUp(f) ? f.pUp : 1 - f.pUp)).toFixed(1)}%`

/** Forecasts that said up or down, oldest mark first. The method in use now often makes no call, which can't be right or wrong. */
export const calls = (all: PublicForecast[]) => all.filter((f) => f.method < 2 || f.called).sort((a, b) => a.scoredOn.localeCompare(b.scoredOn))

export interface Filter { horizon: string; right?: boolean; name: string }
export const EVERYTHING: Filter = { horizon: '', name: '' }
export const matches = (f: PublicForecast, by: Filter) =>
  (!by.horizon || f.horizon === by.horizon) &&
  (by.right === undefined || f.right === by.right) &&
  `${f.symbol} ${assetName(f.symbol)}`.toLowerCase().includes(by.name.trim().toLowerCase())

/** How it stood at the end of a day. */
export interface Standing { date: string; marked: number; right: number }
export const share = (s: Standing) => (100 * s.right) / s.marked

/** The running share right, day by day. It starts once there are enough marks for one more not to swing it. */
export function standings(sorted: PublicForecast[]): Standing[] {
  const days: Standing[] = []
  let marked = 0, right = 0
  for (const f of sorted) {
    marked++
    if (f.right) right++
    const last = days[days.length - 1]
    if (last?.date === f.scoredOn) Object.assign(last, { marked, right })
    else days.push({ date: f.scoredOn, marked, right })
  }
  const enough = Math.max(30, Math.floor(marked / 6))
  return days.filter((d) => d.marked >= enough)
}
