import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { auth, type ProfileView } from '../api'
import { Loading } from '../components'
import { ago } from '../format'
import { useMe } from '../session'
import { Account } from '../you/Account'
import { Answers } from '../you/Answers'
import { Data } from '../you/Data'
import { Devices } from '../you/Devices'
import { Learned } from '../you/Learned'
import { Look } from '../you/Look'
import { Privacy } from '../you/Privacy'
import { opening } from '../you/statements'
import '../kit/kit.css'
import '../you/you.css'

const SECTIONS: [string, string][] = [['answers', 'Your answers'], ['look', 'Your look'], ['learned', 'What it’s learned'], ['privacy', 'What’s recorded'], ['account', 'Account'], ['devices', 'Signed-in devices'], ['data', 'Your data']]
const jump = () => { if (window.location.hash.length > 1) document.getElementById(window.location.hash.slice(1))?.scrollIntoView() }

/** Everything the app keeps about the person, said to them, and changed where it is said. */
export default function AboutYou() {
  const me = useMe()
  const [view, setView] = useState<ProfileView | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    auth.profile().then(setView).catch((e) => setErr((e as Error).message))
  }, [])
  // Links like /about-you#learned jump there once what is above them has loaded.
  const loaded = !!view
  useEffect(() => { if (loaded) jump() }, [loaded])
  const learnedReady = useCallback(() => { if (window.location.hash !== '#learned') jump() }, [])

  const p = view?.profile
  return (
    <div className="you">
      <div className="sky">
        <div className="wrap opening">
          <h1><span className="vh">About you: </span>{view ? opening(view).map((s) => <span key={s}>{s} </span>) : 'About you.'}</h1>
          <p className="lead">Everything the app stores about you, what it does with it, and how to change or delete it.</p>
          {p?.status === 'skipped' && <p className="lead"><b>You skipped the setup,</b> so the app is using its defaults for you. Two minutes of questions make Today and your watchlist yours.</p>}
          {p && <p className="you-setup"><Link to="/welcome">{p.quiz ? 'Retake the setup' : 'Take the setup'}</Link><span className="soft">{p.updatedAt && !p.updatedAt.startsWith('0001') ? `Last changed ${ago(p.updatedAt)}` : 'Not set up yet'}</span></p>}
          <nav aria-label="On this page">{SECTIONS.map(([id, label]) => <a key={id} href={`#${id}`}>{label}</a>)}</nav>
        </div>
      </div>
      <Section id="answers" title="What you told us, and what it changes">
        {err ? <p role="alert"><b>We couldn’t load your answers.</b> {err}</p> : view ? <Answers view={view} onSaved={setView} /> : <Loading label="Loading…" />}
      </Section>
      <Section id="look" title="Your look" sub="Saved to your account, so your phone and computer match. Auto follows your device’s light or dark setting."><Look /></Section>
      <Section id="learned" title="It asks before it changes anything, and you can make it forget." sub="It learns only from what you do here. It never changes a forecast, a test result or a warning. The only thing pooled with other people is how often each kind of suggestion gets a yes, as everyone’s starting point.">
        <Learned onReady={learnedReady} />
      </Section>
      <Privacy />
      <Section id="account" title="Account" sub={`${me.user.role === 'admin' ? 'Admin' : 'Member'} since ${new Date(me.user.createdAt).toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric' })}.`}><Account /></Section>
      <Section id="devices" title="Signed-in devices" sub="Sign out anything you don’t recognise, then change your password."><Devices /></Section>
      <Section id="data" title="Your data"><Data /></Section>
    </div>
  )
}

function Section({ id, title, sub, children }: { id: string; title: string; sub?: string; children: ReactNode }) {
  return (
    <section id={id} className="wrap you-section" aria-labelledby={`${id}-title`}>
      <header><h2 id={`${id}-title`} className="section-title">{title}</h2>{sub && <p className="soft">{sub}</p>}</header>
      {children}
    </section>
  )
}
