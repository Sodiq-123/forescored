import { beforeAll, describe, expect, it } from 'vitest'
import type { PublicForecast } from '../api'
import { touches } from '../stage/geometry'
import { random } from '../stage/noise'
import { testLetters, useTestLetters } from '../stage/testMeter'
import { calls, EVERYTHING, leaned, matches, parseRecord, saidUp, share, standings, type Standing } from './marked'
import { runningLayout, runningLine } from './runningLayout'

beforeAll(useTestLetters)

const forecast = (f: Partial<PublicForecast> = {}): PublicForecast => ({
  symbol: 'AAPL', horizon: '1d', madeOn: '2026-10-01', scoredOn: '2026-10-02', signal: 'NO EDGE', status: 'no_edge', pUp: 0.52, return: 0.01, right: true, method: 1, called: true, ...f,
})

describe('the list of marked forecasts', () => {
  it('reads the CSV by column name', () => {
    const [f] = parseRecord('right,symbol,pUp,extra,sizeChance,sizePassed\r\ntrue,BTC-USD,0.44,x,,false\r\n')
    expect(f).toMatchObject({ right: true, symbol: 'BTC-USD', pUp: 0.44, sizeChance: undefined, sizePassed: false })
  })
  it('knows which way each one leaned, and how strongly', () => {
    expect([forecast(), forecast({ pUp: 0.41 }), forecast({ signal: 'STRONG SELL', pUp: 0.55 })].map(saidUp)).toEqual([true, false, false])
    expect(leaned(forecast({ pUp: 0.41 }))).toBe('59.0%')
  })
  it('leaves out the ones that made no call', () => {
    const list = [forecast({ scoredOn: '2026-10-03' }), forecast({ method: 2, called: false }), forecast({ method: 2 })]
    expect(calls(list).map((f) => f.scoredOn)).toEqual(['2026-10-02', '2026-10-03'])
  })
  it('filters by distance, result and name', () => {
    expect(matches(forecast(), EVERYTHING)).toBe(true)
    expect(matches(forecast(), { ...EVERYTHING, name: ' apple ' })).toBe(true)
    expect(matches(forecast(), { ...EVERYTHING, horizon: '1w' })).toBe(false)
    expect(matches(forecast(), { ...EVERYTHING, right: false })).toBe(false)
  })
})

describe('the running share right', () => {
  it('adds up day by day once there are enough', () => {
    const list = Array.from({ length: 60 }, (_, i) => forecast({ scoredOn: `2026-10-${String(1 + Math.floor(i / 6)).padStart(2, '0')}`, right: i % 3 === 0 }))
    const days = standings(list)
    expect(days[0]).toEqual({ date: '2026-10-05', marked: 30, right: 10 })
    expect(days[days.length - 1]).toEqual({ date: '2026-10-10', marked: 60, right: 20 })
    expect(standings([])).toEqual([])
  })

  // The rule: "Beats guessing." is crossed out if and only if the share is 50% or less.
  it.each([[1264, false], [768, true], [358, true]])('touches the words exactly when it is 50% or less, at %i px', (width, narrow) => {
    const text = 'Beats guessing.', next = random(11), wrong: string[] = []
    for (let k = 0; k < 40; k++) {
      let marked = 30, right = Math.round(30 * (0.3 + 0.4 * (next())))
      const days: Standing[] = Array.from({ length: 45 }, (_, i) => {
        const more = 1 + Math.floor(next() * 12)
        marked += more
        right += Math.round(more * next())
        return { date: new Date(Date.UTC(2026, 6, 1 + i)).toISOString().slice(0, 10), marked, right }
      })
      const l = runningLayout(days, text, width, narrow)
      const letters = testLetters(text, 0, l.baseline, l.size, -0.034)
      days.forEach((d, i) => {
        // The words stand over the whole width, so ask about this day's own height across all of them.
        const y = l.y(share(d))
        const touched = letters.some((b) => touches([[0, y], [l.xEnd, y]], l.stroke, b))
        if (touched !== share(d) <= 50) wrong.push(`${share(d)} at ${y}`)
        const end = runningLine(l, days, i).at(-1)!
        if (Math.abs(end[1] - y) > 1e-9) wrong.push(`day ${i} ends elsewhere`)
        if (i < days.length - 1) {
          const between = runningLine(l, days, i, l.xs[i] + 0.9 * (l.xs[i + 1] - l.xs[i])).at(-1)![1]
          if (between > l.middle !== share(d) <= 50) wrong.push(`crossed over before day ${i + 1}`)
        }
      })
    }
    expect(wrong).toEqual([])
  })
})
