import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api, type ResearchReport, type ResearchView, type TokenReport } from '../api'
import { BackLink, Loading } from '../components'
import { isTokenAddress as isAddr, longDate, shortDate as day } from '../format'
import { useLatest } from '../hooks'
import { Case } from '../research/Case'
import { Findings } from '../research/Findings'
import { closesSince, reportCloses, tokenCloses, type Close } from '../research/priceBand'
import { Evidence, History } from '../research/ReportView'
import { Confirm, NotOn, Progress } from '../research/Run'
import { Since } from '../research/Since'
import { daysAgo, FALLBACK, inOrder, isCoin, KIND, NOT_PRICE, short, sourcesOf, verdictOn, verdictWord } from '../research/text'
import '../research/paper.css'

// eslint-disable-next-line react/only-export-components -- App loads both pages from here
export { ResearchHome } from '../research/Home'

/** One subject's research: the verdict, the case for and against, then the evidence. */
export default function Research() {
  const { subject = '' } = useParams()
  return <SubjectPage key={subject} subject={subject} />
}

function SubjectPage({ subject }: { subject: string }) {
  const [v, setV] = useState<ResearchView | null>(null)
  const [older, setOlder] = useState<ResearchReport | null>(null) // an earlier report picked from the list
  const [err, setErr] = useState('')
  const [tok, setTok] = useState<TokenReport | null>(null)
  const [closes, setCloses] = useState<Close[]>([])
  const [confirming, setConfirming] = useState(false)
  const [now] = useState(() => Date.now())
  // Closes are only for the drawing, so a failure leaves the straight line.
  useEffect(() => {
    if (isAddr(subject)) api.token(subject).then((t) => { setTok(t); setCloses(tokenCloses(t)) }).catch(() => {})
    else if (!isCoin(subject)) api.latestReport(subject).then((x) => setCloses(reportCloses(x))).catch(() => {})
  }, [subject])
  // A token that isn't the listed coin with its ticker is usually a copycat.
  const notOriginal = tok && !tok.listing ? tok : null

  const latestView = useLatest(), latestPick = useLatest()
  const load = useCallback(() => latestView(api.research(subject), (x) => { setV(x); setErr('') }, (e) => setErr(e.message)), [subject, latestView])
  useEffect(() => { load() }, [load])
  const pick = (id: number) => latestPick(api.researchReport(id), (r) => { setOlder(r); setErr(''); window.scrollTo(0, 0) }, (e) => setErr(e.message))
  const running = !!v?.job?.running
  useEffect(() => {
    if (!running) return
    const id = setInterval(load, 5000)
    return () => clearInterval(id)
  }, [running, load])

  const start = async () => {
    setErr('')
    try {
      await api.startResearch(subject)
      setConfirming(false)
      setOlder(null)
      load()
    } catch (e) {
      setErr((e as Error).message)
    }
  }

  const latest = v?.latest, r = older ?? latest
  const since = useMemo(() => (r ? closesSince(r.createdAt, closes) : []), [r, closes])
  if (!v) return <Top>{err ? <><h1>This research didn’t load.</h1><p className="lead" role="alert">{err} <button className="txt" onClick={load}>Try again</button></p></> : <Loading label="Getting the research…" />}</Top>

  const name = (r?.name ?? tok?.name ?? (isCoin(subject) ? short(subject).replace(/(^|-)./g, (c) => c.replace('-', ' ').toUpperCase()) : short(subject))).trim()
  const age = latest ? daysAgo(latest.createdAt, now) : 0
  const canRun = v.enabled && !running && !confirming
  const headline = !r ? `${name} hasn’t been researched yet.` : r.headline || verdictOn(name, r.fundamentals)
  return (
    <div className="paper">
      <Top>
        <p className="paper-name">{r ? <><b>{name}</b> {r.symbol === name ? '' : r.symbol} {KIND[r.kind]?.toLowerCase()}</> : isAddr(subject) ? short(subject) : null}</p>
        <h1 className={headline.length > 44 ? 'long' : undefined}>{headline}</h1>
        {r ? <Answer r={r} /> : <p className="lead">Claude can search and read the web about this {isAddr(subject) ? 'token' : isCoin(subject) ? 'coin' : 'asset'}, then write a report where every finding links to its source.</p>}
        <div className="paper-actions paper-do">
          {canRun && <button className={r ? 'txt' : 'slab-go alone'} onClick={() => setConfirming(true)}>{r ? 'Run new research' : `Research ${name}`}</button>}
          {isCoin(subject) ? <a className="txt" href={`https://www.coingecko.com/en/coins/${subject.slice(3)}`} target="_blank" rel="noreferrer">See it on CoinGecko</a>
            : <Link className="txt" to={isAddr(subject) ? `/token/${subject}` : `/asset/${encodeURIComponent(subject)}`}>{isAddr(subject) ? 'See its safety checks' : 'See its forecast'}</Link>}
        </div>
        {!v.enabled && <NotOn />}
        {notOriginal && <Copycat t={notOriginal} />}
        {r && r.id !== latest?.id && <p className="paper-notice"><b>This is an older report, from {day(r.createdAt)}.</b> <button className="txt" onClick={() => setOlder(null)}>Back to the latest</button></p>}
        {r && r.id === latest?.id && age > 30 && !running && !confirming && (
          <p className="paper-notice">
            <b>Written {age} days ago.</b> A lot can change in a month{v.priceNow && r.price ? Math.abs(v.priceNow / r.price - 1) < 0.0005 ? ', though the price is where it was' : <>, and the price has moved <Since from={r.price} to={v.priceNow} /> since</> : null}.{' '}
            {(r.wouldChangeView ?? []).length > 0 && <>Check <a href="#paper-watch">what would change this view</a>.</>}
          </p>
        )}
        {err && <p className="paper-notice" role="alert"><b>That didn’t work.</b> {err}</p>}
        {v.job && !v.job.running && v.job.error && <p className="paper-notice" role="alert"><b>The last research run failed.</b> {v.job.error}</p>}
        {confirming && !running && <Confirm v={v} name={name} hasReport={!!latest} copycat={!!notOriginal} onStart={start} onCancel={() => setConfirming(false)} />}
        {running && v.job && <Progress stage={v.job.stage} started={v.job.started} name={name} />}
      </Top>
      {r && (
        <>
          {!!r.changes?.length && (
            <div className="wrap paper-body changed">
              <section className="paper-row">
                <h2 className="section-title">What changed since {r.previousAt ? day(r.previousAt) : 'the last report'}</h2>
                <Findings list={r.changes} src={sourcesOf(r)} />
              </section>
            </div>
          )}
          <Case r={r} src={sourcesOf(r)} now={v.priceNow} at={v.priceAt} closes={since} />
          <div className="wrap paper-body">
            <Evidence r={r} />
            <History v={v} shown={r} onPick={pick} />
          </div>
        </>
      )}
    </div>
  )
}

function Top({ children }: { children: ReactNode }) {
  return <div className="sky"><div className="wrap"><div className="paper-top"><BackLink fallback="/research" label="Research" />{children}</div></div></div>
}

function Answer({ r }: { r: ResearchReport }) {
  const sections = inOrder(r.sections), sources = r.sources ?? []
  const count = (k: 'findings' | 'gaps') => sections.reduce((n, s) => n + (s[k] ?? []).length, 0)
  const checked = sources.filter((s) => s.retrieved).length, gaps = count('gaps')
  return (
    <div className="paper-answer">
      <div>
        {!r.headline && <p className="lead">{FALLBACK[r.fundamentals]}</p>}
        <p className="paper-overview">{r.overview}</p>
      </div>
      <div>
        <h2>Why {verdictWord(r.fundamentals).toLowerCase()}?</h2>
        <p>{r.fundamentalsReason}</p>
        <p className="soft">{NOT_PRICE}</p>
        <p className="soft">
          Written {longDate(r.createdAt)} from {r.cost.searches} web searches and {r.cost.fetches} pages read in full{r.cost.seconds > 0 && <>, in about {plural(Math.max(1, Math.round(r.cost.seconds / 60)), 'minute')}</>}.{' '}
          {plural(count('findings'), 'finding')}, {plural(sources.length, 'source')} ({checked === sources.length ? 'all' : checked} checked), and {plural(gaps, 'thing')} it couldn’t check.
        </p>
      </div>
    </div>
  )
}
const plural = (n: number, w: string) => `${n} ${w}${n === 1 ? '' : 's'}`

const CHAIN: Record<string, string> = { solana: 'Solana', ethereum: 'Ethereum', base: 'Base' }
function Copycat({ t }: { t: TokenReport }) {
  const l = t.lookalike
  return (
    <p className="paper-notice" role="note">
      <b>⚠ This token isn’t the listed {t.symbol}.</b>{' '}
      {l?.elsewhere ? (
        <>CoinGecko’s {t.symbol} is <b>{l.name}</b>{l.rank ? ` (#${l.rank})` : ''}, which isn’t on Solana, Ethereum or Base at all, so this token is a lookalike. <Link to={`/research/cg:${l.id}`}>Research the real {l.name}</Link></>
      ) : (
        <>
          {l ? <>CoinGecko’s {t.symbol} on {CHAIN[l.chain] ?? l.chain} is {l.name}. </> : 'Nothing independent confirms it is the coin people mean by this name. '}
          If you meant the well-known coin, research <Link to={`/research/${encodeURIComponent(t.symbol.toUpperCase() + '-USD')}`}>{t.symbol.toUpperCase()}-USD</Link> instead{l && <> or the <Link to={`/research/${l.address}`}>listed token</Link></>}.
        </>
      )}
    </p>
  )
}
