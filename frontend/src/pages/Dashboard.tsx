import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { api, track, type Status, type TodayRow, type WatchItem } from '../api'
import { Loading, SearchBox } from '../components'
import { lastEnd } from '../forecasts/runOut'
import { fromToday } from '../forecasts/subject'
import { useLatest, useNow } from '../hooks'
import { useWidth } from '../kit/big'
import type { SearchPick } from '../search'
import { useMe } from '../session'
import { useViewport } from '../stage/hooks'
import { Coins, type WatchedCoin } from '../watch/Coins'
import { Funnel } from '../watch/Funnel'
import { Name } from '../watch/Name'
import { following } from '../watch/say'
import '../watch/watch.css'

const VIEWS: [string, string][] = [['1d', 'Day'], ['1w', 'Week'], ['1m', 'Month'], ['1y', 'Year'], ['all', 'All']]
const LONG: Record<string, string> = { '1d': 'a day', '1w': 'a week', '1m': 'a month', '1y': 'a year' }
const STARTERS: [string, string][] = [['AAPL', 'Apple'], ['BTC-USD', 'Bitcoin'], ['SPY', 'SPY']]
const NARROW = 960 // px, as in watch.css: below it the drawing opens under a name
const STALE = 16 // hours

export default function Dashboard({ status }: { status: Status | null }) {
  const [items, setItems] = useState<WatchItem[] | null>(null)
  const [rows, setRows] = useState<TodayRow[] | null>(null) // the same assets, with their prices and ranges
  const [coins, setCoins] = useState<WatchedCoin[] | null>(null)
  const [err, setErr] = useState('')
  const [loadErr, setLoadErr] = useState('')
  const [busy, setBusy] = useState<Record<string, boolean>>({})
  const now = useNow()
  const me = useMe()
  const { settings } = me
  const isAdmin = me.user.role === 'admin'
  const [view, setView] = useState<string>(settings.detail === 'full' ? 'all' : settings.horizon || '1m')
  const [chosen, setChosen] = useState<string | null>(null) // null: nobody has chosen; '': closed

  const latestItems = useLatest(), latestRows = useLatest(), latestCoins = useLatest()
  const load = useCallback(() => {
    latestItems(api.watchlist(), (x) => { setItems(x); setLoadErr('') }, (e) => setLoadErr(e.message))
    latestRows(api.today(), (d) => setRows((old) => (JSON.stringify(old) === JSON.stringify(d.rows) ? old : d.rows)), (e) => setLoadErr(e.message))
    latestCoins(api.watchTokens(), setCoins, (e) => setLoadErr(e.message))
  }, [latestItems, latestRows, latestCoins])
  useEffect(() => {
    load()
    const id = setInterval(load, 30000)
    return () => clearInterval(id)
  }, [load])

  const working = (id: string, on: boolean) => setBusy((b) => ({ ...b, [id]: on }))
  const remove = (id: string) => api.removeWatch(id).then(load).catch((e) => setErr((e as Error).message))
  const refresh = async (symbol: string) => {
    working(symbol, true)
    setErr('')
    try {
      await api.runReport(symbol, true, true)
      load()
    } catch (e) {
      setErr(`${symbol}: ${(e as Error).message}`)
    } finally {
      working(symbol, false)
    }
  }
  const check = async (address: string) => {
    working(address, true)
    setErr('')
    await api.token(address, true).catch((e) => setErr((e as Error).message))
    working(address, false)
    load()
  }
  const add = async (p: SearchPick) => {
    setErr('')
    try {
      if (p.kind === 'asset') {
        await api.addWatch(p.symbol)
        setChosen(p.symbol)
        load()
        refresh(p.symbol)
        return
      }
      if (p.kind === 'coin') return // coins on other blockchains open in Research, not the watchlist
      const res = await api.addWatch(p.address)
      const address = res.address ?? p.address
      working(address, true)
      load()
      await api.token(address).catch(() => {}) // first safety check
      working(address, false)
      load()
    } catch (e) {
      setErr((e as Error).message)
    }
  }

  const { width: screen, phone } = useViewport()
  const narrow = screen <= NARROW
  const height = useWallHeight()
  const ended = lastEnd((rows ?? []).flatMap((r) => r.ranges), now)
  const subjects = useMemo(() => new Map((rows ?? []).filter((r) => r.analysed).map((r) => [r.symbol, fromToday(r, ended)])), [rows, ended])
  const first = items?.find((it) => subjects.has(it.symbol))?.symbol
  const shown = chosen == null || (chosen && !items?.some((it) => it.symbol === chosen)) ? first : chosen
  const [says, soft] = items && coins ? following(items, coins.length, now.getTime()) : ['Watchlist', '']
  const empty = items?.length === 0 && coins?.length === 0
  const nothing = busy[shown ?? ''] ? 'Working on its first forecast…' : 'No forecast yet. It needs at least 300 days of prices, and about 1,090 for a chance up or down.'

  return (
    <>
      <div className={`sky${empty ? ' watch-empty' : ''}`}>
        <div className="wrap opening watch-top">
          <h1>{says} <span className="soft">{soft}</span></h1>
          <div className="watch-add">
            <SearchBox onPick={add} placeholder={settings.showTokens ? 'Add a stock, crypto or meme coin' : 'Add a stock, fund or crypto'} />
            {status?.scheduler && <p className="sm soft">Everything here is analysed again at {status.scheduler.times.join(' and ')}.</p>}
            {empty && <p className="watch-starters">Or start with {STARTERS.map(([symbol, name], i) => <span key={symbol}>{i > 0 && (i === STARTERS.length - 1 ? ' or ' : ', ')}<button className="txt" aria-label={`Add ${name}`} onClick={() => add({ kind: 'asset', symbol })}>{name}</button></span>)}.</p>}
          </div>
        </div>
      </div>
      <Notices err={err || loadErr} items={items} status={status} now={now.getTime()} isAdmin={isAdmin} onErr={setErr} />
      {!items ? !loadErr && <Loading label="Loading your watchlist…" /> : items.length > 0 && (
        <div className="watch">
          <section className="watch-side" aria-labelledby="watch-names">
            <div className="watch-head">
              <h2 id="watch-names" className="sm soft">{view === 'all' ? 'Chance each ends higher' : `For ${LONG[view]} ahead`}</h2>
              <div className="switch" role="group" aria-label="How far ahead">
                {VIEWS.map(([k, l]) => <button key={k} aria-pressed={view === k} data-label={l} onClick={() => { setView(k); track('view', k) }}>{l}</button>)}
              </div>
            </div>
            <Names>
              {(width) => items.map((it) => {
                const on = shown === it.symbol
                return (
                  <Name key={it.symbol} it={it} now={now.getTime()} view={view} width={width} narrow={narrow} on={on} busy={!!busy[it.symbol]}
                    onChoose={() => setChosen(narrow && on ? '' : it.symbol)} onRefresh={() => refresh(it.symbol)} onRemove={() => remove(it.symbol)}>
                    {narrow && on && <div className="night"><Funnel subject={subjects.get(it.symbol)} view={view} height={phone ? 360 : 440} message={nothing} /></div>}
                  </Name>
                )
              })}
            </Names>
            <p className="sm soft watch-legend">
              ✓ passed its test, ◐ weak evidence, ○ not proven. Only ✓ beat guessing on past prices by more than luck explains, and even that is no promise. Your own horizon is {LONG[settings.horizon] ?? 'a month'}. <Link to="/methodology">How it works</Link>
            </p>
          </section>
          {!narrow && (
            <aside className="night watch-wall" aria-label="Forecasts for the chosen asset">
              {rows && <Funnel subject={subjects.get(shown ?? '')} view={view} height={height} message={nothing} />}
            </aside>
          )}
        </div>
      )}
      {coins && coins.length > 0 && <Coins coins={coins} busy={busy} onCheck={check} onRemove={remove} />}
      {settings.tips?.length > 0 && (
        <section className="wrap watch-tips">
          <h2 className="section-title">For you</h2>
          <ul className="plain-list">{settings.tips.map((t) => <li key={t}>{t}</li>)}</ul>
          <p className="sm soft">From your answers. <Link to="/about-you">Change them</Link></p>
        </section>
      )}
    </>
  )
}

/** The list, which tells its names how wide they may be. */
function Names({ children }: { children: (width: number) => ReactNode }) {
  const [ref, width] = useWidth<HTMLUListElement>()
  return <ul className="plain-list" ref={ref}>{children(width)}</ul>
}

/** The wall fills the window; the drawing gets what its heading and footnote leave. */
function useWallHeight() {
  const [height, setHeight] = useState(() => window.innerHeight)
  useEffect(() => {
    const measure = () => { if (window.innerHeight > 200) setHeight(window.innerHeight) }
    window.addEventListener('resize', measure)
    return () => window.removeEventListener('resize', measure)
  }, [])
  return Math.max(360, Math.min(900, height) - 170)
}

function Notices({ err, items, status, now, isAdmin, onErr }: { err: string; items: WatchItem[] | null; status: Status | null; now: number; isAdmin: boolean; onErr: (e: string) => void }) {
  const sched = status?.scheduler
  const newest = (items ?? []).reduce((t, it) => Math.max(t, it.generatedAt ? Date.parse(it.generatedAt) : 0), 0)
  const hours = newest ? (now - newest) / 3600000 : 0
  const next = sched?.nextRun ? new Date(sched.nextRun) : null
  const when = (d: Date) => `${d.toDateString() === new Date(now).toDateString() ? 'today' : d.toLocaleDateString(undefined, { weekday: 'long' })} at ${d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })}`
  const stale = hours > STALE, failed = isAdmin && sched?.lastErr
  if (!err && !stale && !failed) return null
  return (
    <div className="wrap watch-notices">
      {err && <p role="alert">{err}</p>}
      {stale && (
        <p>
          <b>These forecasts are {hours >= 36 ? `${Math.round(hours / 24)} days` : `${Math.round(hours)} hours`} old</b> <span className="soft">({new Date(newest).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}).{next && ` The next update is ${when(next)}.`}</span>{' '}
          {isAdmin && <button className="txt" disabled={sched?.running} onClick={() => api.runAll(false).then(() => onErr('')).catch((e) => onErr((e as Error).message))}>{sched?.running ? 'Running…' : 'Run all now'}</button>}
        </p>
      )}
      {failed && <p><b>The last scheduled run had trouble.</b> {sched.lastErr}</p>}
    </div>
  )
}
