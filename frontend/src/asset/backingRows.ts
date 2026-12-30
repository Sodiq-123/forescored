/** "What's written, and what backs it": the rows of the table, from the report alone. */
import type { HorizonForecast, SizeView } from '../api'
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
  const rows: Row[] = [size(z, o, h, pool)]

  const seen = f?.vol?.eval
  const rough = `A rough guide.${seen?.n ? ` In the past, ranges like this held ${pct0(seen.coverage)} of the time, and we aim for 80%.` : ' It hasn’t been tested.'}`
  rows.push(...row('high', '90%', rough), ...row('low', '90%', rough))

  if (!f?.available) return [...rows, { text: 'Nothing written about direction', chance: '–', usually: '–', backing: f?.reason || 'There isn’t enough price history to test a forecast.' }]
  const { accuracy, baseAccuracy } = f.validation.ensemble
  if (o.call) {
    const written = claims.some((c) => c.id === 'call')
    const chance = o.call === 'up' ? f.pUp : 1 - f.pUp, usually = o.call === 'up' ? f.baseRate : 1 - f.baseRate
    rows.push({
      text: written ? capital(claims.find((c) => c.id === 'call')!.text) : `Likelier to end ${o.call === 'up' ? 'higher' : 'lower'}`,
      ...(written && { claim: 'call' }), tested: true,
      about: `It ends ${o.call === 'up' ? 'higher' : 'lower'} than today`, chance: pct0(chance), usually: pct0(usually),
      backing: `A model passed its test on ${s.name}. It was right ${pct1(accuracy)} of the time, against ${pct1(baseAccuracy)} for guessing.`,
    })
  } else {
    rows.push({ text: 'Nothing written about direction', about: 'It ends higher than today', chance: pct0(f.pUp), usually: pct0(f.baseRate), backing: DIRECTION[f.status] ?? DIRECTION.no_edge })
  }
  return rows
}

const DIRECTION: Record<string, string> = {
  validated: 'A model passed its test here, but its answer is too close to even to call.',
  weak: 'The evidence is weak, so we make no call.',
  no_edge: 'No model we tried beat guessing, so we make no call.',
}

function size(z: SizeView | undefined, o: Outlook, h: HorizonKey, pool: string): Row {
  const nothing = { text: 'Nothing written about size', chance: '–', usually: '–' }
  if (!z) return { ...nothing, backing: h === '1y' ? 'We don’t forecast size a year ahead.' : 'We don’t have a size forecast here yet.' }
  if (!z.tested) return { ...nothing, backing: 'This model didn’t pass its test here, so we don’t use it.' }
  const about = `It moves more than ${usualPercent(z).toFixed(1)}%, up or down`
  const chances = { about, chance: pct0(z.pBigger), usually: pct0(z.base) }
  if (!o.bigger) return { ...nothing, ...chances, backing: 'Too close to its usual chance to say anything. We write it at ten points above.' }
  return {
    text: capital(CALM), claim: 'calm', tested: true, ...chances,
    backing: `Passed its test${z.right - z.guess < 0.1 ? ', by a small margin' : ''}. ${pool} it was right ${pct1(z.right)} of the time, against ${pct1(z.guess)} for guessing.`,
  }
}
