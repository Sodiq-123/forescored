import { touches, type Box, type Point } from '../stage/geometry'
import { ink, textWidth } from '../stage/ink'

export const WEIGHT = 600
export const SPACING = -0.045 // em, as .plan-words in plan.css

export const wordsWidth = (text: string, size: number) => textWidth(text, WEIGHT, SPACING) * size

/** Where each letter's ink is, for text drawn from x on this baseline. */
export function letterBoxes(text: string, x: number, baseline: number, size: number): Box[] {
  const { glyphs } = ink(text, WEIGHT)
  return [...text].flatMap((char, i) => {
    if (!char.trim()) return []
    const g = glyphs[i], at = x + wordsWidth(text.slice(0, i), size)
    return [{ left: at + g.left * size, right: at + g.right * size, top: baseline - g.above * size, bottom: baseline + g.below * size }]
  })
}

export const crosses = (line: Point[], stroke: number, text: string, x: number, baseline: number, size: number) =>
  letterBoxes(text, x, baseline, size).some((b) => touches(line, stroke, b))

/**
 * Where along the line the words should start. Across means nothing for them, only their height does, so words the
 * price went through move until it goes through a letter and not a space.
 */
export function placeAcross(line: Point[], stroke: number, text: string, baseline: number, size: number, wanted: number, least: number, most: number): number {
  const start = Math.max(least, Math.min(most, wanted))
  for (let shift = 0; shift <= most - least + 4; shift += 4) {
    for (const x of [start - shift, start + shift]) if (x >= least - 0.5 && x <= Math.max(least, most) + 0.5 && crosses(line, stroke, text, x, baseline, size)) return x
  }
  return start
}
