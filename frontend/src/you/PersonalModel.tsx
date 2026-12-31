import { Link } from 'react-router-dom'
import type { ModelRead } from '../api'

const pc = (x: number) => `${Math.round(x * 100)}%`
const luck = (p: number) => (p >= 0.5 ? 'more likely luck than not' : `about 1 chance in ${Math.max(2, Math.round(1 / p))}`)
const some = (n: number, one: string, many: string) => n > 0 && `${n} ${n === 1 ? one : many}`

/** Progress until the early read, then the read with how unsure it is, then the full test (✓ only if it passes). */
export function PersonalModel({ m, onClear }: { m: ModelRead; onClear: () => void }) {
  const f = m.finding
  const from = [some(m.paper, 'paper trade', 'paper trades'), some(m.practice, 'practice buy', 'practice buys')].filter(Boolean).join(' and ') || 'no trades yet'
  return (
    <div className="you-model">
      {m.stage === 'collecting' ? (
        <>
          <p className="you-big">{m.trades} <span>of {m.early} trades</span></p>
          <span className="you-progress" aria-hidden="true"><i style={{ width: `${Math.max(1, Math.min(100, (m.trades / m.early) * 100))}%` }} /></span>
          <p>So far: {from}. {m.early - m.trades} more for an early read, marked ◐ weak evidence, with how unsure it is. <Link to="/journal/practice">Practice rounds</Link> get there in minutes rather than weeks.</p>
        </>
      ) : (
        <>
          <p><b>{m.test?.passed ? '✓ Passed the full test' : m.stage === 'full' ? '◐ Full test not passed' : '◐ Early read, weak evidence'}</b> <span className="soft">from {from}</span></p>
          {!f ? <p className="you-finding">Nothing to compare yet.</p> : (
            <>
              <p className="you-finding">{m.clear ? f.title : 'Nothing stands out yet.'}</p>
              <p>{m.clear ? f.detail : `The biggest difference so far: ${f.detail.charAt(0).toLowerCase()}${f.detail.slice(1)}`}</p>
              <h4>How unsure</h4>
              <span className="you-scale" role="img" aria-label={`Best guess ${pc(f.rate)}, between ${pc(f.lo)} and ${pc(f.hi)}. The rest of your trades: ${pc(f.other)}.`}>
                <i style={{ left: pc(f.lo), width: pc(f.hi - f.lo) }} /><em style={{ left: pc(f.other) }} /><b style={{ left: pc(f.rate) }} />
              </span>
              <p>Its best guess for those trades: {pc(f.rate)} make money, somewhere between {pc(f.lo)} and {pc(f.hi)} (9 times in 10). The thin line is the rest of your trades, {pc(f.other)}. It could be luck: {luck(f.luck)}, counting that it checked every question.</p>
            </>
          )}
          {m.test ? <p>{m.test.text}</p> : <p className="soft">An early read is a hint, not a finding. From {m.full} trades ({m.full - m.trades} more) it runs the full test: it picks the question on your earlier trades, checks it on later ones it hasn’t seen, and must pass the luck check. It earns ✓ only if it passes.</p>}
        </>
      )}
      {m.practice > 0 && f && <p className="soft">Practice buys are weighted by how often such months really happen, so the percentages can differ a little from the plain counts.</p>}
      {m.practice > 0 && <p className="you-links"><Link to="/journal/practice">More practice rounds</Link><button className="txt" onClick={onClear}>Delete practice rounds</button></p>}
    </div>
  )
}
