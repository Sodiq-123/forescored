import { useEffect, useState } from 'react'
import { api, type ScanProgress, type ScanResult } from '../api'

const NAMES: Record<string, string> = { us_large_caps: 'US large caps', global: 'ETFs and sectors', international: 'International leaders', crypto: 'Crypto', commodities: 'Commodities' }

export function Running({ done, total, children }: { done: number; total: number; children: string }) {
  return <div className="ideas-running" role="status"><i style={{ width: `${(100 * done) / Math.max(1, total)}%` }} /><span className="sm soft">{children}</span></div>
}

/** Which assets to scan, and how far ahead. Admins only. */
export function NewScan({ onDone }: { onDone: (s: ScanResult) => void }) {
  const [universes, setUniverses] = useState<Record<string, string[]>>({})
  const [chosen, setChosen] = useState<string[]>(['us_large_caps', 'crypto'])
  const [horizon, setHorizon] = useState('1w')
  const [extra, setExtra] = useState('')
  const [prog, setProg] = useState<ScanProgress | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    api.universes().then(setUniverses).catch((e) => setErr((e as Error).message))
    api.scanProgress().then(setProg).catch(() => {})
  }, [])
  useEffect(() => {
    if (!prog?.running) return
    let finished = false // two overlapping checks must not both load the result
    const id = setInterval(async () => {
      try {
        const p = await api.scanProgress()
        if (finished) return
        finished = !p.running
        setProg(p)
        setErr('')
        if (finished) onDone(await api.latestScan())
      } catch (e) {
        setErr((e as Error).message) // while it runs, the next check tries again
      }
    }, 2000)
    return () => {
      finished = true
      clearInterval(id)
    }
  }, [prog?.running, onDone])
  const symbols = extra.split(/[\s,]+/).filter(Boolean)
  const total = chosen.reduce((n, u) => n + (universes[u]?.length ?? 0), 0) + symbols.length
  const start = async () => {
    setErr('')
    try {
      setProg(await api.startScan(chosen, symbols, horizon))
    } catch (e) {
      setErr((e as Error).message)
    }
  }
  return (
    <div className="ideas-new">
      <fieldset>
        <legend className="vh">What to scan</legend>
        {Object.keys(universes).map((u) => (
          <label key={u}>
            <input type="checkbox" checked={chosen.includes(u)} onChange={(e) => setChosen(e.target.checked ? [...chosen, u] : chosen.filter((x) => x !== u))} />
            <span>{NAMES[u] ?? u} <span className="sm soft">{universes[u].length}</span></span>
          </label>
        ))}
      </fieldset>
      <div className="slabs">
        <label className="slab"><span>Anything else, separated by commas</span><input value={extra} onChange={(e) => setExtra(e.target.value)} placeholder="Symbols" /></label>
        <label className="slab"><span>How far ahead</span>
          <select value={horizon} onChange={(e) => setHorizon(e.target.value)}>
            <option value="1d">The next day</option><option value="1w">The next week</option><option value="1m">The next month</option><option value="1y">The next year</option>
          </select>
        </label>
        <button className="slab-go" disabled={prog?.running || total === 0} onClick={start}>{prog?.running ? 'Scanning…' : `Scan ${total} assets`}</button>
      </div>
      {prog?.running && <Running done={prog.done} total={prog.total}>{`${prog.done} of ${prog.total}. Checking ${prog.current}`}</Running>}
      {err && <p role="alert">{err}</p>}
    </div>
  )
}
