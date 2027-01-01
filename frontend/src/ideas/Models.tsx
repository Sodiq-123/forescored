import { useEffect, useState } from 'react'
import { api, type DirSummary, type EarningsProgress, type LLMUsage, type TrainingProgress } from '../api'
import { pct, spct } from '../format'
import { FoldTable } from '../kit/FoldTable'
import { H_NEXT } from '../pages/universes'
import { useIsAdmin } from '../session'
import { Running } from './NewScan'

/** Training, the models shared between assets, and the earnings data. */
export function Models() {
  const [dir, setDir] = useState<DirSummary[]>([])
  const [train, setTrain] = useState<TrainingProgress | null>(null)
  const [earn, setEarn] = useState<EarningsProgress | null>(null)
  const [usage, setUsage] = useState<LLMUsage | null>(null)
  const [err, setErr] = useState('')
  const isAdmin = useIsAdmin()
  const failed = (e: Error) => setErr(e.message)
  useEffect(() => {
    const load = () => {
      if (isAdmin) api.llmUsage().then(setUsage).catch(() => {})
      api.models().then((r) => {
        setDir(r.direction ?? [])
        setTrain(r.training)
        setEarn(r.earnings)
      }).catch(() => {}) // the next check tries again
    }
    load()
    const id = setInterval(load, 5000)
    return () => clearInterval(id)
  }, [isAdmin])
  return (
    <div className="ideas-models">
      {isAdmin && <p>They train again every day. {!train?.running && <button className="txt" onClick={() => api.trainModels().then(setTrain).catch(failed)}>Train them now</button>}</p>}
      {train?.running && <Running done={train.done} total={train.total}>{`${train.stage}. ${train.done} of ${train.total} assets loaded`}</Running>}
      {train?.lastError && <p role="alert">{train.lastError}</p>}
      {err && <p role="alert">{err}</p>}
      {usage && usage.calls30 > 0 && <p><b>Claude spend.</b> ${usage.todayUsd.toFixed(2)} today, ${usage.last7Usd.toFixed(2)} in 7 days, ${usage.last30Usd.toFixed(2)} in 30. {usage.calls30} analyses, ${usage.avgPerCallUsd.toFixed(3)} each on average, {pct(usage.batchShare30, 0)} at the half-price batch rate.</p>}
      {earn && (
        <p>
          <b>Earnings history.</b> {earn.events.toLocaleString()} reports{earn.coveredFrom && `, complete from ${earn.coveredFrom}`}.
          {earn.running && ` Downloading day ${earn.daysDone.toLocaleString()} of ${earn.daysTotal.toLocaleString()}.`}{' '}
          {isAdmin && !earn.running && earn.daysTotal > 0 && earn.daysDone < earn.daysTotal && <button className="txt" onClick={() => api.backfillEarnings().then(setEarn).catch(failed)}>Carry on downloading</button>}
        </p>
      )}
      {dir.length > 0 && (
        <FoldTable plain label="Models that learn from many assets" head={['Up or down, learnt from', 'Ahead', ['Assets', 'r'], ['Right', 'r'], ['Guessing', 'r'], ['Closer than guessing', 'r'], ['Telling a rise from a fall', 'r'], ['Chance it’s luck', 'r'], ['Tested', 'wide']]}>
              {dir.map((d) => (
                <tr key={d.pool + d.horizon}>
                  <th scope="row">{d.pool}</th><td>{H_NEXT[d.horizon] ?? d.horizon}</td><td className="r">{d.assets}</td><td className="r">{pct(d.accuracy)}</td><td className="r">{pct(d.baseAccuracy)}</td>
                  <td className="r">{spct(d.brierSkill, 2)}</td><td className="r">{pct(d.auc)}</td><td className="r">{pct(d.pValue)}</td><td className="sm soft">{d.testFrom} to {d.testTo}</td>
                </tr>
              ))}
            </FoldTable>
      )}
    </div>
  )
}
