import { useMemo } from 'react'
import { Link } from 'react-router-dom'
import { api, type JournalSettings, type Position } from '../api'
import { Arrow } from '../forecasts/Figures'
import { pct, signalText } from '../format'
import { Confirm } from './Confirm'
import { clean, day, kindOf, money, nameOf, pageOf, plural, tradePrice } from './figures'
import { PlanDrawing } from './PlanDrawing'

function Result({ p }: { p: Position }) {
  const made = clean(p.pnl)
  return (
    <p className="journal-result">
      <b>{made !== 0 && <Arrow down={made < 0} />}{money(Math.abs(made))}</b>
      <span className="soft">{Math.abs(p.pnlPct * 100).toFixed(1)}% after fees</span>
    </p>
  )
}

/** What was written down when the trade was made. */
function Said({ p }: { p: Position }) {
  if (!p.note && !p.signal) return null
  return (
    <p className="journal-said">
      {p.note && <>“{p.note}”</>}{p.note && p.signal && ' '}
      {p.signal && <span className="soft">The signal then: {signalText(p.signal)}.</span>}
    </p>
  )
}

export function Trade({ p, settings, onChange }: { p: Position; settings: JournalSettings; onChange: () => void }) {
  const closed = p.closedAt != null
  const end = closed ? p.exit : p.price
  const plan = useMemo(() => ({ entry: p.entry, stop: p.stop, target: p.target, end: p.priceErr ? p.entry : end }), [p, end])
  const gapped = closed && p.stop != null && p.exit != null && p.exit < p.stop ? Math.round((1 - p.exit / p.stop) * 100) : 0
  return (
    <li className={closed ? 'journal-trade' : 'journal-trade open'}>
      <div className="journal-trade-head">
        <h3><Link to={pageOf(p)}>{nameOf(p)}</Link></h3>
        <p className="soft">{kindOf(p)}. {closed ? `${day(p.openedAt)} to ${day(p.closedAt)}` : `Since ${day(p.openedAt)}`}, {plural(p.days, 'day')}.</p>
        <Result p={p} />
      </div>
      <PlanDrawing plan={plan} startNote={`in, ${day(p.openedAt)}`} endNote={closed ? `out, ${day(p.closedAt)}` : p.priceErr ? 'no price today' : 'now'} />
      <div className="journal-trade-foot">
        {closed ? (
          <p>
            {gapped > 0 && <b>Sold {gapped}% below its stop. </b>}
            {p.stop == null && 'It had no stop. '}
            <span className="soft">{tradePrice(p.entry)} in, {tradePrice(p.exit)} out. Fees {money(p.fees)}.</span>
          </p>
        ) : (
          <p>
            Worth {money(p.value)}, {pct(p.weight)} of the account{p.weight > settings.maxPosition && <b>, over your {pct(settings.maxPosition, 0)} limit</b>}.{' '}
            {p.stopHit ? <b>It’s at or below your stop, the price you said you’d sell at.</b> : p.stop ? <>If the stop is hit you lose {money(p.riskToStop)}, {pct(p.riskPct)} of the account.</> : <b>No stop set, so all of it is at risk.</b>}{' '}
            <span className="soft">{p.targetHit && 'It’s reached your target. '}Fees so far {money(p.fees)}.</span>
            {p.priceErr && <> <b>We couldn’t get today’s price, so it’s valued at what you paid.</b> <span className="soft">{p.priceErr}</span></>}
          </p>
        )}
        <Said p={p} />
        {!closed && (
          <div className="journal-do">
            <Confirm label="Close at today’s price" question={`Close ${nameOf(p)}?`} yes="Yes, close it" act={() => api.closePosition(p.id).then(onChange)} />
            <Confirm label="Delete, it was a mistake" question="Delete it? Closing keeps it in your record." yes="Yes, delete it" act={() => api.deletePosition(p.id).then(onChange)} />
          </div>
        )}
      </div>
    </li>
  )
}
