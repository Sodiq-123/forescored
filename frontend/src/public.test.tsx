import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App'
import { ApiError, auth, publicApi, type AuthConfig, type InviteRequest, type Me, type PublicForecast, type PublicTrackRecord, type TrackStats } from './api'
import { AuthProvider } from './auth'
import Admin from './pages/Admin'
import { caveats, finding } from './record/summary'
import { AuthContext, type AuthState } from './session'
import { useTestLetters } from './stage/testMeter'

const config: AuthConfig = { signup: 'invite', email: true, needsSetup: false }
const stats = (s: Partial<TrackStats> = {}): TrackStats => ({ n: 400, hitRate: 0.5, brier: 0.256, avgReturn: 0, baseRate: 0.4, baseBrier: 0.25, ...s })
const none = { n: 0, hitRate: 0, brier: 0, avgReturn: 0, baseRate: 0, baseBrier: 0 }
const current: PublicTrackRecord['current'] = { method: 2, since: '', total: 0, open: 0, calls: none, noCall: none, size: { n: 0, open: 0, hitRate: 0, guess: 0, brier: 0, baseBrier: 0, bigger: 0, sureN: 0, sureHit: 0 }, sizeByHorizon: {} }
const record = (r: Partial<PublicTrackRecord> = {}): PublicTrackRecord => ({
  counted: 'Each asset counts once a day.', assets: 106, total: 400, open: 25, since: '2025-01-02', lastScored: '2025-03-04',
  current,
  overall: stats(), byHorizon: { '1d': stats({ n: 300 }), '1m': stats({ n: 100 }) }, noEdge: 300,
  recent: [
    { symbol: 'AAA', horizon: '1d', madeOn: '2025-03-03', scoredOn: '2025-03-04', signal: 'BUY', status: 'validated', pUp: 0.61, return: 0.012, right: true, method: 1, called: true },
    { symbol: 'BBB', horizon: '1m', madeOn: '2025-02-03', scoredOn: '2025-03-04', signal: 'STRONG SELL', status: 'weak', pUp: 0.41, return: 0.02, right: false, method: 1, called: true },
  ],
  ...r,
})

const csv = (list: PublicForecast[]) => {
  const columns = ['symbol', 'horizon', 'madeOn', 'scoredOn', 'signal', 'status', 'pUp', 'return', 'right', 'method', 'called'] as const
  return [columns.join(','), ...list.map((f) => columns.map((c) => f[c]).join(','))].join('\n') + '\n'
}

const Where = () => { const l = useLocation(); return <output data-testid="where">{l.pathname}|{(l.state as { from?: Location } | null)?.from?.pathname ?? ''}</output> }
const where = () => screen.getByTestId('where').textContent
const open = (path: string) => render(<MemoryRouter initialEntries={[path]}><AuthProvider><App /></AuthProvider><Where /></MemoryRouter>)

beforeEach(() => {
  vi.spyOn(auth, 'me').mockRejectedValue(new ApiError(401, 'sign in first'))
  vi.spyOn(auth, 'config').mockResolvedValue(config)
  vi.spyOn(publicApi, 'trackRecord').mockResolvedValue(record())
  vi.spyOn(publicApi, 'trackRecordCsv').mockResolvedValue(csv(record().recent!))
  useTestLetters()
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('signed out', () => {
  it('shows the landing page at /', async () => {
    open('/')
    expect(await screen.findByRole('heading', { level: 1, name: 'Forecasts the price can cross out.' })).toBeTruthy()
    expect(document.title).toContain('Forescored:')
    expect(where()).toBe('/|')
  })

  it('keeps figures, dates, price and source code off the landing page', async () => {
    open('/')
    const text = (await screen.findByRole('main')).textContent!
    expect(text).not.toMatch(/\d|%|\bfree\b|\bbeta\b|open.source|github|source code|—/i)
  })

  it('opens the public record at /track-record', async () => {
    open('/track-record')
    expect(await screen.findByRole('heading', { level: 1, name: 'Our first method didn’t beat guessing.' })).toBeTruthy()
    expect(document.title).toBe('Track record · Forescored')
  })

  it('sends any other page to sign in, remembering it', async () => {
    open('/journal')
    expect(await screen.findByRole('button', { name: 'Sign in' })).toBeTruthy()
    expect(where()).toBe('/login|/journal')
  })

  it('sends a new install to sign-up', async () => {
    vi.spyOn(auth, 'config').mockResolvedValue({ ...config, needsSetup: true })
    open('/')
    expect(await screen.findByRole('heading', { name: 'Create the admin account.' })).toBeTruthy()
    expect(where()).toBe('/signup|')
  })

  it('does not show the landing page when the session check fails', async () => {
    vi.spyOn(auth, 'me').mockRejectedValue(new Error('no connection'))
    open('/')
    expect((await screen.findByRole('alert')).textContent).toContain('no connection')
    expect(screen.queryByRole('heading', { level: 1 })).toBeNull()
  })
})

describe('invite form', () => {
  const send = async (email: string) => {
    open('/')
    const box = await screen.findByLabelText('Your email address')
    fireEvent.change(box, { target: { value: email } })
    fireEvent.submit(box.closest('form')!)
  }

  it('asks for an invite and says so', async () => {
    const ask = vi.spyOn(publicApi, 'requestInvite').mockResolvedValue({ ok: true })
    await send('ada@example.com')
    const message = await screen.findByText(/on the list/)
    expect(ask).toHaveBeenCalledExactlyOnceWith('ada@example.com')
    expect(message.closest('[role="status"]')).toBeTruthy()
    expect(screen.queryByLabelText('Your email address')).toBeNull()
  })

  it('shows what went wrong and keeps the email', async () => {
    vi.spyOn(publicApi, 'requestInvite').mockRejectedValue(new ApiError(429, 'Too many tries. Wait a bit.'))
    await send('ada@example.com')
    expect((await screen.findByRole('alert')).textContent).toContain('Too many tries')
    expect((screen.getByLabelText('Your email address') as HTMLInputElement).value).toBe('ada@example.com')
  })
})

describe('public track record', () => {
  it('shows every forecast, and the wrong ones crossed out', async () => {
    open('/track-record')
    const list = await screen.findByRole('table', { name: 'The same forecasts, newest first' })
    expect(within(list).getAllByRole('row')).toHaveLength(3)
    expect(within(list).getByText('Up, 61.0%')).toBeTruthy()
    const wall = screen.getByRole('group', { name: /Every marked forecast/ })
    expect([...wall.querySelectorAll('s')].map((x) => x.textContent)).toEqual(['Down'])
    const text = screen.getByRole('main').textContent!
    expect(text).toContain('Each asset counts once a day.')
    expect(text).toContain('It leaned the right way 200 times and the wrong way 200 times.')
    expect(text).not.toMatch(/\bbuy\b|\bsell\b|NaN|undefined|—/i)
    expect(within(screen.getByRole('table', { name: /ahead/i })).queryByText('A year')).toBeNull()
    expect(screen.getByRole('link', { name: /CSV/ }).getAttribute('href')).toBe('/api/public/track-record.csv')
  })

  it('says when it could only load the latest', async () => {
    vi.spyOn(publicApi, 'trackRecordCsv').mockRejectedValue(new ApiError(429, 'too many'))
    open('/track-record')
    expect(await screen.findByRole('heading', { name: 'The latest ones.' })).toBeTruthy()
    expect(screen.queryByText(/Every one of them/)).toBeNull()
  })

  it('says when nothing is marked yet', async () => {
    const zero = stats({ n: 0, hitRate: 0, brier: 0, baseRate: 0 })
    vi.spyOn(publicApi, 'trackRecord').mockResolvedValue(record({ total: 0, since: '', lastScored: '', overall: zero, byHorizon: {}, noEdge: 0, recent: null }))
    vi.spyOn(publicApi, 'trackRecordCsv').mockResolvedValue(csv([]))
    open('/track-record')
    expect(await screen.findByRole('heading', { level: 1, name: 'Nothing marked yet.' })).toBeTruthy()
    expect(screen.getByText(/25 forecasts are waiting/)).toBeTruthy()
    expect(screen.queryByRole('table')).toBeNull()
  })

  it('shows an error and can try again', async () => {
    vi.spyOn(publicApi, 'trackRecord').mockRejectedValueOnce(new Error('no connection')).mockResolvedValueOnce(record())
    open('/track-record')
    expect((await screen.findByRole('alert')).textContent).toContain('no connection')
    fireEvent.click(screen.getByText('Try again'))
    expect(await screen.findByRole('table', { name: 'The same forecasts, newest first' })).toBeTruthy()
  })

  it('reports the method in use apart from the first one', async () => {
    const size = { ...current.size, n: 200, open: 9, hitRate: 0.57, guess: 0.51, sureN: 60, sureHit: 0.63 }
    vi.spyOn(publicApi, 'trackRecord').mockResolvedValue(record({ current: { ...current, since: '2026-12-29', total: 200, open: 9, size, noCall: stats({ n: 200, brier: 0.25 }) } }))
    open('/track-record')
    expect(await screen.findByRole('heading', { name: 'A new method started on 29 December.' })).toBeTruthy()
    expect(screen.getByRole('heading', { level: 1 }).textContent).toContain('Our first method')
    expect(document.body.textContent).toContain('Right 57.0% of the time, against 51.0% for guessing, over 200 forecasts. When it was surer: 63.0%.')
  })

  it('doesn’t mark a forecast that made no call', async () => {
    const quiet: PublicForecast = { symbol: 'CCC', horizon: '1d', madeOn: '2026-12-29', scoredOn: '2026-12-30', signal: 'NO EDGE', status: 'no_edge', pUp: 0.55, return: 0.01, right: true, method: 2, called: false }
    vi.spyOn(publicApi, 'trackRecordCsv').mockResolvedValue(csv([...record().recent!, quiet]))
    open('/track-record')
    const list = await screen.findByRole('table', { name: 'The same forecasts, newest first' })
    expect(within(list).queryByText('CCC')).toBeNull()
  })
})

describe('how the record compares with guessing', () => {
  const found = (s: Partial<TrackStats>) => finding(stats(s))

  it('compares with the better of always up and always down', () => {
    expect(found({ hitRate: 0.58, baseRate: 0.4, brier: 0.24 })).toBe('behind') // over half right, but always "down" gets 60%
    expect(found({ hitRate: 0.58, baseRate: 0.6, brier: 0.24 })).toBe('behind')
  })
  it('does not call a small lead a win', () => {
    expect(found({ hitRate: 0.53, baseRate: 0.5, brier: 0.24 })).toBe('level')
    expect(found({ n: 100_000, hitRate: 0.515, baseRate: 0.5, brier: 0.24 })).toBe('level')
  })
  it('calls a clear lead a lead, if the chances were good too', () => {
    expect(found({ hitRate: 0.6, baseRate: 0.5, brier: 0.24 })).toBe('ahead')
    expect(found({ hitRate: 0.6, baseRate: 0.5, brier: 0.26 })).toBe('mixed')
  })
  it('says when there are too few', () => {
    expect(found({ n: 12, hitRate: 0.9, baseRate: 0.5, brier: 0.1 })).toBe('few')
  })
  it('mentions labels and length only when they apply', () => {
    expect(caveats(record())).toMatch(/no proven edge.*about 2 months/)
    expect(caveats(record({ noEdge: 10, since: '2023-01-01' }))).not.toMatch(/no proven edge|which is short/)
  })
})

describe('people asking for an invite', () => {
  const me = { user: { id: 1, email: 'admin@example.com', name: 'Admin', role: 'admin' } } as Me
  const openAdmin = (list: InviteRequest[]) => {
    vi.spyOn(auth, 'invites').mockResolvedValue([])
    vi.spyOn(auth, 'users').mockResolvedValue([])
    vi.spyOn(auth, 'inviteRequests').mockResolvedValue(list)
    render(<AuthContext.Provider value={{ me } as AuthState}><Admin /></AuthContext.Provider>)
  }

  it('says when nobody is waiting', async () => {
    openAdmin([])
    expect(await screen.findByText('Nobody is waiting for an invite.')).toBeTruthy()
  })

  it('invites someone and shows the link, and removes them', async () => {
    openAdmin([{ id: 7, email: 'ada@example.com', createdAt: '2025-03-01T10:00:00Z', invitedAt: null }])
    vi.spyOn(auth, 'sendInvite').mockResolvedValue({ link: 'https://example.com/signup?invite=abc', emailed: false })
    const del = vi.spyOn(auth, 'deleteInviteRequest').mockResolvedValue(null)
    vi.stubGlobal('confirm', () => true)
    fireEvent.click(await screen.findByRole('button', { name: 'Invite' }))
    expect(await screen.findByText('https://example.com/signup?invite=abc')).toBeTruthy()
    expect(screen.getByText(/was not emailed/)).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }))
    expect(del).toHaveBeenCalledWith(7)
    await screen.findByRole('button', { name: 'Remove' })
  })
})
