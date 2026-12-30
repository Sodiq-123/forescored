import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { AccountForm, type Field, type Refusal, type Values } from '../account/AccountForm'
import { AccountPage } from '../account/AccountPage'
import type { WallHandle } from '../account/Wall'
import { ApiError, auth, type AuthConfig, type Me } from '../api'
import { looksLikeEmail, sentence } from '../format'
import { useAuth } from '../session'

const MIN_PASSWORD = 10 // as in backend/internal/auth/password.go

function useConfig() {
  const [cfg, setCfg] = useState<AuthConfig | null>(null)
  useEffect(() => {
    auth.config().then(setCfg).catch(() => {}) // the forms work without it
  }, [])
  return cfg
}

const emailField = (autoComplete: 'username' | 'email'): Field => ({
  id: 'email', label: 'Email', type: 'email', autoComplete, maxLength: 254,
  check: (v) => (!v.trim() ? 'Add your email address.' : looksLikeEmail(v) ? '' : 'That doesn’t look like an email address. Check it and try again.'),
})
const newPassword = (label: string, hint: string): Field => ({
  id: 'new-password', label, type: 'password', autoComplete: 'new-password', hint,
  check: (v) => (!v ? 'Choose a password.' : v.length < MIN_PASSWORD ? `Use at least ${MIN_PASSWORD} characters. This has ${v.length}.` : ''),
})

/** The server names its fields; ours are named for password managers. */
const OURS: Record<string, string> = { email: 'email', name: 'name', password: 'new-password' }
function refusal(e: Error): Refusal {
  const [problem] = Object.entries((e instanceof ApiError && e.problems) || {})
  return problem ? { field: OURS[problem[0]], say: sentence(problem[1]) } : { say: sentence(e.message) }
}
const refusedWith = (e: Error, status: number) => e instanceof ApiError && e.status === status && !e.problems

const ToSignIn = ({ children = 'Sign in' }: { children?: ReactNode }) => <Link className="txt" to="/login">{children}</Link>

export function Login() {
  const { setMe } = useAuth()
  const cfg = useConfig()
  const wall = useRef<WallHandle>(null)
  const [progress, setProgress] = useState(0)

  if (cfg?.needsSetup) {
    return (
      <AccountPage title="Set up Forescored." lead="No account exists yet." statement="Not set up." corner={null}>
        <div className="account-done">
          <p>The first account becomes the admin and takes over the existing watchlist and journal. To make it, open the sign-up link printed in the server’s log. It has a one-time setup code.</p>
          <Link className="account-link" to="/signup">Enter the setup code</Link>
        </div>
      </AccountPage>
    )
  }
  return (
    <AccountPage title="Good to see you." tab="Sign in" statement="Not signed in." progress={progress} wall={wall} corner={<Link className="txt" to="/signup">{cfg?.signup === 'open' ? 'Create an account' : 'Have an invite?'}</Link>}>
      <AccountForm<Me>
        fields={[emailField('username'), { id: 'password', label: 'Password', type: 'password', autoComplete: 'current-password', check: (v) => (v ? '' : 'Add your password.') }]}
        go="Sign in" busy="Signing in…" aside={<Link className="txt" to="/forgot">Forgot your password?</Link>}
        send={(v) => auth.login(v.email.trim(), v.password)}
        refuse={(e) => (refusedWith(e, 401) ? { field: 'password', say: sentence(e.message), wrongPassword: true } : refusal(e))}
        onProgress={setProgress}
        onDone={async (me) => {
          void import('./Today').catch(() => {}) // while the line crosses
          await wall.current?.cross()
          setMe(me) // the /login route then opens the page they came from
        }}
      />
    </AccountPage>
  )
}

export function Signup() {
  const { setMe } = useAuth()
  const cfg = useConfig()
  const nav = useNavigate()
  const [params] = useSearchParams()
  const wall = useRef<WallHandle>(null)
  const [progress, setProgress] = useState(0)
  const [invite] = useState(params.get('invite')?.trim() ?? '')

  const setup = !!cfg?.needsSetup
  const needsCode = setup || cfg?.signup !== 'open'
  const code: Field = {
    id: 'invite', label: setup ? 'Setup code' : 'Invite code', autoComplete: 'off', optional: !needsCode,
    hint: setup ? 'End of the link in the server’s log' : 'In your invite email',
    check: (v) => (v.trim() || !needsCode ? '' : `Add your ${setup ? 'setup' : 'invite'} code.`),
    confirm: { ask: (v) => auth.inviteValid(v).then((r) => r.valid), yes: 'Code accepted.', no: <>This code isn’t valid. It may have expired or been used up.{!setup && <> <AskAgain /></>}</> },
  }
  const fields: Field[] = [
    ...(needsCode || invite ? [code] : []),
    { id: 'name', label: 'Your name', autoComplete: 'name', optional: true, maxLength: 80 },
    emailField('email'),
    newPassword('Password', `At least ${MIN_PASSWORD} characters`),
  ]
  const refuse = (e: Error): Refusal => {
    if (refusedWith(e, 403)) return { field: 'invite', say: <>{sentence(e.message)}{!setup && <> <AskAgain /></>}</> }
    if (refusedWith(e, 409)) return { field: 'email', say: <>{sentence(e.message)} <Link to="/login">Sign in</Link> or <Link to="/forgot">reset the password</Link>.</> }
    return refusal(e)
  }
  return (
    <AccountPage
      title={setup ? 'Create the admin account.' : 'Create your account.'}
      lead={setup ? 'This first account takes over the existing watchlist and journal.' : needsCode ? <>Joining needs an invite. <Link to="/#invite">Ask for one</Link></> : undefined}
      statement={setup ? 'Not set up.' : 'Not a member.'} progress={progress} wall={wall} corner={<ToSignIn />}
    >
      <AccountForm<Me>
        fields={fields} initial={{ invite }} go="Create account" busy="Creating your account…"
        send={(v) => auth.signup({ email: v.email.trim(), name: v.name.trim(), password: v['new-password'], invite: (v.invite ?? '').trim() })}
        refuse={refuse} onProgress={setProgress}
        onDone={async (me) => {
          await wall.current?.cross()
          setMe(me)
          nav('/welcome', { replace: true })
        }}
      />
    </AccountPage>
  )
}

const AskAgain = () => <Link to="/#invite">Ask for a new one</Link>

export function Forgot() {
  const cfg = useConfig()
  const heading = useRef<HTMLHeadingElement>(null)
  const [progress, setProgress] = useState(0)
  const [sentTo, setSentTo] = useState('')
  const [noEmail, setNoEmail] = useState(false)
  useEffect(() => { if (sentTo) heading.current?.focus({ preventScroll: true }) }, [sentTo])

  if (noEmail || (cfg && !cfg.email)) {
    return (
      <AccountPage title="Forgot your password?" statement="Locked out." corner={<ToSignIn />}>
        <div className="account-done">
          <p>This server can’t send emails yet. Ask an admin for a reset link: they can make one for you on the Admin page.</p>
          <ToSignIn>Back to sign in</ToSignIn>
        </div>
      </AccountPage>
    )
  }
  if (sentTo) {
    // The statement stays: until the link is used, it's still true.
    return (
      <AccountPage title="Check your email." statement="Locked out." progress={progress} corner={<ToSignIn />} heading={heading}>
        <div className="account-done">
          <p>If <b>{sentTo}</b> has an account, a reset link is on its way. It works once, for one hour. Check your spam folder too.</p>
          <button className="txt" onClick={() => setSentTo('')}>Use a different email</button>
          <ToSignIn>Back to sign in</ToSignIn>
        </div>
      </AccountPage>
    )
  }
  return (
    <AccountPage title="Forgot your password?" lead="Enter your email and we’ll send a link to choose a new one." statement="Locked out." progress={progress} corner={<ToSignIn />}>
      <AccountForm
        fields={[emailField('username')]} go="Send the link" busy="Sending…" aside={<ToSignIn>Back to sign in</ToSignIn>}
        send={(v) => auth.forgot(v.email.trim())} refuse={refusal} onProgress={setProgress}
        onDone={(r, v) => (r.email === false ? setNoEmail(true) : setSentTo(v.email.trim()))}
      />
    </AccountPage>
  )
}

const REPEAT: Field = {
  id: 'again', label: 'Type it again', type: 'password', autoComplete: 'new-password',
  check: (v, all: Values) => (!v ? 'Type the new password again.' : v !== all['new-password'] ? 'The two passwords don’t match.' : ''),
}

export function Reset() {
  const { setMe } = useAuth()
  const [params] = useSearchParams()
  const heading = useRef<HTMLHeadingElement>(null)
  const wall = useRef<WallHandle>(null)
  const [token] = useState(params.get('token') ?? '')
  const [progress, setProgress] = useState(0)
  const [state, setState] = useState<'open' | 'done' | 'dead'>(token ? 'open' : 'dead')
  useEffect(() => { if (state !== 'open' && token) heading.current?.focus({ preventScroll: true }) }, [state, token])

  // Keep the one-time token out of the address bar and browser history.
  useEffect(() => {
    if (params.get('token')) window.history.replaceState(null, '', '/reset')
  }, [params])

  const page = {
    open: { title: 'Choose a new password.', lead: 'You’ll be signed out everywhere, then you can sign in with the new one.' },
    done: { title: 'Password changed.' },
    dead: token ? { title: 'This link has expired.' } : { title: 'This page needs a reset link.' },
  }[state]
  return (
    <AccountPage {...page} statement="Locked out." progress={state === 'dead' ? 0 : progress} wall={wall} corner={<ToSignIn />} heading={heading}>
      {state === 'open' && (
        <AccountForm
          fields={[newPassword('New password', `At least ${MIN_PASSWORD} characters`), REPEAT]} go="Save the new password" busy="Saving…"
          send={(v) => auth.reset(token, v['new-password'])}
          refuse={(e) => {
            if (!refusedWith(e, 400)) return refusal(e)
            setState('dead')
            return null
          }}
          onProgress={setProgress}
          onDone={async () => {
            await wall.current?.cross()
            setState('done')
          }}
        />
      )}
      {state === 'done' && (
        <div className="account-done">
          <p>You’ve been signed out everywhere. Sign in with the new one.</p>
          <Link to="/login" onClick={() => setMe(null)} className="account-link">Sign in</Link>
        </div>
      )}
      {state === 'dead' && (
        <div className="account-done">
          <p>{token ? 'Reset links work once, for one hour.' : 'Open the link in your reset email, or the one an admin gave you. They work once, for one hour.'}</p>
          <Link to="/forgot" className="account-link">Send a new link</Link>
        </div>
      )}
    </AccountPage>
  )
}
