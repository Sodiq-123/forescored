import type { Judged, Lead, MethodRecord, Verdict } from '../api'
import { dayMonth } from '../forecasts/days'
import { AHEAD, basis, chanceWords, drawn, ENOUGH_PERIODS, overall, rangeWords, reach, rightWords, VERDICT, waiting, warnedWords } from './judged'

/** Every method against guessing: a line for where its true lead could be, and one mark for guessing. */
export function Evidence({ methods }: { methods: MethodRecord[] }) {
  const shown = methods.filter((m) => m.horizons.length > 0)
  if (!shown.length) return null
  return (
    <section aria-labelledby="against">
      <div className="record-split">
        <h2 id="against">Better than guessing?</h2>
        <div>
          <p>The upright line is guessing: always giving each asset’s usual rate. Each heavy line covers where our true lead could be, and the tick is what we’ve seen so far. We say “better” only when the whole line for the chances is past the mark.</p>
          <p className="soft sm">Forecasts made on the same day, or for overlapping weeks, tend to be right or wrong together. So we count separate days, weeks and months, and need 20 before we judge. For a year ahead that’s 20 years, so we don’t. A dashed line has fewer than 20. We fixed this rule before the current method had results.</p>
        </div>
      </div>
      {shown.map((m) => <Method key={m.method} m={m} />)}
    </section>
  )
}

function name(m: MethodRecord): string {
  if (m.inUse) return m.method === 1 ? 'Our method' : 'The method in use now'
  return m.method === 1 ? 'Our first method' : `Method ${m.method}, since replaced`
}

function Method({ m }: { m: MethodRecord }) {
  const far = reach(m.horizons)
  const rows = m.horizons.filter((h) => h.chances && h.horizon !== '1y')
  const sizes = rows.filter((h) => h.size), ranges = rows.filter((h) => h.range)
  return (
    <div className="against">
      <h3>{name(m)}{m.since && <span className="soft">, from {dayMonth(m.since)}</span>}</h3>
      {!rows.length && <p className="against-none">{waiting(m)}</p>}
      {rows.length > 0 && <Part title="Will it go up or down?" verdict={overall(rows.map((h) => h.chances))} />}
      {rows.length > 0 && <Axis far={far} />}
      {rows.map((h) => <Facts key={h.horizon} horizon={h.horizon} judged={h.chances!} right={h.right} inUse={m.inUse} far={far} />)}
      {sizes.length > 0 && <Part title={m.method < 3 ? 'Will it move more than usual?' : 'Is a big move coming?'} verdict={overall(sizes.map((h) => h.size))} />}
      {sizes.length > 0 && <Axis far={far} />}
      {sizes.map((h) => <Facts key={h.horizon} horizon={h.horizon} judged={h.size!} right={h.sizeRight} warned={h.warned} inUse={m.inUse} far={far} />)}
      {ranges.length > 0 && (
        <div className="against-ranges">
          <Part title="Does the range hold?" />
          <ul>{ranges.map((h) => <li key={h.horizon}><b>{AHEAD[h.horizon].name} ahead.</b> {rangeWords(h.range!)}</li>)}</ul>
        </div>
      )}
    </div>
  )
}

const Part = ({ title, verdict }: { title: string; verdict?: Verdict }) => <div className="against-part"><h4>{title}</h4>{verdict && <p>{VERDICT[verdict]}.</p>}</div>

const Axis = ({ far }: { far: number }) => (
  <div className="against-axis soft" aria-hidden="true">
    <div><span>{Math.round(100 * far)}% worse</span><b>Guessing</b><span>{Math.round(100 * far)}% better</span></div>
  </div>
)

function Facts({ horizon, judged, right, warned, inUse, far }: { horizon: string; judged: Judged; right?: Lead; warned?: Lead; inUse: boolean; far: number }) {
  return (
    <div className="against-row">
      <h5>{AHEAD[horizon].name}</h5>
      <div className="against-field" aria-hidden="true">
        <Line l={judged} far={far} label="Its chances" few={judged.periods < ENOUGH_PERIODS} />
        {right && <Line l={right} far={far} label="Times right" few={judged.periods < ENOUGH_PERIODS} thin />}
      </div>
      <div className="against-words">
        <p><b>{VERDICT[judged.verdict]}.</b> {basis(judged, horizon, inUse)}</p>
        <p className="soft sm">{chanceWords(judged)} {right && rightWords(right)} {warned && warnedWords(warned)}</p>
      </div>
    </div>
  )
}

function Line({ l, far, label, thin, few }: { l: Lead; far: number; label: string; thin?: boolean; few?: boolean }) {
  const d = drawn(l, far)
  const className = ['lead-line', thin && 'thin', few && 'few', d.cutLeft && 'cut-left', d.cutRight && 'cut-right'].filter(Boolean).join(' ')
  return (
    <div className={className}>
      <span className="soft sm">{label}</span>
      <i style={{ left: `${d.left}%`, width: `${d.right - d.left}%` }} />
      <b style={{ left: `${d.dot}%` }} />
    </div>
  )
}
