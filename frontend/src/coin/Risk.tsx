import { useEffect, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { api, type SymbolRank, type TokenRisk } from '../api'
import { Move } from '../forecasts/Figures'
import { longDate, pct } from '../format'

const move = (x: number) => <Move percent={x * 100} />
/** In a sentence: "a fall of 10.8%". */
const fall = (x: number) => `a ${x < 0 ? 'fall' : 'rise'} of ${pct(Math.abs(x))}`
const moved = (x: number) => `${x < 0 ? 'fell' : 'rose'} ${pct(Math.abs(x))}`
const Fact = ({ label, value, more }: { label: string; value: ReactNode; more?: ReactNode }) => <div><dt>{label}</dt><dd>{value}{more && <small>{more}</small>}</dd></div>

/** Measured risk over the longest reliable daily history: how much it moves, not where. */
export function Risk({ r, symbol }: { r: TokenRisk; symbol: string }) {
  return (
    <section>
      <h2 className="section-title">On an ordinary day, {symbol} moves {pct(r.typicalDay)}</h2>
      <p className="soft coin-lead">Measured over {r.days} days, {longDate(r.from)} to {longDate(r.to)}, from {r.source}. This describes the past. It says how much the price moves, not which way.</p>
      <dl className="coin-facts four">
        <Fact label="Worst day" value={move(r.worstDay.return)} more={longDate(r.worstDay.date)} />
        <Fact label="Worst 7 days" value={move(r.worstWeek.return)} more={`to ${longDate(r.worstWeek.date)}`} />
        <Fact label="Worst 30 days" value={move(r.worstMonth.return)} more={`to ${longDate(r.worstMonth.date)}`} />
        <Fact label="Biggest fall from a high" value={move(r.maxDrawdown)} more={r.peakDate && `${longDate(r.peakDate)} to ${longDate(r.troughDate)}`} />
        <Fact label="Best day" value={move(r.bestDay.return)} more={longDate(r.bestDay.date)} />
        <Fact label="Days moving 10% or more" value={pct(r.bigDayShare, 0)} more="either way" />
        <Fact label="Weeks falling 20% or more" value={pct(r.crashWeekRate, 0)} more="of all 7-day stretches" />
        <Fact label="Swings over a year" value={pct(r.annualVol, 0)} more="Bitcoin about 40–60%, Apple 25–30%" />
      </dl>
      <p className="coin-lead">
        {r.sizeFor1Pct > 0 ? <b>One time in 20 it was worse than this:</b> : <>With only {r.days} days of prices we can’t say how bad an unusual week gets, so there’s no figure here for how much to hold. In these days, one in 20 was worse than</>}
        {r.sizeFor1Pct > 0 ? <> {fall(r.bad1in20Day)} in a day, or {fall(r.bad1in20Week)} in a week.</> : <> {fall(r.bad1in20Day)}.</>}
        {r.sizeFor1Pct > 0 && <> To keep a week that bad under <b>1% of your account</b>, hold at most <b>{pct(r.sizeFor1Pct)}</b> of the account in {symbol}. Worse weeks do happen: its worst was {fall(r.worstWeek.return)}.</>}
      </p>
      {r.bench && r.bench.length > 0 && (
        <>
          <ul className="plain-list coin-with">
            {r.bench.map((b) => (
              <li key={b.symbol}>
                <h3>With {b.name}</h3>
                <p>Correlation {b.corr.toFixed(2)}. For each 1% {b.name} moves, {symbol} typically moves {b.beta.toFixed(2)}%.</p>
                <p className="soft">{b.downDays > 0 ? `On the ${b.downDays} days ${b.name} fell 3% or more (${pct(Math.abs(b.benchOnDown))} on average), ${symbol} ${moved(b.tokenOnDown)} on average.` : `${b.name} never fell 3% in a day over this time.`}</p>
              </li>
            ))}
          </ul>
          <p className="sm soft coin-lead">Correlation runs from −1 to 1. Near 1, the two rise and fall together. It doesn’t say which way either moves next.</p>
        </>
      )}
    </section>
  )
}

const TESTED: Record<string, string> = { validated: '✓ Group passed its test', weak: '◐ Weak evidence', no_edge: '○ Not proven' }
const NEXT: Record<string, string> = { '1d': 'Next day', '1w': 'Next week', '1m': 'Next month' }

/** The coin's place in the meme-coin ranking, if it is one of the ranked coins. */
export function MemeRank({ address, symbol }: { address: string; symbol: string }) {
  const [ranks, setRanks] = useState<SymbolRank[] | null>(null)
  useEffect(() => {
    api.tokenRanks(address).then(setRanks).catch(() => setRanks([]))
  }, [address])
  if (!ranks?.length) return null
  return (
    <section>
      <h2 className="section-title">{symbol} among the meme coins</h2>
      <p className="soft coin-lead">A model’s guess at which meme coins will beat the others. It was tested on the group, never on {symbol} alone, and it doesn’t say {symbol} will rise. A ranking that hasn’t passed its test is shown only so nothing is hidden.</p>
      <dl className="coin-facts">
        {ranks.map((r) => <Fact key={r.horizon} label={`${NEXT[r.horizon] ?? r.horizon}. ${TESTED[r.status] ?? r.status}`} value={`${r.item.rank} of ${r.item.of}`} more={`${pct(r.item.pOutperform)} chance it beats the middle one`} />)}
      </dl>
      <p className="coin-lead"><Link to="/scanner?universe=meme&h=1w">See the whole ranking and how it tested</Link></p>
    </section>
  )
}
