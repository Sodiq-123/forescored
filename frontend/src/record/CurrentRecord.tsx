import type { CurrentRecord as Current, SizeStats, TrackStats } from '../api'
import { fullDay } from '../forecasts/days'
import { pct } from '../format'
import { ENOUGH, guessing } from './summary'

const AHEAD: [string, string][] = [['1d', 'A day ahead'], ['1w', 'A week ahead'], ['1m', 'A month ahead']]
const count = (n: number) => `${n.toLocaleString()} ${n === 1 ? 'forecast' : 'forecasts'}`

/** What the chances were worth: lower Brier than the usual rate is better. */
function chances(s: TrackStats) {
  if (s.n < ENOUGH) return 'Too few to judge yet.'
  const gain = 1 - s.brier / s.baseBrier
  const how = gain > 0.01 ? 'A little more accurate than' : gain < -0.01 ? 'Less accurate than' : 'About as accurate as'
  return `${how} giving each asset’s usual rate every time (${s.brier.toFixed(3)} against ${s.baseBrier.toFixed(3)}; lower is better).`
}

function sizes(s: SizeStats) {
  if (s.n === 0) return `None scored yet; ${count(s.open)} waiting.`
  return `Right ${pct(s.hitRate)} of the time, against ${pct(s.guess)} for guessing, over ${count(s.n)}.${s.sureN >= ENOUGH ? ` When it was surer: ${pct(s.sureHit)}.` : ''}${s.n < ENOUGH ? ' Too few to judge yet.' : ''}`
}

/** What the rules in use now have scored so far. */
export function CurrentRecord({ rec }: { rec: Current }) {
  const { calls, noCall } = rec
  return (
    <dl className="current-record">
      <div>
        <dt>So far</dt>
        <dd>{count(rec.total)} marked since {fullDay(rec.since)}, {rec.open.toLocaleString()} waiting for their day.</dd>
      </div>
      <div>
        <dt>Bigger or smaller move than usual</dt>
        <dd>
          {sizes(rec.size)}
          {rec.size.n >= ENOUGH && (
            <ul>
              {AHEAD.filter(([k]) => rec.sizeByHorizon[k]?.n > 0).map(([k, label]) => <li key={k}>{label}: {sizes(rec.sizeByHorizon[k])}</li>)}
            </ul>
          )}
        </dd>
      </div>
      <div>
        <dt>Up or down</dt>
        <dd>{calls.n === 0 ? 'No calls scored yet.' : `Right ${pct(calls.hitRate)} of the time, against ${pct(guessing(calls))} for always guessing the more common direction, over ${count(calls.n)}.${calls.n < ENOUGH ? ' Too few to judge yet.' : ''}`}</dd>
      </div>
      <div>
        <dt>A chance, but no call</dt>
        <dd>{noCall.n === 0 ? 'None scored yet.' : `${count(noCall.n)}. ${chances(noCall)}`}</dd>
      </div>
    </dl>
  )
}
