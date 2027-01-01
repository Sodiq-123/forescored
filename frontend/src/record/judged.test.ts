import { describe, expect, it } from 'vitest'
import type { Coverage, Judged, Verdict } from '../api'
import { basis, chanceWords, dailyCount, drawn, howLong, overall, reach, rightWords, signed } from './judged'

const judged = (j: Partial<Judged> = {}): Judged => ({ n: 636, ours: 0.25, guess: 0.25, lead: 0, low: -0.02, high: 0.02, days: 6, periods: 6, verdict: 'early', moreDays: 98, showDays: 0, ...j })
const chances = (...verdicts: Verdict[]) => verdicts.map((verdict) => judged({ verdict }))

describe('judging a method in words', () => {
  it('sums up the distances', () => {
    expect(overall(chances('early', 'better', 'level'))).toBe('better')
    expect(overall(chances('level', 'early'))).toBe('level')
    expect(overall(chances('early', 'early'))).toBe('early')
    expect(overall(chances())).toBe('early')
  })
  it('says what it rests on and what is missing', () => {
    expect(basis(judged(), '1w', true)).toBe('636 forecasts, but only 6 separate weeks. It takes 20 to judge: about 3 months more.')
    expect(basis(judged({ periods: 1 }), '1d', true)).toMatch(/only 1 separate day\./)
    expect(basis(judged({ verdict: 'level', periods: 40, showDays: 800 }), '1d', true)).toMatch(/would take about 2 years more\.$/)
    expect(basis(judged({ verdict: 'level', periods: 40, showDays: 9000 }), '1d', true)).toMatch(/more than 10 years\.$/)
    expect(basis(judged({ verdict: 'level' }), '1w', false)).toMatch(/replaced before it showed a lead/)
    expect(basis(judged({ verdict: 'better', periods: 40 }), '1w', true)).toBe('636 forecasts over 40 separate weeks.')
  })
  it('gives the range the truth could be in', () => {
    expect(chanceWords(judged({ lead: -0.004, low: -0.012, high: 0.0042 }))).toBe('Its chances were 0.4% less accurate than guessing. The truth could be from −1.2% to +0.4%.')
    expect(chanceWords(judged({ lead: 0.0002 }))).toMatch(/^Its chances were as accurate as guessing\./)
    expect(rightWords({ n: 1, ours: 0.488, guess: 0.482, lead: 0.006, low: -0.057, high: 0.069 })).toBe('Right 48.8%, guessing 48.2%. The true lead could be from −5.7 to +6.9 points.')
    expect([-0.0001, 0.0001, 0.02].map(signed)).toEqual(['0.0', '0.0', '+2.0'])
    expect([1, 13, 28, 98, 610, 1000].map(howLong)).toEqual(['1 day', '13 days', 'about 4 weeks', 'about 3 months', 'about 20 months', 'about 3 years'])
  })
})

describe('drawing a range against the mark', () => {
  // The line crosses the mark if, and only if, the range holds zero.
  it('puts zero in the middle and crosses it only when the range does', () => {
    for (const [low, high] of [[-0.01, 0.02], [0.001, 0.02], [-0.3, -0.001], [-0.5, 0.5]]) {
      const d = drawn({ lead: (low + high) / 2, low, high }, 0.1)
      expect(d.left < 50 && d.right > 50).toBe(low < 0 && high > 0)
      expect([d.cutLeft, d.cutRight]).toEqual([low < -0.1, high > 0.1])
      expect(d.left).toBeGreaterThanOrEqual(0)
      expect(d.right).toBeLessThanOrEqual(100)
    }
  })
  it('fits the widest range, up to 20%', () => {
    const at = (low: number, high: number) => reach([{ horizon: '1d', open: 0, chances: judged({ low, high }) }])
    expect([at(-0.01, 0.02), at(-0.07, 0.12), at(-0.9, 0.1)]).toEqual([0.05, 0.15, 0.2])
  })
})

describe('the daily count', () => {
  const count = (c: Partial<Coverage>) => dailyCount({ assets: 106, current: 106, since: '2026-12-30', days: [], ...c })
  it('says how many have a forecast and what was missed', () => {
    const full = { day: '2026-12-30', made: 106, expected: 106 }
    expect(count({ since: '' })).toMatch(/^All 106 assets get a forecast each day they trade\./)
    expect(count({ days: [full] })).toBe('106 of 106 assets have a forecast from their latest close. Counting started on 30 December.')
    expect(count({ days: [full, full] })).toMatch(/none has been missed in 2 trading days\.$/)
    expect(count({ current: 90, days: [full, { day: '2026-12-31', made: 90, expected: 106 }] })).toMatch(/^90 of 106 .* Since 30 December, 1 day of 2 fell short, by 16 forecasts in all\./)
  })
})
