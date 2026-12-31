import { describe, expect, it } from 'vitest'
import { closesSince, LABEL, priceBand, under } from './priceBand'
import { inOrder, tally, tallyWords, verdictOn } from './text'

const made = '2026-10-06T12:00:00Z', day = 86_400_000, t0 = Date.parse(made), end = t0 + 80 * day

describe('the price between the cases', () => {
  it('is a straight line when only two prices are known', () => {
    const b = priceBand(100, 60, [], made, end, 1360, 280, 48)
    expect(b.line).toHaveLength(2)
    expect(b.real).toBe(false)
    expect(b.line[0][0]).toBe(48)
    expect(b.line[1][0]).toBe(1312)
    expect(b.line[1][1]).toBeGreaterThan(b.line[0][1])
  })
  it('keeps both labels inside the band and clear of the line', () => {
    for (const [then, now] of [[100, 60], [60, 100], [80, 80]]) for (const width of [320, 760, 1360]) {
      const closes = Array.from({ length: 60 }, (_, i) => ({ at: t0 + (i + 1) * day, price: 80 + Math.sin(i) * 30 }))
      for (const known of [[], closes]) {
        const b = priceBand(then, now, known, made, end, width, 300, 16)
        const room = Math.min(LABEL.width, (width - 32) / 2)
        for (const l of [b.from, b.to]) {
          expect(l.top).toBeGreaterThanOrEqual(0)
          expect(l.top + LABEL.height).toBeLessThanOrEqual(300)
          const near = b.line.filter((p) => Math.abs(p[0] - l.x) <= room).map((p) => p[1])
          if (l.above) expect(l.top + LABEL.height).toBeLessThan(Math.min(...near))
          else expect(l.top).toBeGreaterThan(Math.max(...near))
        }
      }
    }
  })
  it('uses closes only when they start with the report', () => {
    const from = (n: number) => Array.from({ length: 9 }, (_, i) => ({ at: t0 + (n + i) * day, price: 5 }))
    expect(closesSince(made, from(-3))).toHaveLength(5)
    expect(closesSince(made, from(20))).toHaveLength(0)
    expect(closesSince(made, [])).toHaveLength(0)
  })
  it('fills from edge to edge', () => expect(under([[10, 5], [90, 20]], 100, 40)).toBe('M0 41V5.0L10.0 5.0L90.0 20.0L100 20.0V41Z'))
})

describe('the words of a report', () => {
  const finding = (tone: 'positive' | 'negative' | 'neutral') => ({ text: '', tone, sources: null })
  const section = (key: string) => ({ key, title: key, summary: '', gaps: null, findings: [finding('positive'), finding('negative'), finding('negative')] })
  it('says the verdict as a sentence', () => {
    expect(verdictOn('Fartcoin ', 'mixed')).toBe('Fartcoin is mixed.')
    expect(verdictOn('ZEC', 'insufficient')).toBe('Too little is known about ZEC.')
  })
  it('counts and orders the sections', () => {
    expect(tallyWords(tally(section('team')))).toBe('1 good, 2 concerns')
    expect(tallyWords(tally({ ...section('team'), findings: null }))).toBe('Nothing found')
    expect(inOrder([section('team'), section('red_flags'), section('usage')]).map((s) => s.key)).toEqual(['red_flags', 'team', 'usage'])
  })
})
