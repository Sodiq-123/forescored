import { useEffect, useMemo, useState } from 'react'
import { api, type CoinMatch, type SearchResult, type TokenSearchResult } from './api'
import { isTokenAddress } from './format'

export type SearchItem =
  | { kind: 'asset'; key: string; symbol: string; name: string; meta: string }
  | { kind: 'token'; key: string; address: string; name: string; meta: string; warning?: string; badge?: string }
  | { kind: 'coin'; key: string; id: string; name: string; meta: string }

export type SearchPick = { kind: 'asset'; symbol: string } | { kind: 'token'; address: string } | { kind: 'coin'; id: string }

export const toPick = (it: SearchItem): SearchPick =>
  it.kind === 'asset' ? { kind: 'asset', symbol: it.symbol.toUpperCase() } : it.kind === 'coin' ? { kind: 'coin', id: it.id } : { kind: 'token', address: it.address }

/** The page a search result opens. */
export const pagePath = (p: SearchPick) =>
  p.kind === 'coin' ? `/research/cg:${p.id}` : p.kind === 'token' ? `/token/${p.address}` : `/asset/${encodeURIComponent(p.symbol.toUpperCase())}`

const usd = (x: number) => (x >= 1e9 ? `$${(x / 1e9).toFixed(1)}B` : x >= 1e6 ? `$${(x / 1e6).toFixed(1)}M` : x >= 1e3 ? `$${(x / 1e3).toFixed(0)}K` : `$${x.toFixed(0)}`)

/** Stocks, funds, crypto, coins on any blockchain (`coins`) and tokens matching a
 * query, once typing pauses. A pasted token address is its own only result. */
export function useSearch(query: string, coins: boolean, adding = false): SearchItem[] {
  const [assets, setAssets] = useState<SearchResult[]>([])
  const [tokens, setTokens] = useState<TokenSearchResult[]>([])
  const [coinList, setCoinList] = useState<CoinMatch[]>([])
  const t = query.trim()
  const searchable = !!t && !isTokenAddress(t)

  useEffect(() => {
    if (!searchable) return
    let current = true // a slow reply for an earlier query must not replace this one's results
    const load = <T,>(p: Promise<T[] | null>, set: (r: T[]) => void) => p.catch(() => null).then((r) => { if (current) set(r ?? []) })
    const id = setTimeout(() => {
      const none = Promise.resolve(null)
      load(api.search(t), setAssets)
      load(t.length >= 2 ? api.tokenSearch(t) : none, setTokens)
      load(t.length >= 2 && coins ? api.coinSearch(t).then((r) => (r ?? []).filter((c) => c.rank)) : none, setCoinList)
    }, 300)
    return () => {
      current = false
      clearTimeout(id)
    }
  }, [t, searchable, coins])

  // An emptied box forgets its results, so the next search doesn't start by showing them.
  const [had, setHad] = useState(searchable)
  if (had !== searchable) {
    setHad(searchable)
    if (!searchable) {
      setAssets([])
      setTokens([])
      setCoinList([])
    }
  }

  return useMemo((): SearchItem[] => {
    if (!t) return []
    if (!searchable) return [{ kind: 'token', key: t, address: t, name: adding ? 'Add this token address' : 'Open the token safety report', meta: 'Solana · Ethereum · Base' }]
    return [
      ...assets.map((r): SearchItem => ({ kind: 'asset', key: 'a' + r.symbol, symbol: r.symbol, name: r.name, meta: `${r.type} · ${r.exchange}` })),
      ...coinList.slice(0, 3).map((c): SearchItem => ({
        kind: 'coin', key: 'c' + c.id, id: c.id, name: `${c.symbol} · ${c.name}`, meta: `#${c.rank} on CoinGecko · research the coin itself`,
      })),
      ...tokens.slice(0, 6).map((r): SearchItem => ({
        kind: 'token', key: 't' + r.chain + r.address, address: r.address, name: `${r.symbol} · ${r.name}`,
        meta: `${r.chain} · ${r.address.slice(0, 6)}…${r.address.slice(-4)} · liquidity ${usd(r.liquidity)} · ${r.ageDays < 1 ? 'new today' : `${Math.round(r.ageDays)}d old`}`,
        warning: r.warning,
        badge: r.original
          ? r.listing
            ? `✓ Original: CoinGecko lists this address as ${r.listing.name}${r.listing.rank ? ` (#${r.listing.rank})` : ''}`
            : '✓ Likely original: most liquid token over a month old (not listed on CoinGecko, so verify the address)'
          : undefined,
      })),
    ]
  }, [t, searchable, adding, assets, coinList, tokens])
}
