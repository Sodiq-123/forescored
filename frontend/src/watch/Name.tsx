import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import type { WatchItem } from '../api'
import { Move } from '../forecasts/Figures'
import { ago, money, shortName, verdict } from '../format'
import { fitSize } from '../kit/big'

const HORIZONS: [string, string, string][] = [['1d', 'Day', 'a day'], ['1w', 'Week', 'a week'], ['1m', 'Month', 'a month'], ['1y', 'Year', 'a year']]

interface Props {
  it: WatchItem
  view: string // a horizon, or "all"
  width: number // of the list; 0 until measured
  narrow: boolean // the drawing opens under the name instead of standing beside the list
  on: boolean
  busy: boolean
  onChoose: () => void
  onRefresh: () => void
  onRemove: () => void
  children?: ReactNode // the drawing, when it opens here
}

/** One thing you follow: its name as large as fits, and its figures under it. */
export function Name({ it, view, width, narrow, on, busy, onChoose, onRefresh, onRemove, children }: Props) {
  const name = shortName(it.name, it.symbol)
  const size = width ? Math.max(26, fitSize([name], width - (narrow ? 128 : 170), narrow ? 44 : 64)) : 26
  const h = it.horizons.find((x) => x.key === view)
  return (
    <li className={on ? 'watch-row on' : 'watch-row'} onPointerEnter={(e) => { if (!narrow && e.pointerType === 'mouse') onChoose() }} onFocus={() => { if (!narrow) onChoose() }}>
      <div className="watch-line">
        <h3 style={{ fontSize: size }}>
          {narrow ? <button aria-expanded={on} onClick={onChoose}>{name}</button> : <Link to={`/asset/${encodeURIComponent(it.symbol)}`}>{name}</Link>}
        </h3>
        <p className="watch-price">{it.price != null ? <>{money(it.price, it.currency)}<span className="soft">{it.change1d != null && <Move percent={it.change1d * 100} />}</span></> : <span className="soft">No price yet</span>}</p>
      </div>
      {!it.generatedAt ? <p className="soft watch-chances">{busy ? 'Working on its first forecast…' : 'Not analysed yet. It needs 300 days of prices.'}</p>
        : view === 'all' ? (
          <dl className="watch-chances">
            {HORIZONS.map(([key, label, long]) => {
              const x = it.horizons.find((y) => y.key === key)
              const v = x?.available ? verdict(x.signal, x.status) : null
              return <div key={key}><dt>{label}<span className="vh">: chance it’s higher {long} ahead</span></dt><dd>{v ? <><span aria-hidden="true">{v.mark}</span> {Math.round(x!.pUp * 100)}%<span className="vh"> {v.text}</span></> : <><span aria-hidden="true">–</span><span className="vh">no forecast</span></>}</dd></div>
            })}
          </dl>
        ) : (
          <p className="watch-chances one">{h?.available ? (() => { const v = verdict(h.signal, h.status); return <><b><span aria-hidden="true">{v.mark}</span> {v.text}</b> <span>{Math.round(h.pUp * 100)}% chance it’s higher {HORIZONS.find(([k]) => k === view)?.[2]} ahead</span></> })() : <span className="soft">No forecast this far ahead</span>}</p>
        )}
      <p className="watch-do sm">
        <span className="soft">{it.symbol}{it.generatedAt && `, ${narrow ? '' : 'analysed '}${ago(it.generatedAt)}`}{it.warnings > 0 && <>, <b>{it.warnings} warning{it.warnings > 1 ? 's' : ''}</b></>}</span>
        <button className="txt" disabled={busy} onClick={onRefresh} aria-label={`Analyse ${name} again`}>{busy ? 'Analysing…' : 'Refresh'}</button>
        <button className="txt" onClick={onRemove} aria-label={`Remove ${name}`}>Remove</button>
      </p>
      {children}
    </li>
  )
}
