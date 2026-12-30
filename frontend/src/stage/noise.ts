/** Repeatable randomness, so a drawing looks the same every time. */
export function random(seed: number) {
  return () => (seed = (seed * 16807) % 2147483647) / 2147483647
}

const N = 400
const next = random(41)
const TABLE = Array.from({ length: N }, () => next() - 0.5)

/** A smooth wiggle between −0.5 and 0.5 along x ≥ 0. */
export function noise(x: number): number {
  const i = Math.floor(x)
  const a = TABLE[i % N], b = TABLE[(i + 1) % N]
  return a + (b - a) * (x - i)
}
