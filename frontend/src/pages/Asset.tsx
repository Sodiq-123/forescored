import { Fragment, useCallback, useEffect, useMemo, useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router-dom'
import { useMe } from '../session'
import { api, ApiError, track, type HorizonForecast, type Report, type Status } from '../api'
import { CalibrationChart, EquityChart } from '../charts'
import { Actions } from '../asset/Actions'
import { Backing } from '../asset/Backing'
import { backing } from '../asset/backingRows'
import { Earlier } from '../asset/Earlier'
import type { Tried } from '../asset/Field'
import { HeldLately } from '../asset/Held'
import { Top } from '../asset/Top'
import { past, times } from '../forecasts/howOften'
import '../asset/asset.css'
import { dayMonth, fullDay } from '../forecasts/days'
import { lastEnd, live } from '../forecasts/runOut'
import { fromReport, hasRange } from '../forecasts/subject'
import { HORIZONS, type HorizonKey } from '../stage/forecast'
import { AnalystCard, ConeChart, Deeper, EarningsNotice, HorizonRows, NewsList, WhyCard } from './AssetParts'
import { DEEPER, type DeeperTab } from './assetTabs'
import { useCitations } from './citations'
import { DriverList, Panel, Stat } from '../components'
import { pct, pp, price, signalText, spct, statusLabel, tone } from '../format'
import { useLatest, useNow } from '../hooks'
import { FoldTable } from '../kit/FoldTable'
import type { Column } from '../kit/columns'

const OLD_TABS: Record<string, DeeperTab> = { Why: 'reasoning', Drivers: 'drivers', Analogs: 'sim', Backtest: 'track', 'Risk plan': 'plan' }
const NONE: string[] = []
const NO_HORIZONS: HorizonForecast[] = []
const EMPTY = { news: { articles: [] }, bullCase: [], bearCase: [], catalysts: [], risks: [], narrative: '' } as unknown as Report

/** Each asset gets its own page state, so an analysis still running for the
 * last one can't land on this one. */
export default function Asset({ status }: { status: Status | null }) {
  const sym = (useParams().symbol ?? '').toUpperCase()
  return <AssetPage key={sym} sym={sym} status={status} />
}

function AssetPage({ sym, status }: { sym: string; status: Status | null }) {
  const [saved, setReport] = useState<Report | null>(null)
  const ended = lastEnd(saved?.horizons ?? NO_HORIZONS, useNow())
  const report = useMemo(() => saved && live(saved, ended), [saved, ended])
  const [running, setRunning] = useState(false)
  const [err, setErr] = useState('')
  const [params, setParams] = useSearchParams()
  const { settings } = useMe()
  // Go deeper: people who chose full detail open on the technical tab.
  const tabParam = OLD_TABS[params.get('tab') ?? ''] ?? params.get('tab')
  const tab = (DEEPER.some(([k]) => k === tabParam) ? tabParam : window.location.hash === '#earnings' ? 'earn' : settings.detail === 'full' ? 'tech' : 'earn') as DeeperTab
  const setTab = (t: DeeperTab) => {
    if (t === 'tech' || t === 'drivers' || t === 'reasoning') track('detail', sym)
    setParams((p) => { p.set('tab', t); return p }, { replace: true })
  }
  // Open on the person's own horizon unless a link says otherwise.
  const asked = params.get('h') as HorizonKey
  const sel = HORIZONS.includes(asked) ? asked : settings.horizon
  const setSel = (h: string) => setParams((p) => { p.set('h', h); return p }, { replace: true })
  const [history, setHistory] = useState<{ id: number; createdAt: string; headline: string }[]>([])
  // Links like /asset/NVDA#earnings jump to that panel once the report is in.
  useEffect(() => {
    if (report && window.location.hash.length > 1) document.getElementById(window.location.hash.slice(1))?.scrollIntoView({ behavior: 'smooth' })
  }, [report])

  const loadHistory = useCallback(() => {
    api.reportHistory(sym).then((h) => setHistory(h ?? [])).catch(() => {}) // only the list of earlier analyses is missing
  }, [sym])
  const latest = useLatest()
  const run = useCallback(
    async (llm: boolean, force: boolean) => {
      setRunning(true)
      setErr('')
      try {
        const r = await api.runReport(sym, llm, force)
        setReport(r)
        loadHistory()
      } catch (e) {
        setErr((e as Error).message)
      } finally {
        setRunning(false)
      }
    },
    [sym, loadHistory],
  )

  useEffect(() => track('visit', sym), [sym])

  useEffect(() => {
    api
      .latestReport(sym)
      .then(setReport)
      .catch((e) => {
        if (e instanceof ApiError && e.status === 404) run(true, false)
        else setErr((e as Error).message)
      })
    loadHistory()
  }, [sym, run, loadHistory])
  const pick = (id: number) => {
    setErr('')
    latest(api.reportById(id), setReport, (e) => setErr(e.message))
  }

  const h = useMemo(() => report?.horizons.find((x) => x.key === sel), [report, sel])
  const plainFor = useMemo(() => report?.plain?.find((x) => x.key === sel), [report, sel])
  const cites = useCitations(report ?? EMPTY)
  const subject = useMemo(() => report && fromReport(report), [report])
  const rows = useMemo(() => (report && subject ? backing(subject, sel, h, report.class) : []), [report, subject, sel, h])
  const [tried, setTried] = useState<Tried | null>(null)

  if (!report || !subject) {
    return (
      <div className="sky asset-top"><div className="wrap">
        <header className="asset-title"><h1>{sym}</h1></header>
        {running || !err ? (
          <>
            <p className="asset-says" role="status">{running ? 'Working on the first forecast. It can take up to a couple of minutes.' : 'Getting the forecast…'}</p>
            {running && <p className="soft">We’re reading its whole price history, testing the models on it{status?.llm ? ', and having the AI analyst read the news' : ' and reading the news'}.</p>}
          </>
        ) : (
          <>
            <p className="asset-says" role="alert">{err}</p>
            <button style={{ marginTop: 12 }} onClick={() => run(true, true)}>Try again</button>
          </>
        )}
      </div></div>
    )
  }

  const day = subject.outlooks['1d']
  const earlier = history.length > 1 && (
    <select className="inline-select" aria-label="Earlier analyses" onChange={(e) => pick(Number(e.target.value))} value={report.id || ''}>
      {history.map((x, i) => <option key={x.id} value={x.id}>{i === 0 ? 'Latest analysis' : new Date(x.createdAt).toLocaleString()}</option>)}
    </select>
  )
  return (
    <>
      <Top
        report={report} subject={subject} horizon={sel} onHorizon={setSel} tried={tried} onTry={setTried} earlier={earlier}
        running={running} onFresh={() => run(true, true)}
        actions={<Actions symbol={report.symbol} running={running} hasLLM={!!status?.llm} onRun={run} />}
        notice={<>
          {err && <p className="asset-notice" role="alert"><b>That didn’t work.</b> {err}</p>}
          <EarningsNotice report={report} h={h} />
        </>}
      />
      <div className="wrap asset-more">
        {sel === '1d' && day && !h?.runOut && <HeldLately name={subject.name} closes={report.chart.close} dates={report.chart.dates} range={day} />}
        {!h?.runOut && <Backing rows={rows} crossed={tried?.crossed.map((c) => c.id) ?? NONE} />}
        {report.warnings && report.warnings.length > 0 && (
          <div className="callout warn">
            <strong>Data notes</strong>
            <ul>{report.warnings.map((w) => <li key={w}>{w}</li>)}</ul>
          </div>
        )}
        <section className="chart-card">
          <div style={{ minWidth: 0 }}>
            <h2>The longer view{h?.available ? `, to ${report.daysSure === false ? 'about ' : ''}${sel === '1y' ? fullDay(h.targetDate) : dayMonth(h.targetDate)}` : ''}</h2>
            <p className="soft">{!h?.available ? h?.reason ?? 'We have no forecast this far ahead.' : hasRange(h) ? `We expect the price to end inside the shaded part ${times(subject.outlooks[sel]?.often)}. The dashed line is the middle.` : noRange(h)}</p>
            <ConeChart report={report} h={h} />
          </div>
          <HorizonRows report={report} sel={sel} setSel={setSel} />
        </section>
        {!h?.runOut && <div className={`why-grid ${report.usedLlm && (report.bullCase?.length || report.bearCase?.length) ? '' : 'one'}`}>
          <WhyCard key={sel} a={plainFor} />
          <AnalystCard report={report} cites={cites} />
        </div>}
        <Deeper report={report} h={h} a={plainFor} tab={tab} setTab={setTab} />
        <NewsList report={report} cites={cites} />
        {(report.class === 'equity' || report.class === 'etf') && <p className="soft sm">Prices are adjusted for dividends, so “higher” counts them.</p>}
      </div>
      <Earlier symbol={report.symbol} horizon={sel} />
    </>
  )
}

const noRange = (h: HorizonForecast) => (h.range && !h.range.shown ? h.range.note : 'We leave out the price range here, because it doesn’t agree with the chance of a rise.')

const PARTS: Record<string, string> = { agreement: 'Models agree', edge: 'Strength of edge', significance: 'Statistical significance', trackRecord: 'Past accuracy' }
const STATUS_CODE = /\b(VALIDATED|WEAK|NO_EDGE)\b/g

export function WhyTab({ h }: { h: HorizonForecast; report?: Report }) {
  return (
    <div className="split">
      <ol className="why">{h.why?.map((w) => <li key={w}>{signalText(w).replace(STATUS_CODE, (c) => statusLabel[c.toLowerCase()])}</li>)}</ol>
      <div className="stack">
        <h3>How the {pct(h.pUp)} is built</h3>
        <dl className="kv">
          <dt>How often it usually rises</dt><dd>{pct(h.baseRate)}</dd>
          <dt>Linear factor model</dt><dd>{pct(h.pLogistic)}</dd>
          <dt>Historical-analog model</dt><dd>{pct(h.pAnalogs)}</dd>
          {h.pCross != null && <><dt>Cross-asset model</dt><dd>{pct(h.pCross)}</dd></>}
          <dt>Equal-weight blend</dt><dd>{pct(h.pRaw)}</dd>
          <dt title={h.calibrationNote}>{h.calibrationNote ? 'Not calibrated: too little evidence' : 'After calibration'}</dt><dd>{pct(h.pModel)}</dd>
          <dt>{h.pUp === h.pModel && h.newsShift !== 0 ? 'News would add (not counted)' : 'News'}</dt><dd className={tone(h.newsShift)}>{pp(h.newsShift)}</dd>
          <dt><strong>Final</strong></dt><dd><strong>{pct(h.pUp)}</strong></dd>
        </dl>
        <h3 style={{ marginTop: 10 }}>Conviction {h.conviction}/100</h3>
        <dl className="kv">
          {Object.entries(h.convictionParts).map(([k, val]) => (
            <Fragment key={k}><dt>{PARTS[k] ?? k}</dt><dd>{(val * 100).toFixed(0)}%</dd></Fragment>
          ))}
        </dl>
        <p className="tiny faint">Conviction = 35% strength of edge + 35% past accuracy at this confidence + 20% statistical significance + 10% model agreement. It is halved for weak evidence and zero when there is no proven edge.</p>
      </div>
    </div>
  )
}

export function DriversTab({ h }: { h: HorizonForecast; report?: Report }) {
  return (
    <div className="split">
      <div>
        <p className="small muted" style={{ marginBottom: 10 }}>Each input's effect on the linear model's probability, in percentage points, relative to an average day for this asset. Click a row for the explanation.</p>
        <DriverList drivers={h.drivers ?? []} />
        {h.crossAsset && <CrossAssetDrivers ca={h.crossAsset} />}
      </div>
      <div>
        <h3 style={{ marginBottom: 8 }}>By category</h3>
        {h.groupImpact?.map((g) => (
          <div key={g.group} className="row between small" style={{ padding: '6px 0', borderBottom: '1px solid var(--border)' }}>
            <span>{g.group}</span>
            <span className={`num ${tone(g.probImpact)}`}>{pp(g.probImpact)}</span>
          </div>
        ))}
      </div>
    </div>
  )
}

export function AnalogsTab({ h }: { h: HorizonForecast; report?: Report }) {
  return (
    <div className="stack">
      <div className="grid grid-4">
        <Stat label="Similar past setups" value={h.analogs.k} hint="nearest neighbours across all inputs" />
        <Stat label="Went up afterwards" value={pct(h.analogs.upRate)} tone={h.analogs.upRate >= 0.5 ? 'up' : 'down'} hint={`vs ${pct(h.baseRate)} on a random day`} />
        <Stat label="Median outcome" value={spct(h.analogs.medianReturn)} tone={tone(h.analogs.medianReturn)} hint="scaled to today's volatility" />
        <Stat label="Mean outcome" value={spct(h.analogs.meanReturn)} tone={tone(h.analogs.meanReturn)} />
      </div>
      <div className="table-wrap">
        <table>
          <thead><tr><th>Date</th><th className="r">Similarity</th><th className="r">{h.bars === 1 ? 'The next day' : `Over the next ${h.bars} days`}</th></tr></thead>
          <tbody>
            {h.analogs.examples?.map((a) => (
              <tr key={a.date}>
                <td className="mono">{a.date}</td>
                <td className="num r">{pct(a.similarity, 0)}</td>
                <td className={`num r ${tone(a.return)}`}>{spct(a.return)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

export function BacktestTab({ h }: { h: HorizonForecast; report?: Report }) {
  const v = h.validation
  return (
    <div className="stack" style={{ gap: 18 }}>
      <p className="small muted">
        Walk-forward test from {v.testFrom} to {v.testTo}: the model was re-trained {'>'}40 times, each time only on data available before the forecast date (with a purge gap so no future information leaked), and scored on what actually happened.
      </p>
      <div className="grid grid-4">
        <Stat label="Hit rate" value={pct(v.ensemble.accuracy)} hint={`naive guess ${pct(v.ensemble.baseAccuracy)}`} tone={v.ensemble.accuracy > v.ensemble.baseAccuracy ? 'up' : 'down'} />
        <Stat label="Closer than guessing" value={spct(v.ensemble.brierSkill, 2)} hint="how much nearer its chances came to what happened; below 0 is worse" tone={tone(v.ensemble.brierSkill)} />
        <Stat label="Telling a rise from a fall" value={pct(v.ensemble.auc)} hint="how often it gave a rise the higher chance; a coin toss gets 50%" />
        <Stat label="Chance it's luck" value={pct(v.ensemble.pValue)} hint={`${v.ensemble.nEffective.toLocaleString()} independent periods`} />
      </div>
      <div className="grid grid-2">
        <div>
          <h3 style={{ marginBottom: 6 }}>Calibration: when it said X%, how often did it go up?</h3>
          <CalibrationChart buckets={v.calibration} />
          <p className="tiny faint">Points on the dashed diagonal mean the stated probabilities can be taken at face value. Bubble size = number of forecasts.</p>
        </div>
        <div>
          <h3 style={{ marginBottom: 6 }}>Accuracy by confidence level</h3>
          <div className="table-wrap">
            <table>
              <thead><tr><th>Confidence ≥</th><th className="r">Forecasts</th><th className="r">Share of days</th><th className="r">Hit rate</th></tr></thead>
              <tbody>
                {v.confidence.map((r) => (
                  <tr key={r.minEdge} className={h.trackAtConfidence?.minEdge === r.minEdge ? 'now' : undefined}>
                    <td className="num">{pct(0.5 + r.minEdge, 1)} / {pct(0.5 - r.minEdge, 1)}</td>
                    <td className="num r">{r.n.toLocaleString()}</td>
                    <td className="num r">{pct(r.coverage, 0)}</td>
                    <td className={`num r ${r.accuracy > v.ensemble.baseAccuracy ? 'up' : ''}`}>{r.n ? pct(r.accuracy) : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="tiny faint" style={{ marginTop: 6 }}>The row in bold is today’s confidence level.</p>
        </div>
      </div>
      <div>
        <h3 style={{ marginBottom: 6 }}>Would trading these signals have made money?</h3>
        <p className="small muted" style={{ marginBottom: 8 }}>
          Long when P(up) {'>'} {pct(0.5 + v.strategy.threshold)}, otherwise in cash; non-overlapping {h.bars}-bar holds; {pct(v.strategy.costPerTrade, 2)} cost per trade.
          Solid line: the strategy. Dashed: buy and hold.
        </p>
        {v.strategy.equity && <EquityChart equity={v.strategy.equity} buyHold={v.strategy.buyHold ?? []} dates={v.strategy.dates ?? []} />}
        <FoldTable style={{ marginTop: 10 }} head={['', ['Total return', 'r'], ['CAGR', 'r'], ['Sharpe', 'r'], ['Max drawdown', 'r'], ['Time invested', 'r'], ['Win rate', 'r']]}>
              <tr>
                <td>Model signals</td>
                <td className="num r">{spct(v.strategy.totalReturn, 0)}</td>
                <td className="num r">{spct(v.strategy.cagr)}</td>
                <td className="num r">{v.strategy.sharpe.toFixed(2)}</td>
                <td className="num r down">{pct(v.strategy.maxDrawdown)}</td>
                <td className="num r">{pct(v.strategy.exposure, 0)}</td>
                <td className="num r">{pct(v.strategy.winRate)}</td>
              </tr>
              <tr>
                <td className="muted">Buy & hold</td>
                <td className="num r muted">{spct(v.strategy.buyHoldReturn, 0)}</td>
                <td className="num r muted">{spct(v.strategy.buyHoldCagr)}</td>
                <td className="num r muted">{v.strategy.buyHoldSharpe.toFixed(2)}</td>
                <td className="num r muted">{pct(v.strategy.buyHoldMaxDrawdown)}</td>
                <td className="num r muted">100%</td>
                <td className="num r muted">—</td>
              </tr>
            </FoldTable>
      </div>
      <details>
        <summary>Component models</summary>
        <FoldTable across={2} style={{ marginTop: 8 }} head={['Model', ['Hit rate', 'r'], ['Closer than guessing', 'r'], ['Telling a rise from a fall', 'r']]}>
              {([['Ensemble', v.ensemble], ['Linear factor (logistic)', v.logistic], ['Historical analogs (k-NN)', v.analogs], ...(v.external ? [['Cross-asset model (on this asset)', v.external] as const] : [])] as const).map(([n, m]) => (
                <tr key={n}><td>{n}</td><td className="num r">{pct(m.accuracy)}</td><td className="num r">{spct(m.brierSkill, 2)}</td><td className="num r">{pct(m.auc)}</td></tr>
              ))}
            </FoldTable>
        <p className="tiny faint" style={{ marginTop: 6 }}>Training rows {v.trainRows.toLocaleString()} · ridge λ {v.lambda.toFixed(1)}</p>
      </details>
    </div>
  )
}

const PERCENTILES = ['p05', 'p10', 'p25', 'p50', 'p75', 'p90', 'p95']

/** How far a level is from the price, and how often the price ends past it. */
const levelHint = (level: number, now: number, side: string, holds?: number) => (level > 0 ? `${spct(level / now - 1)}. About ${past(holds)} end ${side} it` : undefined)

export function RiskTab({ h, report }: { h: HorizonForecast; report: Report }) {
  const { stopLoss, takeProfit } = h.risk
  const seen = h.range?.shown ? h.range : undefined
  const plan = new URLSearchParams({ symbol: report.symbol })
  if (stopLoss > 0) plan.set('stop', stopLoss.toPrecision(6))
  if (takeProfit > 0) plan.set('target', takeProfit.toPrecision(6))
  plan.set('signal', `${h.label}: ${h.signal}`)
  return (
    <div className="stack">
      {(stopLoss > 0 || takeProfit > 0) && (
        <div className="grid grid-4">
          <Stat label="Poor-case price" value={stopLoss > 0 ? price(stopLoss) : '—'} hint={levelHint(stopLoss, report.price, 'below', seen?.lowHolds)} />
          {seen && stopLoss > 0 && <Stat label="It gets there on the way" value={pct(seen.touchLow, 0)} hint={`of the time, since ${seen.from.slice(0, 4)}`} />}
          <Stat label="Good-case price" value={takeProfit > 0 ? price(takeProfit) : '—'} hint={levelHint(takeProfit, report.price, 'above', seen?.highHolds)} />
          {seen && takeProfit > 0 && <Stat label="It gets there on the way" value={pct(seen.touchHigh, 0)} hint={`of the time, since ${seen.from.slice(0, 4)}`} />}
        </div>
      )}
      {seen && stopLoss > 0 && (
        <p className="asset-stops">
          <b>A price is touched more often than it’s ended past.</b> Selling at the poor case the moment it’s touched would have sold {pct(seen.touchLow, 0)} of the time, while only {pct(seen.below, 0)} ended below it.
          {' '}{seen.slipped >= 0.005
            ? `And a stop order can fill below its price: ${pct(seen.slipped, 0)} of those times the day opened at least a tenth further down.`
            : 'And a stop order can fill below its price when the market moves fast.'}
        </p>
      )}
      {stopLoss > 0 && stopLoss < report.price && <LossSum fall={1 - stopLoss / report.price} past={past(seen?.lowHolds)} />}
      {h.vol && <p className="small muted">{h.vol.note}</p>}
      <div className="row"><Link className="btn" to={`/journal?${plan}`}>{stopLoss > 0 ? 'Record a paper trade with these levels →' : 'Record a paper trade →'}</Link></div>
      {!hasRange(h) ? <p className="small muted">{noRange(h)}</p> : (
        <>
          <FoldTable head={['Share that end below', ...PERCENTILES.map((k): Column => [`${Number(k.slice(1))}%`, 'r'])]}>
            <tr><td className="muted">Return</td>{PERCENTILES.map((k) => <td key={k} className={`num r ${tone(h.returnRange[k])}`}>{spct(h.returnRange[k])}</td>)}</tr>
            <tr><td className="muted">Price</td>{PERCENTILES.map((k) => <td key={k} className="num r">{price(h.priceTargets[k])}</td>)}</tr>
          </FoldTable>
          {h.range && <p className="small muted">{h.range.note}</p>}
        </>
      )}
    </div>
  )
}

/** What a poor case would cost the person, from an amount they type. It starts empty: any figure of ours would read as advice on how much to buy. */
export function LossSum({ fall, past }: { fall: number; past: string }) {
  const [text, setText] = useState('')
  const amount = Number(text.replace(/[\s,]/g, ''))
  const sum = (x: number) => x.toLocaleString('en-GB', { maximumFractionDigits: x < 100 ? 2 : 0 })
  return (
    <div className="asset-loss">
      <label>If you had <input value={text} onChange={(e) => setText(e.target.value)} inputMode="decimal" placeholder="your amount" autoComplete="off" aria-label="An amount you hold, in any currency" /> in it,</label>{' '}
      <span role="status">{amount > 0 ? <>ending at the poor case would lose you <b>{sum(amount * fall)}</b>. About {past} end lower still.</> : text ? 'type the amount as a number.' : 'what would a poor case lose you?'}</span>
    </div>
  )
}

export function EvidencePanel({ report }: { report: Report }) {
  const keys = report.horizons.filter((h) => h.available).map((h) => h.key)
  if (!report.evidence || report.evidence.length === 0) return null
  return (
    <Panel title="Historical evidence: when this asset was in today's situation before" sub="Each row is a condition that is true today. Compare what happened next with an ordinary day. These are raw counts from this asset's own history, not model output.">
      <FoldTable across={2} head={['Condition true today', ...keys.map((k): Column => [`${k}: up-rate (vs normal) · avg move`, 'r'])]}>
            {report.evidence.map((e) => (
              <tr key={e.condition}>
                <td>{e.condition}{e.note && <div className="tiny faint">{e.note}</div>}</td>
                {keys.map((k) => {
                  const o = e.byHorizon[k]
                  if (!o) return <td key={k} className="r faint">—</td>
                  const edge = o.upRate - o.allUpRate
                  return (
                    <td key={k} className="num r small">
                      <span className={tone(edge)}>{pct(o.upRate, 0)}</span> <span className="faint">({pct(o.allUpRate, 0)})</span> · <span className={tone(o.avgReturn)}>{spct(o.avgReturn)}</span>
                      <div className="tiny faint">n={o.n.toLocaleString()}</div>
                    </td>
                  )
                })}
              </tr>
            ))}
          </FoldTable>
    </Panel>
  )
}

export function CrossAssetDrivers({ ca }: { ca: NonNullable<HorizonForecast['crossAsset']> }) {
  const max = Math.max(0.005, ...(ca.drivers ?? []).map((d) => Math.abs(d.probImpact)))
  return (
    <div style={{ marginTop: 20 }}>
      <h3>
        Cross-asset model: {pct(ca.p)}{' '}
        {ca.used ? <span className="badge up">in the blend</span> : <span className="badge none" title="It joins the forecast only once it has beaten guessing on prices it hadn’t seen">not used: no proven skill yet</span>}
      </h3>
      <p className="small muted" style={{ margin: '4px 0 10px' }}>
        Trained on {ca.assets} {ca.pool} assets{ca.inSample ? ' (including this one)' : ''}. Inputs are measured relative to each asset's own
        last two years, so the model learns patterns that hold across many assets. Tested on days it hadn’t seen, {ca.testFrom} to {ca.testTo}, it was right{' '}
        {pct(ca.overall.accuracy)} of the time, against {pct(ca.overall.baseAccuracy)} for guessing
        {ca.onAsset ? `; on this asset, ${pct(ca.onAsset.accuracy)} of ${ca.onAsset.n.toLocaleString()} forecasts` : ''}.
      </p>
      {(ca.drivers ?? []).slice(0, 10).map((d) => {
        const w = (Math.abs(d.probImpact) / max) * 50
        const pos = d.probImpact >= 0
        return (
          <div key={d.key} className="driver" style={{ cursor: 'default' }}>
            <div className="lbl">{d.label}<span className="grp">{d.z >= 0 ? '+' : ''}{d.z.toFixed(1)}σ vs its own history</span></div>
            <div className="track"><div className="axis" /><div className="bar" style={{ left: pos ? '50%' : `${50 - w}%`, width: `${w}%`, background: pos ? 'var(--up)' : 'var(--down)' }} /></div>
            <div className={`num small ${pos ? 'up' : 'down'}`} style={{ textAlign: 'right' }}>{pp(d.probImpact, Math.abs(d.probImpact) < 0.001 ? 2 : 1)}</div>
          </div>
        )
      })}
    </div>
  )
}

export function EarningsPanel({ report }: { report: Report }) {
  const e = report.earnings!
  if (!e.covered) return null
  const timing = (t: string) => (t === 'pre' ? 'before open' : t === 'after' ? 'after close' : 'time n/a')
  return (
    <Panel title="Earnings" sub={e.note || (e.coveredFrom ? `Reports since ${e.coveredFrom} from the Nasdaq earnings calendar` : '')}>
      <div className="stack">
        <div className="grid grid-4">
          <Stat label="Next report" value={e.next ? `${e.next.estimated ? 'about ' : ''}${e.next.date}` : '—'} hint={e.next?.estimated ? (e.next.planned ? `expected by Alpha Vantage, listed on ${e.next.listedOn}` : e.next.listedOn ? `listed on ${e.next.listedOn}, not checked since` : 'our estimate, from last year’s date') : e.next ? `${timing(e.next.time)} · ${e.next.barsAway} trading day${e.next.barsAway === 1 ? '' : 's'} away${e.next.epsForecast != null ? ` · EPS est. $${e.next.epsForecast.toFixed(2)}` : ''}` : e.checkedTo ? `none listed up to ${e.checkedTo}` : 'we couldn’t check'} />
          <Stat label="Typical earnings move" value={e.reactions ? `±${pct(e.avgAbsMove)}` : '—'} hint={e.reactions ? `vs ±${pct(e.normalMove, 2)} on a normal day · ${e.reactions} reports` : ''} />
          <Stat label="Beat rate" value={e.reactions ? pct(e.beatRate, 0) : '—'} hint="share of reports above consensus EPS" />
          <Stat label="Drift after beat / miss" value={e.driftBeat != null || e.driftMiss != null ? `${spct(e.driftBeat)} / ${spct(e.driftMiss)}` : '—'} hint="average 20-day move after the reaction" />
        </div>
        {e.history.length > 0 && (
          <FoldTable head={['Date', 'Timing', ['EPS', 'r'], ['Consensus', 'r'], ['Surprise', 'r'], ['Price reaction', 'r'], ['Next 20 days', 'r']]}>
                {e.history.map((x) => (
                  <tr key={x.date}>
                    <td className="mono">{x.date}</td>
                    <td className="small muted">{timing(x.time)}</td>
                    <td className="num r">{x.eps != null ? x.eps.toFixed(2) : '—'}</td>
                    <td className="num r muted">{x.forecast != null ? x.forecast.toFixed(2) : '—'}</td>
                    <td className={`num r ${tone(x.surprisePct ?? 0)}`}>{x.surprisePct != null ? `${x.surprisePct >= 0 ? '+' : ''}${x.surprisePct.toFixed(1)}%` : '—'}</td>
                    <td className={`num r ${tone(x.reaction)}`}>{spct(x.reaction)}</td>
                    <td className={`num r ${tone(x.drift20 ?? 0)}`}>{spct(x.drift20)}</td>
                  </tr>
                ))}
              </FoldTable>
        )}
      </div>
    </Panel>
  )
}

export function OptionsPanel({ report }: { report: Report }) {
  const exps = report.options ?? []
  return (
    <Panel title="Options market" sub="What option prices say about the size of the move ahead (direction-neutral). From today's at-the-money straddles: call + put at the strike nearest the price. A live snapshot only, so it is not a model input.">
      <FoldTable across={2} style={{ maxHeight: 340, overflowY: 'auto' }} head={['Expiry', ['Strike', 'r'], ['Straddle', 'r'], ['Expected move (±)', 'r'], ['Implied volatility', 'r']]}>
            {exps.map((e) => (
              <tr key={e.date}>
                <td className="mono">{e.date}</td>
                <td className="num r">{price(e.strike)}</td>
                <td className="num r">{price(e.straddle)}</td>
                <td className="num r">{pct(e.impliedMove)}</td>
                <td className="num r">{pct(e.impliedVol, 0)}</td>
              </tr>
            ))}
          </FoldTable>
      <p className="tiny faint" style={{ marginTop: 6 }}>A jump in expected move around a date usually marks an event the market is pricing, most often earnings.</p>
    </Panel>
  )
}
