import { useState } from 'react'
import { api, type ReplaySeries } from '../api'
import { shortDay } from '../forecasts/days'
import { Move } from '../forecasts/Figures'
import { pct, verdict } from '../format'
import { daysAgo, SHORT } from './words'

/** The replay on a regular schedule, tallied. Give it key={symbol}: results belong to one asset. */
export function ManyDays({ symbol }: { symbol: string }) {
  const [from, setFrom] = useState(daysAgo(730))
  const [to, setTo] = useState(daysAgo(35))
  const [every, setEvery] = useState(30)
  const [series, setSeries] = useState<ReplaySeries | null>(null)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const run = async () => {
    setBusy(true)
    setErr('')
    try {
      setSeries(await api.replaySeries(symbol, from, to, every))
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="wrap replay2-many">
      <div className="replay2-head">
        <h2 className="section-title">One day proves little. Replay many.</h2>
        <p className="soft">This runs the replay on a regular schedule, up to 40 days, and counts how the calls turned out: the most direct test of whether the signals work on {symbol || 'this asset'}.</p>
      </div>
      <form className="slabs" onSubmit={(e) => { e.preventDefault(); run() }}>
        <label className="slab"><span>From</span><input type="date" required value={from} max={daysAgo(2)} onChange={(e) => setFrom(e.target.value)} /></label>
        <label className="slab"><span>To</span><input type="date" required value={to} max={daysAgo(1)} onChange={(e) => setTo(e.target.value)} /></label>
        <label className="slab"><span>Every how many days</span><input type="number" min={1} value={every} onChange={(e) => setEvery(Number(e.target.value))} /></label>
        <button className="slab-go" disabled={busy || !symbol}>{busy ? 'Replaying…' : `Replay ${symbol}`}</button>
      </form>
      <p className="soft" role="status">{busy && 'Each day rebuilds every model from scratch, so this takes a few seconds per day.'}</p>
      {err && <p role="alert"><b>That didn’t work.</b> {err}</p>}
      {series && <Tally s={series} />}
    </section>
  )
}

function Tally({ s }: { s: ReplaySeries }) {
  const rows = s.rows ?? []
  return (
    <div className="replay2-tally">
      {(s.summary ?? []).map((r) => (
        <article key={r.horizon}>
          <h3>{SHORT[r.horizon] ?? r.horizon} <span className="soft">{r.dates} dates</span></h3>
          <p className="big">{pct(r.directionHit, 0)}</p>
          <p>on the right side. {pct(r.upRate, 0)} went up: the bar to beat.</p>
          <dl>
            <div><dt>Inside its 80% range</dt><dd>{r.ranges ? pct(r.inRange, 0) : 'No range given'}</dd></div>
            <div><dt>Up or down calls</dt><dd>{r.calls}</dd></div>
            <div><dt>Calls right</dt><dd>{r.calls ? pct(r.callHit, 0) : '–'}</dd></div>
            <div><dt>Average return a call</dt><dd>{r.calls ? <Move percent={r.avgCallReturn * 100} /> : '–'}</dd></div>
          </dl>
        </article>
      ))}
      <p className="soft note">“On the right side” must beat “went up”, which is what always guessing up would score, to show skill. The 80% range should hold about 80% of the time if the ranges are honest. A few dozen dates is a small sample, so the backtest on the asset’s own page, over thousands of dates, is the stronger evidence.</p>
      <details>
        <summary>Every replayed date ({rows.length} rows)</summary>
        <div className="scroll" tabIndex={0} role="region" aria-label="Every replayed date">
          <table className="plain-table">
            <thead><tr><th>Date</th><th>Ahead</th><th className="wide">It said</th><th className="r">Chance up</th><th className="r">Moved</th><th className="r">Its call</th></tr></thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.date + r.horizon}>
                  <td>{shortDay(r.date)} {r.date.slice(0, 4)}</td>
                  <td>{SHORT[r.horizon] ?? r.horizon}</td>
                  <td className="wide">{verdict(r.signal, r.status).text}</td>
                  <td className="r">{pct(r.pUp, 0)}</td>
                  <td className="r"><Move percent={r.return * 100} />{!r.complete && <span className="soft"> so far</span>}</td>
                  <td className="r">{r.correct === undefined ? <span className="soft">none</span> : r.correct ? 'Right' : 'Wrong'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </details>
      {s.failed && s.failed.length > 0 && <p className="soft">Could not replay: {s.failed.join(', ')}</p>}
    </div>
  )
}
