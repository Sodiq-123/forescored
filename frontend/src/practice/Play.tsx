import { useEffect, useMemo, useRef, useState } from 'react'
import { api, type PracticeRound, type PracticeState } from '../api'
import { Pick } from './PlanChoices'
import { RoundDrawing } from './RoundDrawing'
import { describe, dollars, joined, longDate, percent, pricesOf } from './rounds'
import { useReveal } from './useReveal'

/** How far through the ten you are. */
function Count({ r }: { r: PracticeRound }) {
  return <p className="practice-count"><b>Round {r.n}</b> of {r.of}<span aria-hidden="true">{Array.from({ length: r.of }, (_, i) => <i key={i} className={i + 1 < r.n ? 'done' : i + 1 === r.n ? 'now' : undefined} />)}</span></p>
}

function AppSaid({ r }: { r: PracticeRound }) {
  if (r.appLine) return <p><b>The app that day.</b> {r.appLine}</p>
  if (r.app) return <p><b>What the app said that day.</b> {r.app.text}</p>
  return <p className="soft" role="status">Working out what the app said that day, from only what was known then. It takes a few seconds.</p>
}

export function Decide({ r, s, onDone }: { r: PracticeRound; s: PracticeState; onDone: (r: PracticeRound) => void }) {
  const [call, setCall] = useState<'buy' | 'skip'>('buy')
  const [plan, setPlan] = useState({ stop: 0.08, target: 0.15 })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const prices = useMemo(() => pricesOf(r), [r])
  const lock = async () => {
    setBusy(true)
    setErr('')
    try {
      onDone(await api.decideRound(r.id, call, plan.stop, plan.target))
    } catch (e) {
      setErr((e as Error).message)
      setBusy(false)
    }
  }
  return (
    <>
      <div className="wrap practice-top">
        <Count r={r} />
        <h1>Would you buy it here?</h1>
        <p className="practice-lead">A real day in the past. The name, date and price are hidden, so you decide on the pattern and the plan. You’d hold for up to a month.</p>
      </div>
      <RoundDrawing prices={prices} plan={plan} stops={s.stops} targets={s.targets} onPlan={setPlan} label={describe(r)} />
      <div className="wrap practice-bottom">
        <div className="practice-controls">
          <Pick big label="Your call" options={['buy', 'skip'] as const as ('buy' | 'skip')[]} value={call} onPick={setCall} show={(v) => (v === 'buy' ? 'Buy' : 'Skip')} />
          <Pick label="Sell if it falls" options={s.stops} value={plan.stop} onPick={(stop) => setPlan({ ...plan, stop })} show={percent} />
          <Pick label="Sell if it rises" options={s.targets} value={plan.target} onPick={(target) => setPlan({ ...plan, target })} show={percent} />
          <button className="slab-go alone" disabled={busy} onClick={lock}>{busy ? 'Locking in…' : 'Lock it in'}</button>
        </div>
        {err && <p className="practice-err" role="alert">{err}</p>}
        <div className="practice-notes">
          <AppSaid r={r} />
          <p className="soft">{call === 'skip' ? 'You’re skipping this one. The plan will show what would have happened if you’d bought.' : 'You can also drag the words up and down.'}</p>
        </div>
      </div>
    </>
  )
}

export function Answer({ r, s, onNext, fresh }: { r: PracticeRound; s: PracticeState; onNext: () => void; fresh: boolean }) {
  // The app's line can arrive later; it mustn't redraw the prices.
  const [first] = useState(r)
  const prices = useMemo(() => pricesOf(first), [first])
  const stop = first.stopPct ?? 0.08, target = first.targetPct ?? 0.15
  const plan = useMemo(() => ({ stop, target }), [stop, target])
  const { share, running, skip } = useReveal(prices.exitBar ?? prices.after?.length ?? 0, fresh)
  const next = useRef<HTMLButtonElement>(null)
  useEffect(() => { if (!running) next.current?.focus({ preventScroll: true }) }, [running])
  const entry = r.entry ?? 0
  const gapped = r.result === 'stop' && r.exitPrice && r.exitPrice < entry * (1 - stop) - 1e-9
  const day = Math.round(share * (prices.exitBar ?? prices.after?.length ?? 0))
  return (
    <>
      <div className="wrap practice-top">
        <Count r={r} />
        <h1 className={running ? undefined : 'practice-headline'}>{running ? <>Day {Math.max(1, day)}</> : joined(r.headline ?? '')}</h1>
        <p className="practice-lead" role="status">{running ? 'The month you couldn’t see.' : <>It was <b>{r.name}{r.name !== r.symbol ? ` (${r.symbol})` : ''}</b>, {longDate(r.day)}.</>}</p>
      </div>
      <RoundDrawing prices={prices} plan={plan} stops={s.stops} targets={s.targets} share={share} label={describe(r)} />
      <div className="wrap practice-bottom">
        <div className="practice-after">
          {running ? <p className="soft">Whichever words the price touches, it crosses out.</p> : (
            <div className="practice-notes">
              <p>
                <b>{r.call === 'buy' ? 'Your plan.' : 'The plan.'}</b> Buy at {dollars(entry)}, stop at {dollars(entry * (1 - stop))}, target {dollars(entry * (1 + target))}.
                {gapped && ` It opened below the stop, so it sold at ${dollars(r.exitPrice!)}.`}
                {prices.exitBar && prices.after && prices.exitBar < prices.after.length && <span className="soft"> The thin line is what happened after you were out.</span>}
              </p>
              <AppSaid r={r} />
            </div>
          )}
          {running ? <button className="slab-go alone quiet" onClick={skip}>Skip to the end</button>
            : <button className="slab-go alone" ref={next} onClick={onNext}>{r.n >= r.of ? 'See how you did' : 'Next round'}</button>}
        </div>
      </div>
    </>
  )
}
