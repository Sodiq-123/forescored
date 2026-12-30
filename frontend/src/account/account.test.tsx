import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, auth, type AuthConfig, type Me } from '../api'
import { Forgot, Login, Reset, Signup } from '../pages/Auth'
import { AuthContext, type AuthState } from '../session'
import { testLetters, useTestLetters } from '../stage/testMeter'
import { crossedBy, crosses, upTo, wallLayout } from './wallLayout'

const config: AuthConfig = { signup: 'invite', email: true, needsSetup: false }
const me = { user: { id: 1, email: 'alex@example.com', name: 'Alex', role: 'member' } } as Me
const setMe = vi.fn()
const Where = () => { const l = useLocation(); return <output data-testid="where">{l.pathname}</output> }

/** Opens a page and lets what it asks for on arrival come back. */
async function open(page: 'login' | 'signup' | 'forgot' | 'reset', query = '') {
  const Page = { login: Login, signup: Signup, forgot: Forgot, reset: Reset }[page]
  await act(async () => {
    render(<AuthContext.Provider value={{ me: null, setMe } as unknown as AuthState}><MemoryRouter initialEntries={[`/${page}${query}`]}><Page /><Where /></MemoryRouter></AuthContext.Provider>)
  })
}
const box = (label: string) => screen.getByLabelText(label, { exact: false, selector: 'input' }) as HTMLInputElement
const type = (label: string, value: string) => fireEvent.change(box(label), { target: { value } })
const send = (button: string) => act(async () => { fireEvent.click(screen.getByRole('button', { name: button })) })
const note = (label: string) => document.getElementById(box(label).getAttribute('aria-describedby')!)!.textContent

beforeAll(useTestLetters)
beforeEach(() => {
  vi.spyOn(auth, 'config').mockResolvedValue(config)
  vi.spyOn(auth, 'inviteValid').mockImplementation(async (code) => ({ valid: code === 'GOOD' }))
  setMe.mockReset()
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.restoreAllMocks()
})

describe('signing in', () => {
  it('judges nothing until it is sent, then goes to the first problem', async () => {
    const login = vi.spyOn(auth, 'login')
    await open('login')
    type('Email', 'alex')
    fireEvent.blur(box('Email'))
    expect(box('Email').getAttribute('aria-invalid')).toBe('false')
    await send('Sign in')
    expect(note('Email')).toContain('doesn’t look like an email address')
    expect(note('Password')).toBe('Add your password.')
    expect(document.activeElement).toBe(box('Email'))
    expect(login).not.toHaveBeenCalled()
  })

  it('puts a refused password beside the password', async () => {
    vi.spyOn(auth, 'login').mockRejectedValue(new ApiError(401, 'that email and password don’t match an account'))
    await open('login')
    type('Email', 'alex@example.com')
    type('Password', 'wrong')
    await send('Sign in')
    expect(note('Password')).toBe('That email and password don’t match an account.')
    expect(setMe).not.toHaveBeenCalled()
    type('Password', 'other')
    expect(note('Password')).toBe('')
  })

  it.each([['too many tries', new ApiError(429, 'too many tries')], ['no connection', new Error('no connection')]])('doesn’t blame the password for %s', async (_, error) => {
    vi.spyOn(auth, 'login').mockRejectedValue(error)
    await open('login')
    type('Email', 'alex@example.com')
    type('Password', 'right')
    await send('Sign in')
    expect(screen.getByRole('alert').textContent).toMatch(/Too many tries|No connection/)
    expect(box('Password').getAttribute('aria-invalid')).toBe('false')
    expect(box('Password').value).toBe('right')
  })

  it('never waits long for the drawing', async () => {
    vi.useFakeTimers()
    vi.spyOn(auth, 'login').mockResolvedValue(me)
    vi.stubGlobal('requestAnimationFrame', () => 0) // a tab nobody is looking at
    await open('login')
    type('Email', 'alex@example.com')
    type('Password', 'right')
    await send('Sign in')
    await act(() => vi.advanceTimersByTimeAsync(600))
    expect(setMe).toHaveBeenCalledExactlyOnceWith(me)
    vi.unstubAllGlobals()
  })

  it('shows and hides the password by name', async () => {
    await open('login')
    fireEvent.click(screen.getByRole('button', { name: 'Show password' }))
    expect(box('Password').type).toBe('text')
    fireEvent.click(screen.getByRole('button', { name: 'Hide password' }))
    expect(box('Password').type).toBe('password')
  })
})

describe('signing up', () => {
  it('accepts a code only when the server does', async () => {
    let answer: (r: { valid: boolean }) => void = () => {}
    vi.mocked(auth.inviteValid).mockReturnValueOnce(new Promise((done) => { answer = done }))
    await open('signup', '?invite=GOOD')
    expect(box('Invite code').value).toBe('GOOD')
    expect(note('Invite code')).not.toContain('accepted')
    await act(async () => answer({ valid: true }))
    expect(note('Invite code')).toBe('Code accepted.')
    type('Invite code', 'GOOD2')
    expect(note('Invite code')).not.toContain('accepted')
  })

  it('says at once that the code in a link is no good', async () => {
    await open('signup', '?invite=OLD')
    expect(note('Invite code')).toContain('isn’t valid')
  })

  it('sends everything, then opens the welcome page', async () => {
    const signup = vi.spyOn(auth, 'signup').mockResolvedValue(me)
    await open('signup', '?invite=GOOD')
    type('Email', ' alex@example.com ')
    type('Password', 'short')
    await send('Create account')
    expect(note('Password')).toBe('Use at least 10 characters. This has 5.')
    type('Password', 'three plain words')
    await send('Create account')
    await vi.waitFor(() => expect(screen.getByTestId('where').textContent).toBe('/welcome'))
    expect(signup).toHaveBeenCalledExactlyOnceWith({ email: 'alex@example.com', name: '', password: 'three plain words', invite: 'GOOD' })
    expect(setMe).toHaveBeenCalledWith(me)
  })

  it('puts the server’s own problems beside their boxes', async () => {
    vi.spyOn(auth, 'signup').mockRejectedValue(new ApiError(400, 'check the form', { password: 'that password is too common' }))
    await open('signup', '?invite=GOOD')
    type('Email', 'alex@example.com')
    type('Password', 'password1234')
    await send('Create account')
    expect(note('Password')).toBe('That password is too common.')
  })

  it('needs no code when anyone may join, and asks for the setup code first time', async () => {
    vi.mocked(auth.config).mockResolvedValue({ ...config, signup: 'open' })
    await open('signup')
    expect(screen.queryByLabelText('Invite code')).toBeNull()
    cleanup()
    vi.mocked(auth.config).mockResolvedValue({ ...config, needsSetup: true })
    await open('signup')
    expect(screen.getByLabelText('Setup code')).toBeTruthy()
  })
})

describe('a forgotten password', () => {
  it('doesn’t say whether the account exists', async () => {
    vi.spyOn(auth, 'forgot').mockResolvedValue({ ok: true, email: true })
    await open('forgot')
    type('Email', 'alex@example.com')
    await send('Send the link')
    expect(screen.getByText(/^If/).textContent).toContain('If alex@example.com has an account')
  })
  it('points to an admin when the server can’t send emails', async () => {
    vi.mocked(auth.config).mockResolvedValue({ ...config, email: false })
    await open('forgot')
    expect(screen.getByText(/Ask an admin/)).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Send the link' })).toBeNull()
  })
})

describe('choosing a new password', () => {
  const change = async () => {
    type('New password', 'three plain words')
    type('Type it again', 'three plain words')
    await send('Save the new password')
  }
  it('takes the token out of the address bar', async () => {
    const replace = vi.spyOn(window.history, 'replaceState')
    await open('reset', '?token=abc')
    expect(replace).toHaveBeenCalledWith(null, '', '/reset')
  })
  it('changes it once both match', async () => {
    const reset = vi.spyOn(auth, 'reset').mockResolvedValue(null)
    await open('reset', '?token=abc')
    type('New password', 'three plain words')
    type('Type it again', 'three plain word')
    await send('Save the new password')
    expect(note('Type it again')).toBe('The two passwords don’t match.')
    expect(reset).not.toHaveBeenCalled()
    await change()
    expect(await screen.findByRole('heading', { name: 'Password changed.' })).toBeTruthy()
    expect(reset).toHaveBeenCalledExactlyOnceWith('abc', 'three plain words')
  })
  it('offers a new link when this one is used up, and when there is none', async () => {
    vi.spyOn(auth, 'reset').mockRejectedValue(new ApiError(400, 'this link has expired'))
    await open('reset', '?token=old')
    await change()
    expect(screen.getByRole('link', { name: 'Send a new link' })).toBeTruthy()
    cleanup()
    await open('reset')
    expect(screen.getByRole('link', { name: 'Send a new link' })).toBeTruthy()
  })
  it('keeps the form when the server is only busy', async () => {
    vi.spyOn(auth, 'reset').mockRejectedValue(new ApiError(429, 'too many tries'))
    await open('reset', '?token=abc')
    await change()
    expect(screen.getByRole('alert').textContent).toBe('Too many tries.')
  })
})

// The rule: words are crossed out if and only if the line touches the letters, and nothing typed in takes it through the statement.
describe('the wall beside the form', () => {
  const walls: [statement: string, width: number, height: number, narrow: boolean][] =
    ['Not signed in.', 'Not a member.', 'Locked out.', 'Not set up.'].flatMap((t) => [[t, 802, 860, false], [t, 604, 650, false], [t, 1133, 1080, false], [t, 768, 430, true], [t, 390, 312, true], [t, 320, 210, true]] as [string, number, number, boolean][])
  it.each(walls)('“%s” on a wall of %i × %i', (statement, width, height, narrow) => {
    const top = narrow ? 60 : 80
    const { rows, stroke, dot } = wallLayout(statement, width, height, top, narrow)
    expect(rows[rows.length - 1].text).toBe(statement)
    rows.forEach((r, i) => {
      const letters = testLetters(r.text, r.left, r.baseline, r.size, -0.045)
      expect(crosses(upTo(r.line, r.wait), stroke, letters)).toBe(false)
      for (const l of letters.filter((l) => l.left > 0 && l.right < width)) expect(crosses(upTo(r.line, width + 40), stroke, [l])).toBe(true)
      expect(Math.min(...letters.map((l) => l.top))).toBeGreaterThanOrEqual(top - 8)
      if (i < rows.length - 1) return
      expect(Math.max(...letters.map((l) => l.right))).toBeLessThanOrEqual(width)
      expect(Math.min(...letters.map((l) => l.left))).toBeGreaterThan(r.wait + dot)
      expect(Math.max(...letters.map((l) => l.bottom))).toBeLessThanOrEqual(height)
    })
  })
  it('crosses out one forecast on arrival, more with each answer, and the last only with the last answer', () => {
    expect([0, 0.5, 1].map((share) => crossedBy(share, 4))).toEqual([1, 2, 4])
    expect([0, 1 / 3, 2 / 3, 1].map((share) => crossedBy(share, 4))).toEqual([1, 2, 3, 4])
    expect([0, 0.5, 1].map((share) => crossedBy(share, 2))).toEqual([1, 1, 2])
    expect([0, 1].map((share) => crossedBy(share, 1))).toEqual([0, 1])
  })
})
