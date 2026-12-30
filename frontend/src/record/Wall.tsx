import { memo, useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent } from 'react'
import type { PublicForecast } from '../api'
import { shortDay } from '../forecasts/days'
import { Move } from '../forecasts/Figures'
import { EVERYTHING, leaned, matches, saidUp, type Filter } from './marked'
import { assetName, assetTicker } from './names'

const DISTANCES = [['', 'All'], ['1d', 'Day'], ['1w', 'Week'], ['1m', 'Month'], ['1y', 'Year']] as const
const RESULTS = [[undefined, 'Both'], [true, 'Right'], [false, 'Wrong']] as const
const AHEAD: Record<string, [column: string, inWords: string]> = { '1d': ['Day', 'a day'], '1w': ['Week', 'a week'], '1m': ['Month', 'a month'], '1y': ['Year', 'a year'] }
const FIRST = 10, MORE = 50

/** Every call as a word, the wrong ones crossed out, and the same calls as a list. */
export function Wall({ calls }: { calls: PublicForecast[] }) {
  const [by, setBy] = useState<Filter>(EVERYTHING)
  const [over, setOver] = useState(-1) // the word under the pointer
  const [kept, setKept] = useState(-1) // the word that was chosen
  const [rows, setRows] = useState(FIRST)
  const [found, setFound] = useState<{ row: number } | null>(null) // the row to go to; a new object each time, to go there again
  const wall = useRef<HTMLDivElement>(null)
  const list = useRef<HTMLTableSectionElement>(null)

  const shown = useMemo(() => calls.filter((f) => matches(f, by)), [calls, by])
  const newest = useMemo(() => [...shown].reverse(), [shown])
  const right = shown.filter((f) => f.right).length
  const on = over >= 0 ? over : kept
  const filter = (next: Partial<Filter>) => {
    setBy({ ...by, ...next })
    setOver(-1)
    setKept(-1)
    setFound(null)
    setRows(FIRST)
  }

  const find = (i: number) => {
    const row = shown.length - 1 - i
    setRows((n) => (row < n ? n : row + 5))
    setFound({ row })
  }
  useEffect(() => {
    const row = found && (list.current?.children[found.row] as HTMLElement | undefined)
    if (!row) return
    row.scrollIntoView({ block: 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
    row.focus({ preventScroll: true })
  }, [found])

  const wordAt = (e: MouseEvent) => {
    const word = (e.target as Element).closest('[data-word]')
    return word ? [...wall.current!.children].indexOf(word) : -1
  }
  const key = (e: KeyboardEvent) => {
    const by = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: 10, ArrowUp: -10 }[e.key]
    if (by) {
      e.preventDefault()
      const from = kept >= 0 ? kept + by : by > 0 ? 0 : shown.length - 1
      const to = Math.max(0, Math.min(shown.length - 1, from))
      setKept(to)
      wall.current!.children[to]?.scrollIntoView({ block: 'nearest' })
    } else if (e.key === 'Enter' && kept >= 0) find(kept)
    else if (e.key === 'Escape') setKept(-1)
  }

  const distances = DISTANCES.filter(([h]) => !h || calls.some((f) => f.horizon === h))
  return (
    <>
      <div className="wall-filters">
        <div className="switch" role="group" aria-label="How far ahead">
          {distances.map(([h, label]) => <button key={h} type="button" data-label={label} aria-pressed={by.horizon === h} onClick={() => filter({ horizon: h })}>{label}</button>)}
        </div>
        <div className="switch" role="group" aria-label="Result">
          {RESULTS.map(([r, label]) => <button key={label} type="button" data-label={label} aria-pressed={by.right === r} onClick={() => filter({ right: r })}>{label}</button>)}
        </div>
        <input type="text" value={by.name} onChange={(e) => filter({ name: e.target.value })} aria-label="Asset name" placeholder="Asset name" autoComplete="off" />
        <span className="soft sm wall-count" aria-live="polite">{shown.length > 0 && `${count(shown.length)}, ${right.toLocaleString()} right${right && right < shown.length ? ` (${((100 * right) / shown.length).toFixed(1)}%)` : ''}`}</span>
      </div>

      <div className="wall-detail" aria-live="polite">
        {shown[on] ? <><Told f={shown[on]} /><button className="txt" onClick={() => find(on)}>Find it in the list</button></>
          : <span className="soft">{!shown.length ? 'Nothing matches those filters.' : matchMedia('(hover: hover)').matches ? 'Point at a word to see the forecast. Click to keep it.' : 'Tap a word to see the forecast.'}</span>}
      </div>

      {shown.length > 0 && (
        <>
          <div className="wall" ref={wall} tabIndex={0} role="group" aria-label="Every marked forecast. Use the arrow keys to read them one by one, and Enter to find one in the list."
            onMouseOver={(e) => { const i = wordAt(e); if (i >= 0) setOver(i) }} onMouseLeave={() => setOver(-1)}
            onClick={(e) => { const i = wordAt(e); if (i >= 0) { setOver(-1); setKept(kept === i ? -1 : i) } }} onKeyDown={key}>
            {shown.map((f, i) => <Word key={i} up={saidUp(f)} right={f.right} on={i === on} />)}
          </div>
          <table className="plain-table wall-list" aria-label="The same forecasts, newest first">
            <thead><tr><th scope="col">Asset</th><th scope="col" className="wide">Ahead</th><th scope="col" className="wide">Made</th><th scope="col">Marked</th><th scope="col">We said</th><th scope="col" className="r">What it did</th></tr></thead>
            <tbody ref={list}>{newest.slice(0, rows).map((f, i) => <Row key={i} f={f} on={i === found?.row} />)}</tbody>
          </table>
        </>
      )}
      {!shown.length ? <p className="wall-more"><button className="txt" onClick={() => filter(EVERYTHING)}>Clear the filters</button></p>
        : rows < shown.length && <p className="wall-more"><button className="txt" onClick={() => setRows(rows + MORE)}>Show {Math.min(MORE, shown.length - rows)} more</button></p>}
    </>
  )
}

const count = (n: number) => `${n.toLocaleString()} ${n === 1 ? 'forecast' : 'forecasts'}`

/** Hundreds of these: only the two that change are drawn again. A space after each lets the line wrap. */
const Word = memo(function Word({ up, right, on }: { up: boolean; right: boolean; on: boolean }) {
  const word = up ? 'Up' : 'Down'
  return <><span data-word className={on ? 'on' : undefined}>{right ? word : <s>{word}</s>}</span>{' '}</>
})

const did = (r: number) => (Math.abs(100 * r).toFixed(1) === '0.0' ? 'flat' : `${r < 0 ? 'down' : 'up'} ${Math.abs(100 * r).toFixed(1)}%`)

function Told({ f }: { f: PublicForecast }) {
  const ticker = assetTicker(f.symbol)
  return <span><b>{assetName(f.symbol)}</b>{ticker && ` (${ticker})`}, {AHEAD[f.horizon]?.[1] ?? f.horizon} ahead, made {shortDay(f.madeOn)}. We said {saidUp(f) ? 'up' : 'down'}, {leaned(f)}. By {shortDay(f.scoredOn)} it was {did(f.return)}. {f.right ? 'Right.' : 'Wrong.'}</span>
}

function Row({ f, on }: { f: PublicForecast; on: boolean }) {
  const ticker = assetTicker(f.symbol), said = `${saidUp(f) ? 'Up' : 'Down'}, ${leaned(f)}`
  return (
    <tr className={on ? 'on' : undefined} tabIndex={-1}>
      <th scope="row">{assetName(f.symbol)}{ticker && <span className="soft wide-only"> {ticker}</span>}</th>
      <td className="wide">{AHEAD[f.horizon]?.[0] ?? f.horizon}</td>
      <td className="wide">{shortDay(f.madeOn)}</td>
      <td>{shortDay(f.scoredOn)}</td>
      <td>{f.right ? said : <><s>{said}</s><span className="vh"> wrong</span></>}</td>
      <td className="r"><Move percent={100 * f.return} /></td>
    </tr>
  )
}
