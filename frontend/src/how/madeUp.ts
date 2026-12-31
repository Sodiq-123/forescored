/** Made-up prices for the drawings on How it works, laid out in px. */
import type { Point } from '../stage/geometry'
import { clamp } from '../stage/geometry'
import { random } from '../stage/noise'

/** A made-up price from 0 to 1: it wanders, and ends higher than it began. */
export function madeUp(count: number, seed: number, climb = 0.6): number[] {
  const next = random(seed)
  let v = 0
  const wander = Array.from({ length: count }, () => (v += next() - 0.5))
  const low = Math.min(...wander), high = Math.max(...wander)
  const mixed = wander.map((x, i) => ((x - low) / (high - low || 1)) * (1 - climb) + (i / (count - 1)) * climb)
  const [a, b] = [Math.min(...mixed), Math.max(...mixed)]
  return mixed.map((x) => (x - a) / (b - a))
}

/** The price across a box, highest at the top. */
export const across = (prices: number[], width: number, top: number, bottom: number): Point[] =>
  prices.map((p, i) => [(i / (prices.length - 1)) * width, bottom - p * (bottom - top)])

/** The price drawn so it ends exactly at `middle`, never further from it than `reach`. */
export function endingAt(prices: number[], width: number, middle: number, reach: number): Point[] {
  const last = prices[prices.length - 1], most = Math.max(...prices.map((p) => Math.abs(p - last))) || 1
  return prices.map((p, i) => [(i / (prices.length - 1)) * width, middle - ((p - last) / most) * reach])
}

/** How high, or how low, the line gets under something `room` px wide starting at x. */
export function edge(line: Point[], x: number, room: number, over: boolean): number {
  const near = line.filter((p) => p[0] >= x - 4 && p[0] <= x + room).map((p) => p[1])
  return over ? Math.min(...near) : Math.max(...near)
}

/** The runs of the price shaped most like its last `length` days, best first, none overlapping another. */
export function alike(prices: number[], length: number, count: number): number[] {
  const shape = (at: number) => prices.slice(at, at + length).map((p) => p - prices[at])
  const now = shape(prices.length - length), found: number[] = []
  const all = Array.from({ length: prices.length - 2 * length }, (_, at) => ({ at, off: shape(at).reduce((s, p, i) => s + (p - now[i]) ** 2, 0) }))
  for (const { at } of all.sort((a, b) => a.off - b.off)) {
    if (found.length < count && found.every((f) => Math.abs(f - at) >= length * 1.6)) found.push(at)
  }
  return found
}

export interface Fall { line: Point[]; high: { left: number; baseline: number }; low: { left: number; baseline: number } }
/** A week: the price stays under one limit, then goes straight through the middle of the other's letters. */
export function fall(width: number, height: number, size: number, cap: number): Fall {
  const left = width * (width < 600 ? 0.12 : 0.36), next = random(77)
  const high = { left, baseline: Math.round(height * 0.2 + cap / 2) }, low = { left, baseline: Math.round(height * 0.74 + cap / 2) }
  const from = height * 0.47, to = low.baseline - cap * 0.42, step = width < 600 ? 9 : 16, line: Point[] = []
  for (let x = 0; x < width + step; x += step) {
    const k = clamp((x / (left - size * 0.15)), 0, 1)
    line.push([Math.min(x, width), from + (to - from) * k ** 3 + (next() - 0.5) * cap * (k < 1 ? 0.75 : 0.28)])
  }
  return { line, high, low }
}
