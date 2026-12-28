import { useEffect, useState } from 'react'
import { Link, Navigate } from 'react-router-dom'
import { auth } from '../api'
import { usePageTitle } from '../pageTitle'
import { InviteForm } from './InviteForm'
import { PublicLayout } from './PublicLayout'

export default function Landing() {
  usePageTitle('Forescored: forecasts that show their working, and their misses')
  // A new install has no accounts: whoever opens it is there to set it up.
  const [needsSetup, setNeedsSetup] = useState(false)
  useEffect(() => {
    auth.config().then((c) => setNeedsSetup(c.needsSetup)).catch(() => {})
  }, [])
  if (needsSetup) return <Navigate to="/signup" replace />

  return (
    <PublicLayout>
      <section className="pub-wrap pub-hero">
        <div className="pub-hero-text">
          <p className="pub-eyebrow">Stocks · ETFs · Crypto</p>
          <h1>Forecasts that show their working, and their misses.</h1>
          <p className="pub-lead">Forescored looks at where a stock, fund or coin may be heading. Every model is tested on the past before you see it, every forecast says why, and every one is scored in public once the outcome is known.</p>
          <div className="pub-actions">
            <Link to="/#invite" className="btn primary pub-btn">Request an invite</Link>
            <Link to="/track-record" className="btn pub-btn">See the track record</Link>
          </div>
          <p className="pub-note">By invitation. Not financial advice.</p>
        </div>
        <figure className="pub-example">
          <div className="pub-card pub-example-card">
            <div className="pub-example-top">
              <div>
                <p className="pub-example-name">A stock you follow</p>
                <p className="pub-note">Looking a month ahead</p>
              </div>
              <span className="pub-pill">No edge</span>
            </div>
            <p className="pub-example-say">Leans up, slightly</p>
            <div className="pub-lean" aria-hidden="true"><i /><b /></div>
            <div className="pub-lean-ends" aria-hidden="true"><span>Likely lower</span><span>Even</span><span>Likely higher</span></div>
            <p className="pub-example-why"><strong>Why it says "no edge":</strong> on past prices, this model wasn't reliably better than guessing for this stock. Forescored shows you the lean, and tells you not to rely on it.</p>
            <p className="pub-example-foot">Scored once the month is up</p>
          </div>
          <figcaption>An example of how a forecast looks.</figcaption>
        </figure>
      </section>

      <section className="pub-band" aria-labelledby="score-title">
        <div className="pub-wrap">
          <div className="pub-band-text">
            <h2 id="score-title">We keep score, and you can see it.</h2>
            <p>A forecast you can't check isn't worth much. Ours are all on the record, the wrong ones included.</p>
            <Link to="/track-record">See the track record</Link>
          </div>
          <div className="pub-band-points">
            <div><h3>Nothing removed</h3><p>Misses stay on the page next to the hits.</p></div>
            <div><h3>No second tries</h3><p>The first forecast of the day is the one that counts.</p></div>
            <div><h3>Compared with guessing</h3><p>Being right only matters if it beats a coin flip.</p></div>
          </div>
        </div>
      </section>

      <section id="how" tabIndex={-1} className="pub-wrap pub-how" aria-labelledby="how-title">
        <h2 id="how-title">How it works</h2>
        <div className="pub-steps">
          <div className="pub-card">
            <p className="pub-step" aria-hidden="true">01</p>
            <h3>Tested on the past first</h3>
            <p>Each model is trained on old prices and checked on later ones it never saw. If it can't beat simply guessing, it's labelled "no edge", and stays that way until it can.</p>
          </div>
          <div className="pub-card">
            <p className="pub-step" aria-hidden="true">02</p>
            <h3>A forecast with its reasons</h3>
            <p>A chance of going up, how sure the model is, what the news is doing to it and what the business looks like underneath, in plain words or in full detail.</p>
          </div>
          <div className="pub-card">
            <p className="pub-step" aria-hidden="true">03</p>
            <h3>Scored in public</h3>
            <p>When a forecast's day comes, it's marked right or wrong against the real price. Right or wrong, it stays on the record.</p>
          </div>
        </div>
      </section>

      <div className="pub-wrap pub-who">
        <section className="pub-card tinted" aria-labelledby="new-title">
          <h2 id="new-title">New to this? It starts simple.</h2>
          <p>Everyone starts with plain words and the few numbers that matter. As you use it, Forescored notices what you open and offers more, and asks before it changes anything. Practice rounds on old charts let you try your own calls with nothing at stake.</p>
        </section>
        <section className="pub-card" aria-labelledby="expert-title">
          <h2 id="expert-title">Know your way around? Open it all.</h2>
          <p>Calibration charts, walk-forward results, volatility, earnings effects, SEC fundamentals, and a paper journal that counts the fees.</p>
        </section>
      </div>

      <section id="invite" tabIndex={-1} className="pub-wrap pub-invite" aria-labelledby="invite-title">
        <div className="pub-card">
          <div className="pub-invite-text">
            <h2 id="invite-title">Ask for an invite</h2>
            <p>Forescored is open by invitation. Leave your email and we'll write when there's a place for you.</p>
          </div>
          <InviteForm />
        </div>
      </section>
    </PublicLayout>
  )
}
