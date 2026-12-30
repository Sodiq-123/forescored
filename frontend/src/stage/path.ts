import { type Box, type Point } from './geometry'
import { noise } from './noise'
import { BITE, breaks, clearance, type Claim } from './scale'

export interface PathShape {
  x0: number // today
  xWords: number // where the words start
  y0: number
  stroke: number
  grain: number // px between the wiggles; 0 for a straight line
  wiggle: number // px, their usual height
}

/**
 * The line from today's price to the price being tried. It wiggles like a
 * price, but only as far as it has room: it can't stray into letters that
 * stand, or out of letters it is crossing.
 */
export function trialPath(shape: PathShape, to: Point, value: number, words: { claim: Claim; box: Box }[]): Point[] {
  const { x0, y0, grain } = shape
  const [tx, ty] = to
  const run = tx - x0
  if (run < 4) return [to]
  const rise = Math.min((shape.xWords - x0) * 0.92, run * 0.8) // px it takes to reach the new price
  if (!grain) return [[x0 + rise, ty], to]

  const clear = clearance(shape.stroke)
  const lanes = words.map(({ claim, box }) => {
    const [top, bottom] = breaks(claim, value)
      ? [box.top + BITE, box.bottom - BITE]
      : ty < (box.top + box.bottom) / 2 ? [-Infinity, box.top - clear + 0.5] : [box.bottom + clear - 0.5, Infinity]
    return { left: box.left - clear - 1, right: box.right + clear + 1, top, bottom }
  })
  const room = (x: number) => lanes.reduce((r, l) => (x < l.left - grain || x > l.right + grain ? r : Math.min(r, Math.max(0, ty - l.top), Math.max(0, l.bottom - ty))), Infinity)

  const xs: number[] = []
  for (let x = (Math.ceil(x0 / grain) + 1) * grain; x < tx - grain * 0.6; x += grain) xs.push(x)
  for (const l of lanes) for (const x of [l.left, l.right]) if (x > x0 + rise && x < tx - 1) xs.push(x)
  xs.sort((a, b) => a - b)

  const line = xs.map((x): Point => {
    const k = Math.min(1, (x - x0) / rise)
    const ease = 1 - (1 - k) ** 2.2
    const settling = Math.min(1, (tx - x) / (grain * 3)) // straight into the dot
    const limit = k < 1 ? (shape.wiggle / 2) * 1.5 : Math.min(shape.wiggle / 2, room(x))
    return [x, y0 + (ty - y0) * ease + noise(x / grain) * 2 * limit * settling]
  })
  return [...line, to]
}

/** Rounded to what is painted, so that decisions are made on exactly that. */
export const painted = (line: Point[]): Point[] => line.map(([x, y]) => [Math.round(x * 10) / 10, Math.round(y * 10) / 10])

