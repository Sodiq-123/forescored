/** Sets words in rows that each fill the width, so their sizes follow from what they say. */
export interface WallRow<T> { size: number; items: T[] }

const GAP = 0.42 // em between two claims
const STRETCH = 1.3 // a row may be this much larger than asked

/**
 * Splits the claims, in order, into rows of about `target` px. `width` says how wide one is, in em.
 * A row that would have to be stretched too far stays at the largest size and ends early.
 */
export function wallRows<T>(claims: T[], width: (c: T) => number, room: number, target: number): WallRow<T>[] {
  const n = claims.length, widths = claims.map(width)
  const sizeOf = (from: number, to: number) => {
    let em = GAP * (to - from - 1)
    for (let i = from; i < to; i++) em += widths[i]
    return Math.min(target * STRETCH, room / em)
  }
  // The least total distance from the size asked for; from the end backwards.
  const best: { cost: number; to: number }[] = Array(n + 1)
  best[n] = { cost: 0, to: n }
  for (let from = n - 1; from >= 0; from--) {
    best[from] = { cost: Infinity, to: from + 1 }
    for (let to = from + 1; to <= n; to++) {
      const off = Math.log(sizeOf(from, to) / target), cost = off * off * (off < 0 ? 3 : 1) + best[to].cost
      if (cost < best[from].cost) best[from] = { cost, to }
    }
  }
  const rows: WallRow<T>[] = []
  for (let from = 0; from < n; from = best[from].to) rows.push({ size: Math.floor(sizeOf(from, best[from].to) * 10) / 10, items: claims.slice(from, best[from].to) })
  return rows
}
