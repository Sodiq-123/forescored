import { useMemo } from 'react'
import type { Report } from '../api'
import { dayToCome, fullDay, shortDay } from '../forecasts/days'
import { Move } from '../forecasts/Figures'
import { fromReport, hasRange } from '../forecasts/subject'
import { money, pct, verdict } from '../format'
import { HORIZONS, type HorizonKey } from '../stage/forecast'
import { Run } from './Run'
import { Then } from './Then'
import { AHEAD, byKey, outcomeWords } from './words'

/** One replayed day: what was written, the price since, and how each distance ahead turned out. */
export function Result({ rep, horizon, onHorizon }: { rep: Report; horizon: HorizonKey; onHorizon: (h: HorizonKey) => void }) {
  const subject = useMemo(() => fromReport(rep), [rep])
  const path = rep.replay?.path
  const after = useMemo(() => (path ?? []).slice(1).map((p) => (p.close / rep.price - 1) * 100), [path, rep.price])
  const h = byKey(rep, horizon)!
  const o = rep.replay?.outcomes[horizon]
  const say = rep.plain?.find((x) => x.key === horizon)?.say ?? (h.available ? `${pct(h.pUp)} chance it would be higher.` : '')
  const { verdict: word, happened } = outcomeWords(h, o)
  const cash = (x: number) => money(x, rep.currency)
  return (
    <>
      <div className="wrap">
        <Run
          subject={subject} horizon={horizon} after={after} bars={h.bars} day={shortDay(rep.asOf)} then={cash(rep.price)}
          due={o?.complete ? shortDay(o.exitDate) : `Due ${dayToCome(h.targetDate, rep.asOf)}`} now={o?.complete ? cash(o.exitPrice) : undefined}
          label={`What we’d have written on ${fullDay(rep.asOf)}, and the closes since. ${happened}`}
        />
        <Outcomes rep={rep} horizon={horizon} onHorizon={onHorizon} />
      </div>
      <div className="wrap replay2-verdict" aria-live="polite">
        <h2>{word}</h2>
        <div>
          <p><span className="soft">It said:</span> {say.charAt(0).toLowerCase() + say.slice(1)}</p>
          <p><span className="soft">What happened:</span> {happened}</p>
          {!hasRange(h) && h.available && <p className="soft sm">We leave out the price range here, because it doesn’t agree with the chance of a rise.</p>}
          <p className="soft sm">The orange line is the real closing price. {o?.complete ? 'After the due date it runs level, at the close the forecast was judged on.' : 'It stops at the latest close.'} {rep.replay?.note}</p>
        </div>
      </div>
      <Then rep={rep} h={h} onHorizon={onHorizon} />
    </>
  )
}

/** How each distance ahead turned out. Picking one draws it. */
function Outcomes({ rep, horizon, onHorizon }: { rep: Report; horizon: HorizonKey; onHorizon: (h: HorizonKey) => void }) {
  return (
    <fieldset className="replay2-outcomes">
      <legend className="vh">How far ahead</legend>
      {HORIZONS.map((key) => {
        const h = byKey(rep, key), o = rep.replay?.outcomes[key]
        if (!h) return null
        const v = verdict(h.signal, h.status)
        return (
          <label key={key} className={h.available ? undefined : 'off'}>
            <input type="radio" name="replay-horizon" checked={key === horizon} disabled={!h.available} onChange={() => onHorizon(key)} />
            <b>{AHEAD[key]}</b>
            {!h.available || !o ? <span>{h.reason ?? 'Not available'}</span> : (
              <>
                <span className="figure"><Move percent={o.return * 100} /></span>
                <span>{!hasRange(h) ? 'No range shown' : o.inRange ? 'Inside its range' : 'Outside its range'}{!o.complete && ' so far'}</span>
                <span>{v.text}, {pct(h.pUp, 0)} higher</span>
                <span>{o.correct === undefined ? 'No call made' : o.correct ? 'Its call was right' : 'Its call was wrong'}</span>
              </>
            )}
          </label>
        )
      })}
    </fieldset>
  )
}
