import { beforeAll, describe, expect, it } from 'vitest'
import { clamp, distance, touches, type Box, type Point } from './geometry'
import { calmWidth, priceClaims, pricing, type Outlook } from './forecast'
import { painted, trialPath, type PathShape } from './path'
import { roundLimits } from './prices'
import { random } from './noise'
import { testLetters, useTestLetters } from './testMeter'
import { above, below, breaks, fitRow, fitScale, reachOf, type Claim, type Scale } from './scale'

beforeAll(useTestLetters)

/** Where the stage would put the letters, without a browser to lay them out. */
function letters(c: Claim, scale: Scale, x: number, y0: number): Box[] {
  const edge = scale.edge(c)
  const base = Math.round(c.side === 'calm' ? y0 + (above(c) - below(c)) / 2 : c.side === 'high' ? y0 - edge - below(c) : y0 + edge + above(c))
  return testLetters(c.text, x, base, c.size)
}

const round = (b: Box[]): Box => ({ left: Math.min(...b.map((q) => q.left)), right: Math.max(...b.map((q) => q.right)), top: Math.min(...b.map((q) => q.top)), bottom: Math.max(...b.map((q) => q.bottom)) })

/** Tries every kind of price on a drawing and says where the picture and the numbers disagree. */
function disagreements(claims: Claim[], scale: Scale, y0: number, shape: Omit<PathShape, 'y0'>, tries: number[]) {
  const words = claims.map((claim) => ({ claim, letters: letters(claim, scale, shape.xWords, y0) })).map((w) => ({ ...w, box: round(w.letters) }))
  const xEnd = Math.max(...words.map((w) => w.box.right)) + 14
  const wrong: string[] = []
  const { min, max } = reachOf(claims, scale)
  for (const t of tries) {
    const v = clamp(t, min, max)
    const line = painted([[shape.x0, y0], ...trialPath({ ...shape, y0 }, [xEnd, y0 - scale.px(v)], v, words)])
    for (const w of words) {
      const touched = w.letters.some((l) => touches(line, shape.stroke, l))
      if (touched !== breaks(w.claim, v)) wrong.push(`"${w.claim.text}" at ${v}`)
    }
  }
  return wrong
}

describe('the rule: crossed out if and only if the line touches the letters', () => {
  const quotes: [string, number, string][] = [['share', 149.3, 'USD'], ['yen share', 3120, 'JPY'], ['cheap coin', 0.1229, 'USD'], ['tiny coin', 0.0000213, 'USD'], ['big coin', 95312.4, 'USD'], ['penny share', 4.02, 'GBP']]
  const outlooks: [string, Outlook][] = [
    ['three claims', { low: -8.7, high: 9.6, usual: 1.6, bigger: true }],
    ['two limits', { low: -2.1, high: 1.8, usual: 0.9, bigger: false }],
    ['a narrow range', { low: -0.3, high: 0.2, usual: 0.1, bigger: false }],
    ['only the calm claim', { usual: 3.7, bigger: true }],
    ['a call up', { low: -4, high: 5, usual: 2, bigger: false, call: 'up' }],
    ['a call down', { low: -4, high: 5, usual: 2, bigger: false, call: 'down' }],
  ]
  const next = random(7)
  const past = Array.from({ length: 29 }, () => (next() - 0.5) * 30)

  for (const [who, price, currency] of quotes) for (const [what, o] of outlooks) {
    it(`${who}, ${what}`, () => {
      const quote = { price, currency }
      const { snap } = pricing(quote, o)
      const row = priceClaims(quote, o, 16, 30)
      const big = priceClaims(quote, o, 32, 80)
      // Either side of every limit, tick by tick, then all over.
      const tick = 100 / (price * 10 ** roundLimits(price, price * (1 + (o.low ?? 0) / 100), price * (1 + (o.high ?? 0) / 100)).tick)
      const near = row.flatMap((c) => [-3, -2, -1, 0, 1, 2, 3].flatMap((k) => (c.side === 'calm' ? [c.at + k * 0.01, -c.at - k * 0.01] : [c.at + k * tick])))
      const spread = Array.from({ length: 200 }, (_, i) => (i - 100) * 0.15)
      const tries = [...near, ...spread].map(snap)

      const fit = fitRow(row, o.usual!, 2.5, past, 112, { clear: 16, apart: 28, pad: 8 })
      expect(disagreements(row, fit, fit.y0, { x0: 200, xWords: 240, stroke: 2.5, grain: 7, wiggle: 6 }, tries)).toEqual([])
      const field = fitScale(big, o.usual!, 4.5, past, 420, 20)
      expect(disagreements(big, field, Math.round(30 + field.up), { x0: 400, xWords: 488, stroke: 4.5, grain: 11, wiggle: 11 }, tries)).toEqual([])
    })
  }

  it('reads a height back as the price drawn there', () => {
    const o: Outlook = { low: -8.7, high: 9.6, usual: 1.6, bigger: true }
    const s = fitScale(priceClaims({ price: 149.3, currency: 'USD' }, o, 32, 80), 1.6, 4.5, past, 420)
    for (const v of [-12, -8, -3, -1.7, -1, -0.2, 0.4, 1.5, 2, 9, 11]) expect(s.value(s.px(v))).toBeCloseTo(v, 6)
  })

  it('keeps the past inside a row', () => {
    const claims = priceClaims({ price: 149.3, currency: 'USD' }, outlooks[0][1], 16, 30)
    const s = fitRow(claims, 1.6, 2.5, [...past, 80, -60], 112, { clear: 16, apart: 28, pad: 8 })
    expect(s.px(80)).toBeLessThanOrEqual(s.y0)
    expect(-s.px(-60)).toBeLessThanOrEqual(112 - s.y0)
  })
})

describe('limits people can read', () => {
  it('uses whole units when they are precise enough, and more decimals when not', () => {
    expect(roundLimits(149.3, 136.3, 163.7)).toMatchObject({ decimals: 0, low: 136, high: 164 })
    expect(roundLimits(3120, 3050, 3190)).toMatchObject({ decimals: 0, low: 3050, high: 3190 })
    expect(roundLimits(50, 49.1, 50.9)).toMatchObject({ decimals: 2, low: 49.1, high: 50.9 })
    expect(roundLimits(0.0000213, 0.0000201, 0.0000226)).toMatchObject({ decimals: 7, low: 0.0000201, high: 0.0000226 })
  })

  it('never writes a limit that reads the same as today’s price or the other limit', () => {
    const next = random(99)
    for (let i = 0; i < 5000; i++) {
      const price = 10 ** (next() * 12 - 6), low = price * (1 - next() ** 3 * 0.5), high = price * (1 + next() ** 3)
      const l = roundLimits(price, low, high)
      const read = [l.low, price, l.high].map((x) => x?.toFixed(l.decimals))
      expect(new Set(read).size, `${low} ${price} ${high}`).toBe(3)
      expect(l.low!).toBeLessThan(price)
      expect(l.high!).toBeGreaterThan(price)
    }
  })

  it('leaves out a limit on the wrong side of today’s price', () => {
    expect(roundLimits(100, 103, 120)).toMatchObject({ high: 120 })
    expect(roundLimits(100, 103, 120).low).toBeUndefined()
  })

  it('writes a tried price in full when the short form would read like a limit', () => {
    const p = pricing({ price: 149.3, currency: 'USD' }, { low: -8.7, high: 9.6, bigger: false })
    expect([p.low, p.high]).toEqual(['$136', '$164'])
    expect(p.tried(p.snap(5))).toBe('$157')
    expect(p.tried(p.snap(9.88))).toBe('$164.05')
  })
})

describe('geometry', () => {
  const box: Box = { left: 10, top: 10, right: 20, bottom: 20 }
  it('measures from the paint, not from the middle of the line', () => {
    const line: Point[] = [[0, 7], [30, 7]]
    expect(distance(line[0], line[1], box)).toBe(3)
    expect(touches(line, 6, box)).toBe(true)
    expect(touches(line, 5.9, box)).toBe(false)
  })
  it('sees a line that passes right through, or only past a corner', () => {
    expect(distance([0, 0], [30, 30], box)).toBe(0)
    expect(distance([10, 26], [4, 20], box)).toBeCloseTo(Math.SQRT1_2 * 6, 6) // the corner at 10, 20
  })
})

it('sizes the calm claim by its real width', () => expect(calmWidth()).toBeCloseTo('not this calm'.length * (0.5 - 0.022)))
