/** Where everything goes in the big drawing at the top of an asset's page. */
import { CALM, calmWidth, NOTHING_SAID, priceClaims, usualMove, type HorizonKey, type Outlook } from '../stage/forecast'
import { clamp, distance, type Box, type Point } from '../stage/geometry'
import { textWidth } from '../stage/ink'
import { fitScale, type Fit } from '../stage/scale'
import type { StageLayout } from '../stage/Stage'
import type { Subject } from '../forecasts/subject'

const CLOSES: Record<HorizonKey, number> = { '1d': 30, '1w': 45, '1m': 90, '1y': 400 }

export interface Extreme { index: number; left: number; top: number; width: number } // the highest or lowest close shown
export interface FieldLayout {
  stage: StageLayout
  height: number
  shown: number // closes drawn before today's
  extremes: Extreme[]
  empty?: { size: number; left: number; top: number } // where "Nothing written" goes
}

/** `label` writes a close from its place among those shown, to know how wide it comes out. */
export function fieldLayout(s: Subject, h: HorizonKey, width: number, screen: number, phone: boolean, label: (index: number) => string): FieldLayout {
  const height = phone ? clamp(screen - 480, 260, 320) : clamp(screen - 330, 400, 480)
  const stroke = phone ? 3 : 4.5
  const o = s.outlooks[h] ?? NOTHING_SAID
  const past = s.past.slice(-CLOSES[h] + 1)
  const unit = usualMove(o, Object.values(s.outlooks), past)
  const size = phone ? 19 : 32
  const notes = !phone && width > 1000 // each claim's chance beside it
  const pad = phone ? 26 : 30
  const nothing = !priceClaims(s.quote, o, size, size).length

  const x0 = nothing ? width - (phone ? 10 : 14) : Math.round(width * (phone ? 0.29 : 0.36))
  const xWords = x0 + (phone ? 50 : 88), xEnd = width - (phone ? 10 : 16)

  // The big words are as big as the space allows, then smaller until they stand clear of the limits.
  let calmSize = Math.min((xEnd - xWords - (phone ? 12 : 14) - (notes ? 190 : 0)) / calmWidth(), height * 0.34)
  let claims = priceClaims(s.quote, o, size, calmSize)
  let fit: Fit
  do {
    claims = priceClaims(s.quote, o, size, calmSize)
    fit = fitScale(claims, unit, stroke, past, height - 2 * pad, nothing ? 0 : 20)
    calmSize -= 2
  } while (claims.some((c) => c.text === CALM) && fit.gap < (phone ? 16 : 26) && calmSize > 20)
  if (notes) claims = claims.map((c) => ({ ...c, note: noteFor(c.id, o) }))

  const y0 = Math.round(pad + (height - 2 * pad - fit.up - fit.down) / 2 + fit.up)
  const at = (i: number): Point => [(x0 * i) / past.length, y0 - fit.px(past[i])]
  const highest = Math.max(0, ...past), lowest = Math.min(0, ...past)
  const extreme = (value: number, below: boolean): Extreme[] => {
    if (!value) return [] // today's own price needs no label
    const index = past.indexOf(value), [x, y] = at(index)
    const w = 14 * textWidth(label(index), 400) + 4
    return [{ index, width: w, left: clamp(x - w / 2, 0, (nothing ? width : x0 + 20) - w), top: y + (below ? 8 : -25) }]
  }
  const extremes = [...extreme(highest, false), ...extreme(lowest, true)]
  const history = past.map((v, i): Point => [at(i)[0], v])
  return {
    height, shown: past.length, extremes,
    stage: {
      claims, scale: fit, stroke, x0, xWords, xEnd, y0, history,
      grain: phone ? 7 : 11, wiggle: phone ? 7 : 11, keyStep: h === '1d' ? 0.1 : 0.5,
      mode: nothing ? 'still' : 'drag', dot: true,
    },
    ...(nothing && { empty: emptySpot(past.map((_, i) => at(i)).concat([[x0, y0]]), extremes, width, height, phone) }),
  }
}

function noteFor(id: string, o: Outlook): string {
  if (id === 'calm') return o.limit ? `${percent(o.chance)} chance of over ${o.limit.toFixed(1)}%` : `${percent(o.chance)} chance, usually ${percent(o.usualChance)}`
  if (id === 'call') return `${percent(o.call === 'up' ? o.up : 1 - (o.up ?? 0.5))} chance`
  return `${percent((id === 'high' ? o.highHolds : o.lowHolds) ?? 0.9)} chance`
}
const percent = (chance = 0) => `${Math.round(chance * 100)}%`

export const NOTHING_WRITTEN = 'Nothing written'

/** The place with the most room between the past and the edges, and how big the words can be there. */
function emptySpot(line: Point[], labels: Extreme[], width: number, height: number, phone: boolean) {
  const em = textWidth(NOTHING_WRITTEN, 400, -0.034)
  const boxes: Box[] = labels.map((l) => ({ left: l.left, top: l.top, right: l.left + l.width, bottom: l.top + 18 }))
  const enough = phone ? 14 : 30
  let best = { size: phone ? 26 : 40, left: 0, top: height - (phone ? 34 : 50), room: -1 }
  for (let size = phone ? 44 : 104; size >= (phone ? 26 : 40); size -= phone ? 3 : 8) {
    const w = em * size, h = size * 1.14
    for (let gx = 0; gx <= 8; gx++) for (let gy = 0; gy <= 8; gy++) {
      const box = { left: ((width - w) * gx) / 8, top: ((height - h) * gy) / 8, right: 0, bottom: 0 }
      box.right = box.left + w
      box.bottom = box.top + h
      let room = Infinity
      for (let i = 1; i < line.length; i++) room = Math.min(room, distance(line[i - 1], line[i], box))
      for (const b of boxes) room = Math.min(room, Math.max(box.left - b.right, b.left - box.right, box.top - b.bottom, b.top - box.bottom))
      if (gx === 0 || gx === 8) room += 6 // flush with the page's margin looks meant
      if (room > best.room) best = { size, left: box.left, top: box.top, room }
    }
    if (best.room > enough) break
  }
  return best
}

