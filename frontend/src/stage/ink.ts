/**
 * How much room letters really take. A line of text has empty space above and
 * below its letters, so "the line touches the words" can only be decided from
 * the ink. Everything is in ems: multiply by the font size for pixels.
 */
export type Weight = 400 | 500 | 600

/** One letter's ink, measured from where the pen starts, on the baseline. */
export interface Glyph { left: number; right: number; above: number; below: number }
export interface Ink {
  above: number // the tallest letter's height above the baseline
  below: number // the deepest letter's drop under it
  glyphs: Glyph[]
}

export interface Meter {
  glyph(char: string, weight: Weight): Glyph
  width(text: string, weight: Weight): number
}

export const FONT = '"Special Gothic Variable"'
const SIZE = 200 // measured big, so rounding doesn't matter

function canvasMeter(): Meter {
  const ctx = document.createElement('canvas').getContext('2d')
  if (!ctx) throw new Error('no 2D canvas to measure letters with')
  const measure = (text: string, weight: Weight) => {
    ctx.font = `${weight} ${SIZE}px ${FONT}`
    return ctx.measureText(text)
  }
  return {
    glyph(char, weight) {
      const m = measure(char, weight)
      return { left: -m.actualBoundingBoxLeft / SIZE, right: m.actualBoundingBoxRight / SIZE, above: m.actualBoundingBoxAscent / SIZE, below: m.actualBoundingBoxDescent / SIZE }
    },
    width: (text, weight) => measure(text, weight).width / SIZE,
  }
}

let meter: Meter | undefined
const inks = new Map<string, Ink>()

/** Replaces the browser's measuring; the tests have no fonts. */
export function setMeter(m: Meter) {
  meter = m
  inks.clear()
}

/** Forget what was measured, because the font has only just arrived. */
export const forgetInk = () => inks.clear()

export function ink(text: string, weight: Weight): Ink {
  const key = weight + text
  let found = inks.get(key)
  if (!found) {
    meter ??= canvasMeter()
    const glyphs = [...text].map((c) => meter!.glyph(c, weight))
    found = { above: Math.max(...glyphs.map((g) => g.above)), below: Math.max(0, ...glyphs.map((g) => g.below)), glyphs }
    inks.set(key, found)
  }
  return found
}

/** Height of a capital letter. */
export const capHeight = (weight: Weight = 500) => ink('H', weight).above

export function textWidth(text: string, weight: Weight, letterSpacing = 0): number {
  meter ??= canvasMeter()
  return meter.width(text, weight) + text.length * letterSpacing
}
