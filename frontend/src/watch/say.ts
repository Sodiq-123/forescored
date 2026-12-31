/** The sentence at the top of the watchlist, and what each mark says. */
import type { WatchItem } from '../api'
import { names } from '../forecasts/headline'
import { shortName } from '../format'

const NUMBERS = ['no', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine']
const count = (n: number, one: string, many: string) => `${NUMBERS[n] ?? n} ${n === 1 ? one : many}`

/** Assets with a direction that passed its test, at any distance. */
export const tested = (items: WatchItem[]) =>
  items.filter((it) => it.horizons.some((h) => h.available && h.status === 'validated' && /BUY|SELL|LEAN (UP|DOWN)/.test(h.signal)))

export function following(items: WatchItem[], coins: number): [string, string] {
  const parts = [items.length > 0 && count(items.length, 'asset', 'assets'), coins > 0 && count(coins, 'meme coin', 'meme coins')].filter(Boolean)
  if (!parts.length) return ['Nothing here yet.', 'Add the first thing you want to follow.']
  const first = `You follow ${parts.join(' and ')}.`
  if (!items.length) return [first, 'We check coins like these for danger and never forecast them.']
  if (!items.some((it) => it.generatedAt)) return [first, 'The forecasts aren’t ready yet.']
  const sure = tested(items).map((it) => shortName(it.name, it.symbol))
  return [first, sure.length ? `We have a tested view on ${names(sure)}.` : items.length === 1 ? 'We can’t say which way it will go.' : 'We can’t say which way any of them will go.']
}
