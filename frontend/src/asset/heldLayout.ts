/**
 * Tomorrow's range against the last 20 days, drawn so that a limit is crossed
 * out exactly when some day went past it.
 *
 * Every day starts from the middle. One that stayed inside is drawn clear of
 * the letters, and one that went past is drawn into them. A day could still
 * come down in the gap between two letters, so the words are moved along, and
 * the day's point moved a little within its own slot, until each one that has
 * to meet a letter does.
 */
import { touches, type Box, type Point } from '../stage/geometry'
import { FONT, ink, textWidth } from '../stage/ink'
import { BITE, clearance } from '../stage/scale'

export const DAYS = 20
const SPACING = -0.034 // em, as in asset.css

export interface HeldWords { text: string; left: number; baseline: number; size: number; crossed: boolean; broken: number }
export interface HeldLayout { width: number; height: number; stroke: number; line: Point[]; words: HeldWords[]; missed: number }

/** Measures where each letter of the text starts, in ems, as the browser sets it. */
export type Starts = (text: string) => number[]
const starts: Starts = (text) => [...text].map((_, i) => textWidth(text.slice(0, i), 400, SPACING))

interface Limits { low: number; high: number; decimals: number }

/** `moves` are the last 20 days' moves in per cent; `limits` are rounded already. */
export function heldLayout(moves: number[], limits: Limits, room: number, phone: boolean, shows: Shows = inked()): HeldLayout {
  const { low, high, decimals } = limits
  const texts = [`not above +${high.toFixed(decimals)}%`, `not below −${Math.abs(low).toFixed(decimals)}%`]
  const stroke = phone ? 2.5 : 4.5, clear = clearance(stroke), pad = phone ? 8 : 12, tall = phone ? 210 : 320
  const em = Math.max(...texts.map((t) => textWidth(t, 400, SPACING))) + 0.04
  const biggest = Math.min(phone ? 36 : 72, (room - (phone ? 84 : 112)) / em)
  const width = Math.round(em * biggest + (phone ? 8 : 24))
  const slot = width / moves.length
  const most = Math.max(...moves), least = Math.max(...moves.map((v) => -v))
  const past = (v: number) => (v > high ? 0 : v < low ? 1 : -1) // which limit a move went past

  const attempt = (size: number, bite: number, along: number): HeldLayout & { cost: number } => {
    const [above, below] = texts.map((t) => ({ up: ink(t, 400).above * size, down: ink(t, 400).below * size }))
    const step = [clear + BITE + above.down, clear + bite] // over the gap and into the letters
    // px for each per cent, so that the days and the words fill the height
    let k = 5
    const up = () => Math.max(most * k + (most > high ? step[0] : 0), high * k + clear + above.up + above.down)
    const down = () => Math.max(least * k + (-least < low ? step[1] : 0), -low * k + clear + below.up + below.down)
    for (let lo = 0.01, hi = 400, i = 0; i < 24; i++) {
      k = (lo + hi) / 2
      if (up() + down() <= tall - 2 * pad) lo = k
      else hi = k
    }
    const y0 = Math.round(pad + up())
    const y = (v: number) => y0 - v * k + (past(v) === 0 ? -step[0] : past(v) === 1 ? step[1] : 0)
    const baselines = [Math.round(y0 - high * k - clear - above.down), Math.round(y0 - low * k + clear + below.up)]
    const letters = texts.map((text, n) => {
      const left = (width - textWidth(text, 400, SPACING) * size - 2) * along
      const at = starts(text)
      return { left, boxes: ink(text, 400).glyphs.flatMap((g, i): Letter[] => (text[i] === ' ' ? [] : [{ char: text[i], left: left + (at[i] + g.left) * size, right: left + (at[i] + g.right) * size, top: baselines[n] - g.above * size, bottom: baselines[n] + g.below * size }])) }
    })

    const line: Point[] = [[0, y0]]
    let missed = 0, cost = 0
    moves.forEach((v, i) => {
      const from: Point = [slot * i, y0], to: Point = [slot * (i + 1), y0], middle = slot * (i + 0.5)
      const n = past(v)
      let x = middle
      if (n >= 0) {
        const meets = (px: number) => letters[n].boxes.some((b) => touches([from, [px, y(v)], to], stroke, b) && shows(b, [from, [px, y(v)], to], stroke, size))
        const nudges = [0, 0.1, -0.1, 0.2, -0.2, 0.3, -0.3, 0.4, -0.4]
        const found = nudges.find((d) => meets(middle + d * slot))
        if (found === undefined) missed++
        else {
          x = middle + found * slot
          cost += Math.abs(found)
        }
      }
      line.push([x, y(v)], to)
    })
    const words = texts.map((text, n) => ({ text, size, left: letters[n].left, baseline: baselines[n], broken: moves.filter((v) => past(v) === n).length, crossed: letters[n].boxes.some((b) => touches(line, stroke, b)) }))
    return { width, height: Math.ceil(y0 + down() + pad), stroke, line, words, missed, cost }
  }

  let best: ReturnType<typeof attempt> | undefined
  // Deeper into the letters if need be: right through them, a line can only miss a space.
  for (const bite of [3, 0.1 * biggest, 0.2 * biggest, 0.35 * biggest, 0.75 * biggest]) {
    for (const size of [biggest, biggest * 0.94, biggest * 0.88]) for (let i = 0; i <= 8; i++) {
      const next = attempt(size, bite, i / 8)
      if (!best || next.missed < best.missed || (next.missed === best.missed && next.cost < best.cost)) best = next
      if (!best.missed && !best.cost) return best
    }
    if (!best!.missed) return best!
  }
  return best!
}

interface Letter extends Box { char: string }
/** Whether a line shows on the letter itself, and not only in a corner of the box round it. */
export type Shows = (letter: Letter, line: Point[], stroke: number, size: number) => boolean

/** Paints the letter small, keeps the part of the line that covers it, and counts. */
export function inked(): Shows {
  const ctx = document.createElement('canvas').getContext('2d', { willReadFrequently: true })
  return (letter, line, stroke, size) => {
    if (!ctx) return true
    const width = Math.ceil(letter.right - letter.left) + 4, height = Math.ceil(letter.bottom - letter.top) + 4
    const [glyph] = ink(letter.char, 400).glyphs
    ctx.canvas.width = width // also clears it
    ctx.canvas.height = height
    ctx.font = `400 ${size}px ${FONT}`
    ctx.fillText(letter.char, 2 - glyph.left * size, 2 + glyph.above * size)
    ctx.globalCompositeOperation = 'source-in'
    ctx.lineWidth = stroke
    ctx.lineJoin = 'round'
    ctx.beginPath()
    line.forEach(([x, y], i) => ctx[i ? 'lineTo' : 'moveTo'](x - letter.left + 2, y - letter.top + 2))
    ctx.stroke()
    const { data } = ctx.getImageData(0, 0, width, height)
    let covered = 0
    for (let i = 3; i < data.length; i += 4) if (data[i] > 120) covered++
    return covered >= 2 * stroke
  }
}
