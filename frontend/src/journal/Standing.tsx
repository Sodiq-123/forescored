import type { ReactNode } from 'react'
import type { Journal } from '../api'
import { Arrow } from '../forecasts/Figures'
import { pct } from '../format'
import { clean, money, plural } from './figures'
import { PlanDrawing } from './PlanDrawing'
import { UNPRICED } from './planLayout'

/** Where you stand, as one sentence, and the four figures behind it. */
export function Standing({ j, onNew, children }: { j: Journal; onNew: () => void; children?: ReactNode }) {
  const s = j.settings
  const total = clean(j.realized + j.openPnl), closed = j.closed.length, open = j.open.length
  const fresh = !closed && !open
  const from = [closed > 0 && plural(closed, 'closed trade'), open > 0 && `${open} open`].filter(Boolean).join(' and ')
  const over = j.openRiskPct > s.maxOpenRisk, growth = j.equity / s.account - 1
  return (
    <div className="sky">
      <div className="wrap opening journal-opening">
        <div>
          <h1>{fresh ? 'No trades yet.' : total ? `${total > 0 ? 'Up' : 'Down'} ${money(Math.abs(total))} on paper.` : 'Even on paper.'}</h1>
          <p className="lead">
            {fresh ? <>Practise with {money(s.account)} of pretend money. Every trade starts with two prices: where you’d be wrong, and where you’d have enough. If the price gets there, it crosses them out.</>
              : <>From {from}. {open === 0 ? 'Nothing is open, so nothing is at risk.' : `If every stop were hit you’d lose ${money(j.openRisk)}, ${over ? 'more than' : 'within'} the ${pct(s.maxOpenRisk, 0)} of the account you allow.`}</>}
          </p>
        </div>
        <button className="slab-go alone journal-new" onClick={onNew}>New paper trade</button>
        {fresh && <PlanDrawing unpriced plan={UNPRICED} startNote="the price you buy at" />}
        <dl className="journal-facts">
          <div><dt>Account</dt><dd>{money(j.equity)}</dd><dd>{Math.abs(growth) < 0.0005 ? 'where you started' : <><Arrow down={growth < 0} />{Math.abs(growth * 100).toFixed(1)}% since you started</>}</dd></div>
          <div>
            <dt>At risk now</dt><dd>{money(j.openRisk)}</dd>
            <dd>{pct(j.openRiskPct)} of the account. Your limit is {pct(s.maxOpenRisk, 0)}{over && <b>, and this is over it</b>}</dd>
          </div>
          <div><dt>Closed trades won</dt><dd>{closed ? `${j.closed.filter((p) => p.pnl > 0).length} of ${closed}` : 'None yet'}</dd><dd>{closed ? `${money(j.realized)} after fees` : 'Your record builds as you close trades'}</dd></div>
          <div><dt>Fees paid</dt><dd>{money(j.feesPaid)}</dd><dd>buying and selling, all trades</dd></div>
        </dl>
        {children}
      </div>
    </div>
  )
}

const LEVEL = { red: 'Problem', amber: 'Careful', green: 'Fine' }

export function Checks({ j }: { j: Journal }) {
  if (!j.warnings.length) return null
  return (
    <ul className="journal-checks plain-list" aria-label="Checks on your account">
      {j.warnings.map((w) => <li key={w.title + w.detail} className={w.level}><b>{LEVEL[w.level]}</b><span><b>{w.title}.</b> {w.detail}</span></li>)}
    </ul>
  )
}
