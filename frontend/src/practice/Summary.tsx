import { Link } from 'react-router-dom'
import type { PracticeRound, PracticeState } from '../api'
import { RoundDrawing } from './RoundDrawing'
import { describe, gain, joined, MISSING, pricesOf } from './rounds'

function One({ r, s }: { r: PracticeRound; s: PracticeState }) {
  const name = r.name || r.symbol
  return (
    <li>
      <RoundDrawing small prices={pricesOf(r)} plan={{ stop: r.stopPct ?? 0.08, target: r.targetPct ?? 0.15 }} stops={s.stops} targets={s.targets} label={`${name}. ${describe(r)}`} />
      <p><b>{name}</b> {r.call === 'buy' ? gain(r.pnl ?? 0) : <span className="soft">skipped, {gain(r.pnl ?? 0)}</span>}</p>
    </li>
  )
}

export function Summary({ s, onMore, busy }: { s: PracticeState; onMore: () => void; busy: boolean }) {
  const m = s.summary!
  const facts: [string, string][] = [['Reached the target', String(m.target)], ['Fell to the stop', String(m.stop)], ['Ran out of time', String(m.time)], ['In all, after fees', m.bought ? gain(m.pnl) : '–']]
  const rounds = s.rounds.filter((r) => r.decided)
  return (
    <>
      <div className="wrap practice-top">
        <p className="practice-count"><b>{m.rounds} rounds done</b></p>
        <h1 className="practice-headline sum">{joined(m.headline)}</h1>
      </div>
      <div className="wrap practice-bottom">
        <dl className="practice-facts">{facts.map(([a, b]) => <div key={a}><dt>{a}</dt><dd>{b}</dd></div>)}</dl>
        <ul className="practice-ten plain-list">{rounds.map((r) => <One key={r.id} r={r} s={s} />)}</ul>
        <p className="soft sm">What each buy made on ${s.stake.toLocaleString()}, after fees. For a day you skipped, it’s what you’d have made.</p>
        <div className="practice-learned">
          <div>
            {m.worth ? <><h2>{m.worth.title}</h2><p>{m.worth.detail} <span className="soft">{m.worth.count}</span></p></>
              : <><h2>Nothing stood out.</h2><p>We look for patterns again as your rounds add up.</p></>}
            {m.lines.map((l) => <p key={l}>{joined(l)}</p>)}
          </div>
          <div>
            <button className="slab-go alone" disabled={busy} onClick={onMore}>{busy ? 'Picking 10 days…' : '10 more rounds'}</button>
            <p><Link to="/journal">Back to the journal</Link></p>
          </div>
        </div>
        <p className="soft practice-fair">Practice rounds are kept apart from your paper trades. Your buys count towards your <Link to="/about-you#learned">personal model</Link> as practice, and it always says how many came from practice. {MISSING}</p>
      </div>
    </>
  )
}
