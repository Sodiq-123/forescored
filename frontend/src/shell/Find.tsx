import { useEffect, useId, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { api, type WatchItem } from '../api'
import { isTokenAddress, money, shortName } from '../format'
import { pagePath, toPick, useSearch } from '../search'
import { useIsAdmin } from '../session'
import { HORIZONS, type HorizonKey } from '../stage/forecast'
import { ADMIN, BAR, MENU } from './pages'
import { useDialog } from './useDialog'

interface Found { key: string; to: string; name: string; note: string; more?: string; words?: string }

const AHEAD: Record<HorizonKey, string> = { '1d': 'next day', '1w': 'next week', '1m': 'next month', '1y': 'next year' }
const matches = (f: Found, words: string[]) => words.every((w) => `${f.name} ${f.words ?? ''}`.toLowerCase().includes(w))

/** Opens any page, anything on the person's list, and any stock, fund, coin or token there is. */
export function Find({ open, onClose }: { open: boolean; onClose: () => void }) {
  const dialog = useDialog(open, onClose)
  return <dialog className="finder" aria-label="Find" {...dialog}>{open && <Finder onClose={onClose} />}</dialog>
}

function Finder({ onClose }: { onClose: () => void }) {
  const admin = useIsAdmin()
  const nav = useNavigate()
  const id = useId()
  const [q, setQ] = useState('')
  const [at, setAt] = useState('') // by key: late results can move a row
  const [list, setList] = useState<WatchItem[]>([])
  useEffect(() => {
    api.watchlist().then(setList).catch(() => {}) // pages and search still work
  }, [])
  const found = useSearch(q, true)

  const words = q.trim().toLowerCase().split(/\s+/).filter(Boolean)
  const mine = list.map((it): Found => ({
    key: it.symbol, to: `/asset/${encodeURIComponent(it.symbol)}`, name: shortName(it.name, it.symbol), words: it.symbol, note: it.price != null ? money(it.price, it.currency) : '',
  }))
  const pages = [...BAR, ...MENU, ...(admin ? [ADMIN] : [])].map((p): Found => ({ key: p.to, to: p.to, name: p.label, note: 'Page' }))
  const results: Found[] = !words.length ? [...mine, ...pages] : [
    ...[
      ...mine,
      ...mine.flatMap((m) => HORIZONS.map((h): Found => ({ ...m, key: `${m.key} ${h}`, to: `${m.to}?h=${h}`, name: `${m.name}, ${AHEAD[h]}`, note: '' }))),
      ...pages,
    ].filter((f) => matches(f, words)),
    ...found.filter((r) => r.kind !== 'asset' || !list.some((it) => it.symbol === r.symbol)).map((r): Found => ({
      key: r.key, to: pagePath(toPick(r)), name: r.kind === 'asset' ? `${r.name} (${r.symbol})` : r.name, note: r.meta,
      more: r.kind !== 'token' ? undefined : r.warning ? `⚠ ${r.warning}` : r.badge,
    })),
  ]
  const typed = q.trim()
  // A symbol typed in full opens without waiting for the search.
  if (typed && !results.length && !/\s/.test(typed) && !isTokenAddress(typed)) {
    results.push({ key: 'typed', to: pagePath({ kind: 'asset', symbol: typed }), name: `Open ${typed.toUpperCase()}`, note: 'Symbol' })
  }
  const chosen = Math.max(0, results.findIndex((r) => r.key === at))
  const move = (by: number) => {
    const next = (chosen + by + results.length) % (results.length || 1)
    setAt(results[next]?.key ?? '')
    document.getElementById(`${id}-${next}`)?.scrollIntoView({ block: 'nearest' })
  }
  const go = (f?: Found) => {
    if (!f) return
    onClose()
    nav(f.to)
  }

  return (
    <>
      <input
        value={q} autoFocus type="text" role="combobox" aria-expanded="true" aria-controls={id} aria-activedescendant={results.length ? `${id}-${chosen}` : undefined}
        aria-label="Find an asset, a coin address or a page" placeholder="An asset, a coin address or a page" autoComplete="off" spellCheck={false}
        onChange={(e) => { setQ(e.target.value); setAt('') }}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); move(e.key === 'ArrowDown' ? 1 : -1) }
          if (e.key === 'Enter') go(results[chosen])
        }}
      />
      <ul id={id} role="listbox" aria-label="Results" className="plain-list">
        {results.map((r, i) => (
          <li key={r.key} id={`${id}-${i}`} role="option" aria-selected={i === chosen} className={i === chosen ? 'on' : undefined} onPointerMove={() => r.key !== at && setAt(r.key)} onClick={() => go(r)}>
            <span>{r.name}{r.more && <span className="soft sm">{r.more}</span>}</span>
            <span className="soft">{r.note}</span>
          </li>
        ))}
        {!results.length && <li className="none">Nothing called that yet. Try a name, a symbol like AAPL, or a coin’s address.</li>}
      </ul>
    </>
  )
}
