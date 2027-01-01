import { beforeAll, describe, expect, it } from 'vitest'
import { random } from '../stage/noise'
import { useTestLetters } from '../stage/testMeter'
import { partOf, roundLayout } from './roundLayout'

beforeAll(() => { useTestLetters() })
const STOPS = [0.05, 0.08, 0.12], TARGETS = [0.1, 0.15, 0.25]
const ROOMS = [{ width: 1360, height: 460 }, { width: 768, height: 420 }, { width: 390, height: 320, narrow: true }, { width: 320, height: 300, narrow: true }, { width: 230, height: 120, small: true }]
const next = random(99)
const walk = (n: number, step: number, from = 1) => { let v = from; return Array.from({ length: n }, () => (v *= 1 + (next() - 0.5) * step)) }
const past = (step: number) => { const w = walk(126, step); return w.map((v) => v / w[125]) }

describe('a practice round’s drawing', () => {
  it('crosses out the words that were reached, whatever the day, and leaves the rest', () => {
    for (const room of ROOMS) for (const stop of STOPS) for (const target of TARGETS) for (const step of [0.02, 0.15]) for (let exitBar = 1; exitBar <= 21; exitBar++) for (const exit of [1 - stop, 1 - stop - 0.2, 1 + target, 1 + target + 0.3]) {
      const after = walk(21, 0.01).map((v) => Math.min(1 + target * 0.95, Math.max(1 - stop * 0.95, v)))
      const l = roundLayout({ before: past(step), hold: 21, after, exitBar, exit }, { stop, target }, { ...room, stops: STOPS, targets: TARGETS })
      const what = JSON.stringify({ ...room, stop, target, exitBar, exit })
      expect(l.words.find((w) => w.id === 'stop')!.crossed, what).toBe(exit < 1)
      expect(l.words.find((w) => w.id === 'target')!.crossed, what).toBe(exit > 1)
    }
  }, 30_000) // thousands of layouts: slow on a busy computer
  it('leaves both standing when neither was reached', () => {
    for (const room of ROOMS) for (const stop of STOPS) for (const target of TARGETS) {
      const after = Array.from({ length: 21 }, (_, i) => (i % 2 ? 1 + target * 0.99 : 1 - stop * 0.99))
      const l = roundLayout({ before: past(0.03), hold: 21, after }, { stop, target }, { ...room, stops: STOPS, targets: TARGETS })
      expect(l.words.some((w) => w.crossed)).toBe(false)
    }
  })
  it('keeps the prices and words inside, and today still while the plan changes', () => {
    const before = past(0.12)
    const days = STOPS.flatMap((stop) => TARGETS.map((target) => {
      const l = roundLayout({ before, hold: 21 }, { stop, target }, { ...ROOMS[0], stops: STOPS, targets: TARGETS })
      for (const [, y] of l.past) { expect(y).toBeGreaterThan(0); expect(y).toBeLessThan(460) }
      for (const w of l.words) { expect(w.baseline).toBeLessThan(460); expect(w.baseline - w.size * 0.7).toBeGreaterThan(0); expect(w.x + w.width).toBeLessThanOrEqual(1360) }
      return l.day[1]
    }))
    expect(new Set(days).size).toBe(1)
  })
  it('turns a height back into the option written there', () => {
    const l = (stop: number) => roundLayout({ before: past(0.03), hold: 21 }, { stop, target: 0.15 }, { ...ROOMS[0], stops: STOPS, targets: TARGETS })
    for (const s of STOPS) { const w = l(s).words[1]; expect(l(0.08).nearest('stop', w.baseline - w.size * 0.35)).toBe(s) }
  })
  it('draws part of a line', () => {
    expect(partOf([[0, 0], [10, 10], [20, 0]], 0.75)).toEqual([[0, 0], [10, 10], [15, 5]])
    expect(partOf([[0, 0], [10, 10]], 1)).toEqual([[0, 0], [10, 10]])
  })
})
