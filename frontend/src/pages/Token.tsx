import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { api, type TokenFlag, type TokenReport } from '../api'
import { TokenChart } from '../charts'
import { copyText } from '../clipboard'
import { Identity } from '../coin/Identity'
import { coinPrice, mainPool, shortAddress, usd } from '../coin/money'
import { PriceLine } from '../coin/PriceLine'
import { MemeRank, Risk } from '../coin/Risk'
import { Supply } from '../coin/Supply'
import { BackLink, Loading } from '../components'
import { Move } from '../forecasts/Figures'
import { ago, longDate, pct } from '../format'
import { useViewport } from '../stage/hooks'
import '../coin/coin.css'

export default function Token() {
  const { address = '' } = useParams()
  return <TokenPage key={address} address={address} />
}

function TokenPage({ address }: { address: string }) {
  const [rep, setRep] = useState<TokenReport | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const load = useCallback((refresh: boolean) => api.token(address, refresh).then(setRep).catch((e) => setErr((e as Error).message)), [address])
  useEffect(() => { load(false) }, [load])
  const recheck = () => {
    setBusy(true)
    setErr('')
    load(true).finally(() => setBusy(false))
  }

  if (!rep)
    return (
      <div className="sky coin-wait">
        <div className="wrap opening">
          <h1>{err ? 'We couldn’t check this coin.' : 'Checking who owns it…'}</h1>
          {err ? <p className="lead" role="alert">{err} <button className="txt" disabled={busy} onClick={recheck}>Try again</button><br /><span className="soft coin-address">{address}</span></p>
            : <Loading label="Reading the contract, the holders, the trading pools and the price history." />}
        </div>
      </div>
    )

  const name = rep.name.trim(), symbol = rep.symbol.trim()
  const reds = rep.flags.filter((f) => f.level === 'red'), ambers = rep.flags.filter((f) => f.level === 'amber'), greens = rep.flags.filter((f) => f.level === 'green')
  return (
    <>
      <Identity rep={rep} />
      <div className="sky coin-top">
        <div className="wrap">
          <BackLink fallback="/watchlist" />
          <h1>{name}. <span>{rep.verdict.replace(/\.$/, '')}.</span></h1>
          <div className="coin-under">
            <div>
              <p className="coin-now">{coinPrice(rep.priceUsd)} {rep.change.h24 ? <span className="soft"><Move percent={rep.change.h24 * 100} /> in 24h</span> : null}</p>
              <p className="coin-summary">{rep.summary}</p>
            </div>
            <Actions rep={rep} busy={busy} onCheck={recheck} />
          </div>
          {rep.unchecked && rep.unchecked.length > 0 && <Unchecked gaps={rep.unchecked} />}
          {err && <p role="alert" className="coin-lead">{err}</p>}
        </div>
        {rep.holders && rep.holders.length > 0
          ? <Supply holders={rep.holders} symbol={symbol} />
          : <p className="wrap coin-unknown">We couldn’t find out who owns it. Not knowing is itself a reason for care.</p>}
      </div>

      <div className="wrap coin-body">
        <section>
          <h2 className="section-title">{reds.length + ambers.length ? 'What could hurt you' : 'No warning signs in what we could check'}</h2>
          {reds.length + ambers.length > 0 && <ul className="plain-list coin-flags">{[...reds, ...ambers].map((f) => <Flag key={f.title} f={f} />)}</ul>}
          {greens.length > 0 && <Passed flags={greens} not={rep.lookalike && !rep.listing ? symbol : undefined} />}
          {rep.notes?.map((n) => <p key={n} className="soft coin-lead">{n}</p>)}
          <p className="sm soft coin-lead">
            Red is a known way to lose your money: scam mechanics, a few owners, nothing to sell into. Amber is a risk to understand first. Each red adds 25 to the warning score, each amber 8 and each check with no answer 8, which makes {rep.riskScore} out of 100 here{rep.riskScore === 15 && ' (the least a coin can have unless everything was checked)'}. The score counts signs. It isn’t the chance of a scam.
          </p>
        </section>

        {rep.impact && <Selling impact={rep.impact} symbol={symbol} pools={rep.pairs} />}

        <section className="coin-say">
          <h2 className="section-title">We don’t forecast this price.</h2>
          <p>{rep.noForecast.replace(/^No price forecast[:.]\s*/i, '').replace(/^./, (c) => c.toUpperCase())}</p>
        </section>

        <Numbers rep={rep} />
        <History rep={rep} />
        {rep.risk && <Risk r={rep.risk} symbol={symbol} />}
        <MemeRank address={rep.address} symbol={symbol} />
        {rep.holders && rep.holders.length > 0 && <Holders holders={rep.holders} />}
      </div>
    </>
  )
}

function Actions({ rep, busy, onCheck }: { rep: TokenReport; busy: boolean; onCheck: () => void }) {
  const [copied, setCopied] = useState(false)
  return (
    <div className="coin-actions">
      <p>
        <WatchButton address={rep.address} />
        <Link className="txt" to={`/research/${rep.address}`}>Research</Link>
        <Link className="txt" to={`/journal?symbol=${rep.address}&signal=${encodeURIComponent(`Token check: ${rep.verdict} (${rep.riskScore}/100)`)}`}>Paper trade</Link>
        <button className="txt" onClick={onCheck} disabled={busy}>{busy ? 'Checking…' : 'Check again'}</button>
      </p>
      <p className="sm soft">
        {rep.symbol.trim()} on {rep.chainLabel}, checked {ago(rep.fetchedAt)}.{' '}
        <span className="nowrap" title={rep.address}>{shortAddress(rep.address)}</span> <button className="txt" onClick={() => copyText(rep.address).then((ok) => { if (ok) setCopied(true) })}>{copied ? 'Copied' : 'Copy address'}</button>{' '}
        <a href={rep.pairUrl} target="_blank" rel="noreferrer">DexScreener</a>
      </p>
    </div>
  )
}

function WatchButton({ address }: { address: string }) {
  const [state, setState] = useState<'idle' | 'busy' | 'done' | 'failed'>('idle')
  useEffect(() => {
    api.watchTokens().then((ts) => ts.some((t) => t.address === address) && setState('done')).catch(() => {})
  }, [address])
  if (state === 'done') return <span role="status">On your watchlist</span>
  const add = () => {
    setState('busy')
    api.addWatch(address).then(() => setState('done')).catch(() => setState('failed'))
  }
  return <button className="txt" disabled={state === 'busy'} onClick={add}>{state === 'failed' ? 'That didn’t work. Try again' : 'Add to watchlist'}</button>
}

/** Said beside the verdict, because the verdict can only be as good as what was looked at. */
function Unchecked({ gaps }: { gaps: NonNullable<TokenReport['unchecked']> }) {
  return (
    <section className="coin-gaps">
      <h2>What we couldn’t check</h2>
      <ul className="plain-list">{gaps.map((g) => <li key={g.title}><h3>{g.title}</h3><p>{g.detail}</p></li>)}</ul>
    </section>
  )
}

function Selling({ impact: { dex, money, tax, sells }, symbol, pools }: { impact: NonNullable<TokenReport['impact']>; symbol: string; pools: number }) {
  return (
    <section>
      <h2 className="section-title">What selling it would fetch</h2>
      <p className="soft coin-lead">An estimate, from what the largest pool holds: {usd(money)} to pay sellers with, on {dex}. {tax > 0 && `The ${pct(tax, 0)} sell tax is taken off. `}The pool’s own fee isn’t, and comes on top.{pools > 1 && ` Splitting a sale over the ${pools === 2 ? 'other pool' : `${pools - 1} smaller pools`} could do a little better.`} It holds only while the money stays in the pool.</p>
      <dl className="coin-facts coin-sells">
        {sells.map((s) => <div key={s.usd}><dt>Sell ${s.usd.toLocaleString('en-US')} of {symbol}</dt><dd>${s.gets.toLocaleString('en-US', { maximumFractionDigits: s.usd < 1000 ? 2 : 0 })}<small>{s.lost < 0.001 ? 'under 0.1% lost' : `${pct(s.lost)} lost`}</small></dd></div>)}
      </dl>
    </section>
  )
}

const LEVEL = { red: 'Red', amber: 'Amber', green: 'Clean' }

function Flag({ f }: { f: TokenFlag }) {
  return <li className={f.level}><span>{LEVEL[f.level]}<small>{f.area}</small></span><div><h3>{f.title}</h3><p>{f.detail}{f.seen && ` Found on ${longDate(f.seen)}. We couldn’t check again this time.`}</p></div></li>
}

function Passed({ flags, not }: { flags: TokenFlag[]; not?: string }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <button className="txt coin-toggle" onClick={() => setOpen(!open)} aria-expanded={open}>{open ? 'Hide what came back clean' : `${flags.length} check${flags.length === 1 ? '' : 's'} came back clean`}</button>
      {not && <p className="soft coin-lead">None of them makes this the real {not}.</p>}
      {open && <ul className="plain-list coin-flags passed">{flags.map((f) => <Flag key={f.title} f={f} />)}</ul>}
    </>
  )
}

const hoursOrDays = (days: number) => {
  const n = Math.max(1, Math.round(days < 2 ? days * 24 : days))
  return `${n} ${days < 2 ? 'hour' : 'day'}${n === 1 ? '' : 's'}`
}

function Numbers({ rep }: { rep: TokenReport }) {
  const cap = rep.marketCap || rep.fdv, main = mainPool(rep)
  const rows: [string, string, string?][] = [
    ['Market cap', usd(cap), rep.fdv && rep.fdv !== rep.marketCap ? `${usd(rep.fdv)} with every coin counted` : undefined],
    ['Money in the pools', usd(rep.totalLiquidity), cap ? `${pct(rep.totalLiquidity / cap)} of market cap; under about 2% is thin` : `across ${rep.pairs} pools`],
    ['Main pool', usd(main), `on ${rep.dexId}${rep.exit ? `, with ${usd(rep.exit)} of it to pay sellers` : ''}${rep.liquidity > 2 * main ? `. It’s listed at ${usd(rep.liquidity)}, but most of that is ${rep.symbol.trim() || 'the coin'} itself` : ''}; ${rep.pairs} pool${rep.pairs === 1 ? '' : 's'} in all`],
    ['Traded in 24 hours', usd(rep.volume24h), `${rep.buys24h.toLocaleString()} buys, ${rep.sells24h.toLocaleString()} sells`],
    ['Age', rep.ageDays <= 0 ? '–' : rep.ageDays >= 365 ? `${(rep.ageDays / 365).toFixed(1)} years` : hoursOrDays(rep.ageDays), rep.launched && !rep.launched.startsWith('0001') ? `first pool ${rep.launched.slice(0, 10)}` : undefined],
    ['Holders', rep.holderCount ? rep.holderCount.toLocaleString() : '–', undefined],
    ['Ten largest wallets', rep.top10 ? pct(rep.top10, 0) : '–', rep.top10 ? 'of the supply' : 'not known'],
    ['Largest wallet', rep.top1 ? pct(rep.top1) : '–', rep.top1 ? 'pools, locked and burned coins left out' : 'not known'],
  ]
  return (
    <section>
      <h2 className="section-title">The numbers</h2>
      <dl className="coin-facts four">{rows.map(([label, value, more]) => <div key={label}><dt>{label}</dt><dd>{value}{more && <small>{more}</small>}</dd></div>)}</dl>
    </section>
  )
}

function History({ rep }: { rep: TokenReport }) {
  const [candles, setCandles] = useState(false)
  const { phone } = useViewport()
  const h = rep.history
  if (!h) return <section><h2 className="section-title">No price history</h2><p className="soft coin-lead">None is available for this coin.</p></section>
  const moves: [string, number | undefined][] = [['7 days', h.return7d], ['30 days', h.return30d], [`From its high of ${coinPrice(h.high)}`, h.fromHigh]]
  return (
    <section>
      <h2 className="section-title">Where the price has been</h2>
      <p className="soft coin-lead">{h.interval === 'day' ? 'Daily' : 'Hourly'} closes from the main pool, about {hoursOrDays(h.windowDays)}. Free data goes back about six months.</p>
      <div className="coin-history">{candles ? <TokenChart candles={h.candles} /> : <PriceLine candles={h.candles} now={rep.priceUsd} height={phone ? 260 : 400} />}</div>
      <button className="txt coin-toggle" onClick={() => setCandles(!candles)}>{candles ? 'Show the closes only' : 'Show each day’s range and volume'}</button>
      <dl className="coin-facts four">
        {moves.map(([label, x]) => <div key={label}><dt>{label}</dt><dd>{x == null ? '–' : <Move percent={x * 100} />}</dd></div>)}
        <div><dt>Typical day</dt><dd>{pct(h.typicalDayMove, 0)}<small>up or down; {pct(h.annualizedVol, 0)} over a year</small></dd></div>
      </dl>
    </section>
  )
}

function Holders({ holders }: { holders: NonNullable<TokenReport['holders']> }) {
  const [open, setOpen] = useState(false)
  return (
    <section>
      <h2 className="section-title">The largest holders, one by one</h2>
      <p className="soft coin-lead">Pools, locked and burned coins are labelled, and left out of the figures for the largest wallets. An unlabelled wallet could be the team, an exchange or one large owner; a block explorer can often tell you.</p>
      <button className="txt coin-toggle" onClick={() => setOpen(!open)} aria-expanded={open}>{open ? 'Hide them' : `Show ${holders.length}`}</button>
      {open && (
        <table className="plain-table coin-holders">
          <thead><tr><th>Wallet</th><th>What it is</th><th className="r">Share</th></tr></thead>
          <tbody>
            {holders.map((x, i) => <tr key={x.address + i}><th scope="row" title={x.address}>{shortAddress(x.address)}</th><td className="soft">{[x.isPool && 'trading pool', x.locked && 'locked', x.tag].filter(Boolean).join(', ') || 'wallet'}</td><td className="r">{pct(x.percent, 2)}</td></tr>)}
          </tbody>
        </table>
      )}
    </section>
  )
}
