/** A wall of forecasts with one true statement under them, and the line that crosses each of them out. */
import { touches, type Box, type Point } from '../stage/geometry'
import { capHeight, textWidth } from '../stage/ink'
import { random } from '../stage/noise'

export const NARROW = 900 // px; at or below, the wall stands above the form. The same width as in the CSS
export const WEIGHT = 600
const SPACING = -0.045 // em, as in account.css
const LONGEST = ['Not signed in.', 'Not a member.'] // the size suits these, so it's the same on every page
/** Above the statement, and how far each starts from the edge, in em. Some run off the wall on purpose. */
const FORECASTS: [text: string, shift: number][] = [['Not this high.', -0.05], ['Not this calm.', 0.2], ['Not this low.', -0.4], ['Not so fast.', 0.42]]

export interface Row { text: string; size: number; left: number; baseline: number; line: Point[]; wait: number }
export interface WallLayout { rows: Row[]; stroke: number; dot: number }

/** `top` is the room kept for the logo. The last row is the statement. */
export function wallLayout(statement: string, width: number, height: number, top: number, narrow: boolean): WallLayout {
  const left = narrow ? 36 : 56, right = narrow ? 14 : 32
  const fits = (width - left - right) / Math.max(...LONGEST.map((t) => textWidth(t, WEIGHT, SPACING)))
  const room = height - top - (narrow ? 8 : 20)
  const count = Math.max(3, Math.min(FORECASTS.length + 1, Math.round(room / (fits * 1.12))))
  const tall = room / count, stroke = narrow ? 5 : 9, dot = narrow ? 7 : 12
  const texts: [string, number][] = [...FORECASTS.slice(-(count - 1)), [statement, 0]]
  const rows = texts.map(([text, shift], i): Row => {
    const last = i === count - 1
    const size = Math.min(tall * 1.04, fits * (last ? 1 : 1.3)), cap = size * capHeight(WEIGHT)
    const baseline = Math.round(top + tall * (i + 0.5) + cap / 2)
    return { text, size, baseline, left: last ? left : shift * size, line: price(width, baseline - cap * 0.36, cap, narrow, 907 + i * 61), wait: last ? left - dot * 2 - 6 : -30 }
  })
  return { rows, stroke, dot }
}

/** A price that wanders along the middle of the letters, from edge to edge. */
function price(width: number, y: number, cap: number, narrow: boolean, seed: number): Point[] {
  const next = random(seed), step = narrow ? 11 : 24, points: Point[] = []
  const slow = next() * 6
  for (let x = -20; x < width + 20 + step; x += step) points.push([x, y + Math.sin(slow + x / width * 5) * cap * 0.07 + (next() - 0.5) * cap * 0.15])
  return points
}

/** The line drawn as far as x. */
export function upTo(points: Point[], x: number): Point[] {
  const done = points.filter((p) => p[0] < x), next = points[done.length], last = done[done.length - 1]
  if (!last) return []
  return next ? [...done, [x, last[1] + ((next[1] - last[1]) * (x - last[0])) / (next[0] - last[0])]] : done
}

/** How many forecasts are crossed out once this share of the form is answered: one when you arrive, and the last only when it all is. */
export function crossedBy(share: number, forecasts: number): number {
  const before = forecasts > 1 ? 1 : 0
  return before + Math.floor(share * (forecasts - before) + 1e-9)
}

export const crosses = (line: Point[], stroke: number, letters: Box[]) => letters.some((l) => touches(line, stroke, l))
