// Names for the ranking groups and horizons, shared by the Opportunities page.
export const UNIVERSE_LABELS: Record<string, string> = {
  stocks: 'Stocks',
  etfs: 'ETFs and sectors',
  crypto: 'Crypto',
  meme: 'Meme coins',
  commodities: 'Commodities',
}
const UNIVERSE_ORDER = ['stocks', 'etfs', 'crypto', 'meme', 'commodities']
export const byUniverse = (a: string, b: string) => (UNIVERSE_ORDER.indexOf(a) + 1 || 99) - (UNIVERSE_ORDER.indexOf(b) + 1 || 99)
export const UNIVERSE_ITEMS: Record<string, string> = { stocks: 'stocks', etfs: 'funds', crypto: 'coins', meme: 'meme coins', commodities: 'commodities' }
export const H_AHEAD: Record<string, string> = { '1d': 'a day', '1w': 'a week', '1m': 'a month', '1y': 'a year' }
export const H_NEXT: Record<string, string> = { '1d': 'next day', '1w': 'next week', '1m': 'next month', '1y': 'next year' }
export const H_PER: Record<string, string> = { '1d': 'day', '1w': 'week', '1m': 'month', '1y': 'year' }
