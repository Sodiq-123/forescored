/** Words and small sums the research pages share. */
import type { ResearchReport } from '../api'
import { isTokenAddress as isAddr, money as inCurrency, price } from '../format'

const MS_DAY = 86_400_000
export const isCoin = (s: string) => s.startsWith('cg:')
export const short = (s: string) => (isCoin(s) ? s.slice(3) : isAddr(s) ? `${s.slice(0, 4)}…${s.slice(-4)}` : s)
export const usd = (x?: number) => (x == null ? '–' : `$${x.toFixed(2)}`)
export const KIND: Record<string, string> = { stock: 'Stock', crypto: 'Crypto', token: 'Token' }
export const daysAgo = (iso: string, now: number) => Math.max(0, Math.floor((now - Date.parse(iso)) / MS_DAY))
export const agoDays = (n: number) => (n === 0 ? 'today' : n === 1 ? 'yesterday' : `${n} days ago`)
export const money = (x: number, kind: string) => (kind === 'stock' ? price(x) : inCurrency(x))

const VERDICT: Record<string, string> = { strong: 'strong', mixed: 'mixed', weak: 'weak' }
/** The verdict as a word for a table or a question. */
export const verdictWord = (f: string) => (f === 'insufficient' ? 'Not enough information' : f.charAt(0).toUpperCase() + f.slice(1))
/** The verdict as a sentence. It is about the project, never the price. */
export const verdictOn = (name: string, f: string) => (VERDICT[f] ? `${name.trim()} is ${VERDICT[f]}.` : `Too little is known about ${name.trim()}.`)

/** What stands in for the one-line answer that reports made before 19 November 2026 don't have. */
export const FALLBACK: Record<string, string> = {
  strong: 'The evidence about the project is mostly good.',
  mixed: 'Real strengths, and real problems.',
  weak: 'The evidence raises more problems than it settles.',
  insufficient: 'Not enough verified information to judge this one.',
}
export const NOT_PRICE = 'This is about the project, not the price. It isn’t advice to buy or sell, and a sound project can still fall in price.'

export type Sources = Map<number, { url: string; title?: string; retrieved: boolean }>
export const sourcesOf = (r: ResearchReport): Sources => new Map((r.sources ?? []).map((s) => [s.id, s]))

export interface Tally { positive: number; neutral: number; negative: number }
type Section = NonNullable<ResearchReport['sections']>[number]
export function tally(s: Section): Tally {
  const n: Tally = { positive: 0, neutral: 0, negative: 0 }
  for (const f of s.findings ?? []) n[f.tone] = (n[f.tone] ?? 0) + 1
  return n
}
export const tallyWords = (n: Tally) =>
  [n.positive && `${n.positive} good`, n.negative && `${n.negative} concern${n.negative > 1 ? 's' : ''}`, n.neutral && `${n.neutral} neutral`].filter(Boolean).join(', ') || 'Nothing found'
export const sectionTitle = (s: Section) => (s.key === 'red_flags' ? 'Red flags' : s.title.replace(/ \((Reddit|hacks|lawsuits|guidance)[^)]*\)$/, ''))
/** Red flags first, the rest as written. */
export const inOrder = (sections: ResearchReport['sections']) =>
  [...(sections ?? [])].sort((a, b) => Number(b.key === 'red_flags') - Number(a.key === 'red_flags'))
