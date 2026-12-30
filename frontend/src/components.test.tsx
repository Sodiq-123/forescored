import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, type Driver, type SearchResult } from './api'
import { DriverList, SearchBox } from './components'
import type { SearchPick } from './search'

afterEach(cleanup)

describe('SearchBox', () => {
  const results: SearchResult[] = [
    { symbol: 'AAPL', name: 'Apple Inc.', exchange: 'NMS', type: 'Equity' },
    { symbol: 'APLE', name: 'Apple Hospitality', exchange: 'NYQ', type: 'Equity' },
  ]
  const Where = () => <output>{useLocation().pathname}</output>
  const open = (onPick?: (p: SearchPick) => void) => {
    render(<MemoryRouter><SearchBox onPick={onPick} /><Where /></MemoryRouter>)
    return screen.getByRole('combobox')
  }
  const type = (box: HTMLElement, value: string) => { fireEvent.change(box, { target: { value } }) }
  const wait = () => act(() => vi.advanceTimersByTimeAsync(300)) // it searches after a pause in typing
  const path = () => screen.getByRole('status').textContent

  beforeEach(() => {
    vi.useFakeTimers()
    vi.spyOn(api, 'search').mockResolvedValue(results)
    vi.spyOn(api, 'tokenSearch').mockResolvedValue(null)
    vi.spyOn(api, 'coinSearch').mockResolvedValue([])
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('searches once, after typing stops', async () => {
    const box = open()
    type(box, 'ap')
    type(box, 'appl')
    await wait()
    expect(api.search).toHaveBeenCalledExactlyOnceWith('appl')
    expect(screen.getAllByRole('option')).toHaveLength(2)
  })

  it('opens the result chosen with the arrow keys', async () => {
    const box = open()
    type(box, 'apple')
    await wait()
    fireEvent.keyDown(box, { key: 'ArrowDown' })
    fireEvent.keyDown(box, { key: 'ArrowDown' })
    expect(screen.getAllByRole('option')[1].getAttribute('aria-selected')).toBe('true')
    fireEvent.keyDown(box, { key: 'Enter' })
    expect(path()).toBe('/asset/APLE')
  })

  it('takes a typed symbol as it is, without waiting for results', () => {
    const pick = vi.fn()
    const box = open(pick)
    type(box, ' btc-usd ')
    fireEvent.keyDown(box, { key: 'Enter' })
    expect(pick).toHaveBeenCalledWith({ kind: 'asset', symbol: 'BTC-USD' })
    expect(path()).toBe('/') // the caller decides what happens
  })

  it('recognises a pasted token address and keeps its letter case', async () => {
    const address = 'EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v'
    const box = open()
    type(box, address)
    await wait()
    expect(api.search).not.toHaveBeenCalled()
    fireEvent.keyDown(box, { key: 'Enter' })
    expect(path()).toBe(`/token/${address}`)
  })

  it('ignores a slow reply to an earlier search', async () => {
    let late: (r: SearchResult[]) => void = () => {}
    vi.mocked(api.search).mockReturnValueOnce(new Promise((done) => { late = done }))
    const box = open()
    type(box, 'old')
    await wait()
    type(box, 'apple')
    await wait()
    await act(async () => { late([{ symbol: 'OLD', name: 'Old Co', exchange: 'X', type: 'Equity' }]) })
    expect(screen.queryByText('OLD')).toBeNull()
    expect(screen.getByText('AAPL')).toBeTruthy()
  })

  it('still shows the other results when one search fails', async () => {
    vi.mocked(api.tokenSearch).mockRejectedValue(new Error('down'))
    type(open(), 'apple')
    await wait()
    expect(screen.getAllByRole('option')).toHaveLength(2)
  })
})

describe('DriverList', () => {
  const driver = (i: number, probImpact: number): Driver => ({
    key: `d${i}`, label: `Input ${i}`, group: 'trend', value: 0, z: 1, weight: 0, contribution: 0, probImpact, text: `Why ${i}`,
  })

  it('shows the first few inputs until asked for all', () => {
    render(<DriverList drivers={[1, 2, 3].map((i) => driver(i, 0.01))} limit={2} />)
    expect(screen.queryByText('Input 3')).toBeNull()
    fireEvent.click(screen.getByText('Show all 3 inputs'))
    expect(screen.getByText('Input 3')).toBeTruthy()
    fireEvent.click(screen.getByText('Show fewer'))
    expect(screen.queryByText('Input 3')).toBeNull()
  })

  it('explains one input at a time', () => {
    render(<DriverList drivers={[driver(1, 0.02), driver(2, -0.0004)]} />)
    expect(screen.getByText('+2.0 pp')).toBeTruthy()
    expect(screen.getByText('-0.04 pp')).toBeTruthy() // a tiny effect gets a second decimal
    const [first, second] = screen.getAllByRole('button')
    fireEvent.click(first)
    expect(screen.getByText('Why 1')).toBeTruthy()
    fireEvent.keyDown(second, { key: 'Enter' })
    expect(screen.queryByText('Why 1')).toBeNull()
    expect(screen.getByText('Why 2')).toBeTruthy()
  })
})
