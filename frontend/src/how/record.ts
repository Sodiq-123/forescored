import type { Judged, PublicTrackRecord, Verdict } from '../api'
import { AHEAD, overall } from '../record/judged'

const FOUND: { [v in Verdict]: string } = {
  better: 'has done better than guessing',
  level: 'has done no better than guessing',
  early: 'has too few results to judge',
}

/** What the live record says so far, by the same verdicts the track record page shows. */
export function liveSoFar(rec: Pick<PublicTrackRecord, 'methods'>): string {
  const now = rec.methods.find((m) => m.inUse)
  const before = rec.methods.filter((m) => !m.inUse && m.horizons.some((h) => h.chances))
  const said: string[] = []
  if (now) {
    said.push(say('whether the price rises', now.horizons.map((h) => [h.horizon, h.chances])))
    if (now.horizons.some((h) => h.size)) said.push(say('whether a big move is coming', now.horizons.map((h) => [h.horizon, h.size])))
  }
  if (before.length) {
    const found = overall(before.flatMap((m) => m.horizons.map((h) => h.chances)))
    if (found === 'level') said.push('What we used before it did no better than guessing at up or down, which is why we replaced it.')
    if (found === 'better') said.push('What we used before it did better than guessing at up or down.')
  }
  return said.join(' ')
}

/** One sentence for one question, naming the distances where it beat guessing. */
function say(question: string, judged: [string, Judged | undefined][]): string {
  const found = overall(judged.map(([, j]) => j))
  const where = judged.filter(([, j]) => j?.verdict === 'better').map(([h]) => AHEAD[h].name.toLowerCase())
  const which = found === 'better' && where.length < judged.length ? `, for ${where.join(' and ')} ahead` : ''
  return `On ${question}, the method in use now ${FOUND[found]}${which}.`
}
