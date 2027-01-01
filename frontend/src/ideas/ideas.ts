/** Everything we have tested, as claims that past prices either crossed out or didn't. */
import type { RankModel, ScanResult, StrategyResults } from '../api'
import { hasRunOut } from '../forecasts/runOut'
import { byUniverse, H_NEXT, UNIVERSE_ITEMS, UNIVERSE_LABELS } from '../pages/universes'

/** stands: beat guessing. half: signs of skill, not enough to rely on. gone: didn't beat guessing. */
export type Standing = 'stands' | 'half' | 'gone'
export interface Idea { id: string; text: string; standing: Standing; model?: RankModel }

export const GONE: Record<Standing, number> = { stands: 0, half: 0.5, gone: 1 }
const MEANS: Record<Standing, string> = {
  stands: 'Still standing: on past prices it hadn’t seen, it beat guessing by more than luck explains. That is no promise about the next ones.',
  half: 'Crossed halfway: some sign of skill on past prices, not enough to rely on.',
  gone: 'Crossed out: it didn’t beat guessing on past prices.',
}
const LEVEL: Partial<Record<Standing, string>> = { stands: 'Still standing: past prices turned there more often than at the ordinary levels beside it.', gone: 'Crossed out: past prices treated it no better than the ordinary levels beside it.' }
/** What an idea's crossing-out says, in a sentence. */
export const meaning = (i: Idea) => (i.id === 'levels' && LEVEL[i.standing]) || MEANS[i.standing]
const OF: Record<string, Standing> = { validated: 'stands', special: 'stands', weak: 'half' }
const NATURAL = ['1d', '1w', '1m', '1y']
const RANK: Standing[] = ['stands', 'half', 'gone']

export const rankingId = (m: Pick<RankModel, 'universe' | 'horizon'>) => `${m.universe}-${m.horizon}`

/** The ones still standing first. */
export function ideasOf(models: RankModel[], scan: ScanResult | null | undefined, strat: StrategyResults | null | undefined): Idea[] {
  const ideas: Idea[] = models.filter((m) => m.validation)
    .sort((a, b) => byUniverse(a.universe, b.universe) || NATURAL.indexOf(a.horizon) - NATURAL.indexOf(b.horizon))
    .map((model) => ({ id: rankingId(model), text: `${UNIVERSE_LABELS[model.universe] ?? model.universe}, ${H_NEXT[model.horizon] ?? model.horizon}`, standing: OF[model.validation.status] ?? 'gone', model }))
  if (scan) ideas.push({ id: 'scan', text: `Up or down, ${H_NEXT[scan.horizon] ?? scan.horizon}`, standing: (scan.buys?.length ?? 0) + (scan.avoid?.length ?? 0) ? 'stands' : 'gone' })
  const r = strat?.results
  if (r?.value) ideas.push({ id: 'value', text: 'Stronger business, lower price', standing: OF[r.value.status] ?? 'gone' })
  if (r?.levels) ideas.push({ id: 'levels', text: 'The 0.618 level', standing: OF[r.levels.status] ?? 'gone' })
  return ideas.sort((a, b) => RANK.indexOf(a.standing) - RANK.indexOf(b.standing)) // the order within each stays
}

/** The count at the top, in one or two sentences. */
export function countOf(ideas: Idea[], retesting = false): { lead: string; rest: string } {
  if (retesting && !ideas.some((i) => i.model)) return { lead: 'Our rankings are being tested again.', rest: 'It takes a few minutes, and they’ll appear here by themselves.' }
  const n = (s: Standing) => ideas.filter((i) => i.standing === s).length
  const [stands, half, gone] = [n('stands'), n('half'), n('gone')]
  const lead = `We tested ${ideas.length} ${ideas.length === 1 ? 'idea' : 'ideas'} against past prices. ${stands === 0 ? 'None still stands.' : `${stands} still ${stands === 1 ? 'stands' : 'stand'}.`}`
  const parts = [gone > 0 && `crossed out ${gone}`, half > 0 && `got halfway through ${half}`].filter(Boolean)
  return { lead, rest: parts.length ? `The price ${parts.join(' and ')}.` : '' }
}

/** Beating guessing isn't the same as paying: whether trading it would have cost more than its average gain. */
export const costsEatIt = (m?: RankModel) => {
  const s = m?.validation?.strategy
  return !!s && s.breakEvenCost != null && s.breakEvenCost <= s.costPerTrade
}

/** How little even the ones left standing say, from their own top picks today. */
export function modesty(ideas: Idea[], now: number, retesting = false): string {
  if (retesting && !ideas.some((i) => i.model)) return 'Until then, these are the other ideas we’ve tested.'
  const standing = ideas.filter((i) => i.standing === 'stands')
  if (!standing.length) return `${ideas.some((i) => i.standing === 'half') ? 'Some showed a little skill, but not enough to act on.' : 'Nothing we tried has beaten guessing.'} Sitting out is a valid position.`
  const tops = standing.flatMap((i) => (hasRunOut(i.model, now) ? [] : i.model?.live?.[0]?.pOutperform ?? []))
  if (!tops.length) return 'Beating guessing in a test is no promise about tomorrow.'
  const one = standing.length === 1, best = Math.max(...tops), eaten = standing.filter((i) => costsEatIt(i.model)).length
  const pick = `the strongest pick in ${one ? 'it' : 'them'} today has a ${Math.round(best * 100)}% chance of beating the middle of its group.`
  return `${best < 0.6 ? `${one ? 'It beats' : 'They beat'} guessing only by a little: ${pick}` : pick.replace('the', 'The')}${eaten ? ` ${one ? 'Trading it' : `For ${eaten} of them, trading`} would have cost more than it gained.` : ''}`
}

/** The idea to open first: the one a link asked for, else one standing a week ahead whose edge outlasts its costs, else the first of all. */
export function firstIdea(ideas: Idea[], want: { universe: string | null; horizon: string | null; hash: string }): Idea | undefined {
  if (want.hash === '#strategies') {
    const s = ideas.find((i) => i.id === 'value') ?? ideas.find((i) => i.id === 'levels')
    if (s) return s
  }
  const asked = want.universe && ideas.find((i) => i.id === `${want.universe}-${want.horizon ?? '1m'}`)
  if (asked) return asked
  const standing = ideas.filter((i) => i.standing === 'stands')
  const pays = standing.filter((i) => !costsEatIt(i.model))
  return pays.find((i) => i.model?.horizon === '1w') ?? standing.find((i) => i.model?.horizon === '1w') ?? standing[0] ?? ideas.find((i) => i.id === 'stocks-1m') ?? ideas[0]
}

export const itemsOf = (universe: string) => UNIVERSE_ITEMS[universe] ?? 'assets'
