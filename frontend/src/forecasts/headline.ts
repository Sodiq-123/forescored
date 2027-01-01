/** What Today says at the top, written from the list. A sentence the data can't support is left out. */
import type { TodayBigMove } from '../api'
import { CALM, type HorizonKey } from '../stage/forecast'
import { pastDay, type Ahead } from './days'
import { shareOfAll } from './howOften'
import type { Subject } from './subject'

export interface Sentence { text: string; soft?: boolean }

const MOST_NAMED = 3
const NOTABLE = 1 // per cent; a smaller move isn't news even for a quiet fund

export function names(list: string[], most = MOST_NAMED): string {
  const shown = list.length > most ? [...list.slice(0, most - 1), `${list.length - most + 1} more`] : list
  return shown.length < 2 ? (shown[0] ?? '') : `${shown.slice(0, -1).join(', ')} and ${shown[shown.length - 1]}`
}

const did = (s: Subject) => `${s.name} ${s.change < 0 ? 'fell' : 'rose'} ${Math.abs(s.change).toFixed(1)}%`
const usualDay = (s: Subject) => s.outlooks['1d']?.usual ?? NOTABLE

/** Moves bigger than that asset's usual day, the most unusual first. */
function moved(list: Subject[], now: Date): string {
  const big = list
    .filter((s) => Math.abs(s.change) >= Math.max(NOTABLE, usualDay(s)))
    .sort((a, b) => Math.abs(b.change) / usualDay(b) - Math.abs(a.change) / usualDay(a))
  if (!big.length) return list.length === 1 ? `${list[0].name} hasn’t moved much.` : 'Nothing on your list has moved much.'
  const [first, second] = big
  const day = (s: Subject) => (s.asOf ? ` ${pastDay(s.asOf, now)}` : '')
  const lead = !second ? did(first) + day(first) : day(first) === day(second) ? `${did(first)} and ${did(second)}${day(first)}` : `${did(first)}${day(first)} and ${did(second)}${day(second)}`
  const others = big.length - 2, rest = list.length - big.length
  const after = others > 0 ? ` ${others === 1 ? 'One other' : `${others} others`} moved more than usual.` : rest > 0 ? ' Nothing else has moved much.' : ''
  return `${lead}.${after}`
}

const OVER: Record<Exclude<HorizonKey, '1d'>, string> = { '1w': 'Over the next week', '1m': 'Over the next month', '1y': 'Over the next year' }

export function headline(list: Subject[], h: HorizonKey, day: Ahead, now: Date): Sentence[] {
  if (!list.length) return []
  const at = (s: Subject) => s.outlooks[h]
  const up = list.filter((s) => at(s)?.call === 'up'), down = list.filter((s) => at(s)?.call === 'down')
  const calls = up.length + down.length
  const said: Sentence[] = [{ text: moved(list, now) }]
  const when = h === '1d' ? day.Start : OVER[h]
  if (up.length) said.push({ text: `${when}, ${names(up.map((s) => s.name))} ${up.length > 1 ? 'are' : 'is'} likelier to go up than down.` })
  if (down.length) said.push({ text: `${when}, ${names(down.map((s) => s.name))} ${down.length > 1 ? 'are' : 'is'} likelier to go down than up.` })

  const sized = list.some((s) => at(s)?.chance != null)
  const bigger = list.filter((s) => at(s)?.bigger).map((s) => s.name)
  const cant = calls ? (calls < list.length ? 'We can’t say which way the rest go' : '') : 'We can’t say which way next'
  if (cant) said.push({ text: h === '1y' && !sized && !calls ? `${cant}, and we don’t forecast how big a year’s move will be.` : `${cant}.`, soft: true })
  if (bigger.length) said.push({ text: `${calls ? 'Expect' : `${when}, expect`} a bigger move than usual from ${names(bigger)}.` })
  return said
}

/** What the words on the list mean, and how far they've been tested. */
export function footnote(list: Subject[], h: HorizonKey): { lead?: string; text: string } {
  const outlooks = list.flatMap((s) => (s.outlooks[h] ? [{ s, o: s.outlooks[h] }] : []))
  const ranged = outlooks.filter(({ o }) => o.low != null)
  const prices = ranged.length ? `We expect ${shareOfAll(ranged.map(({ o }) => o.often))} outcomes to land between the two prices.` : ''
  const bigger = outlooks.filter(({ o }) => o.bigger)
  if (!bigger.length) return { text: prices || 'There’s nothing we can say this far ahead yet.' }
  const sizes = bigger.map(({ s }) => s.sizes[h]), old = sizes.find((z) => z?.right != null), pct = (x: number) => `${Math.round(x * 100)}%`
  const test = old ? ` In testing it was right ${pct(old.right!)} of the time, where guessing gets ${pct(old.guess!)}.`
    : cameTrue(sizes.flatMap((z) => (z?.like ? [z.like.follows] : [])), sizes.length > 1) + (sizes.some((z) => z?.unchecked) ? ' We couldn’t check when some of these report earnings, which can bring a big move.' : '')
  return { lead: CALM.charAt(0).toUpperCase() + CALM.slice(1), text: ` means we expect a bigger move than usual, up or down.${test} ${prices}` }
}

/** The order of the list: calls, then what looks least usual, then the person's own order. */
export function byInterest(list: Subject[], h: HorizonKey): Subject[] {
  const rank = (s: Subject) => {
    const o = s.outlooks[h]
    return o?.call ? 2 : o?.bigger ? 1 + (o.chance ?? 0) - (o.usualChance ?? 0) : 0
  }
  return [...list].sort((a, b) => rank(b) - rank(a))
}

/** How the forecasts whose day has come turned out. */
export function markedSummary(total: number, said: number, right: number): string {
  if (!said) return 'We hadn’t said anything about these a day ahead, so there’s nothing to mark.'
  if (total === 1) return `We were ${right ? 'right' : 'wrong'} about this one.`
  if (said === 1) return `We wrote something about one of these, and it was ${right ? 'right' : 'wrong'}.`
  const outcome = !right ? 'none was right' : right === said ? `${said === 2 ? 'both' : 'all'} were right` : `${right} ${right === 1 ? 'was' : 'were'} right`
  return `We wrote something about ${said === total ? `all ${total}` : `${said} of these`}, and ${outcome}.`
}

/** How past warnings as strong as these turned out: one share, or a span when they differ in strength. */
function cameTrue(follows: number[], several: boolean): string {
  if (!follows.length) return ''
  const all = follows.map((x) => Math.round(x * 100)), low = Math.min(...all), high = Math.max(...all)
  return ` In testing, ${low === high ? `${low}%` : `${low}% to ${high}%`} of warnings as strong as ${several ? 'these' : 'this one'} came true.`
}

/** The same for Today's list of big moves. */
export function bigMovesTest(moves: TodayBigMove[]): string {
  const said = cameTrue(moves.flatMap((m) => (m.follows ? [m.follows] : [])), moves.length > 1)
  return said && `${said.trim()} A move this big normally comes about one time in five.`
}
