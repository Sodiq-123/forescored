/** "What's written, and what backs it": the rows of the table, from the report alone. */
import { chancePct } from '../forecasts/howOften'
import { alike, UNCHECKED } from './warnings'
import type { HorizonForecast, SizeView } from '../api'
import { fmtDate } from '../format'
import { CALM, NOTHING_SAID, priceClaims, unitName, type HorizonKey, type Outlook } from '../stage/forecast'
import { usualPercent, type Subject } from '../forecasts/subject'

export interface Row {
  text: string
  claim?: string // the id of the claim on the drawing; nothing was written when it's missing
  tested?: boolean
  about?: string // what the chance is the chance of
  chance: string
  usually: string
  backing: string
}

const pct0 = (x: number) => `${Math.round(100 * x)}%`
const pct1 = (x: number) => `${(100 * x).toFixed(1)}%`
const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
const POOLS: Record<string, string> = { crypto: 'crypto', equity: 'stocks and funds', etf: 'stocks and funds' }

export function backing(s: Subject, h: HorizonKey, f: HorizonForecast | undefined, assetClass: string): Row[] {
  const o = s.outlooks[h] ?? NOTHING_SAID
  const about = POOLS[assetClass]
  const pool = `${about ? `For ${about} a` : 'A'} ${unitName(h)} ahead`
  const claims = priceClaims(s.quote, o, 1, 1)
  const row = (id: string, chance: string, backing: string): Row[] =>
    claims.filter((c) => c.id === id).map((c) => ({ text: capital(c.text), claim: id, chance, usually: '–', backing }))

  const z = s.sizes[h]
  const rows: Row[] = [size(z, o, h, pool, f?.sizeNote)]

  const limits = [...row('high', pct0(o.highHolds ?? 0.9), f?.range?.note ?? 'A rough guide. It hasn’t been tested.'), ...row('low', pct0(o.lowHolds ?? 0.9), 'The same test, with the limit above.')]
  if (limits.length === 1) limits[0].backing = f?.range?.note ?? limits[0].backing
  rows.push(...limits)
  if (f?.range && !f.range.shown) rows.push({ text: 'No price range', chance: '–', usually: '–', backing: f.range.note })

  if (!f?.available) return [...rows, { text: 'Nothing written about direction', chance: '–', usually: '–', backing: f?.reason || 'There isn’t enough price history to test a forecast.' }]
  // Over a month or more they are part of the answer. Our prices count them in.
  const dividends = (assetClass === 'equity' || assetClass === 'etf') && (h === '1m' || h === '1y') ? ', counting dividends' : ''
  const { accuracy, baseAccuracy } = f.validation.ensemble
  if (o.call) {
    const written = claims.some((c) => c.id === 'call')
    const chance = o.call === 'up' ? f.pUp : 1 - f.pUp, usually = o.call === 'up' ? f.baseRate : 1 - f.baseRate
    rows.push({
      text: written ? capital(claims.find((c) => c.id === 'call')!.text) : `Likelier to end ${o.call === 'up' ? 'higher' : 'lower'}`,
      ...(written && { claim: 'call' }), tested: true,
      about: `It ends ${o.call === 'up' ? 'higher' : 'lower'} than today${dividends}`, chance: pct0(chance), usually: pct0(usually),
      backing: `A model passed its test on ${s.name}’s past prices, which is no promise. It was right ${pct1(accuracy)} of the time, against ${pct1(baseAccuracy)} for guessing.`,
    })
  } else {
    rows.push({ text: 'Nothing written about direction', about: `It ends higher than today${dividends}`, chance: pct0(f.pUp), usually: pct0(f.baseRate), backing: f.standing && f.status !== 'validated' ? f.statusNote : DIRECTION[f.status] ?? DIRECTION.no_edge })
  }
  return rows
}

const DIRECTION: Record<string, string> = {
  validated: 'A model passed its test on past prices, but its answer is too close to even to call.',
  weak: 'The evidence is weak, so we make no call.',
  no_edge: 'Nothing we tried here beat guessing by more than luck explains, so we make no call.',
}

function size(z: SizeView | undefined, o: Outlook, h: HorizonKey, pool: string, why?: string): Row {
  const nothing = { text: 'Nothing written about size', chance: '–', usually: '–' }
  if (!z) return { ...nothing, backing: why ?? (h === '1y' ? 'We don’t forecast size a year ahead.' : 'We don’t have a size forecast here yet.') }
  if (!z.tested) return { ...nothing, backing: why ?? 'Nothing we tried has passed its test here, so we make no call.' }
  const about = `It moves more than ${(o.limit ?? usualPercent(z)).toFixed(1)}%, up or down`
  const chances = { about, chance: chancePct(o.chance ?? 0), usually: pct0(o.usualChance ?? 0) }
  if (z.record) {
    if (!o.bigger) return { ...nothing, ...chances, backing: 'Too close to its usual chance to say anything. We write it from 30%.' }
    const since = fmtDate(z.record.from, { month: 'long', year: 'numeric' })
    return {
      text: capital(CALM), claim: 'calm', tested: true, ...chances,
      backing: `Passed its test. ${z.like ? `${pool}, ${pct0(z.like.follows)} of ${alike(z.like, z.unchecked)} came true, tested since ${since}.` : `${pool}, it was tested since ${since}.`} Normally it’s ${pct0(z.record.normal)}.${z.unchecked ? ` ${UNCHECKED}` : ''}`,
    }
  }
  if (!o.bigger) return { ...nothing, ...chances, backing: 'Too close to its usual chance to say anything. We write it at ten points above.' }
  return {
    text: capital(CALM), claim: 'calm', tested: true, ...chances,
    backing: `Passed its test${z.right! - z.guess! < 0.1 ? ', by a small margin' : ''}. ${pool} it was right ${pct1(z.right!)} of the time, against ${pct1(z.guess!)} for guessing.`,
  }
}
