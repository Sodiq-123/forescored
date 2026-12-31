import { beforeAll, describe, expect, it } from 'vitest'
import { useTestLetters } from '../stage/testMeter'
import { planLayout } from './planLayout'

beforeAll(() => { useTestLetters() })
const TEXTS = { stop: 'Not below $0.05', target: 'Enough at $380' }
const at = (l: ReturnType<typeof planLayout>, id: string) => l.words.find((w) => w.id === id)

describe('a trade’s drawing', () => {
  it('crosses out the words the price got to, and no others', () => {
    for (const [width, height, narrow] of [[1264, 230, false], [672, 200, false], [358, 170, true], [288, 170, true]] as const)
      for (const stop of [99, 95, 80, 40])
        for (const target of [100.5, 106, 125, 300])
          for (const end of [1, 20, 38, 41, 79, 80, 81, 94.9, 95, 95.1, 98.9, 100, 100.4, 100.5, 106, 124.9, 125, 180, 301, 900]) {
            const l = planLayout({ entry: 100, stop, target, end }, TEXTS, width, height, narrow)
            const what = JSON.stringify({ width, stop, target, end })
            expect(at(l, 'stop')!.crossed, what).toBe(end <= stop)
            expect(at(l, 'target')!.crossed, what).toBe(end >= target)
            for (const w of l.words) expect(w.x, what).toBeGreaterThanOrEqual(0)
          }
  })
  it('keeps everything inside', () => {
    const l = planLayout({ entry: 100, stop: 92, target: 115, end: 60 }, TEXTS, 1264, 230, false)
    for (const w of l.words) {
      expect(w.baseline).toBeLessThan(230)
      expect(w.baseline - w.size * 0.7).toBeGreaterThan(0)
    }
    expect(l.end![1]).toBeLessThan(230)
  })
  it('leaves out a stop or target a finished trade never had', () => {
    expect(planLayout({ entry: 100, end: 104 }, TEXTS, 800, 200, false).words).toEqual([])
  })
  it('shows where they will go while the trade is planned', () => {
    const l = planLayout({ entry: 100, stop: 90 }, TEXTS, 600, 400, false)
    expect(l.words.map((w) => [w.id, w.ghost])).toEqual([['target', true], ['stop', false]])
    expect(l.line).toEqual([])
  })
})
