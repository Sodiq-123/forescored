import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import type { TokenReport } from '../api'

const CHAIN: Record<string, string> = { solana: 'Solana', ethereum: 'Ethereum', base: 'Base' }

/** Is this the coin people mean by its ticker? Said first, before any analysis. */
export function Identity({ rep }: { rep: TokenReport }) {
  const sym = rep.symbol.trim().toUpperCase(), l = rep.listing, o = rep.lookalike
  const rank = (r?: number) => (r ? ` (#${r} by market cap)` : '')
  if (rep.identity === 'listed' && l)
    return (
      <div className="sky"><p className="coin-identity">
        <b>CoinGecko lists this address as <a href={l.url} target="_blank" rel="noreferrer">{l.name}</a>.</b> We couldn’t check whether a bigger coin is also called {sym}.
      </p></div>
    )
  if (l && !o)
    return (
      <div className="sky"><p className="coin-identity">
        <b>✓ This is the original {sym}.</b> CoinGecko lists this exact address as <a href={l.url} target="_blank" rel="noreferrer">{l.name}</a>{rank(l.rank)}. That says which coin it is, not whether it’s safe.
      </p></div>
    )
  if (o?.elsewhere)
    return (
      <Warning title={`This is not ${o.name}.`}>
        CoinGecko’s {sym} is {o.name}{rank(o.rank)}, which isn’t on Solana, Ethereum or Base at all, so any {sym} on {rep.chainLabel} is a lookalike.{' '}
        <Link to={`/research/cg:${o.id}`}>Research the real {o.name}</Link>
      </Warning>
    )
  if (o)
    return (
      <Warning title={l ? `A bigger, different coin is also called ${sym}.` : `This is not the listed ${sym}.`}>
        {l ? `This one is listed as ${l.name}${rank(l.rank)}. ` : 'It copies the ticker at a different address. '}
        CoinGecko’s {sym} is <b>{o.name}</b>{rank(o.rank)} at <span className="coin-address">{o.address}</span> on {CHAIN[o.chain] ?? o.chain}.{' '}
        <Link to={`/token/${o.address}`}>Open the original</Link>
      </Warning>
    )
  if (rep.identity === 'unknown')
    return (
      <Warning title={`We couldn’t check whether this is the real ${sym}.`}>
        CoinGecko’s listings didn’t answer. Try again in a minute, or copy the address from the project’s own website or account and check that it matches: <span className="coin-address">{rep.address}</span>
      </Warning>
    )
  if (rep.identity === 'unlisted' || rep.flags.some((f) => f.area === 'Identity'))
    return (
      <Warning title={`We can’t confirm this is the original ${sym}.`}>
        It isn’t listed on CoinGecko, so nothing independent ties this address to the name. Copy the address from the project’s own website or account and check that it matches: <span className="coin-address">{rep.address}</span>
      </Warning>
    )
  return null
}

function Warning({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="coin-warning">
      <div className="wrap"><h2>{title}</h2><p>{children}</p></div>
    </section>
  )
}
