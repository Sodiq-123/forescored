import { useState } from 'react'
import { Link } from 'react-router-dom'
import type { RankItem, RankModel } from '../api'
import { ago, fmtDate, pct } from '../format'
import { H_AHEAD, H_PER } from '../pages/universes'
import { costsEatIt, itemsOf } from './ideas'
import { assetName, phrase, reach, reasons } from './names'
import { RankingRecord } from './RankingRecord'

const FIRST = 8
const went = (x: number) => `${x < 0 ? 'lost' : 'made'} ${pct(Math.abs(x))}`

/** Today's order, and the test behind it. */
export function RankingEvidence({ m }: { m: RankModel }) {
  const [all, setAll] = useState(false)
  const v = m.validation, live = m.live ?? [], items = itemsOf(m.universe), per = H_PER[m.horizon] ?? 'period'
  const wide = reach(live.map((i) => i.pOutperform))
  const basket = `after costs, a basket of them ${went(v.strategy.cagr)} a year, while all ${items} ${went(v.strategy.benchCagr)}`
  const found = v.status === 'validated'
    ? `In testing since ${fmtDate(v.testFrom, { month: 'long', year: 'numeric' })}, the top fifth beat the group by ${pct(v.topExcess, 2)} a ${per}; ${basket}.`
    : v.status === 'weak'
      ? `In testing, the top fifth beat the group by ${pct(v.topExcess, 2)} a ${per}. That isn’t enough to rely on, so this is shown for interest.`
      : 'In testing, its top picks did not beat the rest. Today’s order is shown for interest only; don’t pick from it.'
  return (
    <>
      <p className="ideas-lead">{live.length} {items}, in order of how likely each is to beat the middle one over {H_AHEAD[m.horizon] ?? 'the period'}. {found}</p>
      {v.status === 'validated' && costsEatIt(m) && <p className="ideas-lead ideas-costs"><b>Trading it probably wouldn’t have paid.</b> It chose better than guessing, but its average gain only covers costs up to {pct(v.strategy.breakEvenCost ?? 0, 2)} a trade, and we assume {pct(v.strategy.costPerTrade, 1)}.</p>}
      {live.length === 0 ? <p className="ideas-none">There is no order for today yet.</p> : (
        <>
          <div className="ideas-scale-head sm soft" aria-hidden="true">
            <span />
            <span className="ideas-axis"><span>{Math.round((0.5 - wide) * 100)}%</span><span>50%, a coin toss</span><span>{Math.round((0.5 + wide) * 100)}%</span></span>
          </div>
          <ol className="ideas-order">
            {(all ? live : live.slice(0, FIRST)).map((it, i) => <Place key={it.symbol} it={it} wide={wide} size={i < 3 ? 'first' : i < FIRST ? 'next' : 'rest'} />)}
          </ol>
          <div className="ideas-under">
            <p className="soft">{closeness(live)}</p>
            {live.length > FIRST && <button className="txt" onClick={() => setAll(!all)}>{all ? `Show the first ${FIRST}` : `Show all ${live.length}`}</button>}
          </div>
          <p className="sm soft">Prices from {fmtDate(m.asOf)}. Trained {ago(m.trainedAt)}.</p>
        </>
      )}
      <RankingRecord m={m} />
    </>
  )
}

function closeness(live: RankItem[]) {
  const top = (live[0].pOutperform - 0.5) * 100, last = (0.5 - live[live.length - 1].pOutperform) * 100
  return `First place is ${Math.abs(top).toFixed(1)} points ${top >= 0 ? 'above' : 'below'} a coin toss, and last place ${Math.abs(last).toFixed(1)} ${last >= 0 ? 'below' : 'above'}. Small differences like these only add up over many tries.`
}

function Place({ it, wide, size }: { it: RankItem; wide: number; size: string }) {
  const p = it.pOutperform, at = Math.min(1, Math.max(0, (p - 0.5 + wide) / (2 * wide))) * 100
  const name = assetName(it.name, it.symbol), { helps, hurts } = reasons(it.drivers)
  return (
    <li className={size}>
      <span className="ideas-rank">{it.rank}</span>
      <span className="ideas-name">
        <Link to={`/asset/${encodeURIComponent(it.symbol)}`}>{name}</Link>
        <span className="sm soft">{name === it.symbol ? it.name : it.symbol}</span>
      </span>
      <span className="ideas-chance" aria-hidden="true">
        <i style={{ left: `${Math.min(50, at)}%`, width: `${Math.abs(at - 50)}%` }} /><b style={{ left: `${at}%` }} />
      </span>
      <span className="ideas-value"><span className="vh">Chance of beating the middle: </span>{pct(p)}</span>
      <span className="ideas-why sm soft">
        {helps.length > 0 && <span><b>Lifts it</b> {phrase(helps)}</span>}
        {hurts.length > 0 && <span><b>Lowers it</b> {phrase(hurts)}</span>}
      </span>
    </li>
  )
}
