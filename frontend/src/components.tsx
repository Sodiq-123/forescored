import { Fragment, useId, useRef, useState, type InputHTMLAttributes, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import type { Driver } from './api'
import { isTokenAddress, pct, pp, pressable, signalClass, signalText, statusLabel } from './format'
import { useDismiss } from './hooks'
import { Logo } from './Logo'
import { pagePath, toPick, useSearch, type SearchItem, type SearchPick } from './search'

/** Colour is never the only cue: up and down signals also carry ▲ and ▼. */
export function SignalBadge({ signal, large }: { signal: string; large?: boolean }) {
  const cls = signalClass(signal)
  const shape = cls === 'up' ? '▲ ' : cls === 'down' ? '▼ ' : ''
  return <span className={`badge ${cls} ${large ? 'lg' : ''}`}>{shape}{signalText(signal) || '—'}</span>
}

export function Brand() {
  return <Link to="/" className="brand"><Logo />Forescored</Link>
}

export function StatusBadge({ status }: { status: string }) {
  const cls = status === 'validated' ? 'up' : status === 'weak' ? 'hold' : 'none'
  return (
    <span className={`badge ${cls}`} title="Out-of-sample validation status for this asset and horizon">
      <span className="dot" />
      {statusLabel[status] ?? status}
    </span>
  )
}

/** Horizontal probability bar: fill from 50% toward p, with the base rate marked. */
export function ProbBar({ p, base }: { p: number; base?: number }) {
  const left = Math.min(p, 0.5) * 100
  const width = Math.abs(p - 0.5) * 100
  return (
    <div className="probbar" title={`P(up) ${pct(p)}${base != null ? ` · base rate ${pct(base)}` : ''}`}>
      <div className="fill" style={{ left: `${left}%`, width: `${width}%`, background: p >= 0.5 ? 'var(--up)' : 'var(--down)' }} />
      <div className="mid" />
      {base != null && <div className="base" style={{ left: `calc(${base * 100}% - 1px)` }} />}
    </div>
  )
}

export function Panel({ title, sub, actions, children, pad = true }: { title: ReactNode; sub?: ReactNode; actions?: ReactNode; children: ReactNode; pad?: boolean }) {
  return (
    <section className="panel">
      <div className="panel-head">
        <div>
          <h2>{title}</h2>
          {sub && <div className="sub">{sub}</div>}
        </div>
        {actions && <div className="row">{actions}</div>}
      </div>
      {pad ? <div className="panel-body">{children}</div> : children}
    </section>
  )
}

export function Stat({ label, value, hint, tone }: { label: string; value: ReactNode; hint?: ReactNode; tone?: string }) {
  return (
    <div className="stat">
      <span className="label">{label}</span>
      <span className={`value ${tone ?? ''}`}>{value}</span>
      {hint && <span className="hint">{hint}</span>}
    </div>
  )
}

export function Loading({ label }: { label: string }) {
  return (
    <div className="loading-block">
      <span className="spinner" />
      <span>{label}</span>
    </div>
  )
}

/** A price move: ▲ 1.2%, ▼ 3.4%, or a plain 0.0% when it's flat. */
export function Change({ x }: { x?: number }) {
  if (x == null || !Number.isFinite(x)) return null
  if (Math.abs(x) < 0.0005) return <span className="muted">0.0%</span>
  return <span className={x > 0 ? 'up' : 'down'}>{x > 0 ? '▲' : '▼'} {Math.abs(x * 100).toFixed(1)}%</span>
}

/** Search stocks/ETFs/crypto tickers, DEX tokens by name, or paste a token contract address.
 * By default a choice opens its page; with onPick (e.g. the watchlist) it is handed to the caller. */
export function SearchBox({
  placeholder = 'Search AAPL, BTC-USD, a meme coin name, or paste a token address',
  onPick,
  width,
  coins: showCoins,
}: {
  placeholder?: string
  onPick?: (p: SearchPick) => void
  width?: number
  coins?: boolean // also list CoinGecko coins on any blockchain (opens their research)
}) {
  const withCoins = showCoins ?? !onPick
  const [q, setQ] = useState('')
  const [open, setOpen] = useState(false)
  const [hlKey, setHlKey] = useState('') // by key: late results can move a row
  const listId = useId()
  const nav = useNavigate()
  const box = useRef<HTMLDivElement>(null)

  const items = useSearch(q, withCoins, !!onPick)

  useDismiss(box, () => setOpen(false))
  const type = (v: string) => {
    setQ(v)
    setHlKey('')
  }

  const t = q.trim()

  const choose = (p: SearchPick) => {
    if (onPick) onPick(p)
    else nav(pagePath(p))
  }
  const go = (it?: SearchItem) => {
    setOpen(false)
    type('')
    if (!it) {
      if (t) choose({ kind: 'asset', symbol: t.toUpperCase() })
      return
    }
    choose(toPick(it))
  }

  const hl = items.findIndex((i) => i.key === hlKey)
  const move = (to: number) => setHlKey(items[to]?.key ?? '')
  const firstToken = items.findIndex((i) => i.kind === 'token')
  const firstCoin = items.findIndex((i) => i.kind === 'coin')
  return (
    <div className="search" ref={box} style={width ? { width } : undefined}>
      <input
        value={q}
        placeholder={placeholder}
        aria-label={placeholder}
        role="combobox"
        aria-autocomplete="list"
        aria-expanded={open && items.length > 0}
        aria-controls={listId}
        aria-activedescendant={open && hl >= 0 ? `${listId}-${hl}` : undefined}
        autoComplete="off"
        onChange={(e) => {
          type(e.target.value)
          setOpen(true)
        }}
        onFocus={() => setOpen(true)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown') { e.preventDefault(); setOpen(true); move(Math.min(hl + 1, items.length - 1)) }
          if (e.key === 'ArrowUp') { e.preventDefault(); move(hl - 1) }
          if (e.key === 'Tab') setOpen(false)
          if (e.key === 'Enter' && t) go(hl >= 0 ? items[hl] : isTokenAddress(t) ? items[0] : undefined)
        }}
      />
      {open && items.length > 0 && (
        <div className="results" role="listbox" id={listId} aria-label="Search results">
          {items.map((it, i) => (
            <Fragment key={it.key}>
              {i === firstCoin && <div className="search-section" role="presentation">Coins on any blockchain (CoinGecko) · opens research</div>}
              {i === firstToken && !isTokenAddress(t) && <div className="search-section" role="presentation">DEX tokens (Solana · Ethereum · Base)</div>}
              {i === 0 && it.kind === 'asset' && <div className="search-section" role="presentation">Stocks, ETFs, crypto</div>}
              <div id={`${listId}-${i}`} role="option" aria-selected={i === hl} className={i === hl ? 'hl' : ''} onMouseDown={() => go(it)}>
                <span>
                  <strong className="mono">{it.kind === 'asset' ? it.symbol : it.name.split(' · ')[0]}</strong>{' '}
                  <span className="muted">{it.kind === 'asset' ? it.name : it.name.split(' · ').slice(1).join(' · ') || it.name}</span>
                  {it.kind === 'token' && it.badge && <span className="tiny" style={{ display: 'block', color: 'var(--up)' }}>{it.badge}</span>}
                  {it.kind === 'token' && it.warning && (
                    <span className="tiny" style={{ display: 'block', color: /copycat|fake/i.test(it.warning) ? 'var(--down)' : 'var(--hold)' }}>⚠ {it.warning}</span>
                  )}
                </span>
                <span className="faint small">{it.meta}</span>
              </div>
            </Fragment>
          ))}
        </div>
      )}
    </div>
  )
}

export function DriverList({ drivers, limit = 12 }: { drivers: Driver[]; limit?: number }) {
  const [open, setOpen] = useState<string | null>(null)
  const [showAll, setShowAll] = useState(false)
  const shown = showAll ? drivers : drivers.slice(0, limit)
  const maxAbs = Math.max(0.005, ...drivers.map((d) => Math.abs(d.probImpact)))
  return (
    <div>
      {shown.map((d) => {
        const w = (Math.abs(d.probImpact) / maxAbs) * 50
        const pos = d.probImpact >= 0
        return (
          <div key={d.key} className="driver" aria-expanded={open === d.key} {...pressable(() => setOpen(open === d.key ? null : d.key))}>
            <div className="lbl">
              {d.label}
              <span className="grp">
                {d.group} · {d.z >= 0 ? '+' : ''}
                {d.z.toFixed(1)}σ
              </span>
            </div>
            <div className="track">
              <div className="axis" />
              <div
                className="bar"
                style={{ left: pos ? '50%' : `${50 - w}%`, width: `${w}%`, background: pos ? 'var(--up)' : 'var(--down)' }}
              />
            </div>
            <div className={`num r small ${pos ? 'up' : 'down'}`} style={{ textAlign: 'right' }}>
              {pp(d.probImpact, Math.abs(d.probImpact) < 0.001 ? 2 : 1)}
            </div>
            {open === d.key && <div className="text">{d.text}</div>}
          </div>
        )
      })}
      {drivers.length > limit && (
        <button className="ghost small" style={{ marginTop: 10 }} onClick={() => setShowAll(!showAll)}>
          {showAll ? 'Show fewer' : `Show all ${drivers.length} inputs`}
        </button>
      )}
    </div>
  )
}

/** "← Back": returns to the previous page inside the app, or to a sensible
 * parent page when this one was opened directly (bookmark, new tab, link). */
export function BackLink({ fallback, label = 'Back' }: { fallback: string; label?: string }) {
  const nav = useNavigate()
  const inApp = ((window.history.state as { idx?: number } | null)?.idx ?? 0) > 0
  return (
    <button className="txt" style={{ fontSize: 14, alignSelf: 'flex-start' }} onClick={() => (inApp ? nav(-1) : nav(fallback))}>
      ← {label}
    </button>
  )
}

/** A password box with a button to show what's been typed. */
export function PasswordInput(props: Omit<InputHTMLAttributes<HTMLInputElement>, 'type'>) {
  const [shown, setShown] = useState(false)
  return (
    <span className="pw">
      <input {...props} type={shown ? 'text' : 'password'} autoCapitalize="off" autoCorrect="off" spellCheck={false} />
      <button type="button" className="txt" onClick={() => setShown(!shown)} aria-label={shown ? 'Hide password' : 'Show password'}>{shown ? 'Hide' : 'Show'}</button>
    </span>
  )
}
