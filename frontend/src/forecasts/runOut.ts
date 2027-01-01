/**
 * The one rule on when a forecast has run out: the day it was for has closed at its exchange, or it has been marked.
 * The server applies it to everything it sends (Settle in backend/internal/engine/runout.go). `endsAt` lets a page
 * that stays open go on applying it. A run-out forecast is said to have run out, and never shown as live.
 */
import type { Report } from '../api'

export interface Ends { endsAt?: string; runOut?: boolean }

/** `at` is a moment in ms: now, or lastEnd below. */
export const hasRunOut = (f: Ends | undefined, at: number) => !!f && (!!f.runOut || (!!f.endsAt && Date.parse(f.endsAt) <= at))

/** When the latest of these ran out, or 0. It changes only as another does, so a page can keep its drawings until then. */
export const lastEnd = (all: Ends[], now: Date) =>
  all.reduce((last, f) => { const t = f.endsAt ? Date.parse(f.endsAt) : 0; return t <= now.getTime() ? Math.max(last, t) : last }, 0)

/** A report without the forecasts that have run out. */
export const live = (r: Report, at: number): Report => ({
  ...r, horizons: r.horizons.map((h) => (hasRunOut(h, at) ? { ...h, runOut: true, available: false, reason: 'This forecast has run out.', size: undefined, range: undefined } : h)),
})
