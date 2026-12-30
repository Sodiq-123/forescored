import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError, auth, track } from './api'

const fetchMock = vi.fn<typeof fetch>()
const signedOut = vi.fn()

beforeEach(() => {
  vi.stubGlobal('fetch', fetchMock)
  window.addEventListener('auth:signed-out', signedOut)
})
afterEach(() => {
  window.removeEventListener('auth:signed-out', signedOut)
  vi.unstubAllGlobals()
  fetchMock.mockReset()
  signedOut.mockReset()
})

const reply = (status: number, body: string, statusText = '') => fetchMock.mockResolvedValueOnce(new Response(body, { status, statusText }))
const failure = (p: Promise<unknown>) => p.then(() => { throw new Error('it should have failed') }, (e: Error) => e)

describe('requests', () => {
  it('send the anti-forgery header, and a body only when there is one', async () => {
    reply(200, '[]')
    await api.watchlist()
    expect(fetchMock).toHaveBeenLastCalledWith('/api/watchlist', { method: 'GET', headers: { 'X-Requested-With': 'market-oracle' }, body: undefined })
    reply(200, '{}')
    await api.addWatch('AAPL')
    expect(fetchMock).toHaveBeenLastCalledWith('/api/watchlist', {
      method: 'POST',
      headers: { 'X-Requested-With': 'market-oracle', 'Content-Type': 'application/json' },
      body: '{"symbol":"AAPL"}',
    })
  })

  it('escape what goes into the address', async () => {
    reply(200, '{}')
    await api.latestReport('A/B?c')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/report/A%2FB%3Fc')
  })

  it('accept an empty reply', async () => {
    reply(200, '')
    expect(await api.removeWatch('AAPL')).toBeNull()
  })
})

describe('failures', () => {
  it('carry the server’s own message and status', async () => {
    reply(409, '{"error":"a scan is already running"}')
    const e = await failure(api.latestScan())
    expect(e).toBeInstanceOf(ApiError)
    expect(e).toMatchObject({ status: 409, message: 'a scan is already running' })
  })

  it('say something plain when the server gives no reason', async () => {
    reply(500, '', 'Internal Server Error')
    expect(await failure(api.status())).toMatchObject({ status: 500, message: 'The server isn’t answering. Try again in a minute.' })
  })

  it('explain an unreachable server', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    const e = await failure(api.status())
    expect(e).not.toBeInstanceOf(ApiError)
    expect(e.message).toMatch(/Can’t reach the server/)
  })

  it('never show a proxy’s own page', async () => {
    reply(502, '<html>' + 'x'.repeat(1000))
    expect(await failure(api.status())).toMatchObject({ status: 502, message: 'The server isn’t answering. Try again in a minute.' })
  })

  it('carry what is wrong with each field', async () => {
    reply(400, '{"error":"check the form","problems":{"email":"that address looks wrong"}}')
    expect(await failure(auth.login('x', 'y'))).toMatchObject({ problems: { email: 'that address looks wrong' } })
  })

  it('announce an ended session, but not a wrong password', async () => {
    reply(401, '{"error":"wrong email or password"}')
    await failure(auth.login('me@example.com', 'x'))
    expect(signedOut).not.toHaveBeenCalled()
    reply(401, '{"error":"sign in first"}')
    await failure(api.watchlist())
    expect(signedOut).toHaveBeenCalledOnce()
  })

  it('are ignored when only recording a visit', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'))
    track('visit', 'AAPL')
    await new Promise((done) => setTimeout(done, 10))
    expect(fetchMock).toHaveBeenCalledOnce() // Vitest itself fails the run on an error nobody handles
  })
})
