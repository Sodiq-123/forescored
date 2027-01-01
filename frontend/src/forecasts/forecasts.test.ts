import { beforeAll, describe, expect, it } from 'vitest'
import type { Report, TodayBigMove, TodayRange, TodayRow } from '../api'
import type { Outlook } from '../stage/forecast'
import { useTestLetters } from '../stage/testMeter'
import { dayAhead, pastDay, dayToCome } from './days'
import { chancePct, chanceShort, past, share, shareOfAll } from './howOften'
import { bigMovesTest, byInterest, footnote, headline, markedSummary, names } from './headline'
import { rowLayout } from './rowLayout'
import { hasRunOut, lastEnd, live } from './runOut'
import { fromToday, type Subject } from './subject'

beforeAll(useTestLetters)

const now = new Date(2026, 11, 30, 9) // a Wednesday
const subject = (name: string, o: Partial<Subject> & { day?: Partial<Outlook> } = {}): Subject => ({
  id: name, name, quote: { price: 100, currency: 'USD' }, change: 0.2, asOf: '2026-12-29', target: '2026-12-30', past: [3, -2, 1, 4, 0.5], sizes: {},
  outlooks: { '1d': { low: -3, high: 3, usual: 1.5, chance: 0.5, usualChance: 0.5, bigger: false, ...o.day } }, ...o,
})
const say = (list: Subject[], h: '1d' | '1y' = '1d') => headline(list, h, dayAhead(list.map((s) => s.target), now), now).map((s) => s.text).join(' ')

describe('naming days', () => {
  it('says a day the way a person would', () => {
    expect(['2026-12-30', '2026-12-28', '2026-12-20'].map((d) => pastDay(d, now))).toEqual(['today', 'on Monday', 'on 20 December'])
  })
  it('names the day ahead only when it is one day', () => {
    expect(dayAhead(['2026-12-31', '2026-12-31'], now).label).toBe('Tomorrow')
    expect(dayAhead(['2026-12-30'], now).label).toBe('Today')
    expect(dayAhead(['2027-01-04'], now).label).toBe('Monday')
    expect(dayAhead(['2026-12-30', '2026-12-31'], now).label).toBe('Next day')
    expect(dayAhead(['2026-12-01'], now).label).toBe('Next day') // out of date
    expect(dayAhead([], now).label).toBe('Next day')
    expect(dayAhead([''], now)).toEqual({ label: 'Next day', when: 'on the next trading day', Start: 'On the next trading day' }) // a holiday could move it
  })
})

describe('the headline on Today', () => {
  it('is empty for an empty list', () => expect(say([])).toBe(''))
  it('says when nothing happened', () => {
    expect(say([subject('A')])).toBe('A hasn’t moved much. We can’t say which way next.')
    expect(say([subject('A'), subject('B')])).toContain('Nothing on your list has moved much.')
  })
  it('names what moved, and what it expects to', () => {
    const list = [subject('A'), subject('B', { change: -5.31, day: { bigger: true } })]
    expect(say(list)).toBe('B fell 5.3% on Tuesday. Nothing else has moved much. We can’t say which way next. Today, expect a bigger move than usual from B.')
  })
  it('counts the rest, and gives each its own day', () => {
    const list = ['A', 'B', 'C', 'D'].map((n, i) => subject(n, { change: 9 - i, asOf: i ? '2026-12-29' : '2026-12-30' }))
    expect(say(list)).toMatch(/^A rose 9\.0% today and B rose 8\.0% on Tuesday\. 2 others moved more than usual\./)
  })
  it('gives a direction only for a call', () => {
    const list = [subject('A', { day: { call: 'down' } }), subject('B')]
    expect(say(list)).toContain('Today, A is likelier to go down than up. We can’t say which way the rest go.')
  })
  it('says what it doesn’t forecast', () => {
    expect(say([subject('A', { outlooks: { '1y': { low: -20, high: 30, bigger: false } } })], '1y')).toContain('we don’t forecast how big a year’s move will be')
  })
  it('joins names', () => {
    expect([names([]), names(['A']), names(['A', 'B']), names(['A', 'B', 'C']), names(['A', 'B', 'C', 'D', 'E'])]).toEqual(['', 'A', 'A and B', 'A, B and C', 'A, B and 3 more'])
  })
  it('explains the big words only when they are there', () => {
    expect(footnote([subject('A')], '1d')).toEqual({ text: 'We expect 8 in 10 outcomes to land between the two prices.' })
    expect(footnote([subject('A', { day: { bigger: true } })], '1d').lead).toBe('Not this calm')
  })
  it('says how warnings as strong as these did, and nothing when that isn’t known', () => {
    const move = (follows: number) => ({ follows }) as TodayBigMove
    expect(bigMovesTest([move(0.398)])).toBe('In testing, 40% of warnings as strong as this one came true. A move this big normally comes about one time in five.')
    expect(bigMovesTest([move(0.313), move(0.61), move(0)])).toContain('31% to 61% of warnings as strong as these came true')
    expect(bigMovesTest([move(0)])).toBe('')
  })
  it('says how often the ranges on the list held, not what we aim for', () => {
    expect([undefined, 0.759, 0.7, 0.835, 0.9, 0.97].map(share)).toEqual(['8 in 10', 'about 3 in 4', 'about 7 in 10', '8 in 10', 'about 9 in 10', 'more than 9 in 10'])
    expect(shareOfAll([0.81, 0.79])).toBe('8 in 10')
    expect(shareOfAll([0.759, 0.81])).toBe('76 to 81 in 100')
    expect([0.2979, 0.3, 0.294].flatMap((p) => [chancePct(p), chanceShort(p)])).toEqual(['29.7%', '29%', '30%', '30%', '29%', '29%'])
    expect([past(), past(0.9), past(0.874)]).toEqual(['1 in 10', '1 in 10', '13 in 100'])
  })
  it('puts calls first, then the least usual', () => {
    const list = [subject('A'), subject('B', { day: { bigger: true, chance: 0.62 } }), subject('C', { day: { bigger: true, chance: 0.7 } }), subject('D', { day: { call: 'up' } })]
    expect(byInterest(list, '1d').map((s) => s.name)).toEqual(['D', 'C', 'B', 'A'])
  })
  it('counts what was marked', () => {
    expect([markedSummary(3, 0, 0), markedSummary(1, 1, 1), markedSummary(4, 1, 0), markedSummary(4, 2, 2), markedSummary(4, 4, 1)]).toEqual([
      'We hadn’t said anything about these a day ahead, so there’s nothing to mark.', 'We were right about this one.',
      'We wrote something about one of these, and it was wrong.', 'We wrote something about 2 of these, and both were right.', 'We wrote something about all 4, and 1 was right.',
    ])
  })
})

describe('an asset from the Today page', () => {
  const range = (r: Partial<TodayRange> = {}): TodayRange => ({ key: '1d', available: true, pUp: 0.6, base: 0.5, p10: -0.03, p50: 0, p90: 0.04, status: 'weak', signal: 'BUY', verdict: '', bigger: false, ...r })
  const row = (r: Partial<TodayRange> = {}): TodayRow => ({ symbol: 'ABC', name: 'Abc', price: 104, change1d: 0.02, currency: 'USD', analysed: true, daysSure: true, class: 'equity', asOf: '2026-12-29', closes: [{ date: 'x', price: 100 }, { date: 'y', price: 104 }], ranges: [range(r)] })

  it('draws the past from today’s price', () => expect(fromToday(row(), 0).past[0]).toBeCloseTo(-3.846, 3))
  it('takes a call only from a tested model', () => {
    expect(fromToday(row(), 0).outlooks['1d']?.call).toBeUndefined()
    expect(fromToday(row({ status: 'validated' }), 0).outlooks['1d']?.call).toBe('up')
  })
  it('leaves out a range it doesn’t have', () => {
    expect(fromToday(row({ available: false, p10: 0, p90: 0 }), 0).outlooks['1d']).toEqual({ bigger: false })
  })
  it.each([
    ['all above today’s price, but only 81% likely to rise', 0.53, 2.97, 0.81, false], ['all above, and 95% likely to rise', 0.01, 0.2, 0.95, true],
    ['all below, but 40% likely to rise', -0.3, -0.1, 0.4, false], ['both sides of it', -0.1, 0.4, 0.81, true],
  ])('writes a range only when it agrees with the chance of a rise: %s', (_, p10, p90, pUp, shown) => {
    expect(fromToday(row({ p10, p90, pUp }), 0).outlooks['1d']?.low != null).toBe(shown)
  })
  it('names the day only where holidays are known', () => {
    expect(fromToday(row({ target: '2027-01-04' }), 0).target).toBe('2027-01-04')
    expect(fromToday({ ...row({ target: '2027-01-04' }), daysSure: false }, 0).target).toBe('')
  })
  it('says nothing once its day has closed or it has been marked', () => {
    const ends = { target: '2026-12-30', endsAt: '2026-12-30T21:00:00Z', status: 'validated' }, closed = Date.parse('2026-12-30T21:00:00Z')
    expect(fromToday(row(ends), closed - 1)).toMatchObject({ target: '2026-12-30', outlooks: { '1d': { call: 'up' } }, ranOut: {} })
    for (const s of [fromToday(row(ends), closed), fromToday(row({ ...ends, runOut: true }), 0)]) expect(s).toMatchObject({ target: '', outlooks: {}, sizes: {}, ranOut: { '1d': '2026-12-30' } })
  })
})

describe('a forecast that has run out', () => {
  const at = (s: string) => Date.parse(s), day = { endsAt: '2026-12-30T21:00:00Z' }, week = { endsAt: '2027-01-06T21:00:00Z' }
  it('has when its day closes, or when the server says so', () => {
    expect([hasRunOut(day, at('2026-12-30T20:59:00Z')), hasRunOut(day, at('2026-12-30T21:00:00Z')), hasRunOut({ runOut: true }, 0), hasRunOut({}, at('2030-01-01')), hasRunOut(undefined, 0)]).toEqual([false, true, true, false, false])
  })
  it('keeps the drawings until another one does', () => {
    expect(lastEnd([day, week], new Date('2026-12-30T20:00:00Z'))).toBe(0)
    expect(lastEnd([day, week], new Date('2026-12-31T20:00:00Z'))).toBe(at(day.endsAt))
    expect(lastEnd([day, week], new Date('2027-01-07T20:00:00Z'))).toBe(at(week.endsAt))
  })
  it('is no part of a report any more', () => {
    const h = (key: string, ends: object) => ({ key, available: true, size: {}, range: {}, ...ends })
    const [a, b] = live({ horizons: [h('1d', day), h('1w', week)] } as unknown as Report, at('2026-12-31')).horizons
    expect(a).toMatchObject({ runOut: true, available: false, size: undefined, range: undefined })
    expect(b.available).toBe(true)
  })
})

describe('a day to come', () => {
  it('has its year only when it’s a year away', () => {
    expect(dayToCome('2027-01-06', '2026-12-30')).toBe('6 Jan')
    expect(dayToCome('2027-12-30', '2026-12-30')).toBe('30 Dec 2027')
  })
})

describe('a row of the list', () => {
  it.each([[904, false], [560, false], [358, true], [328, true]])('keeps its words apart and inside, %i px wide', (width, phone) => {
    for (const day of [{ bigger: true }, {}, { low: -0.4, high: 0.3 }, { low: undefined, high: undefined }]) {
      const l = rowLayout(subject('A', { day }), '1d', width, phone, true)
      expect(l.xWords).toBeGreaterThan(l.x0)
      for (const c of l.claims) expect(c.size).toBeGreaterThanOrEqual(14)
    }
    expect(rowLayout(subject('A', { day: { bigger: true } }), '1d', width, phone, false).claims).toEqual([]) // not written
  })
})
