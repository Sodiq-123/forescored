import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { api, track, type Prediction, type TrackRecord as Everything, type TrackStats } from '../api'
import { CalibrationChart } from '../charts'
import { dayToCome, localDate, shortDay } from '../forecasts/days'
import { Move } from '../forecasts/Figures'
import { pct, verdict } from '../format'
import { leaned, saidUp } from '../record/marked'
import { assetName } from '../record/names'
import { Record } from '../record/Record'
import { ENOUGH, guessing, guessWord } from '../record/summary'
import { useIsAdmin } from '../session'

const AHEAD: { [horizon: string]: string } = { '1d': 'Day', '1w': 'Week', '1m': 'Month', '1y': 'Year' }
const STATUS = [['validated', 'Passed its test'], ['weak', 'Weak evidence'], ['no_edge', 'Not proven']] as const

/** The public record, with what members can see besides. */
export default function TrackRecord() {
  const [refreshed, setRefreshed] = useState(0)
  useEffect(() => track('page', 'track-record'), [])
  return <Record key={refreshed} more={<Insider onScored={() => setRefreshed((n) => n + 1)} />} />
}

function Insider({ onScored }: { onScored: () => void }) {
  const [rec, setRec] = useState<Everything | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const isAdmin = useIsAdmin()
  const load = useCallback(() => { api.trackRecord().then(setRec, (e: Error) => setError(e.message)) }, [])
  useEffect(load, [load])

  const score = async () => {
    setBusy(true)
    setError('')
    try {
      await api.resolve()
      onScored()
    } catch (e) {
      setError((e as Error).message)
      setBusy(false)
    }
  }

  return (
    <>
      <section className="record-split" aria-labelledby="insider-title">
        <h2 id="insider-title">Behind the figures.</h2>
        <div>
          <p>These cover every asset followed here, not only the public list above, so the counts are higher.</p>
          {error && <p role="alert">{error} {!rec && <button className="txt" onClick={() => { setError(''); load() }}>Try again</button>}</p>}
          {isAdmin && <p><button onClick={score} disabled={busy}>{busy ? 'Marking…' : 'Mark what’s due now'}</button></p>}
        </div>
      </section>
      {rec && rec.total > 0 && <Figures rec={rec} />}
      {rec && <Forecasts title="Lately marked" list={rec.recent ?? []} />}
      {rec && <Forecasts title="Waiting for their day" list={rec.pending ?? []} waiting />}
    </>
  )
}

function Figures({ rec }: { rec: Everything }) {
  const helped = rec.withNews.brier < rec.modelOnly.brier - 0.0005
  return (
    <>
      <Part title="Did passing the test help?">
        <p>{tested(rec)}</p>
        <table className="plain-table">
          <thead><tr><th scope="col">When it was made</th><th scope="col" className="r">Marked</th><th scope="col" className="r">Right</th><th scope="col" className="r">Guessing</th></tr></thead>
          <tbody>{STATUS.filter(([k]) => rec.byStatus[k]).map(([k, label]) => <StatusRow key={k} label={label} s={rec.byStatus[k]} />)}</tbody>
        </table>
        <p className="soft sm">Guessing means always naming the direction that turned out more common.</p>
      </Part>
      <Part title="When it said 60%, did it happen 60% of the time?">
        <p>Each circle is a group of forecasts: how likely they said a rise was, against how often it rose. On the dashed line is perfect. Bigger circles hold more forecasts.</p>
        <div className="calibration"><CalibrationChart buckets={rec.calibration} /></div>
      </Part>
      <Part title="Does the news help?">
        <p>{helped ? 'A little, so far.' : 'Not yet.'} We score the same forecasts with and without the news: {rec.withNews.brier.toFixed(4)} with it, {rec.modelOnly.brier.toFixed(4)} without (lower is better). Right {pct(rec.withNews.hitRate)} against {pct(rec.modelOnly.hitRate)}. The method we use now leaves the news out, and this keeps checking whether that’s right.</p>
      </Part>
      <Part title="Which ones have we switched off?">
        {rec.drift?.length ? (
          <>
            <p>We stopped relying on these because their live forecasts did worse than the usual rate, by more than luck explains. What happened outranks what a test said.</p>
            <table className="plain-table">
              <thead><tr><th scope="col">Asset</th><th scope="col">Ahead</th><th scope="col" className="r">Marked</th><th scope="col" className="r">Right</th><th scope="col" className="r wide">Score</th><th scope="col" className="r wide">Usual rate’s score</th></tr></thead>
              <tbody>{rec.drift.map((d) => <tr key={(d.group ?? d.symbol) + d.horizon}><th scope="row">{d.group ? `All ${d.group}` : <AssetLink symbol={d.symbol} />}</th><td>{AHEAD[d.horizon]}</td><td className="r">{d.n}</td><td className="r">{pct(d.hitRate)}</td><td className="r wide">{d.brier.toFixed(3)}</td><td className="r wide">{d.baseBrier.toFixed(3)}</td></tr>)}</tbody>
            </table>
          </>
        ) : <>
            <p>None. We switch a tested forecast off when its live results are worse than the usual rate by more than luck explains. We check each asset a day ahead. We also check stocks and funds, crypto and commodities as groups, up to a month ahead.</p>
            <p className="soft sm">A check needs 20 separate periods: about a month for a day ahead, 5 months for a week and 20 months for a month. A forecast that is only slightly worse than guessing can take years to catch. A year ahead can’t be checked this way.</p>
          </>}
      </Part>
    </>
  )
}

const Part = ({ title, children }: { title: string; children: ReactNode }) => <section className="record-split insider"><h3>{title}</h3><div>{children}</div></section>

function tested(rec: Everything): string {
  const s = rec.byStatus.validated
  if (!s?.n) return 'No forecast from a model that passed its test has been marked yet.'
  if (s.n < ENOUGH) return `Too early to say: only ${s.n} from a model that passed its test ${s.n === 1 ? 'has' : 'have'} been marked.`
  const helped = s.hitRate > guessing(s) && s.brier < 0.25
  return `${helped ? 'Yes, so far.' : 'Not so far.'} Forecasts from models that passed were right ${pct(s.hitRate)} of the time. Always saying “${guessWord(s)}” would have got ${pct(guessing(s))}.`
}

function StatusRow({ label, s }: { label: string; s: TrackStats }) {
  return <tr><th scope="row">{label}{s.n < ENOUGH && <span className="soft sm"> too few</span>}</th><td className="r">{s.n.toLocaleString()}</td><td className="r">{pct(s.hitRate)}</td><td className="r">{pct(guessing(s))}</td></tr>
}

const AssetLink = ({ symbol }: { symbol: string }) => <Link to={`/asset/${encodeURIComponent(symbol)}`}>{assetName(symbol)}</Link>

const SHORT = 8

function Forecasts({ title, list, waiting }: { title: string; list: Prediction[]; waiting?: boolean }) {
  const [all, setAll] = useState(false)
  const [today] = useState(() => localDate(new Date()))
  if (list.length === 0) return null
  const due = waiting ? list.filter((p) => p.targetDate.slice(0, 10) < today).length : 0
  return (
    <section className="insider">
      <h3>{title}</h3>
      <p className="soft sm">{waiting ? due > 0 ? `${due} are already due and will be marked at the next run.` : `The next is due ${shortDay(list.reduce((a, p) => (p.targetDate < a ? p.targetDate : a), list[0].targetDate).slice(0, 10))}.` : 'Every asset, newest first.'}</p>
      <table className="plain-table" aria-label={title}>
        <thead><tr><th scope="col">Asset</th><th scope="col" className="wide">Ahead</th><th scope="col" className="wide">Made</th><th scope="col">{waiting ? 'Due' : 'Marked'}</th><th scope="col">We said</th><th scope="col" className="wide">Backing</th>{!waiting && <th scope="col" className="r">What it did</th>}</tr></thead>
        <tbody>
          {(all ? list : list.slice(0, SHORT)).map((p) => (
            <tr key={p.id}>
              <th scope="row"><AssetLink symbol={p.symbol} /></th>
              <td className="wide">{AHEAD[p.horizon] ?? p.horizon}</td>
              <td className="wide">{shortDay(p.createdAt.slice(0, 10))}</td>
              <td>{waiting ? dayToCome(p.targetDate.slice(0, 10), today) : shortDay((p.exitDate ?? p.targetDate).slice(0, 10))}</td>
              <td><Said p={p} /></td>
              <td className="wide">{verdict(p.signal, p.status).text}</td>
              {!waiting && <td className="r"><Move percent={100 * (p.realizedReturn ?? 0)} /></td>}
            </tr>
          ))}
        </tbody>
      </table>
      {list.length > SHORT && <p className="wall-more"><button className="txt" onClick={() => setAll(!all)}>{all ? 'Show fewer' : `Show all ${list.length.toLocaleString()}`}</button></p>}
    </section>
  )
}

/** What a forecast said, crossed out when it was marked wrong. Without a call there's nothing to be wrong. */
function Said({ p }: { p: Prediction }) {
  const up = saidUp(p)
  if (p.method >= 2 && !/BUY|SELL/.test(p.signal)) return <span className="soft">No call, {pct(p.pUp, 0)} up</span>
  const text = `${up ? 'Up' : 'Down'}, ${leaned(p)}`
  const r = p.realizedReturn
  const right = r === undefined || (p.signal.includes('SELL') ? r <= 0 : p.signal.includes('BUY') ? r > 0 : up === r > 0)
  return right ? <>{text}</> : <><s>{text}</s><span className="vh"> wrong</span></>
}
