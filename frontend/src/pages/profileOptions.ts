// The setup questions' answers, shared by Welcome and About you.
export type Opt = { v: string; label: string; sub?: string }

export const EXPERIENCE: Opt[] = [
  { v: 'new', label: 'New to investing', sub: "I haven't bought shares or crypto before, or only once or twice." },
  { v: 'some', label: 'Some experience', sub: "I've bought a few things and know the basics." },
  { v: 'experienced', label: 'Experienced', sub: 'I invest or trade regularly and know terms like P/E, stop-loss and volatility.' },
]
export const GOALS: Opt[] = [
  { v: 'grow', label: 'Grow my savings over years' },
  { v: 'income', label: 'Regular income' },
  { v: 'trade', label: 'Short-term trading' },
  { v: 'learn', label: 'Learn how markets work' },
  { v: 'protect', label: 'Protect my money from inflation or a weak currency' },
]
export const HORIZONS: Opt[] = [
  { v: '1d', label: 'Days', sub: 'In and out quickly.' },
  { v: '1w', label: 'Weeks' },
  { v: '1m', label: 'Months' },
  { v: '1y', label: 'A year or more', sub: 'Buy and hold.' },
]
export const INTERESTS: Opt[] = [
  { v: 'stocks', label: 'Individual stocks', sub: 'Apple, Nvidia, …' },
  { v: 'funds', label: 'Funds and ETFs', sub: 'One purchase that holds many companies, like the S&P 500.' },
  { v: 'crypto', label: 'Major crypto', sub: 'Bitcoin, Ethereum.' },
  { v: 'meme', label: 'Meme coins and DEX tokens', sub: 'Pump.fun, Solana and Base tokens.' },
]
export const DROPS: Opt[] = [
  { v: 'sell_all', label: 'Sell everything', sub: "I'd rather lock in the loss than risk more." },
  { v: 'sell_some', label: 'Sell some' },
  { v: 'hold', label: 'Hold and wait' },
  { v: 'buy_more', label: 'Buy more', sub: 'It is cheaper now.' },
]
