/** What the asset page says in words. Each sentence comes from the forecast; one it can't support isn't written. */
import type { Ahead } from '../forecasts/days'
import type { Subject } from '../forecasts/subject'
import type { Sentence } from '../forecasts/headline'
import { NOTHING_SAID, pricing, unitName, type HorizonKey } from '../stage/forecast'
import type { Tried } from './Field'

const ahead = (h: HorizonKey, day: Ahead) => (h === '1d' ? day.when : `over the next ${unitName(h)}`)

export function short(s: Subject, h: HorizonKey, day: Ahead): Sentence[] {
  const o = s.outlooks[h] ?? NOTHING_SAID, when = ahead(h, day)
  if (o.call) {
    return [{ text: `${s.name} is likelier to ${o.call === 'up' ? 'rise than fall' : 'fall than rise'} ${when}.` }, ...(o.bigger ? [{ text: 'Expect a bigger move than usual.' }] : [])]
  }
  const cant = { text: 'We can’t say which way.', soft: true }
  if (o.bigger) return [{ text: `Expect a bigger move than usual ${when}.` }, cant]
  if (o.low == null && o.high == null) return [{ text: `We’ve nothing to say about ${s.name} ${when}.` }]
  if (o.chance != null) return [{ text: `Expect a move of about the usual size ${when}.` }, cant]
  return [{ text: h === '1y' ? 'We don’t forecast how big a year’s move will be.' : 'We can’t say how big a move to expect.' }, cant]
}

/** The sentence under the drawing. */
export function reading(s: Subject, h: HorizonKey, tried: Tried | null): string {
  if (tried) {
    if (tried.crossed.length) return `At ${tried.price} it crosses out ${tried.crossed.map((c) => `“${c.text}”`).join(' and ')}. We’d be wrong, and we’d leave it up.`
    return tried.arrived ? `At ${tried.price} everything we wrote still stands.` : `Pull it across the words to see what ${tried.price} would cross out.`
  }
  const o = s.outlooks[h] ?? NOTHING_SAID, { low, high } = pricing(s.quote, o)
  if (low && high) return `Eight times in ten, we’d expect it between ${low} and ${high}.`
  if (o.bigger) return `Not this calm: we expect it to move more than ${o.usual!.toFixed(1)}%, up or down. We don’t have a price range a ${unitName(h)} ahead yet.`
  if (h === '1y') return 'We don’t forecast the size of a year’s move, and we don’t have a price range for this one yet. So we say nothing.'
  if (o.chance != null) return `A move over ${o.usual!.toFixed(1)}% has a ${Math.round(100 * o.chance)}% chance, and usually it’s ${Math.round(100 * (o.usualChance ?? 0))}%. That’s too close to say anything, and we don’t have a price range yet.`
  return 'We don’t have anything that’s passed its test here, so we say nothing.'
}
