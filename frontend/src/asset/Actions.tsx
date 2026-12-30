import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../api'
import { useDismiss } from '../hooks'

interface Props { symbol: string; running: boolean; hasLLM: boolean; onRun: (llm: boolean, force: boolean) => void }

/** What can be done with an asset: follow it, read about it, analyse it again. */
export function Actions({ symbol, running, hasLLM, onRun }: Props) {
  const [watching, setWatching] = useState<boolean | null>(null)
  const [error, setError] = useState('')
  const [menu, setMenu] = useState(false)
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    api.watchlist().then((w) => setWatching(w.some((x) => x.symbol === symbol)), () => setWatching(false))
  }, [symbol])
  useDismiss(box, () => setMenu(false))
  const add = () => {
    setError('')
    api.addWatch(symbol).then(() => setWatching(true), (e: Error) => setError(e.message))
  }
  const run = (llm: boolean) => {
    setMenu(false)
    onRun(llm, true)
  }
  return (
    <>
      {error && <span role="alert">{error}</span>}
      {watching ? <span className="soft">On your watchlist</span> : <button className="txt" disabled={watching === null} onClick={add}>Add to watchlist</button>}
      <Link className="txt" to={`/research/${encodeURIComponent(symbol)}`}>Research</Link>
      <div className="dropdown" ref={box}>
        <button className="txt" onClick={() => setMenu(!menu)} aria-expanded={menu} disabled={running}>{running ? 'Analysing…' : 'Refresh'}</button>
        {menu && (
          <div className="menu">
            <button onClick={() => run(false)}>Quick refresh<span className="sub">Prices and model, about a minute</span></button>
            <button onClick={() => run(true)}>Full analysis<span className="sub">{hasLLM ? 'Also has the AI analyst read the news' : 'AI analyst not set up on this server'}</span></button>
          </div>
        )}
      </div>
    </>
  )
}
