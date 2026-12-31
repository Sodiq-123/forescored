import { beforeAll, describe, expect, it } from 'vitest'
import type { Subject } from '../forecasts/subject'
import type { HorizonKey } from '../stage/forecast'
import { touches } from '../stage/geometry'
import { breaks } from '../stage/scale'
import { random } from '../stage/noise'
import { testLetters, useTestLetters } from '../stage/testMeter'
import { dayIndex, dialLayout, plainDays } from './dialLayout'
import { runLayout } from './runLayout'

beforeAll(useTestLetters)

const subject = (past: number[], low: number, high: number, extra = {}): Subject => ({
  id: 'A', name: 'A', quote: { price: 100, currency: 'USD' }, change: 0, asOf: '', target: '', past, sizes: {},
  outlooks: { '1m': { low, high, bigger: false, ...extra } },
})

describe('the closes after a past day', () => {
  // The rule: a claim is crossed out if and only if the close it was due on proves it wrong.
  it.each([[1264, 440, false], [358, 300, true]])('cross out exactly what they prove wrong, %i px wide', (width, height, phone) => {
    const next = random(11), wrong: string[] = []
    for (let k = 0; k < 150; k++) {
      const swing = 0.4 + next() * 9
      const walk = (n: number) => { let v = 0; return Array.from({ length: n }, () => (v += (next() - 0.5) * swing)) }
      const extra = k % 3 === 1 ? { bigger: true, usual: 1.5 } : k % 3 === 2 ? { call: 'up' as const } : {}
      const after = walk(k % 5 ? 21 : 1 + Math.floor(next() * 40)).map((v) => Math.max(-90, v))
      const l = runLayout(subject(walk(60).map((v) => Math.max(-90, v)), -2 - next() * 20, 2 + next() * 20, extra), '1m' as HorizonKey, after, 21, width, height, phone)
      const last = after[20]
      l.claims.forEach((c, i) => {
        const touched = testLetters(c.text, l.xWords, l.baselines[i], c.size).some((b) => touches(l.line, l.stroke, b))
        const should = last !== undefined && breaks(c, last)
        if (touched !== should) wrong.push(`${c.text} at ${last}: ${touched}`)
      })
      if (l.line.some(([, y]) => y < 0 || y > height)) wrong.push('off the drawing')
    }
    expect(wrong).toEqual([])
  })
  it('stops short of the words until the forecast is due', () => {
    const l = runLayout(subject([1, 2], -5, 5), '1m', [1, 9, 30], 21, 1264, 440, false)
    expect(l.line.at(-1)![0]).toBeLessThan(l.xDue)
  })
})

describe('the strip of days', () => {
  it('finds the last day at or before the one asked for', () => {
    const days = ['2026-01-02', '2026-01-05', '2026-01-06']
    expect(['2026-01-01', '2026-01-04', '2026-01-05', '2027-01-01'].map((d) => dayIndex(days, d))).toEqual([-1, 0, 1, 2])
  })
  it('is a level line with no prices, ending yesterday', () => {
    const days = plainDays('2026-12-30')
    expect(days.at(-1)).toBe('2026-12-29')
    expect(new Set(dialLayout(days, [], 500, 100).points.map((p) => p[1]))).toEqual(new Set([50]))
  })
})
