import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { HorizonForecast, Report } from '../api'
import { ForecastList } from '../forecasts/ForecastList'
import type { Subject } from '../forecasts/subject'
import { Deeper } from '../pages/AssetParts'
import type { Outlook } from '../stage/forecast'

vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener() {}, removeEventListener() {} }))
afterEach(cleanup)

describe('“If you hold it”', () => {
  const h = {
    key: '1w', label: '1 week', bars: 5, available: true, signal: 'BUY', status: 'validated', pUp: 0.6, returnRange: { p10: -0.05, p90: 0.07 }, priceTargets: { p10: 95, p90: 107 },
    risk: { stopLoss: 95, takeProfit: 107, kellyFraction: 0.806, suggestedSize: 0.2015, onePctSize: 0.333, note: 'The quarter-Kelly figure' },
  } as unknown as HorizonForecast
  const report = { symbol: 'AAPL', currency: 'USD', price: 100, class: 'equity', horizons: [h] } as unknown as Report
  it('says no size, and works out a loss only from an amount the person types', () => {
    const { container } = render(<MemoryRouter><Deeper report={report} h={h} tab="plan" setTab={() => {}} /></MemoryRouter>)
    expect(container.textContent).toContain('We don’t say how much to buy.')
    expect(container.textContent).not.toMatch(/Kelly|80\.6|20\.\d%|33\.3|costs 1%/)
    expect(screen.getByRole('status').textContent).toBe('what would a poor case lose you?')
    const box = screen.getByRole('textbox')
    fireEvent.change(box, { target: { value: '2,000' } })
    expect(screen.getByRole('status').textContent).toContain('would lose you 100.')
    fireEvent.change(box, { target: { value: 'lots' } })
    expect(screen.getByRole('status').textContent).toContain('as a number')
  })
})

describe('the list on Today', () => {
  const subject = (o: Partial<Outlook>): Subject => ({ id: 'A', name: 'Abc', quote: { price: 100, currency: 'USD' }, change: 1, asOf: '2026-12-30', target: '', past: [], sizes: {}, outlooks: { '1d': { up: 0.9, usualUp: 0.8, bigger: false, ...o } } })
  const text = (o: Partial<Outlook>) => {
    cleanup()
    const { container } = render(<MemoryRouter><ForecastList label="Your list" rows={[{ subject: subject(o) }]} horizon="1d" onHorizon={() => {}} day="Next day" /></MemoryRouter>)
    return container.innerHTML.replace(/<[^>]*>/g, ' ')
  }
  it('gives no chance of a rise unless a model that passed its test makes a call', () => {
    expect(text({})).not.toMatch(/90%|80%|Chance up/)
    expect(text({ call: 'up' })).toMatch(/Up\s+90%\s+usually 80%/)
    expect(text({ call: 'down', up: 0.4, usualUp: 0.5 })).toMatch(/Down\s+60%\s+usually 50%/)
  })
  it('says what a big move means here', () => expect(text({ chance: 0.24, usualChance: 0.2, limit: 2.94 })).toMatch(/24%\s+usually 20%\s+over 2\.9%/))
})
