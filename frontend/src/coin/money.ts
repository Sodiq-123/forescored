/** Amounts and very small prices, as coins need them. */
export const usd = (x: number) =>
  !Number.isFinite(x) || x <= 0 ? '–' : x >= 1e9 ? `$${(x / 1e9).toFixed(2)}B` : x >= 1e6 ? `$${(x / 1e6).toFixed(1)}M` : x >= 1e3 ? `$${(x / 1e3).toFixed(1)}K` : `$${x.toFixed(2)}`
export const coinPrice = (x: number) => (!x ? '–' : x >= 1 ? `$${x.toFixed(4)}` : `$${x.toFixed(Math.min(20, 3 - Math.floor(Math.log10(x))))}`)
export const shortAddress = (a: string) => `${a.slice(0, 6)}…${a.slice(-4)}`
