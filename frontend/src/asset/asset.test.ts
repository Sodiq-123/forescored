import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { beforeAll, describe, expect, it } from 'vitest'
import type { HorizonForecast, Report, SizeView } from '../api'
import type { Ahead } from '../forecasts/days'
import { fromReport } from '../forecasts/subject'
import type { HorizonKey } from '../stage/forecast'
import { touches } from '../stage/geometry'
import { random } from '../stage/noise'
import { testLetters, useTestLetters } from '../stage/testMeter'
import { backing } from './backingRows'
import { BigMove } from './BigMove'
import { fieldLayout } from './fieldLayout'
import { held } from './heldDays'
import { DAYS, heldLayout } from './heldLayout'
import { reading, short } from './sentences'

beforeAll(useTestLetters)

const tomorrow: Ahead = { label: 'Tomorrow', when: 'tomorrow', Start: 'Tomorrow' }
const size = (z: Partial<SizeView> = {}) => ({ usual: Math.log1p(0.016), pBigger: 0.77, base: 0.5, tested: true, right: 0.567, guess: 0.509, ...z }) as SizeView
const horizon = (key: HorizonKey, h: Partial<HorizonForecast> = {}) => ({
  key, available: true, pUp: 0.52, baseRate: 0.53, status: 'no_edge', signal: 'NO EDGE', returnRange: { p10: -0.087, p90: 0.096 }, targetDate: '2026-12-31',
  size: size(), range: { shown: true, note: 'Ranges like this held 81% of the time.' }, validation: { ensemble: { accuracy: 0.56, baseAccuracy: 0.52 } }, ...h,
}) as unknown as HorizonForecast
const report = (horizons: HorizonForecast[]) => ({
  symbol: 'ABC', name: 'Abc Inc.', currency: 'USD', price: 100, change1d: 0.01, asOf: '2026-12-30', class: 'equity', horizons,
  chart: { close: Array.from({ length: 40 }, (_, i) => 90 + (i % 7) + i / 4) },
}) as unknown as Report

describe('the last 20 days against the range', () => {
  // The rule: a limit is crossed out if and only if some day went past it, and the count beside it agrees.
  it.each([[620, false], [358, true]])('crosses out a limit exactly when a day broke it, %i px wide', (room, phone) => {
    const next = random(3), wrong: string[] = []
    for (let k = 0; k < 60; k++) {
      const spread = 0.5 + 8 * next()
      const moves = Array.from({ length: DAYS }, () => (next() - 0.5) * 2 * spread)
      const low = -Number((spread * (0.5 + next())).toFixed(1)), high = Number((spread * (0.5 + next())).toFixed(1))
      const l = heldLayout(moves, { low, high, decimals: 1 }, room, phone)
      const broken = [moves.filter((v) => v > high).length, moves.filter((v) => v < low).length]
      l.words.forEach((w, n) => {
        const touched = testLetters(w.text, w.left, w.baseline, w.size, -0.034).some((b) => touches(l.line, l.stroke, b))
        if (touched !== broken[n] > 0 || w.crossed !== touched || w.broken !== broken[n]) wrong.push(`${w.text}: ${broken[n]} broken, touched ${touched}`)
      })
      if (l.missed) wrong.push('a day that broke the range is drawn between the letters')
    }
    expect(wrong).toEqual([])
  })

  it('counts them, and says how that compares with 8 in 10', () => {
    const closes = Array.from({ length: 21 }, (_, i) => 100 * 1.01 ** (i % 2)) // 1% up, 1% down
    const dates = closes.map((_, i) => `day ${i}`)
    expect(held('Abc', closes, dates, { low: -2, high: 2 })).toMatchObject({ title: 'This range would have held on 20 of the last 20 days.', text: expect.stringContaining('too wide'), dates: ['day 1', 'day 20'] })
    expect(held('Abc', closes, dates, { low: -2, high: 0.5 })?.title).toContain('on 10 of the last 20')
    expect(held('Abc', closes.slice(1), dates, { low: -2, high: 2 })).toBeNull()
    expect(held('Abc', closes, dates, { high: 2 })).toBeNull()
  })
})

describe('what an asset’s page says', () => {
  const about = (h: Partial<HorizonForecast>, key: HorizonKey = '1d') => {
    const r = report([horizon(key, h)]), s = fromReport(r)
    const field = fieldLayout(s, key, 1264, 850, false, () => '$100, 1 Dec')
    return { rows: backing(s, key, r.horizons[0], 'equity'), says: short(s, key, tomorrow).map((x) => x.text).join(' '), under: reading(s, key, null), drawn: field.stage.claims.map((c) => c.text), empty: !!field.empty }
  }

  it('writes, tabulates and explains the same three claims', () => {
    const { rows, says, under, drawn } = about({})
    expect(drawn).toEqual(['not above $110', 'not this calm', 'not below $91'])
    expect(rows.filter((r) => r.claim).map((r) => r.text)).toEqual(['Not this calm', 'Not above $110', 'Not below $91'])
    expect(rows[1].backing).toBe('Ranges like this held 81% of the time.')
    expect(rows[0]).toMatchObject({ chance: '77%', usually: '50%', about: 'It moves more than 1.6%, up or down', backing: expect.stringContaining('For stocks and funds a day ahead it was right 56.7% of the time, against 50.9% for guessing.') })
    expect(says).toBe('Expect a bigger move than usual tomorrow. We can’t say which way.')
    expect(under).toBe('Eight times in ten, we’d expect it between $91 and $110.')
  })
  it('never says a size it hasn’t passed the ten-point rule for', () => {
    const { rows, says, drawn } = about({ size: size({ pBigger: 0.59 }) })
    expect(drawn).not.toContain('not this calm')
    expect(rows[0].text).toBe('Nothing written about size')
    expect(says).toContain('about the usual size')
    expect(about({ size: size({ pBigger: 0.9, tested: false }) }).drawn).not.toContain('not this calm')
  })
  const record = { from: '2023-01-03', to: '2026-12-30', n: 80080, assets: 80, months: 48, warned: 0.107, follows: 0.398, normal: 0.197, followsUsual: 0.68, normalUsual: 0.5 }
  const like = { from: 0.4, to: 0.5, n: 1500, periods: 40, follows: 0.447 }
  const big = (z: Partial<SizeView> = {}) => size({ pBigger: undefined, base: undefined, right: undefined, guess: undefined, limit: Math.log1p(0.041), pBig: 0.43, bigger: true, record, like, ...z })
  const shown = (z: Partial<SizeView>) => { const s = fromReport(report([horizon('1d', { size: big(z) })])); return renderToStaticMarkup(createElement(BigMove, { outlook: s.outlooks['1d'], size: s.sizes['1d'] })) }
  it('gives a warning its own chance, and what followed ones as strong', () => {
    const { rows, says, drawn } = about({ size: big() })
    expect(drawn).toContain('not this calm')
    expect(says).toBe('Expect a bigger move than usual tomorrow. We can’t say which way.')
    expect(rows[0]).toMatchObject({ claim: 'calm', chance: '43%', usually: '20%', about: 'It moves more than 4.1%, up or down', backing: 'Passed its test. For stocks and funds a day ahead, 45% of warnings about this strong came true, tested since January 2023. Normally it’s 20%.' })
    expect(shown({})).toContain('We put the chance of a move over 4.1%, up or down, at 43%. Normally it’s 20%. In testing, 45% of warnings about this strong came true.')
    expect(shown({ like: { ...like, report: true } })).toContain('45% of warnings about this strong, with an earnings report due, came true.')
    expect(shown({ like: { ...like, report: true }, unchecked: true })).toContain('with an earnings report probably due, came true.')
    expect(shown({ like: { ...like, report: false, outside: true } })).toContain('45% of warnings about this strong on other large US shares, with no earnings report due, came true.')
    expect(shown({ unchecked: true })).toContain('We couldn’t confirm the date of its next earnings report')
    expect(about({ size: big({ unchecked: true }) }).rows[0].backing).toContain('We couldn’t confirm the date of its next earnings report')
    expect(shown({ bigger: false, pBig: 0.24 })).toBe('')
    expect(shown({ tested: false, bigger: false })).toBe('')
  })
  it('never quotes the average of every warning for one of them', () => {
    const z = { pBig: 0.31, like: undefined }
    expect(shown(z) + about({ size: big(z) }).rows[0].backing).not.toContain('40%')
  })
  it('doesn’t round a chance up to the 30% that would be a warning', () => {
    const z = big({ pBig: 0.2979, bigger: false, like: undefined })
    expect(about({ size: z }).rows[0]).toMatchObject({ text: 'Nothing written about size', chance: '29.7%', backing: expect.stringContaining('We write it from 30%') })
    expect(about({ size: z, returnRange: {} }).under).toContain('has a 29.7% chance')
  })
  it('gives the true reason when it makes no call on size', () => {
    const sizeNote = 'Our warnings were tested on large, heavily traded shares and funds.'
    expect(about({ size: big({ tested: false, bigger: false }), sizeNote }).rows[0]).toMatchObject({ chance: '–', backing: sizeNote })
    expect(about({ size: undefined, sizeNote }).rows[0].backing).toBe(sizeNote)
  })
  it('says how often a range held where that isn’t 8 in 10', () => {
    const { rows, under } = about({ range: { shown: true, note: '', often: 0.759, highHolds: 0.874, lowHolds: 0.885 } as HorizonForecast['range'] }, '1m')
    expect(under).toBe('About three times in four, we’d expect it between $91 and $110.')
    expect(rows.filter((r) => /above|below/.test(r.text)).map((r) => r.chance)).toEqual(['87%', '89%'])
  })
  it('makes no call where the chance is ordinary or no model passed', () => {
    expect(about({ size: big({ bigger: false, pBig: 0.24 }) }).rows[0]).toMatchObject({ text: 'Nothing written about size', chance: '24%', usually: '20%' })
    expect(about({ size: big({ bigger: false, tested: false }) }).rows[0]).toMatchObject({ text: 'Nothing written about size', chance: '–' })
  })
  it('takes the server’s word for "bigger" when it gives it', () => {
    expect(about({ size: size({ pBigger: 0.7, bigger: false }) }).drawn).not.toContain('not this calm')
  })
  it('gives a direction only when a tested model does', () => {
    expect(about({ status: 'weak', signal: 'BUY' }).says).toContain('can’t say which way')
    const call = about({ status: 'validated', signal: 'BUY', pUp: 0.61, size: undefined })
    expect(call.drawn).toEqual(['not above $110', 'not lower'])
    expect(call.says).toBe('Abc is likelier to rise than fall tomorrow.')
    expect(call.rows.find((r) => r.claim === 'call')).toMatchObject({ chance: '61%', usually: '53%' })
  })
  it('says nothing when it has nothing', () => {
    const { rows, under, drawn, empty } = about({ available: false, reason: 'Too new.', returnRange: {}, size: undefined }, '1y')
    expect([drawn, empty]).toEqual([[], true])
    expect(rows.every((r) => !r.claim)).toBe(true)
    expect(rows[1].backing).toBe('Too new.')
    expect(under).toContain('So we say nothing.')
  })
  it('says why there is no range, or no forecast', () => {
    const note = 'We don’t show a price range a year ahead: it could only be tested on 8 separate years.'
    const { rows, drawn } = about({ returnRange: {}, range: { shown: false, note } as HorizonForecast['range'], size: undefined }, '1y')
    expect(drawn).toEqual([])
    expect(rows.find((r) => r.text === 'No price range')?.backing).toBe(note)
    const s = fromReport(report([horizon('1y', { available: false, returnRange: {} })]))
    expect(reading(s, '1y', null, 'Not enough price history.')).toBe('Not enough price history.')
  })
  it('counts dividends only where they matter, and quotes the server on what isn’t proven', () => {
    const weak = { status: 'weak' as const, standing: { status: 'weak', q: 0.4, family: 300 }, statusNote: 'We run 300 such tests.' }
    expect(about(weak, '1m').rows.at(-1)).toMatchObject({ about: 'It ends higher than today, counting dividends', backing: 'We run 300 such tests.' })
    expect(about(weak).rows.at(-1)?.about).toBe('It ends higher than today')
  })
})
