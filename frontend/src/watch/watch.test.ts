import { beforeAll, describe, expect, it } from 'vitest'
import type { WatchItem } from '../api'
import type { Subject } from '../forecasts/subject'
import type { HorizonKey, Outlook } from '../stage/forecast'
import { useTestLetters } from '../stage/testMeter'
import { funnelLayout, squeeze } from './funnelLayout'
import { following } from './say'

beforeAll(useTestLetters)

const o = (low: number, high: number): Outlook => ({ low, high, up: 0.5, bigger: false })
const subject = (outlooks: Partial<Record<HorizonKey, Outlook>>, price = 343.4): Subject => ({
  id: 'A', name: 'A', quote: { price, currency: 'USD' }, change: 1, asOf: '', target: '', sizes: {}, outlooks,
  past: Array.from({ length: 40 }, (_, i) => Math.sin(i) * 9),
})
const APPLE = subject({ '1d': o(-1.2, 1.6), '1w': o(-2.7, 4.9), '1m': o(-9.2, 14), '1y': o(-3.1, 55) })
const COIN = subject({ '1d': o(-3.2, 4.5), '1w': o(-9, 11), '1m': o(-6.6, 22), '1y': o(-53, 1006) }, 48643.83)

describe('the funnel', () => {
  it.each([[640, 730, false], [470, 560, false], [390, 360, true], [320, 360, true]])('keeps every word on the drawing and off its neighbours, %i×%i', (width, height, phone) => {
    for (const s of [APPLE, COIN]) {
      const { columns, dot, past, y0 } = funnelLayout(s, width, height, phone)
      let left = dot
      for (const c of columns) {
        expect(c.right - c.width).toBeGreaterThan(left)
        left = c.right
        expect(c.high!.edge).toBeLessThan(y0)
        expect(c.low!.edge).toBeGreaterThan(y0)
        expect(c.high!.edge - 7 - c.size - 1.2 * 15).toBeGreaterThanOrEqual(0)
        expect(c.low!.edge + 7 + c.size + 1.2 * 15).toBeLessThanOrEqual(height)
      }
      expect(left).toBeLessThanOrEqual(width)
      expect(dot).toBeGreaterThan(20)
      expect(past[past.length - 1]).toEqual([dot, y0]) // so the price never reaches the words
      expect(Math.max(...past.map((p) => p[0]))).toBe(dot)
    }
  })
  it('says "not above" once on a phone, beside the furthest limits', () => {
    expect(funnelLayout(COIN, 390, 360, true).columns.map((c) => c.quiet)).toEqual([true, true, true, false])
    expect(funnelLayout(subject({ '1d': o(-1, 1), '1w': o(-2, 2) }), 390, 360, true).columns.map((c) => c.quiet)).toEqual([true, false, true, true])
    expect(funnelLayout(COIN, 640, 730, false).columns.some((c) => c.quiet)).toBe(false)
  })
  it('stands further out for a larger move, whatever the size', () => {
    const at = [0, 0.5, 1, 5, 80, 1000].map((v) => squeeze(v, 1, 1000))
    expect(at).toEqual([...at].sort((a, b) => a - b))
    expect(squeeze(-1000, 1, 1000)).toBe(-1)
  })
  it('says when there is no range or no forecast', () => {
    const { columns } = funnelLayout(subject({ '1d': o(-1, 1), '1w': { up: 0.8, bigger: false } }), 640, 700, false)
    expect(columns.map((c) => c.missing)).toEqual([undefined, 'no range', 'no forecast', 'no forecast'])
    expect(funnelLayout({ ...subject({ '1w': o(-2, 2) }), ranOut: { '1d': '2026-12-30' } }, 640, 700, false).columns[0].missing).toBe('run out')
  })
})

describe('the sentence at the top', () => {
  const item = (name: string, status: string, signal = 'BUY') => ({ symbol: name, name, generatedAt: 'x', warnings: 0, horizons: [{ key: '1d', signal, status, pUp: 0.6, conviction: 1, available: true }] }) as WatchItem
  it.each<[WatchItem[], number, string]>([
    [[], 0, 'Nothing here yet. Add the first thing you want to follow.'],
    [[item('Apple', 'no_edge')], 0, 'You follow one asset. We can’t say which way it will go.'],
    [[item('Apple', 'weak'), item('SPY', 'validated', 'NO EDGE')], 1, 'You follow two assets and one meme coin. We can’t say which way any of them will go.'],
    [[item('Apple', 'validated'), item('SPY', 'no_edge')], 0, 'You follow two assets. A forecast that passed its test leans one way on Apple.'],
    [[], 2, 'You follow two meme coins. We check coins like these for danger and never forecast them.'],
    [[{ ...item('Apple', 'validated'), horizons: [{ ...item('Apple', 'validated').horizons[0], runOut: true }] }], 0, 'You follow one asset. We can’t say which way it will go.'],
  ])('%#', (items, coins, says) => expect(following(items, coins, 0).join(' ')).toBe(says))
})
