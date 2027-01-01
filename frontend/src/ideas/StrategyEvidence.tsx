import { useState, type CSSProperties } from 'react'
import { Link } from 'react-router-dom'
import type { StrategyResults } from '../api'
import { pct, spct } from '../format'
import { FoldTable } from '../kit/FoldTable'
import { Growth } from './Growth'
import { Facts } from './RankingRecord'

type Results = NonNullable<StrategyResults['results']>
const GROUPS = [['signal', 'The pattern: business stronger, price 20%+ lower'], ['dip_only', 'Price 20%+ lower, business not stronger'], ['all', 'All stocks']] as const

/** "Buy good companies when they're cheap", tested. */
export function ValueEvidence({ r }: { r: Results }) {
  const [open, setOpen] = useState(false)
  const v = r.value!, p = v.portfolio, screen = r.screen ?? []
  return (
    <>
      <p className="ideas-lead">{v.statusNote} <span className="soft">Tested on {v.stocks} stocks that have been in the S&amp;P 500, {v.from.slice(0, 4)} to {v.to.slice(0, 4)}, using only what was known at the time. Companies that failed or were bought are often missing, which makes past results look better than they were.</span></p>
      {p.equity && p.bench && p.dates && <Growth picked={p.equity} all={p.bench} dates={p.dates} names={['The pattern', 'Average stock']} />}
      <Facts facts={[
        { label: 'The pattern, a year', value: spct(p.cagr), hint: `average stock ${spct(p.benchCagr)}, rebalanced monthly` },
        { label: 'Monthly edge', value: spct(p.meanExcess, 2), hint: `t-stat ${p.tStat.toFixed(2)} over ${p.months} months. 2 or more is hard to put down to luck` },
        { label: 'Worst fall', value: pct(p.maxDrawdown, 0), hint: `average stock ${pct(p.benchMaxDrawdown, 0)}` },
        { label: 'Just buying 20% dips, a year', value: spct(v.dipOnly.cagr), hint: `t-stat ${v.dipOnly.tStat.toFixed(2)}` },
      ]} />
      <h3>The rule</h3>
      <p className="ideas-text">Buy when the stock is 20%+ below its 3-year high while 12-month revenue (+5%) and operating profit (+10%) are higher than they were at that high, the company is profitable and debt hasn’t ballooned. {v.stocks} stocks, {(v.groups.signal?.n ?? 0).toLocaleString()} cases.</p>
      <FoldTable plain across={2} label="Results by group" head={['Group', ['Cases', 'r'], ['Against average, 6 months', 'r'], ['12 months', 'r'], ['Beat the average', 'r'], ['Fell another 20%+', 'r']]}>
            {GROUPS.map(([k, label]) => {
              const g = v.groups[k]
              return g && <tr key={k}><th scope="row">{label}</th><td className="r">{g.n.toLocaleString()}</td><td className="r">{spct(g.excess6m)}</td><td className="r">{spct(g.excess12m)}</td><td className="r">{pct(g.hit12m, 0)}</td><td className="r">{pct(g.trap12m, 0)}</td></tr>
            })}
          </FoldTable>
      <p className="sm soft ideas-text">The last two columns are over 12 months. {v.notes?.join(' ')}</p>
      {screen.length > 0 && (
        <>
          <h3>{screen.length} of {r.evaluated} S&amp;P 500 stocks match it today</h3>
          <p className="ideas-text">Candidates only. The test above says how much to trust the pattern, so research each one before acting.</p>
          <button className="txt ideas-toggle" onClick={() => setOpen(!open)} aria-expanded={open}>{open ? 'Hide them' : 'Show them'}</button>
          {open && (
            <FoldTable plain label="Stocks matching the pattern today" head={['Stock', ['From 3-year high', 'r'], ['Revenue since', 'r'], ['Operating profit since', 'r'], ['Free cash flow since', 'r'], ['P/E then → now', 'r']]}>
                  {screen.map((s) => (
                    <tr key={s.symbol}>
                      <th scope="row"><Link to={`/asset/${encodeURIComponent(s.symbol)}`}>{s.symbol}</Link> <span className="sm soft">{s.name}</span></th>
                      <td className="r">{spct(s.cmp.fromPeak)}</td><td className="r">{spct(s.cmp.revenueChange)}</td><td className="r">{spct(s.cmp.opIncomeChange)}</td><td className="r">{spct(s.cmp.fcfChange)}</td>
                      <td className="r">{s.cmp.peThen != null && s.cmp.peNow != null ? `${s.cmp.peThen.toFixed(0)} → ${s.cmp.peNow.toFixed(0)}` : '–'}</td>
                    </tr>
                  ))}
                </FoldTable>
          )}
        </>
      )}
    </>
  )
}

/** Is there anything special about the 0.618 retracement? */
export function LevelsEvidence({ r }: { r: Results }) {
  const l = r.levels!, fib = l.levels.find((x) => x.ratio === 0.618)
  const lo = Math.min(...l.levels.map((x) => x.bounceRate), l.breakEven) - 0.02, hi = Math.max(...l.levels.map((x) => x.bounceRate), l.breakEven) + 0.02
  const at = (v: number) => `${((v - lo) / (hi - lo)) * 100}%`
  return (
    <>
      <p className="ideas-lead">{fib && <>The price bounced off the 0.618 Fibonacci level {pct(fib.bounceRate, 1)} of the time, over {fib.touches.toLocaleString()} touches. </>}{l.note}</p>
      <h3>How often the price bounced, level by level</h3>
      <ul className="ideas-levels">
        {l.levels.map((s) => (
          <li key={s.ratio} className={s.ratio === 0.618 ? 'on' : undefined}>
            <b>{s.ratio.toFixed(3)}</b><span className="sm soft">{s.fib ? 'Fibonacci' : 'an ordinary level'}</span>
            <span className="ideas-bounce" style={{ '--even': at(l.breakEven) } as CSSProperties} aria-hidden="true"><i style={{ left: at(s.bounceRate) }} /></span>
            <span>{pct(s.bounceRate, 1)}</span>
          </li>
        ))}
      </ul>
      <p className="sm soft ideas-text">The upright line is {pct(l.breakEven, 0)}, where a trader would break even before costs. Bouncing more often than that isn’t the 0.618 level’s doing if every level does it. A “bounce” is back up 0.236 of the leg before falling 0.168 further. Every first weekly close into each level of a major up-leg, {l.stocks} stocks, {l.from.slice(0, 4)} to {l.to.slice(0, 4)}. z = {l.z.toFixed(2)}; 2 or more either way is hard to put down to luck. Companies that failed are often missing.</p>
      <FoldTable plain across={2} label="Results by level" head={['Level', ['Touches', 'r'], ['Bounced', 'r'], ['Average result', 'r'], ['13 weeks later', 'r'], ['26 weeks later', 'r']]}>{l.levels.map((s) => <tr key={s.ratio}><th scope="row">{s.ratio.toFixed(3)}</th><td className="r">{s.touches.toLocaleString()}</td><td className="r">{pct(s.bounceRate, 1)}</td><td className="r">{s.expectancy >= 0 ? '+' : ''}{s.expectancy.toFixed(2)}R</td><td className="r">{spct(s.avg13w)}</td><td className="r">{spct(s.avg26w)}</td></tr>)}</FoldTable>
      <p className="sm soft ideas-text">“R” is the result against what was risked: +0.10R means making 10% of the money at risk on an average trade, before costs.</p>
    </>
  )
}
