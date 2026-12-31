import { useState, type ReactNode } from 'react'
import type { RankModel } from '../api'
import { pct, price, spct } from '../format'
import { H_PER } from '../pages/universes'
import { Growth } from './Growth'
import { itemsOf } from './ideas'

export interface Fact { value: ReactNode; label: string; hint?: string }
/** Figures set large, side by side, without boxes. */
export function Facts({ facts }: { facts: Fact[] }) {
  return <dl className="ideas-facts">{facts.map((f) => <div key={f.label}><dt>{f.label}</dt><dd><b>{f.value}</b>{f.hint && <span className="sm soft">{f.hint}</span>}</dd></div>)}</dl>
}

/** How the ranking did on years it hadn't seen. */
export function RankingRecord({ m }: { m: RankModel }) {
  const [open, setOpen] = useState(false)
  const v = m.validation, s = v.strategy, per = H_PER[m.horizon] ?? 'period', items = itemsOf(m.universe)
  return (
    <div className="ideas-record">
      <h3 className="section-title">How well has this ranking worked?</h3>
      {s.equity && s.bench && <Growth picked={s.equity} all={s.bench} dates={s.dates ?? []} names={['Its top fifth', `All ${items}`]} />}
      <p className="sm soft ideas-text">
        What 1 would have grown into, buying the top fifth again every {per}, after costs of {pct(s.costPerTrade, 1)} a trade.
        {s.breakEvenCost != null && s.breakEvenCost > 0 && <> Costs above <b>{pct(s.breakEvenCost, 2)} a trade</b> would use up the edge.</>}
      </p>
      <button className="txt ideas-toggle" onClick={() => setOpen(!open)} aria-expanded={open}>{open ? 'Hide the test record' : 'Show the full test record'}</button>
      {open && (
        <div className="ideas-full">
          <p className="ideas-text">{v.statusNote}</p>
          <Facts facts={[
            { label: 'Top fifth against the group', value: spct(v.topExcess, 2), hint: `a ${per}. Bottom fifth ${spct(v.botExcess, 2)}` },
            { label: 'Top fifth, a year', value: spct(s.cagr), hint: `whole group ${spct(s.benchCagr)}` },
            { label: 'Picks that beat the middle', value: pct(v.hitRate), hint: `of ${v.rows.toLocaleString()} forecasts, ${v.testFrom} to ${v.testTo}` },
            { label: 'Rank correlation (IC)', value: v.meanIc.toFixed(3), hint: `t-stat ${v.icTStat.toFixed(2)} over ${v.periods} periods. Above 0 ${pct(v.icHitRate, 0)} of the time` },
            { label: 'Worst fall', value: pct(s.maxDrawdown, 0), hint: `whole group ${pct(s.benchMaxDrawdown, 0)}` },
            { label: 'Sharpe ratio', value: s.sharpe.toFixed(2), hint: `whole group ${s.benchSharpe.toFixed(2)}. ${pct(s.turnover, 0)} of the basket changes each time` },
          ]} />
          {(v.deciles?.length ?? 0) > 0 && <Tenths tenths={v.deciles!} />}
          {(v.topAlpha !== undefined || v.components) && (
            <p className="sm soft ideas-text">
              {v.topAlpha !== undefined && <>With market exposure removed, the top fifth’s edge was {spct(v.topAlpha, 2)} a {per} (average beta {v.topBeta?.toFixed(2)}). </>}
              {v.components && <>Rank correlation by model: {Object.entries(v.components).map(([k, c]) => `${k === 'gbm' ? 'boosted trees' : k} ${c.meanIc.toFixed(3)} (t ${c.icTStat.toFixed(1)})`).join(', ')}.</>}
            </p>
          )}
          <p className="sm soft ideas-text">Prices: {(m.live ?? []).slice(0, 3).map((x) => `${x.symbol} ${price(x.price)}`).join(', ')}…</p>
        </div>
      )}
    </div>
  )
}

/** Does a higher place mean a higher return? A working ranking climbs from left to right. */
function Tenths({ tenths }: { tenths: { decile: number; avgExcess: number; n: number }[] }) {
  const most = Math.max(0.0001, ...tenths.map((t) => Math.abs(t.avgExcess)))
  return (
    <figure className="ideas-tenths">
      <figcaption><h4>Does a higher place mean a higher return?</h4><p className="sm soft">Average return against the group, for each tenth of the order. A working ranking climbs to the right.</p></figcaption>
      <ol>
        {tenths.map((t) => (
          <li key={t.decile} title={`${t.n.toLocaleString()} forecasts`}>
            <span className={t.avgExcess >= 0 ? 'up' : 'down'}><i style={{ height: `${(Math.abs(t.avgExcess) / most) * 100}%` }} /></span>
            <b className="sm">{spct(t.avgExcess, 2)}</b>
          </li>
        ))}
      </ol>
      <p className="sm soft"><span>Least favoured</span><span>Most favoured</span></p>
    </figure>
  )
}
