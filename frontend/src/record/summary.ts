import type { PublicTrackRecord, TrackStats } from '../api'
import { pct } from '../format'

export const ENOUGH = 30 // fewer scored forecasts than this tells you little

/** How often the better of "always up" and "always down" was right. */
export const guessing = (s: TrackStats) => Math.max(s.baseRate, 1 - s.baseRate)
export const guessWord = (s: TrackStats) => (s.baseRate >= 0.5 ? 'up' : 'down')

/** The lead over guessing that luck alone could easily give: about two standard
 * errors, and never less than two points however many are scored. */
const luck = (n: number) => Math.max(0.02, 1 / Math.sqrt(n))

/** How long the record has been running, in words; '' when the dates don't say. */
function span(since: string, until: string): { text: string; short: boolean } {
  const days = Math.round((Date.parse(until) - Date.parse(since)) / 86_400_000)
  if (!(days > 0)) return { text: '', short: true }
  const say = (n: number, unit: string) => `${n} ${unit}${n === 1 ? '' : 's'}`
  const text = days < 14 ? say(days, 'day') : days < 60 ? `about ${say(Math.round(days / 7), 'week')}` : `about ${say(Math.round(days / 30.4), 'month')}`
  return { text, short: days < 365 }
}

export type Finding = 'few' | 'behind' | 'level' | 'mixed' | 'ahead'

/** How the forecasts did against guessing, put no more strongly than their number allows. */
export function finding(s: TrackStats): Finding {
  const gap = s.hitRate - guessing(s)
  if (s.n < ENOUGH) return 'few'
  if (gap <= 0) return 'behind'
  if (gap <= luck(s.n)) return 'level'
  return s.brier >= 0.25 ? 'mixed' : 'ahead'
}

/** What to bear in mind about the figures, in sentences. */
export function caveats(rec: PublicTrackRecord): string {
  const s = rec.overall
  const rates = `Taken together, the forecasts were right ${pct(s.hitRate)} of the time; always saying “${guessWord(s)}” would have been right ${pct(guessing(s))}.`
  const said: { [f in Finding]: string[] } = {
    few: [`Only ${s.n} ${s.n === 1 ? 'forecast has' : 'forecasts have'} been scored, and a handful can look good or bad by luck.`],
    behind: [rates],
    level: [rates, 'That lead is small enough to be luck.'],
    mixed: [rates, 'But the chances it gave were no more accurate than saying 50% every time.'],
    ahead: [rates, 'Forecasts made close together tend to be right or wrong together, so this is weaker proof than the count suggests.'],
  }
  const rest = said[finding(s)]
  if (rec.noEdge > rec.total / 2) rest.push('Most of them were labelled “no proven edge” when they were made, which is a warning not to rely on them.')
  const { text, short } = span(rec.since, rec.lastScored)
  if (text && short) rest.push(`The record covers ${text}, which is short; it keeps running.`)
  return rest.join(' ')
}
