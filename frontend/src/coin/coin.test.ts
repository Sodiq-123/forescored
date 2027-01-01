import { describe, expect, it } from 'vitest'
import { mainPool } from './money'
import { inside, share, supply } from './shares'

const h = (address: string, percent: number, more = {}) => ({ address, percent, locked: false, isPool: false, ...more })

describe('the whole supply', () => {
  it('adds up to all of it, with everyone else last', () => {
    const slabs = supply([h('aaaaaaaaaaaa', 0.1), h('bbbbbbbbbbbb', 0.3), h('p', 0.2, { isPool: true })])
    expect(slabs.map((s) => s.owner)).toEqual(['wallet', 'wallet', 'pool', 'rest'])
    expect(slabs[0].share).toBeCloseTo(0.3)
    expect(slabs.reduce((t, s) => t + s.share, 0)).toBeCloseTo(1)
    expect(slabs[3].from).toBeCloseTo(0.6)
  })
  it('still fits when the listed shares come to more than all of it', () => {
    const slabs = supply([h('aaaaaaaaaaaa', 0.8), h('bbbbbbbbbbbb', 0.4)])
    expect(slabs.reduce((t, s) => t + s.share, 0)).toBeCloseTo(1)
    expect(slabs.some((s) => s.owner === 'rest')).toBe(false)
  })
  it('writes shares the way people say them', () => expect([0.2814, 0.0982, 0.0999, 0.004].map(share)).toEqual(['28%', '9.8%', '10%', '0.4%']))
  it('leaves out a share that can’t be read in its slab', () => {
    expect(inside(2, { across: 40, down: 300 }, 132)).toBe(0)
    expect(inside(2, { across: 600, down: 300 }, 132)).toBe(132)
  })
})

describe('the main pool', () => {
  it('counts the coin itself only up to the money that could pay for it', () => {
    expect(mainPool({ liquidity: 34_200_000, totalLiquidity: 34.92, exit: 17.46 })).toBeCloseTo(34.92)
    expect(mainPool({ liquidity: 900_000, totalLiquidity: 2_000_000, exit: 450_000 })).toBe(900_000)
    expect(mainPool({ liquidity: 34_200_000, totalLiquidity: 16_300 })).toBe(16_300) // checked before we kept what pays sellers
  })
})
