/**
 * Where the running share right is drawn, so that the line touches "Beats
 * guessing." exactly when the share is 50% or less.
 *
 * Above 50% the line is kept clear of the tops of the letters; at 50% or
 * below it is drawn inside them. Between two days it may only cross over in
 * the last stretch before the day that crossed.
 */
import { clamp, type Point } from '../stage/geometry'
import { capHeight, ink } from '../stage/ink'
import { BITE, clearance } from '../stage/scale'
import { daysBetween } from '../forecasts/days'
import { share, type Standing } from './marked'

export interface RunningLayout {
  size: number // of the words, px
  stroke: number
  baseline: number
  height: number
  middle: number // where 50% is drawn, px from the top
  xs: number[] // of each day
  xEnd: number
  first: number // the first day at 50% or less; -1 if there is none
  y(share: number): number
}

const STEEP = 0.177 // of a capital's height for each point, when there's room

export function runningLayout(days: Standing[], text: string, width: number, narrow: boolean): RunningLayout {
  const size = narrow ? Math.min(92, width * 0.128) : Math.min(118, width * 0.0815)
  const stroke = narrow ? 4.5 : 7
  const cap = capHeight() * size
  const shares = days.map(share)
  const best = Math.max(0, Math.max(...shares) - 50), worst = Math.max(0, 50 - Math.min(...shares))
  const up = Math.min(STEEP, 1.35 / best) * cap // px for each point above 50%
  const down = Math.min(STEEP * 0.8, 0.53 / worst) * cap // and below it, never out of the letters
  const middle = best * up + (narrow ? 30 : 28)
  const above = size * (ink(text, 500).above - capHeight()) + clearance(stroke)
  const inside = size * (capHeight() - xHeight()) + BITE
  const xEnd = width - (narrow ? 10 : 14)
  const span = daysBetween(days[0].date, days[days.length - 1].date) || 1
  return {
    size, stroke, middle, xEnd,
    baseline: middle + cap,
    height: Math.round(middle + cap * 1.24 + (narrow ? 30 : 36)),
    xs: days.map((d) => (daysBetween(days[0].date, d.date) / span) * xEnd),
    first: shares.findIndex((s) => s <= 50),
    y: (s) => (s > 50 ? middle - above - (s - 50) * up : middle + inside + (50 - s) * down),
  }
}

const xHeight = () => ink('a', 500).above

/** The line up to a day, and on towards the next one when it is being dragged. */
export function runningLine(l: RunningLayout, days: Standing[], at: number, x?: number): Point[] {
  const y = (i: number) => l.y(share(days[i]))
  const line = l.xs.slice(0, at + 1).map((px, i): Point => [px, y(i)])
  if (x === undefined || at >= days.length - 1) return line
  const k = clamp((x - l.xs[at]) / (l.xs[at + 1] - l.xs[at]), 0, 1)
  const towards = y(at) + (y(at + 1) - y(at)) * k
  // It isn't the next day yet, so stay on this day's side of 50%.
  const edge = share(days[at]) > 50 ? Math.min(towards, l.y(50 + 1e-9)) : Math.max(towards, l.y(50))
  return [...line, [l.xs[at] + (l.xs[at + 1] - l.xs[at]) * k, edge]]
}
