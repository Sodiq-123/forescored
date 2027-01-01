import { describe, expect, it } from 'vitest'
import type { PublicTrackRecord } from '../api'
import { liveSoFar } from './record'
import { across, alike, edge, endingAt, fall, madeUp } from './madeUp'

const judged = (verdict: string) => ({ verdict })
const method = (inUse: boolean, chances?: string, size?: string) => ({ inUse, horizons: [{ horizon: '1d', chances: chances && judged(chances), size: size && judged(size) }, { horizon: '1w', chances: chances && judged('early') }] })
const record = (...methods: object[]) => ({ methods }) as unknown as PublicTrackRecord

describe('the live record in words', () => {
  it('says plainly when an earlier method did no better than guessing', () => {
    expect(liveSoFar(record(method(true), method(false, 'level')))).toBe('On whether the price rises, the method in use now has too few results to judge. What we used before it did no better than guessing at up or down, which is why we replaced it.')
  })
  it('claims a lead only where the record page does', () => {
    expect(liveSoFar(record(method(true, 'level', 'better')))).toBe('On whether the price rises, the method in use now has done no better than guessing. On whether a big move is coming, the method in use now has done better than guessing, for a day ahead.')
  })
  it('leaves out an earlier method that was never marked', () => {
    expect(liveSoFar(record(method(true), method(false)))).not.toContain('before')
  })
})

describe('the made-up prices', () => {
  const prices = madeUp(200, 41)
  it('stay between 0 and 1 and repeat', () => {
    expect(Math.min(...prices)).toBe(0)
    expect(Math.max(...prices)).toBe(1)
    expect(madeUp(200, 41)).toEqual(prices)
    expect(across([0, 1], 100, 10, 50)).toEqual([[0, 50], [100, 10]])
  })
  it('find stretches that don’t overlap each other or today', () => {
    const found = alike(prices, 18, 3)
    expect(found).toHaveLength(3)
    for (const f of found) {
      expect(f + 18).toBeLessThanOrEqual(200 - 18)
      for (const g of found) if (f !== g) expect(Math.abs(f - g)).toBeGreaterThanOrEqual(18)
    }
  })
  it('can end where a forecast begins', () => {
    const line = endingAt(prices, 300, 40, 30)
    expect(line[line.length - 1]).toEqual([300, 40])
    for (const [, y] of line) expect(Math.abs(y - 40)).toBeLessThanOrEqual(30)
    expect(edge([[0, 9], [10, 3], [90, 1]], 0, 50, true)).toBe(3)
    expect(edge([[0, 9], [10, 3], [90, 40]], 0, 50, false)).toBe(9)
  })
  it('cross the lower words and miss the upper ones', () => {
    for (const [width, height, size] of [[288, 300, 34], [740, 420, 84], [1264, 480, 120]]) {
      const cap = size * 0.7, { line, high, low } = fall(width, height, size, cap)
      for (const [x, y] of line) {
        expect(y).toBeGreaterThan(high.baseline + 8)
        if (x > low.left) {
          expect(y).toBeLessThan(low.baseline)
          expect(y).toBeGreaterThan(low.baseline - cap)
        }
      }
    }
  })
})
