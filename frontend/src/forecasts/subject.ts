/** One asset as the drawings need it, whichever part of the API it came from. */
import type { HorizonForecast, Report, SizeView, TodayRow } from '../api'
import { shortName } from '../format'
import { history, type HorizonKey, type Outlook, type Quote } from '../stage/forecast'
import { daysBetween, localDate, nextTradingDay } from './days'

export interface Subject {
  id: string
  name: string
  to?: string // its page
  quote: Quote
  change: number // its last move, per cent
  asOf: string // the day of that close; '' in examples
  target: string // the day the day-ahead forecast is for; '' in examples
  past: number[] // closes as per cent from today's price, oldest first
  outlooks: Partial<Record<HorizonKey, Outlook>>
  sizes: Partial<Record<HorizonKey, SizeView>>
  example?: boolean
}

/** The usual move of a size forecast, in per cent. */
export const usualPercent = (size: SizeView) => Math.expm1(size.usual) * 100

interface ForecastFields { available: boolean; pUp: number; base: number; p10?: number; p90?: number; status: string; signal: string; size?: SizeView; bigger: boolean }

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
    ...(range && { low: f.p10! * 100, high: f.p90! * 100 }),
    ...(f.size && { usual: usualPercent(f.size) }),
    ...(f.size?.tested && { chance: f.size.pBigger, usualChance: f.size.base }),
    bigger: f.bigger,
    ...(f.available && { up: f.pUp, usualUp: f.base }),
    ...(f.available && f.status === 'validated' && { call: f.signal.includes('BUY') ? 'up' as const : f.signal.includes('SELL') ? 'down' as const : undefined }),
  }
}

export const tradesEveryDay = (assetClass: string) => assetClass === 'crypto'

export function fromToday(r: TodayRow): Subject {
  return {
    id: r.symbol, name: r.name, to: `/asset/${encodeURIComponent(r.symbol)}`,
    quote: { price: r.price, currency: r.currency }, change: r.change1d * 100,
    asOf: r.asOf, target: r.asOf && nextTradingDay(r.asOf, tradesEveryDay(r.class)),
    past: history(r.closes.map((c) => c.price)),
    outlooks: Object.fromEntries(r.ranges.map((g) => [g.key, outlook(g)])),
    sizes: Object.fromEntries(r.ranges.flatMap((g) => (g.size ? [[g.key, g.size]] : []))),
  }
}

// Days until a forecast's day has surely gone by, with room for a long weekend.
const LASTS: Record<HorizonKey, number> = { '1d': 5, '1w': 11, '1m': 35, '1y': 370 }

/** Whether the day a forecast was for has passed. Assets are analysed again every morning, so it shouldn't happen. */
export const expired = (asOf: string, everyDay: boolean, h: HorizonKey, now: Date) =>
  !!asOf && daysBetween(asOf, localDate(now)) > LASTS[h] - (everyDay ? 3 : 0)

// Reports saved before the server sent "bigger": the same rule as SaysBigger in backend/internal/engine/method.go.
const saysBigger = (z: SizeView) => z.bigger ?? (z.tested && z.pBigger - z.base >= 0.1 - 1e-9)

export function fromReport(r: Report): Subject {
  const at = (key: string) => r.horizons.find((h) => h.key === key)
  return {
    id: r.symbol, name: shortName(r.name, r.symbol),
    quote: { price: r.price, currency: r.currency }, change: r.change1d * 100,
    asOf: r.asOf, target: at('1d')?.targetDate ?? '',
    past: history(r.chart.close),
    outlooks: Object.fromEntries(r.horizons.map((h) => [h.key, outlook({
      available: h.available, pUp: h.pUp, base: h.baseRate, p10: h.returnRange?.p10, p90: h.returnRange?.p90,
      status: h.status, signal: h.signal, size: h.size, bigger: !!h.size && saysBigger(h.size),
    })])),
    sizes: Object.fromEntries(r.horizons.flatMap((h) => (h.size ? [[h.key, h.size]] : []))),
  }
}
