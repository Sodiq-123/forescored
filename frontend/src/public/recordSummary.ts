import type { PublicTrackRecord, TrackStats } from '../api'
import { pct } from '../format'

const ENOUGH = 30 // fewer scored forecasts than this tells you little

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

/** What the scored forecasts show, said no more strongly than they allow. */
export function summarise(rec: PublicTrackRecord): { lead: string; rest: string } {
  const s = rec.overall
  const guess = guessing(s)
  const gap = s.hitRate - guess
  const always = `always saying “${guessWord(s)}”`
  const rates = `Taken together, the forecasts were right ${pct(s.hitRate)} of the time; ${always} would have been right ${pct(guess)}.`

  let lead: string
  const rest: string[] = []
  if (s.n < ENOUGH) {
    lead = 'too few to say.'
    rest.push(`Only ${s.n} ${s.n === 1 ? 'forecast has' : 'forecasts have'} been scored, and a handful can look good or bad by luck.`)
  } else if (gap <= 0) {
    lead = "it doesn't beat guessing."
    rest.push(rates)
  } else if (gap <= luck(s.n)) {
    lead = 'about level with guessing.'
    rest.push(rates, 'That lead is small enough to be luck.')
  } else if (s.brier >= 0.25) {
    lead = 'a mixed result.'
    rest.push(rates, 'But the chances it gave were no more accurate than saying 50% every time.')
  } else {
    lead = "it's ahead of guessing."
    rest.push(rates, 'Forecasts made close together tend to be right or wrong together, so this is weaker proof than the count suggests.')
  }

  if (rec.noEdge > rec.total / 2) rest.push('Most of them were labelled “no proven edge” when they were made, which is a warning not to rely on them.')
  const { text, short } = span(rec.since, rec.lastScored)
  if (text && short) rest.push(`The record covers ${text}, which is short; it keeps running.`)
  return { lead, rest: rest.join(' ') }
}
