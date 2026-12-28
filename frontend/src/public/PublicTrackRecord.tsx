import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { publicApi, PUBLIC_RECORD_CSV, type PublicTrackRecord as Rec, type TrackStats } from '../api'
import { Loading } from '../components'
import { longDate, pct, shortDate, spct, tone, verdict } from '../format'
import { usePageTitle } from '../pageTitle'
import { PublicLayout } from './PublicLayout'
import { guessing, guessWord, summarise } from './recordSummary'

const AHEAD: [string, string][] = [['1d', 'A day'], ['1w', 'A week'], ['1m', 'A month'], ['1y', 'A year']]
const ahead = (key: string) => AHEAD.find(([k]) => k === key)?.[1] ?? key

export default function PublicTrackRecord() {
  usePageTitle('Track record · Forescored')
  const [rec, setRec] = useState<Rec | null>(null)
  const [err, setErr] = useState('')
  const load = useCallback(() => publicApi.trackRecord().then(setRec, (e: Error) => setErr(e.message)), [])
  useEffect(() => {
    load()
  }, [load])
  const retry = () => {
    setErr('')
    load()
  }

  return (
    <PublicLayout>
      <div className="pub-wrap pub-record">
        {rec && rec.total > 0 && <Dates rec={rec} />}
        <h1>Track record</h1>
        <p className="pub-lead">Every forecast the app has made, marked right or wrong once its day came. {rec?.counted}</p>
        {rec ? <Body rec={rec} /> : err ? (
          <div className="callout bad pub-state" role="alert">
            The track record couldn't be loaded: {err}
            <div style={{ marginTop: 8 }}><button onClick={retry}>Try again</button></div>
          </div>
        ) : <div role="status"><Loading label="Loading the track record…" /></div>}
      </div>
    </PublicLayout>
  )
}

function Dates({ rec }: { rec: Rec }) {
  const parts: string[] = []
  if (rec.lastScored) parts.push(`Last scored ${longDate(rec.lastScored)}`)
  if (rec.since) parts.push(`${parts.length ? 'f' : 'F'}orecasts since ${longDate(rec.since)}`)
  return <p className="pub-note pub-dates">{parts.join(' · ')}</p>
}

function Body({ rec }: { rec: Rec }) {
  if (rec.total === 0) {
    return (
      <div className="pub-card pub-state">
        <h2>Nothing scored yet</h2>
        <p>{rec.open > 0 ? `${rec.open.toLocaleString()} ${rec.open === 1 ? 'forecast is' : 'forecasts are'} waiting for ${rec.open === 1 ? 'its' : 'their'} day to come. ` : ''}Results appear here as soon as the first forecasts are scored.</p>
      </div>
    )
  }
  const o = rec.overall
  const { lead, rest } = summarise(rec)
  const recent = rec.recent ?? []
  return (
    <>
      <div className="pub-stats">
        <Figure label="Scored" value={rec.total.toLocaleString()} hint={`and ${rec.open.toLocaleString()} still open`} />
        <Figure label="Called the right way" value={pct(o.hitRate)} hint={`always saying “${guessWord(o)}” gets ${pct(guessing(o))}`} />
        <Figure label="Periods that went up" value={pct(o.baseRate)} hint={o.baseRate < 0.45 ? 'mostly falling prices' : o.baseRate > 0.55 ? 'mostly rising prices' : 'close to an even split'} />
        <Figure label="Brier score (lower is better)" value={o.brier.toFixed(3)} hint="always saying 50% scores 0.250" />
      </div>

      <p className="pub-sofar"><strong>What this says so far:</strong> {lead} {rest}</p>

      <h2 id="ahead-title">By how far ahead</h2>
      <TableBox labelledBy="ahead-title">
        <thead><tr><th scope="col">Horizon</th><th scope="col" className="r">Scored</th><th scope="col" className="r">Right</th><th scope="col" className="r">Went up</th><th scope="col" className="r">Brier</th></tr></thead>
        <tbody>
          {AHEAD.filter(([k]) => rec.byHorizon[k]?.n > 0).map(([k, label]) => <StatsRow key={k} label={label} s={rec.byHorizon[k]} />)}
        </tbody>
        <tfoot><StatsRow label="All" s={o} /></tfoot>
      </TableBox>

      {recent.length > 0 && (
        <>
          <h2 id="latest-title">Latest scored</h2>
          <TableBox labelledBy="latest-title">
            <thead><tr><th scope="col">Asset</th><th scope="col">Ahead</th><th scope="col">Made → scored</th><th scope="col">Label then</th><th scope="col" className="r">Chance up</th><th scope="col" className="r">What happened</th><th scope="col">Result</th></tr></thead>
            <tbody>
              {recent.map((p) => {
                const v = verdict(p.signal, p.status)
                return (
                  <tr key={`${p.symbol} ${p.horizon} ${p.madeOn}`}>
                    <th scope="row">{p.symbol}</th>
                    <td>{ahead(p.horizon)}</td>
                    <td>{shortDate(p.madeOn)} → {shortDate(p.scoredOn)}</td>
                    <td><span className={`pub-pill ${v.cls}`}>{v.text}</span></td>
                    <td className="r mono">{pct(p.pUp, 0)}</td>
                    <td className={`r mono ${tone(p.return)}`}>{spct(p.return)}</td>
                    <td className={`pub-result ${p.right ? 'up' : 'down'}`}><span aria-hidden="true">{p.right ? '✓' : '✕'}</span> {p.right ? 'Right' : 'Wrong'}</td>
                  </tr>
                )
              })}
            </tbody>
          </TableBox>
        </>
      )}
      <p className="pub-note pub-download">{recent.length > 0 && `Showing ${recent.length.toLocaleString()} of ${rec.total.toLocaleString()}. `}<a href={PUBLIC_RECORD_CSV} download>Download every scored forecast (CSV)</a></p>
    </>
  )
}

function Figure({ label, value, hint }: { label: string; value: string; hint: string }) {
  return (
    <div className="pub-card">
      <p className="pub-note">{label}</p>
      <p className="pub-figure">{value}</p>
      <p className="pub-note">{hint}</p>
    </div>
  )
}

function StatsRow({ label, s }: { label: string; s: TrackStats }) {
  return (
    <tr>
      <th scope="row">{label}</th>
      <td className="r mono">{s.n.toLocaleString()}</td>
      <td className="r mono">{pct(s.hitRate)}</td>
      <td className="r mono">{pct(s.baseRate)}</td>
      <td className="r mono">{s.brier.toFixed(3)}</td>
    </tr>
  )
}

/** Wide tables scroll inside their own box, from the keyboard too. */
function TableBox({ labelledBy, children }: { labelledBy: string; children: ReactNode }) {
  return <div className="pub-table" role="region" aria-labelledby={labelledBy} tabIndex={0}><table aria-labelledby={labelledBy}>{children}</table></div>
}
