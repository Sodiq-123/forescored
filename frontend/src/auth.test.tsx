import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError, auth, type Me } from './api'
import { AuthProvider } from './auth'
import { useAuth, useIsAdmin } from './session'

const person = (role: 'admin' | 'member') => ({ user: { id: 1, email: 'me@example.com', name: 'Ada', role } }) as Me

function Role() {
  return <p>{useIsAdmin() ? 'admin' : 'member'}</p>
}

function Page() {
  const { me, loadError, retry, signOut } = useAuth()
  if (loadError) return <button onClick={retry}>failed: {loadError}</button>
  if (me === undefined) return <p>loading</p>
  if (me === null) return <p>signed out</p>
  return <><p>hello {me.user.name}</p><Role /><button onClick={signOut}>Sign out</button></>
}

const open = () => render(<AuthProvider><Page /></AuthProvider>)
const alertMock = vi.fn()

beforeEach(() => { vi.stubGlobal('alert', alertMock) })
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  alertMock.mockReset()
})

it('shows who is signed in, and their role', async () => {
  vi.spyOn(auth, 'me').mockResolvedValue(person('admin'))
  open()
  expect(screen.getByText('loading')).toBeTruthy()
  expect(await screen.findByText('hello Ada')).toBeTruthy()
  expect(screen.getByText('admin')).toBeTruthy()
})

it('treats 401 as signed out', async () => {
  vi.spyOn(auth, 'me').mockRejectedValue(new ApiError(401, 'sign in first'))
  open()
  expect(await screen.findByText('signed out')).toBeTruthy()
})

it('does not take an unreachable server for signed out, and can retry', async () => {
  vi.spyOn(auth, 'me').mockRejectedValueOnce(new Error('no connection')).mockResolvedValueOnce(person('member'))
  open()
  fireEvent.click(await screen.findByText('failed: no connection'))
  expect(await screen.findByText('hello Ada')).toBeTruthy()
  expect(screen.getByText('member')).toBeTruthy()
})

it('signs out when any request finds the session has ended', async () => {
  vi.spyOn(auth, 'me').mockResolvedValue(person('member'))
  open()
  await screen.findByText('hello Ada')
  act(() => { window.dispatchEvent(new Event('auth:signed-out')) })
  expect(screen.getByText('signed out')).toBeTruthy()
})

it('stays signed in when signing out fails', async () => {
  vi.spyOn(auth, 'me').mockResolvedValue(person('member'))
  const logout = vi.spyOn(auth, 'logout').mockRejectedValueOnce(new Error('no connection')).mockResolvedValueOnce(null)
  open()
  const button = await screen.findByText('Sign out')
  await act(async () => { fireEvent.click(button) })
  expect(alertMock).toHaveBeenCalledWith(expect.stringContaining('no connection'))
  expect(screen.getByText('hello Ada')).toBeTruthy()
  await act(async () => { fireEvent.click(button) })
  expect(logout).toHaveBeenCalledTimes(2)
  expect(screen.getByText('signed out')).toBeTruthy()
})
