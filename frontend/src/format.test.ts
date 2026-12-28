import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ago, isTokenAddress, longDate, money, pct, pp, pressable, price, shortDate, shortName, signalText, spct, verdict } from './format'

// Numbers and dates follow the reader's language, so expected values are built the same way.
const num = (x: number, digits: number) => x.toLocaleString(undefined, { minimumFractionDigits: digits, maximumFractionDigits: digits })

describe('percentages', () => {
  it('turns fractions into percent, with a sign where asked', () => {
    expect(pct(0.1234)).toBe('12.3%')
    expect(pct(0.1234, 0)).toBe('12%')
    expect(spct(0.05)).toBe('+5.0%')
    expect(spct(-0.05)).toBe('-5.0%')
    expect(pp(0.021)).toBe('+2.1 pp')
  })

  it('shows a dash for a missing number, but not for zero', () => {
    for (const f of [pct, spct, pp, price]) for (const x of [undefined, null, NaN, Infinity]) expect(f(x)).toBe('—')
    expect(pct(0)).toBe('0.0%')
  })
})

describe('price', () => {
  it('uses more decimals for smaller prices', () => {
    expect(price(1234.5)).toBe(num(1234.5, 2))
    expect(price(0.1234)).toBe(num(0.1234, 4))
    expect(price(0.00001234)).toBe(num(0.00001234, 8))
  })

  it('never rounds a tiny price down to zero', () => {
    expect(price(0.0000000012)).toMatch(/12/)
  })

  it('names the currency unless it is dollars', () => {
    expect(money(12.3)).toBe('$' + num(12.3, 2))
    expect(money(12.3, 'USD')).toBe('$' + num(12.3, 2))
    expect(money(12.3, 'GBP')).toBe(num(12.3, 2) + ' GBP')
  })
})

describe('dates', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-06-15T12:00:00Z'))
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllEnvs()
  })

  it('says how long ago something was', () => {
    expect(ago('2026-06-15T11:59:30Z')).toBe('just now')
    expect(ago('2026-06-15T11:15:00Z')).toBe('45m ago')
    expect(ago('2026-06-15T09:00:00Z')).toBe('3h ago')
    expect(ago('2026-06-12T12:00:00Z')).toBe('3d ago')
    expect(ago(undefined)).toBe('—')
    expect(ago('not a date')).toBe('—')
  })

  it('keeps the day of a plain calendar date in every time zone', () => {
    const noon = new Date('2026-01-01T12:00:00Z').toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' })
    for (const [tz, offset] of [['Pacific/Honolulu', 600], ['Pacific/Auckland', -780]] as const) {
      vi.stubEnv('TZ', tz)
      expect(new Date('2026-01-01').getTimezoneOffset()).toBe(offset) // the zone really changed
      expect(longDate('2026-01-01')).toBe(noon)
    }
  })

  it('adds the year only when it is not this one', () => {
    expect(shortDate('2026-03-05')).not.toContain('2026')
    expect(shortDate('2024-03-05')).toContain('2024')
  })
})

describe('names and addresses', () => {
  it('drops the legal ending, and falls back to the symbol', () => {
    expect(shortName('Apple Inc.', 'AAPL')).toBe('Apple')
    expect(shortName('Bitcoin USD', 'BTC-USD')).toBe('Bitcoin')
    expect(shortName(undefined, 'XYZ')).toBe('XYZ')
    expect(shortName('A Very Long Name That Will Not Fit', 'LONG')).toBe('LONG')
  })

  it('tells token addresses from symbols', () => {
    expect(isTokenAddress(' 0x' + 'aB'.repeat(20) + ' ')).toBe(true)
    expect(isTokenAddress('So11111111111111111111111111111111111111112')).toBe(true)
    expect(isTokenAddress('BTC-USD')).toBe(false)
    expect(isTokenAddress('0x1234')).toBe(false)
  })
})

describe('verdict', () => {
  it('only claims what the evidence supports', () => {
    expect(verdict('BUY', 'validated').text).toBe('Likely higher')
    expect(verdict('SELL', 'weak').text).toBe('Leaning lower')
    expect(verdict('LEAN UP', 'weak')).toEqual({ mark: '◐', text: 'Leaning higher', cls: 'up' })
    expect(verdict('LEAN DOWN', 'weak').text).toBe('Leaning lower')
    expect(verdict('HOLD', 'weak').text).toBe('Too close to call')
    expect(verdict('HOLD', 'validated').text).toBe('No clear lean')
    // Without proof the signal is not repeated, not even as a colour.
    expect(verdict('STRONG BUY', 'no_edge')).toEqual({ mark: '○', text: 'No proven edge', cls: '' })
  })
})

describe('signalText', () => {
  it('words stored codes as a forecast, and keeps weak ones distinct', () => {
    expect(signalText('Next month: BUY')).toBe('Next month: Leans up')
    expect(signalText('STRONG SELL')).toBe('Leans strongly down')
    expect(signalText('LEAN UP')).toBe('Weak lean up')
    expect(signalText('HOLD')).toBe('No clear lean')
    expect(signalText('so it does not count as a signal to sell.')).toBe('so it does not count as a lean down.')
  })
  it('leaves other text alone', () => {
    expect(signalText('Token check: High risk (62/100)')).toBe('Token check: High risk (62/100)')
    expect(signalText('Buy & hold')).toBe('Buy & hold')
  })
})

describe('pressable', () => {
  it('answers to Enter and Space, and leaves other keys alone', () => {
    const press = vi.fn(), preventDefault = vi.fn()
    const { onKeyDown } = pressable(press)
    onKeyDown({ key: 'Enter', preventDefault })
    onKeyDown({ key: ' ', preventDefault })
    onKeyDown({ key: 'Tab', preventDefault })
    expect(press).toHaveBeenCalledTimes(2)
    expect(preventDefault).toHaveBeenCalledTimes(2)
  })
})
