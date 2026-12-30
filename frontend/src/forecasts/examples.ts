/** Made-up assets, for people who have none yet. Nothing here is, or looks like, a real price. */
import type { HorizonKey, Outlook } from '../stage/forecast'
import type { Subject } from './subject'

type Size = [chance: number, usualChance: number, usual: number]
type Range = [low: number, high: number]
interface Example { name: string; change: number; sizes: [Size, Size, Size]; ranges: Partial<Record<HorizonKey, Range>>; shape: number[]; noise: number; seed: number }

const EXAMPLES: Example[] = [
  { name: 'A chip maker', change: -7, sizes: [[75, 50, 1.5], [74, 52, 3.6], [78, 62, 5.5]], ranges: { '1d': [-6, 7], '1w': [-13, 15], '1m': [-24, 27], '1y': [-29, 38] }, shape: [-19, -14, -17, -6, -9, 4, 2, 6, 5, 7.5], noise: 3.4, seed: 77 },
  { name: 'A broad fund', change: 0.6, sizes: [[51, 50, 0.6], [52, 51, 1.3], [60, 58, 2.2]], ranges: { '1d': [-1.2, 1.3], '1w': [-2.6, 3], '1m': [-3.2, 3.6], '1y': [-8, 11] }, shape: [-6.5, -5.6, -5.9, -4.4, -4.8, -3.1, -2.2, -2.5, -1.1, -0.2], noise: 0.5, seed: 1213 },
  { name: 'A big bank', change: 0.8, sizes: [[49, 50, 0.8], [50, 50, 1.8], [51, 50, 3.4]], ranges: { '1d': [-1.7, 1.5], '1w': [-3.8, 3.6], '1m': [-4.6, 4.6] }, shape: [0.9, -0.8, 1.1, -0.5, 0.7, -1.2, 0.4, 1, -0.6, 0], noise: 0.9, seed: 31 },
  { name: 'An old coin', change: -1.4, sizes: [[52, 49, 1.4], [49, 49, 3.4], [0, 0, 8]], ranges: { '1d': [-3, 3.2], '1m': [-5.6, 6.2] }, shape: [9, 5, -3, -12, -15, -13, -9, -6, -2.5, 0.6], noise: 2.2, seed: 509 },
  { name: 'A young coin', change: 2.5, sizes: [[73, 52, 2.6], [72, 53, 6], [0, 0, 14]], ranges: { '1d': [-11, 14], '1w': [-24, 32], '1m': [-28, 38] }, shape: [-24, -26, -22, 9, -12, -17, -15, 26, 6, -1.2], noise: 5, seed: 4242 },
]
const CLOSES = 30

/** A made-up run of closes along a shape, ending where the last move left it. */
function closes({ shape, noise, seed, change }: Example): number[] {
  let state = seed * 7919, drift = 0
  const next = () => (state = (state * 16807) % 2147483647) / 2147483647 - 0.5
  for (let i = 0; i < 9; i++) next()
  const wander = Array.from({ length: CLOSES }, () => (drift += next() * noise) + next() * noise * 1.1)
  const along = (t: number) => {
    const at = t * (shape.length - 1), i = Math.min(shape.length - 2, Math.floor(at))
    return shape[i] + (shape[i + 1] - shape[i]) * (at - i)
  }
  const last = CLOSES - 1
  const line = wander.map((w, i) => along(i / last) + w - (wander[last] * i) / last)
  line[last - 1] = 100 / (1 + change / 100) - 100
  return line.slice(0, last)
}

function outlooks(e: Example): Subject['outlooks'] {
  const at = (h: HorizonKey, size?: Size): Outlook => {
    const [chance, usualChance, usual] = size ?? [0, 0, 0]
    const range = e.ranges[h]
    return {
      ...(range && { low: range[0], high: range[1] }), ...(usual && { usual }),
      ...(chance && { chance: chance / 100, usualChance: usualChance / 100 }), bigger: chance - usualChance >= 10,
    }
  }
  return { '1d': at('1d', e.sizes[0]), '1w': at('1w', e.sizes[1]), '1m': at('1m', e.sizes[2]), '1y': at('1y') }
}

export const examples: Subject[] = EXAMPLES.map((e) => ({
  id: e.name, name: e.name, quote: { price: 100, currency: '' }, change: e.change, asOf: '', target: '', past: closes(e), outlooks: outlooks(e), sizes: {}, example: true,
}))
