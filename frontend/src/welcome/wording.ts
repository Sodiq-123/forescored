/** What the live example says for the answers so far. Made-up assets only: see forecasts/examples.ts. */
import { examples } from '../forecasts/examples'
import type { Subject } from '../forecasts/subject'
import type { HorizonKey, Outlook } from '../stage/forecast'

export type Level = 'beginner' | 'intermediate' | 'advanced'
export interface Answers { experience: string; horizon: string; interests: string[] }

const [CHIPS, FUND, , OLD, YOUNG] = examples
const AHEAD: Record<HorizonKey, string> = { '1d': 'a day', '1w': 'a week', '1m': 'a month', '1y': 'a year' }

/** How things would be explained, going by experience alone. The knowledge check can change it. */
export const levelOf = (experience: string): Level => (experience === 'experienced' ? 'advanced' : experience === 'some' ? 'intermediate' : 'beginner')
export const horizonOf = (horizon: string) => (horizon || '1m') as HorizonKey

/** The asset drawn: one of the kind picked last. None when only meme coins are picked, which get no forecast. */
export function exampleOf(interests: string[], h: HorizonKey): Subject | null {
  const kind = interests.filter((i) => i !== 'meme').at(-1)
  if (!kind) return interests.length ? null : CHIPS
  if (kind === 'crypto') return OLD.outlooks[h]?.high == null && YOUNG.outlooks[h]?.high != null ? YOUNG : OLD
  return kind === 'funds' ? FUND : CHIPS
}

export const title = (s: Subject, h: HorizonKey) => `${s.name}, ${AHEAD[h]} ahead`
const signed = (v: number) => `${v < 0 ? '−' : '+'}${Math.abs(v)}%`

/** The same forecast in the wording this person would get. */
export function sentence(o: Outlook, h: HorizonKey, level: Level): string {
  if (o.low == null || o.high == null) return 'We have nothing we can stand behind here, so we’d say so and show no range.'
  if (level === 'beginner') return `In ${AHEAD[h]}, the price should be between these two lines. We expect to be right about 8 times in 10.${o.bigger ? ' And it’s likely to move more than it usually does.' : ''}`
  const range = `80% range: ${signed(o.low)} to ${signed(o.high)}.`
  if (o.chance == null || o.usualChance == null) return range
  const chance = `${Math.round(o.chance * 100)}%`, usual = `${Math.round(o.usualChance * 100)}%`
  if (level === 'intermediate') return `${range} Chance of a big move for it, over ${o.limit}%: ${chance}.`
  return `${range} Chance of a move over ±${o.limit}%: ${chance}, against a base rate of ${usual}. The test statistics sit beside it.`
}

const STARTER: [string, string[]][] = [['stocks', ['AAPL', 'MSFT', 'NVDA']], ['funds', ['SPY', 'QQQ']], ['crypto', ['BTC', 'ETH']]]
/** What the watchlist would start with. */
export const starters = (interests: string[]) => STARTER.filter(([kind]) => interests.includes(kind)).flatMap(([, list]) => list)
