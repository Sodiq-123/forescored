import { useEffect, useState } from 'react'
import { Link, Navigate } from 'react-router-dom'
import { auth } from '../api'
import { examples } from '../forecasts/examples'
import { ForecastList } from '../forecasts/ForecastList'
import { names } from '../forecasts/headline'
import { Logo } from '../Logo'
import { usePageTitle } from '../pageTitle'
import type { HorizonKey } from '../stage/forecast'
import { Hero } from './Hero'
import { InviteForm } from './InviteForm'
import { PublicLayout } from './PublicLayout'
import { Trip } from './Trip'

export default function Landing() {
  usePageTitle('Forescored: forecasts the price can cross out')
  // A new install has no accounts: whoever opens it is there to set it up.
  const [needsSetup, setNeedsSetup] = useState(false)
  useEffect(() => {
    auth.config().then((c) => setNeedsSetup(c.needsSetup)).catch(() => {})
  }, [])
  if (needsSetup) return <Navigate to="/signup" replace />

  return (
    <PublicLayout light closing={<Invite />} footer={<div><Link to="/track-record">Track record</Link><Link to="/login">Sign in</Link></div>}>
      <section className="sky hero">
        <div className="wrap">
          <div className="hero-inner">
            <div className="hero-text">
              <h1>Forecasts the price can cross out.</h1>
              <p>Forescored forecasts stocks, funds and crypto. It writes each forecast where the price would have to go to prove it wrong. If the price goes there, it runs straight through the words.</p>
              <Link className="btn primary lg" to="/#invite">Ask for an invite</Link>
            </div>
            <Hero />
          </div>
        </div>
      </section>

      <section className="wrap landing-section">
        <div className="landing-intro">
          <h2>One page a day.</h2>
          <p>What moved, what to expect, and where each forecast would be wrong. When we can’t tell which way a price will go, we say so. That’s most days.</p>
        </div>
        <ExampleDay />
        <p className="soft sm caption">Example. Made-up assets and prices. Point at a row, or tap it, to try a price.</p>
      </section>

      <section className="wrap landing-section">
        <div className="landing-intro">
          <h2>Crossed out stays up.</h2>
          <p>When a forecast is wrong, we don’t tidy it away. The words stay where the price went through them, and running it again can’t replace them.</p>
        </div>
      </section>
      <Trip />
      <p className="wrap soft sm caption">Example. One made-up price that proves us wrong three times.</p>
    </PublicLayout>
  )
}

const WHEN: Record<HorizonKey, string> = { '1d': 'Tomorrow', '1w': 'Over the next week', '1m': 'Over the next month', '1y': '' }

/** The Today page as a member sees it, with made-up assets. */
function ExampleDay() {
  const [horizon, setHorizon] = useState<HorizonKey>('1d')
  const bigger = examples.filter((s) => s.outlooks[horizon]?.bigger).map((s) => s.name.replace(/^An? /, 'the '))
  return (
    <div className="example-app" data-theme="dark">
      <div className="sky">
        <div className="example-bar" aria-hidden="true"><span className="brand"><Logo />Forescored</span><b>Today</b><span>Watchlist</span><span>Opportunities</span><span>Research</span></div>
        <h3>
          The chip maker fell hard. Nothing else moved much.{' '}
          <span className="soft">We can’t say which way next{horizon === '1y' && ', or how big a year’s move will be'}.</span>
          {bigger.length > 0 && ` ${WHEN[horizon]}, expect a bigger move than usual from ${names(bigger)}.`}
        </h3>
      </div>
      <ForecastList label="Example list" rows={examples.map((subject) => ({ subject }))} horizon={horizon} onHorizon={setHorizon} day="Tomorrow" />
    </div>
  )
}

function Invite() {
  return (
    <section id="invite" tabIndex={-1} className="wrap landing-invite" aria-labelledby="invite-title">
      <h2 id="invite-title">Forescored is by invitation.</h2>
      <InviteForm />
    </section>
  )
}
