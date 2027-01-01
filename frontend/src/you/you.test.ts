import { describe, expect, it } from 'vitest'
import type { ProfileView } from '../api'
import { decidedBy, opening, statement } from './statements'
import { exampleOf, sentence, starters } from '../welcome/wording'

const view = (p: object) => ({ profile: { experience: '', goals: [], horizon: '', interests: [], dropReaction: '', detail: '', wording: '', status: 'done', updatedAt: '', ...p }, settings: { level: 'beginner', detail: 'simple' } }) as unknown as ProfileView

describe('statements about the person', () => {
  it('says what was answered, and what was not', () => {
    expect(statement('goals', view({ goals: ['grow', 'learn'] }))).toBe('You want to grow your savings over years and learn how markets work.')
    expect(statement('goals', view({ goals: null }))).toBe('You haven’t said what you want from investing.')
    expect(statement('dropReaction', view({ dropReaction: 'hold' }))).toBe('After a 30% fall, you’d hold and wait.')
  })
  it('opens with what is known', () => {
    expect(opening(view({ experience: 'new', horizon: '1m', interests: ['funds'] }))).toEqual(['You’re new to investing.', 'You hold for months.'])
    expect(opening(view({}))).toEqual(['You haven’t told us anything yet.'])
  })
  it('knows who decided', () => {
    expect(decidedBy('Plain words (chosen from your answers)')).toBe('chosen from your answers')
    expect(decidedBy('Major crypto (Bitcoin, Ethereum)')).toBeUndefined()
  })
})

describe('the setup’s example', () => {
  it('draws the kind picked last, and nothing for meme coins alone', () => {
    expect(exampleOf(['stocks', 'funds'], '1m')?.name).toBe('A broad fund')
    expect(exampleOf(['crypto', 'meme'], '1w')?.name).toBe('A young coin')
    expect(exampleOf(['meme'], '1m')).toBeNull()
  })
  it('claims no range where the example has none', () => {
    expect(sentence(exampleOf(['crypto'], '1y')!.outlooks['1y']!, '1y', 'advanced')).toMatch(/show no range/)
    expect(sentence(exampleOf([], '1m')!.outlooks['1m']!, '1m', 'intermediate')).toBe('80% range: −24% to +27%. Chance of a big move for it, over 13%: 38%.')
  })
  it('lists the starters', () => expect(starters(['crypto', 'funds'])).toEqual(['SPY', 'QQQ', 'BTC', 'ETH']))
})
