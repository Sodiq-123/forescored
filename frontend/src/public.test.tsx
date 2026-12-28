import { cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import App from './App'
import { ApiError, auth, publicApi, type AuthConfig, type InviteRequest, type Me, type PublicTrackRecord, type TrackStats } from './api'
import { AuthProvider } from './auth'
import Admin from './pages/Admin'
import { summarise } from './public/recordSummary'
import { AuthContext, type AuthState } from './session'

const config: AuthConfig = { signup: 'invite', email: true, needsSetup: false }
const stats = (s: Partial<TrackStats> = {}): TrackStats => ({ n: 400, hitRate: 0.5, brier: 0.256, avgReturn: 0, baseRate: 0.4, ...s })
const record = (r: Partial<PublicTrackRecord> = {}): PublicTrackRecord => ({
  counted: 'Each asset counts once a day.', total: 400, open: 25, since: '2025-01-02', lastScored: '2025-03-04',
  overall: stats(), byHorizon: { '1d': stats({ n: 300 }), '1m': stats({ n: 100 }) }, noEdge: 300,
  recent: [
    { symbol: 'AAA', horizon: '1d', madeOn: '2025-03-03', scoredOn: '2025-03-04', signal: 'BUY', status: 'validated', pUp: 0.61, return: 0.012, right: true },
    { symbol: 'BBB', horizon: '1m', madeOn: '2025-02-03', scoredOn: '2025-03-04', signal: 'STRONG SELL', status: 'weak', pUp: 0.41, return: 0.02, right: false },
  ],
  ...r,
})

const Where = () => { const l = useLocation(); return <output data-testid="where">{l.pathname}|{(l.state as { from?: Location } | null)?.from?.pathname ?? ''}</output> }
const where = () => screen.getByTestId('where').textContent
const open = (path: string) => render(<MemoryRouter initialEntries={[path]}><AuthProvider><App /></AuthProvider><Where /></MemoryRouter>)

beforeEach(() => {
  vi.spyOn(auth, 'me').mockRejectedValue(new ApiError(401, 'sign in first'))
  vi.spyOn(auth, 'config').mockResolvedValue(config)
  vi.spyOn(publicApi, 'trackRecord').mockResolvedValue(record())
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
    expect(await screen.findByRole('heading', { level: 1, name: /show their working/ })).toBeTruthy()
    expect(document.title).toContain('Forescored:')
    expect(where()).toBe('/|')
  })

  it('keeps figures, dates, price and source code off the landing page', async () => {
    open('/')
    const text = (await screen.findByRole('main')).textContent!.replace(/0[123](?=Tested|A forecast|Scored)/g, '') // the step numbers
    expect(text).not.toMatch(/\d|%|\bfree\b|\bbeta\b|open.source|github|source code|—/i)
  })

  it('opens the public record at /track-record', async () => {
    open('/track-record')
    expect(await screen.findByRole('heading', { level: 1, name: 'Track record' })).toBeTruthy()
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
    expect(await screen.findByText('Create the admin account')).toBeTruthy()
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
    const box = await screen.findByLabelText('Email')
    fireEvent.change(box, { target: { value: email } })
    fireEvent.submit(box.closest('form')!)
  }

  it('asks for an invite and says so', async () => {
    const ask = vi.spyOn(publicApi, 'requestInvite').mockResolvedValue({ ok: true })
    await send('ada@example.com')
    const message = await screen.findByText(/on the list/)
    expect(ask).toHaveBeenCalledExactlyOnceWith('ada@example.com')
    expect(message.closest('[role="status"]')).toBeTruthy()
    expect(screen.queryByLabelText('Email')).toBeNull()
  })

  it('shows what went wrong and keeps the email', async () => {
    vi.spyOn(publicApi, 'requestInvite').mockRejectedValue(new ApiError(429, 'Too many tries. Wait a bit.'))
    await send('ada@example.com')
    expect((await screen.findByRole('alert')).textContent).toContain('Too many tries')
    expect((screen.getByLabelText('Email') as HTMLInputElement).value).toBe('ada@example.com')
  })
})

describe('public track record', () => {
  it('shows the figures and never says buy or sell', async () => {
    open('/track-record')
    const latest = await screen.findByRole('table', { name: 'Latest scored' })
    expect(within(latest).getAllByRole('row')).toHaveLength(3)
    expect(within(latest).getByText('Right')).toBeTruthy()
    expect(within(latest).getByText('Wrong')).toBeTruthy()
    const text = screen.getByRole('main').textContent!
    expect(text).toContain('Showing 2 of 400')
    expect(text).toContain('Each asset counts once a day.')
    expect(text).toContain("doesn't beat guessing")
    expect(text).not.toMatch(/\bbuy\b|\bsell\b|NaN|undefined|—/i)
    expect(within(screen.getByRole('table', { name: 'By how far ahead' })).queryByText('A year')).toBeNull()
    expect(screen.getByRole('link', { name: /CSV/ }).getAttribute('href')).toBe('/api/public/track-record.csv')
  })

  it('says when nothing is scored yet', async () => {
    const zero = stats({ n: 0, hitRate: 0, brier: 0, baseRate: 0 })
    vi.spyOn(publicApi, 'trackRecord').mockResolvedValue(record({ total: 0, since: '', lastScored: '', overall: zero, byHorizon: {}, noEdge: 0, recent: null }))
    open('/track-record')
    expect(await screen.findByText('Nothing scored yet')).toBeTruthy()
    expect(screen.getByText(/25 forecasts are waiting/)).toBeTruthy()
    expect(screen.queryByRole('table')).toBeNull()
  })

  it('shows an error and can try again', async () => {
    vi.spyOn(publicApi, 'trackRecord').mockRejectedValueOnce(new Error('no connection')).mockResolvedValueOnce(record())
    open('/track-record')
    expect((await screen.findByRole('alert')).textContent).toContain('no connection')
    fireEvent.click(screen.getByText('Try again'))
    expect(await screen.findByRole('table', { name: 'Latest scored' })).toBeTruthy()
  })
})

describe('what the record says so far', () => {
  const lead = (s: Partial<TrackStats>, r: Partial<PublicTrackRecord> = {}) => summarise(record({ overall: stats(s), total: s.n ?? 400, ...r })).lead

  it('compares with the better of always up and always down', () => {
    expect(lead({ hitRate: 0.58, baseRate: 0.4, brier: 0.24 })).toContain("doesn't beat") // over half right, but always "down" gets 60%
    expect(lead({ hitRate: 0.58, baseRate: 0.6, brier: 0.24 })).toContain("doesn't beat")
  })
  it('does not call a small lead a win', () => {
    expect(lead({ hitRate: 0.53, baseRate: 0.5, brier: 0.24 })).toContain('level with')
    expect(lead({ n: 100_000, hitRate: 0.515, baseRate: 0.5, brier: 0.24 })).toContain('level with')
  })
  it('calls a clear lead a lead, if the chances were good too', () => {
    expect(lead({ hitRate: 0.6, baseRate: 0.5, brier: 0.24 })).toContain('ahead of guessing')
    expect(lead({ hitRate: 0.6, baseRate: 0.5, brier: 0.26 })).toContain('mixed')
  })
  it('says when there are too few', () => {
    expect(lead({ n: 12, hitRate: 0.9, baseRate: 0.5, brier: 0.1 })).toContain('too few')
  })
  it('mentions labels and length only when they apply', () => {
    expect(summarise(record()).rest).toMatch(/no proven edge.*about 2 months/)
    expect(summarise(record({ noEdge: 10, since: '2023-01-01' })).rest).not.toMatch(/no proven edge|which is short/)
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
