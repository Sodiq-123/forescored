import { useCallback, useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, track, type Report } from '../api'
import { Loading } from '../components'
import { fullDay, localDate } from '../forecasts/days'
import { money, shortName } from '../format'
import { useLatest } from '../hooks'
import { fitSize, useWidth } from '../kit/big'
import { Dial } from '../replay/Dial'
import { plainDays } from '../replay/dialLayout'
import { ManyDays } from '../replay/ManyDays'
import { Result } from '../replay/Result'
import { daysAgo, openOn, presets } from '../replay/words'
import type { HorizonKey } from '../stage/forecast'
import { useViewport } from '../stage/hooks'
import '../replay/replay.css'

interface Strip { name: string; currency: string; days: string[]; closes: number[] }

/** Pick a past day, read what we'd have written then, and watch the real price run through it. */
export default function Replay() {
  useEffect(() => track('page', 'replay'), [])
  // ?symbol=SPY&date=2025-04-08 opens a replay directly (shareable links).
  const [params, setParams] = useSearchParams()
  const [typed, setTyped] = useState(params.get('symbol') ?? 'AAPL')
  const [day, setDay] = useState(params.get('date') ?? daysAgo(92))
  const [strip, setStrip] = useState<Strip | null>(null)
  const [rep, setRep] = useState<Report | null>(null)
  const [sel, setSel] = useState<HorizonKey>('1m')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const symbol = typed.trim().toUpperCase()
  const latestStrip = useLatest(), latestRun = useLatest()

  // The closes to pick a day on come from the last saved analysis. Without one the strip is just days.
  useEffect(() => {
    const id = setTimeout(() => {
      if (!symbol) return setStrip(null)
      latestStrip(api.latestReport(symbol), (r) => setStrip({ name: shortName(r.name, r.symbol), currency: r.currency, days: r.chart.dates.slice(0, -1), closes: r.chart.close.slice(0, -1) }), () => setStrip(null))
    }, 350)
    return () => clearTimeout(id)
  }, [symbol, latestStrip])
  const days = useMemo(() => plainDays(localDate(new Date())), [])

  const run = useCallback(async (d: string, s: string) => {
    setBusy(true)
    setErr('')
    setDay(d)
    setParams((p) => { p.set('symbol', s); p.set('date', d); return p }, { replace: true })
    await latestRun(api.replay(s, d), (r) => { setRep(r); window.scrollTo({ top: 0 }) }, (e) => setErr(/no provider/i.test(e.message) ? `We couldn’t find prices for ${s} up to that day. Check the symbol, or try a later day.` : e.message))
    setBusy(false)
  }, [setParams, latestRun])
  useEffect(() => {
    const s = params.get('symbol'), d = params.get('date')
    if (s && d) run(d, s.toUpperCase())
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  const again = () => {
    setRep(null)
    setParams((p) => { p.delete('date'); p.delete('tab'); return p }, { replace: true })
  }

  const horizon = rep && openOn(rep, sel)
  return (
    <>
      <div className={busy ? 'night replay2 busy' : 'night replay2'} aria-busy={busy}>
        <div className="wrap opening">
          <BigDay day={rep?.asOf ?? day} />
          {rep ? (
            <p className="lead">What we’d have written about <b>{shortName(rep.name, rep.symbol)}</b> that day, at {money(rep.price, rep.currency)}. <button className="txt" onClick={again}>Pick another day</button></p>
          ) : (
            <p className="lead">Go back to any day, see what we’d have said, and watch what really happened. Every model is rebuilt using only what was known on that day. Replays never count towards the track record.</p>
          )}
        </div>
        {rep && horizon ? <Result rep={rep} horizon={horizon} onHorizon={setSel} /> : (
          <div className="wrap">
            <Dial days={strip?.days ?? days} closes={strip?.closes ?? []} day={day} price={(c) => money(c, strip?.currency)} onPick={setDay} />
            <form className="slabs replay2-set" onSubmit={(e) => { e.preventDefault(); if (symbol && !busy) run(day, symbol) }}>
              <label className="slab"><span>Asset{strip && `: ${strip.name}`}</span><input value={typed} onChange={(e) => setTyped(e.target.value)} placeholder="NVDA, SPY, BTC-USD" autoCapitalize="characters" autoCorrect="off" spellCheck={false} /></label>
              <label className="slab"><span>Day</span><input type="date" required value={day} max={daysAgo(1)} onChange={(e) => e.target.value && setDay(e.target.value)} /></label>
              <button className="slab-go" disabled={busy || !symbol}>{busy ? 'Going back…' : 'Go back to this day'}</button>
            </form>
            {err && <p className="replay2-problem" role="alert"><b>That didn’t work.</b> {err}</p>}
            <p className="replay2-presets"><span className="soft">Or go to</span>{presets().map(([label, d]) => <button key={label} className="txt" disabled={busy || !symbol} onClick={() => run(d, symbol)}>{label}</button>)}</p>
            {busy && <Loading label="Rebuilding the analysis as of that day…" />}
          </div>
        )}
      </div>
      <ManyDays key={symbol} symbol={symbol} />
    </>
  )
}

/** The day itself, as wide as the page. */
function BigDay({ day }: { day: string }) {
  const { fonts, phone } = useViewport()
  const [box, width] = useWidth<HTMLHeadingElement>()
  const text = fullDay(day)
  // Sized for the longest month, so it doesn't jump while the day is dragged.
  const [date, year] = [text.replace(/ \d{4}$/, ''), text.slice(-4)]
  const size = fonts && width ? fitSize(phone ? ['30 September'] : ['30 September 2026'], width, 176) : 60
  return <h1 ref={box} style={{ fontSize: size }}><span className="vh">Replay: </span>{date} <span className="year">{year}</span></h1>
}
