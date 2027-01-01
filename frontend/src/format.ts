export const pct = (x: number | undefined | null, digits = 1) =>
  x == null || !Number.isFinite(x) ? '—' : `${(x * 100).toFixed(digits)}%`

/** Signed, except when it rounds to nothing: "0.0%", never "-0.0%". */
const signed = (x: number, digits: number) => {
  const n = (x * 100).toFixed(digits)
  return Number(n) === 0 ? n.replace('-', '') : x > 0 ? `+${n}` : n
}

export const spct = (x: number | undefined | null, digits = 1) =>
  x == null || !Number.isFinite(x) ? '—' : `${signed(x, digits)}%`

export const pp = (x: number | undefined | null, digits = 1) =>
  x == null || !Number.isFinite(x) ? '—' : `${signed(x, digits)} pp`

/** Decimals a price is quoted with: more for smaller prices. */
export const priceDigits = (x: number) => (x >= 1 ? 2 : x >= 0.01 ? 4 : x > 0 ? Math.min(12, Math.max(6, 3 - Math.floor(Math.log10(x)))) : 6)

export function price(x: number | undefined | null, currency?: string, digits = priceDigits(x ?? 0)) {
  if (x == null || !Number.isFinite(x)) return '—'
  const s = x.toLocaleString(undefined, { minimumFractionDigits: digits, maximumFractionDigits: digits })
  return currency ? `${s} ${currency}` : s
}

export function ago(iso?: string) {
  if (!iso) return '—'
  const t = new Date(iso).getTime()
  if (!Number.isFinite(t)) return '—'
  const s = (Date.now() - t) / 1000
  if (s < 60) return 'just now'
  if (s < 3600) return `${Math.round(s / 60)}m ago`
  if (s < 86400) return `${Math.round(s / 3600)}h ago`
  return `${Math.round(s / 86400)}d ago`
}

const DAY_MONTH: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short' }

/** A date in the reader's language. A plain calendar date (YYYY-MM-DD) keeps its
 * day in every time zone; a full timestamp is shown in the reader's own zone. */
export function fmtDate(iso: string, opts: Intl.DateTimeFormatOptions = DAY_MONTH) {
  const t = new Date(iso)
  if (Number.isNaN(t.getTime())) return iso
  return t.toLocaleDateString(undefined, iso.length === 10 ? { ...opts, timeZone: 'UTC' } : opts)
}

/** Day and month, plus the year when it isn't this one. */
export const shortDate = (iso: string) =>
  fmtDate(iso, (iso.length === 10 ? Number(iso.slice(0, 4)) : new Date(iso).getFullYear()) === new Date().getFullYear() ? DAY_MONTH : { ...DAY_MONTH, year: 'numeric' })

export const longDate = (iso: string) => fmtDate(iso, { ...DAY_MONTH, year: 'numeric' })

const SUFFIXES = [' USD', ' Corporation', ' Corp.', ' Corp', ' Inc.', ' Inc', ' plc', ' PLC', ' Ltd.', ' Ltd', ' N.V.', ' S.A.', ' Holdings', ' Company']

/** A company or coin name without its legal ending; the symbol if that is still too long. */
export function shortName(name: string | undefined, sym: string) {
  let n = (name ?? '').trim()
  for (const s of SUFFIXES) if (n.endsWith(s)) n = n.slice(0, -s.length)
  n = n.replace(/,$/, '').trim()
  return !n || n.length > 24 ? sym : n
}

/** An amount in the asset's own currency: $12.30 or 12.30 GBP. */
export const money = (x: number, cur?: string, digits?: number) => (cur === 'USD' || !cur ? `$${price(x, undefined, digits)}` : `${price(x, undefined, digits)} ${cur}`)

const evmAddr = /^0x[0-9a-fA-F]{40}$/
const solAddr = /^[1-9A-HJ-NP-Za-km-z]{32,44}$/
export const isTokenAddress = (q: string) => evmAddr.test(q.trim()) || solAddr.test(q.trim())

/** The plain reading of a signal, with how well it is tested. */
export function verdict(signal: string, status: string): { mark: string; text: string; cls: string } {
  const up = /BUY|LEAN UP/.test(signal), down = /SELL|LEAN DOWN/.test(signal)
  const cls = up ? 'up' : down ? 'down' : ''
  if (status === 'validated') return { mark: '✓', text: up ? 'Likely higher' : down ? 'Likely lower' : 'No clear lean', cls }
  if (status === 'weak') return { mark: '◐', text: up ? 'Leaning higher' : down ? 'Leaning lower' : 'Too close to call', cls }
  return { mark: '○', text: 'No proven edge', cls: '' }
}

/** Props that make a clickable block work from the keyboard too. */
export function pressable(onPress: () => void) {
  return {
    role: 'button',
    tabIndex: 0,
    onClick: onPress,
    onKeyDown: (e: { key: string; preventDefault: () => void }) => {
      if (e.key !== 'Enter' && e.key !== ' ') return
      e.preventDefault()
      onPress()
    },
  }
}

// The codes are stored and matched as they are; only the display is worded as
// a forecast. "Leans up" is a tested signal, so a weak one always says "weak".
// backend/internal/engine/signal.go keeps the same words.
const SIGNAL_TEXT: Record<string, string> = {
  'STRONG BUY': 'Leans strongly up',
  'STRONG SELL': 'Leans strongly down',
  BUY: 'Leans up',
  SELL: 'Leans down',
  'LEAN UP': 'Weak lean up',
  'LEAN DOWN': 'Weak lean down',
  HOLD: 'No clear lean',
  'NO EDGE': 'No proven edge',
}
const CODES = new RegExp(`\\b(${Object.keys(SIGNAL_TEXT).join('|')})\\b`, 'g')

/** Words the signal codes in a text, such as a stored "Next month: BUY", for display. */
export const signalText = (s: string) =>
  s.replace(CODES, (c) => SIGNAL_TEXT[c]).replace('a signal to buy', 'a lean up').replace('a signal to sell', 'a lean down')

export function signalClass(signal: string) {
  if (signal.includes('BUY')) return 'up'
  if (signal.includes('SELL')) return 'down'
  if (signal === 'HOLD' || signal.startsWith('LEAN')) return 'hold'
  return 'none'
}

export const statusLabel: Record<string, string> = {
  validated: 'Passed its test',
  weak: 'Weak evidence',
  no_edge: 'No proven edge',
}

export const tone = (x: number) => (x > 0 ? 'up' : x < 0 ? 'down' : '')

/** Enough to catch a slip; only the server can say whether an address is real. */
export const looksLikeEmail = (s: string) => /^\S+@\S+\.\S+$/.test(s.trim())

/** A message from the server as a sentence: some come without a capital or a full stop. */
export const sentence = (s: string) => (s ? s.charAt(0).toUpperCase() + s.slice(1) + (/[.!?]$/.test(s) ? '' : '.') : s)
