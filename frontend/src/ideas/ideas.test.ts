import { describe, expect, it } from 'vitest'
import type { RankModel, ScanResult } from '../api'
import { costsEatIt, countOf, firstIdea, ideasOf, modesty } from './ideas'
import { assetName, reach } from './names'
import { wallRows } from './wallRows'

const model = (universe: string, horizon: string, status: string, p = 0.51) => ({ universe, horizon, validation: { status }, live: [{ pOutperform: p }] }) as unknown as RankModel
const scan = { horizon: '1w', scanned: 79, buys: null, avoid: null, noEdge: [] } as unknown as ScanResult
const none = { universe: null, horizon: null, hash: '' }

describe('ideas', () => {
  const ideas = ideasOf([model('stocks', '1m', 'no_edge'), model('crypto', '1w', 'validated', 0.56), model('stocks', '1d', 'weak'), model('crypto', '1d', 'validated')], scan, null)
  it('puts the ones still standing first and counts them', () => {
    expect(ideas.map((i) => i.id)).toEqual(['crypto-1d', 'crypto-1w', 'stocks-1d', 'stocks-1m', 'scan'])
    expect(countOf(ideas)).toEqual({ lead: 'We tested 5 ideas against past prices. 2 still stand.', rest: 'The price crossed out 2 and got halfway through 1.' })
    expect(modesty(ideas, 0)).toBe('They beat guessing only by a little: the strongest pick in them today has a 56% chance of beating the middle of its group.')
    expect(modesty(ideas.filter((i) => i.id !== 'crypto-1d'), 0)).toMatch(/^It beats guessing only by a little: the strongest pick in it/)
    const out = ideas.map((i) => (i.model ? { ...i, model: { ...i.model, runOut: true } } : i))
    expect(modesty(out, 0)).toBe('Beating guessing in a test is no promise about tomorrow.')
  })
  it('says so when nothing is left', () => {
    const left = ideasOf([model('stocks', '1m', 'no_edge')], null, null)
    expect(countOf(left).lead).toContain('None still stands.')
    expect(modesty(left, 0)).toBe('Nothing we tried has beaten guessing. Sitting out is a valid position.')
    const others = left.filter((i) => !i.model)
    expect(countOf(others, true).lead).toBe('Our rankings are being tested again.')
    expect(modesty(others, 0, true)).not.toContain('Nothing we tried')
    expect(modesty(ideasOf([model('crypto', '1w', 'weak'), model('stocks', '1m', 'no_edge')], null, null), 0)).toBe('Some showed a little skill, but not enough to act on. Sitting out is a valid position.')
  })
  it('says when trading would have cost more than it gained, and opens one that paid first', () => {
    const cost = (universe: string, breakEvenCost: number) => ({ universe, horizon: '1w', validation: { status: 'validated', strategy: { breakEvenCost, costPerTrade: 0.001 } }, live: [{ pOutperform: 0.51 }] }) as unknown as RankModel
    const two = ideasOf([cost('crypto', 0.0009), cost('commodities', 0.004)], null, null)
    expect(two.map((i) => costsEatIt(i.model))).toEqual([true, false])
    expect(modesty(two, 0)).toContain('For 1 of them, trading would have cost')
    expect(firstIdea(two, none)?.id).toBe('commodities-1w')
  })
  it('opens what the link asked for', () => {
    expect(firstIdea(ideas, none)?.id).toBe('crypto-1w')
    expect(firstIdea(ideas, { ...none, universe: 'stocks' })?.id).toBe('stocks-1m')
    expect(firstIdea(ideas, { universe: 'meme', horizon: '1w', hash: '' })?.id).toBe('crypto-1w')
  })
})

describe('wall rows', () => {
  const words = ['aaaaaaaa', 'bbbbbb', 'cccccccccc', 'dddd', 'eeeeeee', 'ff']
  it.each([300, 700, 1264])('keeps the order, loses nothing and never runs over at %i px', (room) => {
    const rows = wallRows(words, (w) => w.length / 2, room, 50)
    expect(rows.flatMap((r) => r.items)).toEqual(words)
    for (const r of rows) expect(r.size * (r.items.reduce((n, w) => n + w.length / 2, 0) + 0.42 * (r.items.length - 1))).toBeLessThanOrEqual(room)
  })
  it('copes with nothing', () => expect(wallRows([], () => 1, 500, 50)).toEqual([]))
})

describe('names', () => {
  it('drops contracts and slugs', () => {
    expect(assetName('Soybean Futures,Nov-2026', 'ZS=F')).toBe('Soybean')
    expect(assetName('Crude Oil Feb 27', 'CL=F')).toBe('Crude Oil')
    expect(assetName('shiba-inu', 'SHIB-USD')).toBe('Shiba inu')
  })
  it('draws every ranking on at least forty to sixty', () => {
    expect(reach([0.51, 0.49])).toBe(0.1)
    expect(reach([0.6])).toBe(0.1)
    expect(reach([0.62, 0.4])).toBe(0.15)
  })
})
