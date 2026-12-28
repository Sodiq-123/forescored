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
export const UNIVERSE_ADJ: Record<string, string> = { stocks: 'stock', etfs: 'fund', crypto: 'crypto', meme: 'meme-coin', commodities: 'commodity' }
export const UNIVERSE_ITEMS: Record<string, string> = { stocks: 'stocks', etfs: 'funds', crypto: 'coins', meme: 'meme coins', commodities: 'commodities' }
export const H_AHEAD: Record<string, string> = { '1d': 'a day', '1w': 'a week', '1m': 'a month', '1y': 'a year' }
