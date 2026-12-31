import type { JournalSettings, Position } from '../api'
import { isTokenAddress, pct, price, shortDate } from '../format'

/** How the journal writes money, prices and days. */
export const clean = (x: number) => (Math.abs(x) < 0.005 ? 0 : x)
export const money = (x: number) => {
  if (!Number.isFinite(x)) return '–'
  const v = clean(x)
  return `${v < 0 ? '−' : ''}$${Math.abs(v).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`
}
/** Trade prices keep their significant digits: a coin at 0.06395 must not show as 0.0640. */
export const tradePrice = (x?: number) => (x == null || !Number.isFinite(x) ? '–' : x >= 1 ? `$${price(x)}` : `$${Number(x.toPrecision(4))}`)
/** The same without cents that say nothing: $365. */
export const roundPrice = (x: number) => tradePrice(x).replace(/\.00$/, '')
/** 1% rather than 1.0%. */
export const rate = (x: number) => pct(x).replace(/\.0%$/, '%')
/** A typed number: undefined when blank, NaN when it isn't a number. */
export const num = (s: string) => (s.trim() === '' ? undefined : Number(s.replace(/[$,]/g, '')))
export const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`
export const day = (d?: string) => (d ? shortDate(d.slice(0, 10)) : '')

export const isCrypto = (s: string) => /-(USD|USDT|EUR|GBP|BTC|ETH)$/i.test(s.trim())
export const feeFor = (s: JournalSettings, symbol: string) => (isTokenAddress(symbol) ? s.feeToken : isCrypto(symbol) ? s.feeCrypto : s.feeStock)
export const kindOf = (p: Position) => (p.kind === 'token' ? 'Coin' : isCrypto(p.symbol) ? 'Crypto' : 'Stock')
export const nameOf = (p: Position) => (p.kind === 'token' ? p.name?.trim() || `${p.symbol.slice(0, 4)}…${p.symbol.slice(-4)}` : p.symbol)
export const pageOf = (p: Position) => (p.kind === 'token' ? `/token/${p.symbol}` : `/asset/${encodeURIComponent(p.symbol)}`)
