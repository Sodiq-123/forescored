/** How often our ranges really held, in words. They follow the test's figure, not the 8 in 10 we aim for. */

const AIM = 0.8

/** The same steps as howOften in backend/internal/engine/ranges.go. */
const STEPS: [below: number, words: string][] = [[0.725, 'about 7 in 10'], [0.775, 'about 3 in 4'], [0.85, '8 in 10'], [0.95, 'about 9 in 10'], [Infinity, 'more than 9 in 10']]

export const share = (held = AIM) => STEPS.find(([below]) => held < below)![1]
export const times = (held?: number) => share(held).replace(' in ', ' times in ')

/** One share for several ranges, or the lowest and highest when they differ. */
export function shareOfAll(held: (number | undefined)[]): string {
  const all = held.map((x) => x ?? AIM), low = Math.min(...all), high = Math.max(...all)
  return share(low) === share(high) ? share(low) : `${Math.round(100 * low)} to ${Math.round(100 * high)} in 100`
}

const NUMBERS: Record<string, string> = { 3: 'three', 4: 'four', 7: 'seven', 8: 'eight', 9: 'nine', 10: 'ten' }
/** To start a sentence with. */
export function Times(held?: number): string {
  const words = times(held).replace(/\d+/g, (n) => NUMBERS[n])
  return words.charAt(0).toUpperCase() + words.slice(1)
}

/** How often the price ends past an edge that holds this often. */
export const past = (holds = 0.9) => (Math.abs(holds - 0.9) < 0.005 ? '1 in 10' : `${Math.round(100 * (1 - holds))} in 100`)

const WARN_AT = 0.3 // as in backend/internal/pooled/warn.go
const justShort = (p: number) => p < WARN_AT && p >= WARN_AT - 0.005
/** The chance of a big move. One just short of a warning isn't rounded up to the 30% that would be one. */
export const chancePct = (p: number) => (justShort(p) ? `${(Math.floor(p * 1000) / 10).toFixed(1)}%` : `${Math.round(p * 100)}%`)
/** The same where there's only room for a whole number. */
export const chanceShort = (p: number) => (justShort(p) ? '29%' : `${Math.round(p * 100)}%`)
