import { useCallback, useEffect, useState } from 'react'
import { api, type ScanResult, type StrategyResults } from '../api'
import { ago } from '../format'
import { useIsAdmin } from '../session'
import { Models } from './Models'
import { NewScan } from './NewScan'

/** When each kind of test last ran, and for admins the buttons that run them again. */
export function HowTested({ scan, onScan, strat, onStrat }: { scan: ScanResult | null | undefined; onScan: (s: ScanResult) => void; strat: StrategyResults | null | undefined; onStrat: (s: StrategyResults) => void }) {
  const isAdmin = useIsAdmin()
  const [form, setForm] = useState(false)
  const [models, setModels] = useState(false)
  const [err, setErr] = useState('')
  const load = useCallback(() => api.strategies().then(onStrat).catch(() => {}), [onStrat]) // while running, the next check tries again
  const run = strat?.progress, running = run?.running
  useEffect(() => {
    if (!running) return
    const id = setInterval(load, 5000)
    return () => clearInterval(id)
  }, [running, load])
  const rerun = () => { setErr(''); api.runStrategies().then(load).catch((e) => setErr((e as Error).message)) }
  return (
    <section className="wrap ideas-how">
      <h2 className="section-title">The tests behind it</h2>
      <div className="ideas-test">
        <h3>Up or down</h3>
        <div>
          <p>{scan ? `${scan.scanned} assets, one at a time. Last scanned ${ago(scan.finishedAt)}.` : `No scan by today’s rules yet. Scans run on a schedule${isAdmin ? ', or start one here' : ''}.`}</p>
          {isAdmin && <button className="txt" onClick={() => setForm(!form)} aria-expanded={form}>{form ? 'Close' : 'Run a new scan'}</button>}
          {form && <NewScan onDone={onScan} />}
        </div>
      </div>
      <div className="ideas-test">
        <h3>Two popular strategies</h3>
        <div>
          <p>
            {strat === null ? 'These results didn’t load.' : strat?.results ? `“Stronger business, lower price” and the 0.618 level, on the stocks in the S&P 500 since 2012 that we could get prices and filings for. Last run ${ago(strat.results.at)}.` : running ? '' : 'Not run yet. The first run downloads the official filings of about 500 companies.'}
            {running && <span role="status"> Running now: {run!.stage} ({run!.done} of {run!.total}).</span>}
          </p>
          {isAdmin && strat !== null && !running && <button className="txt" onClick={rerun}>{strat?.results ? 'Run them again' : 'Run the tests (10 to 20 minutes)'}</button>}
          {run?.lastError && <p role="alert">{run.lastError}</p>}
          {err && <p role="alert">{err}</p>}
        </div>
      </div>
      <div className="ideas-test">
        <h3>Models and data</h3>
        <div>
          <p>Training, earnings history, and the models that learn from many assets at once.</p>
          <button className="txt" onClick={() => setModels(!models)} aria-expanded={models}>{models ? 'Hide' : 'Show'}</button>
          {models && <Models />}
        </div>
      </div>
    </section>
  )
}
