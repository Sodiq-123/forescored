/** Where everything in a list row goes: the past on the left, the words on the right. */
import { calmWidth, claimWidth, exampleClaims, NOTHING_SAID, priceClaims, usualMove, type HorizonKey } from '../stage/forecast'
import { fitRow, fitScale, type Claim, type Scale } from '../stage/scale'
import type { StageLayout } from '../stage/Stage'
import type { Subject } from './subject'

export const rowHeight = (phone: boolean) => (phone ? 96 : 112)

export interface Columns { past: number; x0: number; xWords: number; xEnd: number } // px in the row's drawing
/** The words get the width they need and the past gets the rest. */
export function rowColumns(width: number, phone: boolean, example = false): Columns {
  if (phone) {
    const x0 = Math.round(width * 0.32)
    return { past: 4, x0, xWords: x0 + 14, xEnd: width - 5 }
  }
  const narrow = width < 400
  const label = example ? 28 : narrow ? 86 : 104 // room for "If $168"
  const words = narrow ? label + 143 : Math.min(372, width * 0.6)
  const xWords = Math.round(width - words)
  return { past: narrow ? 8 : 32, x0: xWords - (narrow ? 20 : 40), xWords, xEnd: width - label }
}

export type RowLayout = Pick<StageLayout, 'x0' | 'xWords' | 'xEnd' | 'y0' | 'scale' | 'claims' | 'history' | 'stroke' | 'grain' | 'wiggle' | 'mode' | 'dot' | 'keyStep'>

/** `written` is false when the row's forecast can't be shown, only its past. */
export function rowLayout(s: Subject, h: HorizonKey, width: number, phone: boolean, written: boolean): RowLayout {
  const { past: left, x0, xWords, xEnd } = rowColumns(width, phone, s.example)
  const height = rowHeight(phone), stroke = phone ? 2 : 2.5
  const o = (written && s.outlooks[h]) || NOTHING_SAID
  const unit = usualMove(o, Object.values(s.outlooks), s.past)
  const across = xEnd - xWords - (phone ? 6 : 14)

  const make = (size: number, calmSize: number): Claim[] =>
    (s.example ? exampleClaims(o, size, calmSize) : priceClaims(s.quote, o, size, calmSize)).map((c) => (c.id === 'call' ? { ...c, size: Math.min(calmSize, phone ? 18 : 26) } : c))
  const most = phone ? 14 : 16
  const longest = Math.max(0, ...make(most, 20).filter((c) => c.weight === 400).map(claimWidth))
  const size = longest ? Math.max(14, Math.min(most, across / longest)) : most

  let calmSize = Math.min(phone ? 21 : 46, across / calmWidth())
  let claims = make(size, calmSize)
  let scale: Scale & { y0: number; gap: number }
  if (claims.length) {
    // Smaller big words until they stand clear of the limits.
    const room = { clear: phone ? 15 : 16, apart: phone ? 22 : 28, pad: phone ? 6 : 8 }
    const fits = () => fitRow(claims, unit, stroke, s.past, height, room)
    scale = fits()
    while (scale.gap < (phone ? 6 : 8.5) && calmSize > 14) {
      calmSize -= 0.5
      claims = make(size, calmSize)
      scale = fits()
    }
  } else {
    const fit = fitScale(claims, unit, stroke, s.past, height - (phone ? 12 : 16), 14)
    scale = { ...fit, y0: Math.round((height - 1 - fit.up - fit.down) / 2 + fit.up) }
  }

  const n = s.past.length
  return {
    x0, xWords, xEnd, y0: scale.y0, scale, claims, stroke,
    history: s.past.map((v, i): [number, number] => [left + ((x0 - left) * i) / n, v]),
    grain: phone ? 5 : 7, wiggle: phone ? 4 : 6,
    mode: claims.length ? 'hover' : 'still', dot: written, keyStep: h === '1d' ? 0.1 : 0.5,
  }
}
