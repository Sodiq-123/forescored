import { useState } from 'react'
import { Link } from 'react-router-dom'
import type { ScanItem, ScanResult } from '../api'
import { Move } from '../forecasts/Figures'
import { fmtDate, pct, verdict } from '../format'
import { H_AHEAD } from '../pages/universes'
import { assetName } from './names'

/** One asset at a time: does its own model say up or down, and has that model earned it? */
export function ScanEvidence({ scan }: { scan: ScanResult }) {
  const [all, setAll] = useState(false)
  const buys = scan.buys ?? [], avoid = scan.avoid ?? [], rest = scan.noEdge ?? [], found = [...buys, ...avoid]
  const ahead = H_AHEAD[scan.horizon] ?? scan.horizon
  return (
    <>
      <p className="ideas-lead">
        {found.length === 0 ? <>None of the {scan.scanned} assets has a tested edge pointing up or down for {ahead}. Sitting out is a valid position.</> : (
          <>{buys.length > 0 && <>{buys.length} {buys.length === 1 ? 'asset has' : 'assets have'} a tested edge pointing up for {ahead}. </>}{avoid.length > 0 && <>{avoid.length} {avoid.length === 1 ? 'has' : 'have'} one pointing down.</>}</>
        )}{' '}
        <span className="soft">We check each asset’s own model, and correct for testing so many at once. Scanned {fmtDate(scan.finishedAt)}.</span>
      </p>
      {found.length > 0 && <ul className="ideas-scanned large">{found.map((it) => <Scanned key={it.symbol} it={it} />)}</ul>}
      {rest.length > 0 && <button className="txt ideas-toggle" onClick={() => setAll(!all)} aria-expanded={all}>{all ? 'Hide the rest' : found.length ? `Show the other ${rest.length}` : `Show all ${rest.length}`}</button>}
      {all && <ul className="ideas-scanned">{rest.map((it) => <Scanned key={it.symbol} it={it} />)}</ul>}
      {scan.failed && scan.failed.length > 0 && <p className="sm soft ideas-text">{scan.failed.length} couldn’t be checked: {scan.failed.map((f) => f.symbol).join(', ')}</p>}
    </>
  )
}

function Scanned({ it }: { it: ScanItem }) {
  return (
    <li>
      <Link to={`/asset/${encodeURIComponent(it.symbol)}`}>{assetName(it.name, it.symbol)}</Link>
      <span className="soft">{verdict(it.signal, it.status).text}</span>
      <span>{pct(it.pUp, 0)} <span className="sm soft">chance up</span></span>
      <span><Move percent={it.expectedReturn * 100} /> <span className="sm soft">expected</span></span>
    </li>
  )
}
