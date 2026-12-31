import { useState } from 'react'
import { Link } from 'react-router-dom'
import { EXAMPLE } from './example'
import { RoundDrawing } from './RoundDrawing'
import { MISSING } from './rounds'

const STOPS = [0.05, 0.08, 0.12, 0.2], TARGETS = [0.1, 0.15, 0.25, 0.4]
const STEPS = [
  ['You see six months.', 'Real prices, up to a day in the past. What it is, when it was and what it cost stay hidden.'],
  ['You make a plan.', 'Buy at that day’s close, or skip. Then say where you’d sell if it falls, and where you’d have enough.'],
  ['The month plays out.', 'The price runs through your plan. You see what you’d have made after fees, and what the app said that day.'],
]

export function Start({ busy, onStart }: { busy: boolean; onStart: () => void }) {
  const [plan, setPlan] = useState({ stop: 0.08, target: 0.15 })
  return (
    <>
      <div className="wrap practice-top start">
        <h1>Would you have bought?</h1>
        <div>
          <p className="practice-lead">Ten real days from the past. You decide without knowing what came next, then you find out. It takes about ten minutes.</p>
          <button className="slab-go alone" disabled={busy} onClick={onStart}>{busy ? 'Picking 10 days…' : 'Start 10 rounds'}</button>
        </div>
      </div>
      <RoundDrawing prices={EXAMPLE} plan={plan} stops={STOPS} targets={TARGETS} onPlan={setPlan} label="Example: made-up prices, and a plan you can move" />
      <div className="wrap practice-bottom">
        <p className="soft sm">Example, with made-up prices. Drag the words to change the plan.</p>
        <ol className="practice-steps plain-list">{STEPS.map(([a, b]) => <li key={a}><h2>{a}</h2><p>{b}</p></li>)}</ol>
        <p className="soft practice-fair">The days come from the stocks, funds and coins the app has long price histories for, including some that later fell heavily. {MISSING} What you buy here counts towards your <Link to="/about-you#learned">personal model</Link> as practice, so it can learn your habits sooner than from paper trades alone.</p>
      </div>
    </>
  )
}
