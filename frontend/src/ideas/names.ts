import type { RankDriver } from '../api'
import { shortName } from '../format'

/** "Soybean Futures,Nov-2026" is Soybean, and "shiba-inu" is Shiba inu. The symbol if the name is too long to set large. */
export function assetName(name: string, symbol: string): string {
  let n = name.trim().replace(/\s*Futures.*$/, '').replace(/,?\s+[A-Z][a-z]{2}[ -]\d{2,4}$/, '')
  if (/^[a-z]+(-[a-z]+)*$/.test(n)) n = n[0].toUpperCase() + n.slice(1).replace(/-/g, ' ')
  return shortName(n, symbol).replace(/^The /, '').replace(/,? Co\.?$/, '')
}

// Plain words for where an asset sits within its group on each input: [low, high].
const PLAIN: Record<string, [string, string]> = {
  ret_1: ['weak last day', 'strong last day'], ret_5: ['weak last week', 'strong last week'], ret_21: ['weak last month', 'strong last month'],
  ret_63: ['weak last 3 months', 'strong last 3 months'], mom_12_1: ['weak past year', 'strong past year'], mom_vol: ['weak past year', 'strong past year'],
  dist_sma20: ['low vs its 20-day average', 'high vs its 20-day average'], dist_sma50: ['low vs its 50-day average', 'high vs its 50-day average'],
  dist_sma200: ['low vs its 200-day average', 'high vs its 200-day average'], sma50_200: ['weak long-term trend', 'strong long-term trend'],
  adx_dir: ['weak trend', 'strong uptrend'], rsi14: ['oversold', 'overbought'], stoch14: ['oversold', 'overbought'], bb_z20: ['stretched low', 'stretched high'],
  macd_hist: ['losing momentum', 'gaining momentum'], vol_21: ['calmer than most', 'swings more than most'], atr_pct: ['small daily swings', 'big daily swings'],
  vol_ratio: ['calming down', 'getting choppier'], dist_52w_high: ['far below its 52-week high', 'near its 52-week high'],
  dist_52w_low: ['near its 52-week low', 'far above its 52-week low'], volume_z: ['quiet trading', 'busy trading'], obv_flow: ['money flowing out', 'money flowing in'],
  rel_strength_63: ['lagging the market', 'beating the market'], funding_7d: ['cheap to bet on', 'expensive to bet on'], funding_z: ['cheap to bet on', 'expensive to bet on'],
}

/** The two inputs that matter most, in plain words: what lifts the rank and what lowers it. */
export function reasons(drivers: RankDriver[] | null): { helps: string[]; hurts: string[] } {
  const all = drivers ?? [], strong = all.filter((d) => d.percentile <= 0.33 || d.percentile >= 0.67)
  const out = { helps: [] as string[], hurts: [] as string[] }
  for (const d of (strong.length ? strong : all).slice(0, 2)) {
    const words = PLAIN[d.key]?.[d.percentile >= 0.5 ? 1 : 0] ?? `${d.percentile >= 0.67 ? 'high' : d.percentile <= 0.33 ? 'low' : 'middling'} ${d.label.toLowerCase()}`
    const side = d.contribution >= 0 ? out.helps : out.hurts
    if (!side.includes(words)) side.push(words)
  }
  return out
}
/** "Weak last month, near its 52-week low" */
export const phrase = (words: string[]) => words.join(', ').replace(/^./, (c) => c.toUpperCase())

/** Half the width of the scale round 50%: 10 points, or more if something lies outside. */
export const reach = (chances: number[]) => Math.max(0.1, Math.ceil(Math.max(0, ...chances.map((p) => Math.abs(p - 0.5))) * 20 - 1e-9) / 20)
