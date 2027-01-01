/** One asset as the drawings need it, whichever part of the API it came from. */
import type { HorizonForecast, Report, SizeView, TodayRow } from '../api'
import { shortName } from '../format'
import { history, type HorizonKey, type Outlook, type Quote } from '../stage/forecast'
import { hasRunOut } from './runOut'

export interface Subject {
  id: string
  name: string
  to?: string // its page
  quote: Quote
  change: number // its last move, per cent
  asOf: string // the day of that close; '' in examples
  target: string // the day the day-ahead forecast is for; '' in examples, and where a holiday could move it
  past: number[] // closes as per cent from today's price, oldest first
  outlooks: Partial<Record<HorizonKey, Outlook>>
  sizes: Partial<Record<HorizonKey, SizeView>>
  ranOut?: Partial<Record<HorizonKey, string>> // the forecasts that have run out, with the day each was for
  example?: boolean
}

/** The usual move of a size forecast, in per cent. */
export const usualPercent = (size: SizeView) => Math.expm1(size.usual) * 100

interface ForecastFields { available: boolean; pUp: number; base: number; p10?: number; p90?: number; status: string; signal: string; size?: SizeView; bigger: boolean; often?: number; highHolds?: number; lowHolds?: number }

/**
 * Whether a range may be shown. The range and the chance of a rise come from different methods, so they can disagree:
 * a range that is all above today's price says nine in ten end higher, which can't stand beside a lower chance.
 */
export const rangeStands = (p10: number | undefined, p90: number | undefined, pUp: number) =>
  p10 != null && p90 != null && p10 < p90 && !(p10 >= 0 && pUp < 0.9) && !(p90 <= 0 && pUp > 0.1)

/** The same, for one horizon of a report. */
export const hasRange = (h: HorizonForecast) => h.available && rangeStands(h.returnRange?.p10, h.returnRange?.p90, h.pUp)

export function outlook(f: ForecastFields): Outlook {
  const range = f.available && rangeStands(f.p10, f.p90, f.pUp)
  return {
    ...(range && { low: f.p10! * 100, high: f.p90! * 100, ...(f.often && { often: f.often, highHolds: f.highHolds, lowHolds: f.lowHolds }) }),
    ...(f.size && { usual: usualPercent(f.size) }),
    ...(f.size?.tested && (f.size.limit
      ? { limit: Math.expm1(f.size.limit) * 100, chance: f.size.pBig, usualChance: f.size.record?.normal }
      : { chance: f.size.pBigger, usualChance: f.size.base })),
    bigger: f.bigger,
    ...(f.available && { up: f.pUp, usualUp: f.base }),
    ...(f.available && f.status === 'validated' && { call: f.signal.includes('BUY') ? 'up' as const : f.signal.includes('SELL') ? 'down' as const : undefined }),
  }
}

export const tradesEveryDay = (assetClass: string) => assetClass === 'crypto'

/** `at`: which forecasts have run out by then; see runOut.ts. */
export function fromToday(r: TodayRow, at: number): Subject {
  const live = r.ranges.filter((g) => !hasRunOut(g, at))
  return {
    id: r.symbol, name: r.name, to: `/asset/${encodeURIComponent(r.symbol)}`,
    quote: { price: r.price, currency: r.currency }, change: r.change1d * 100,
    asOf: r.asOf, target: (r.daysSure && live.find((g) => g.key === '1d')?.target) || '',
    past: history(r.closes.map((c) => c.price)),
    outlooks: Object.fromEntries(live.map((g) => [g.key, outlook(g)])),
    sizes: Object.fromEntries(live.flatMap((g) => (g.size ? [[g.key, g.size]] : []))),
    ranOut: Object.fromEntries(r.ranges.flatMap((g) => (hasRunOut(g, at) ? [[g.key, g.target ?? '']] : []))),
  }
}

// Reports saved before the server sent "bigger": the same rule as SaysBigger in backend/internal/engine/method.go.
const saysBigger = (z: SizeView) => z.bigger ?? (z.tested && (z.pBigger ?? 0) - (z.base ?? 0) >= 0.1 - 1e-9)

export function fromReport(r: Report): Subject {
  const at = (key: string) => r.horizons.find((h) => h.key === key)
  return {
    id: r.symbol, name: shortName(r.name, r.symbol),
    quote: { price: r.price, currency: r.currency }, change: r.change1d * 100,
    asOf: r.asOf, target: (r.daysSure !== false && at('1d')?.available && at('1d')?.targetDate) || '',
    past: history(r.chart.close),
    outlooks: Object.fromEntries(r.horizons.map((h) => [h.key, outlook({
      available: h.available, pUp: h.pUp, base: h.baseRate, p10: h.returnRange?.p10, p90: h.returnRange?.p90,
      status: h.status, signal: h.signal, size: h.size, bigger: !!h.size && saysBigger(h.size),
      often: h.range?.often ?? h.range?.held, highHolds: h.range?.highHolds, lowHolds: h.range?.lowHolds,
    })])),
    sizes: Object.fromEntries(r.horizons.flatMap((h) => (h.size ? [[h.key, h.size]] : []))),
    ranOut: Object.fromEntries(r.horizons.flatMap((h) => (h.runOut ? [[h.key, h.targetDate]] : []))),
  }
}
