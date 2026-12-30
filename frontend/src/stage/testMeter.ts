/** Letters of plausible sizes, for tests: there are no fonts there. g, p and y hang below the line. */
import type { Box } from './geometry'
import { setMeter, type Glyph } from './ink'

const WIDTH = 0.5
const glyph = (c: string): Glyph => ({
  left: 0.04, right: WIDTH - 0.04,
  above: /[a-z]/.test(c) && !/[bdfhklt]/.test(c) ? 0.5 : 0.7,
  below: /[gpqy]/.test(c) ? 0.2 : c === '$' ? 0.08 : 0,
})

export const useTestLetters = () => setMeter({ glyph, width: (t) => t.length * WIDTH })

/** Where a browser would put the letters of a line of text. */
export function testLetters(text: string, x: number, baseline: number, size: number, letterSpacing = 0): Box[] {
  return [...text].flatMap((c, i) => {
    if (c === ' ') return []
    const g = glyph(c), at = x + i * (WIDTH + letterSpacing) * size
    return [{ left: at + g.left * size, right: at + g.right * size, top: baseline - g.above * size, bottom: baseline + g.below * size }]
  })
}
