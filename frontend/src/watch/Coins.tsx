import { Link } from 'react-router-dom'
import type { TokenBrief } from '../api'
import { Move } from '../forecasts/Figures'
import { ago } from '../format'
import { coinPrice, usd } from '../coin/money'

export interface WatchedCoin { address: string; chain: string; brief?: TokenBrief }

const IDENTITY: Record<TokenBrief['identity'], string> = {
  original: 'The listed coin',
  different_project: 'Same ticker as a bigger coin',
  lookalike: 'Not the listed one',
  unlisted: 'Not listed on CoinGecko',
  listed: 'Listed on CoinGecko',
  unknown: '',
}

/** Coins are checked, never forecast. The bar is the whole supply; the dark part belongs to ten wallets. */
export function Coins({ coins, busy, onCheck, onRemove }: { coins: WatchedCoin[]; busy: Record<string, boolean>; onCheck: (address: string) => void; onRemove: (address: string) => void }) {
  return (
    <section className="wrap watch-coins">
      <h2 className="section-title">{coins.length > 1 ? 'Coins we check, not forecast' : 'A coin we check, not forecast'}</h2>
      <p className="soft">There isn’t enough history to test a forecast for these. We check each one for known dangers at every update. A clean check doesn’t make a coin safe.</p>
      <ul className="plain-list">
        {coins.map(({ address, chain, brief: b }) => {
          const name = b?.name.trim() ?? `${address.slice(0, 6)}…`
          return (
            <li key={address}>
              <div className="watch-coin-top">
                <h3><Link to={`/token/${address}`}>{name}</Link></h3>
                <p className="watch-coin-says">{b ? b.verdict.replace(/ \(.*/, ', still risky') : 'Not checked yet'}</p>
              </div>
              {b && b.top10 > 0 && (
                <div className="watch-coin-own">
                  <span aria-hidden="true"><i style={{ width: `${Math.min(100, b.top10 * 100)}%` }} /></span>
                  <p>Ten wallets hold {Math.round(b.top10 * 100)}%</p>
                </div>
              )}
              <div className="watch-coin-facts">
                {b && <p>{coinPrice(b.priceUsd)} {b.change24h ? <span className="soft"><Move percent={b.change24h * 100} /> in 24h</span> : null}</p>}
                {b && <p><span className="soft">Market cap</span> {usd(b.marketCap)}</p>}
                {b && <p><span className="soft">Liquidity</span> {usd(b.liquidity)}</p>}
                {b && <p>{b.reds} red, {b.ambers} amber{b.unchecked ? `, ${b.unchecked} unanswered` : ''}</p>}
              </div>
              <p className="watch-do sm">
                <span className="soft">{b ? `${b.symbol} on ${b.chainLabel}` : chain}{b && IDENTITY[b.identity] && <>, <b>{IDENTITY[b.identity].toLowerCase().replace('coingecko', 'CoinGecko')}</b></>}{b && `, checked ${ago(b.checkedAt)}`}</span>
                <button className="txt" disabled={busy[address]} onClick={() => onCheck(address)} aria-label={`Check ${name} again`}>{busy[address] ? 'Checking…' : 'Check again'}</button>
                <button className="txt" onClick={() => onRemove(address)} aria-label={`Remove ${name}`}>Remove</button>
              </p>
            </li>
          )
        })}
      </ul>
    </section>
  )
}
