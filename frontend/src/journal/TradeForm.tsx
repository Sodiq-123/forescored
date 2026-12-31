import { useEffect, useId, useState, type ReactNode } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, type Journal, type JournalSettings } from '../api'
import { isTokenAddress, pct, signalText } from '../format'
import { WorthALook } from '../learn'
import { feeFor, money, num, rate, tradePrice } from './figures'
import { PlanDrawing } from './PlanDrawing'
import { UNPRICED } from './planLayout'

/** A gap in the sentence, as wide as what's typed in it. */
function Blank({ label, value, onChange, hint, before = '', after = '', words }: { label: string; value: string; onChange: (v: string) => void; hint: string; before?: string; after?: string; words?: boolean }) {
  const long = value.length > 14
  return (
    <span className={long ? 'journal-long' : 'journal-keep'}><label className="journal-blank">
      <span className="vh">{label}</span>
      {before && <span aria-hidden="true">{before}</span>}
      <span className="journal-blank-fit">
        <span aria-hidden="true">{value || hint}</span>
        <input value={value} onChange={(e) => onChange(e.target.value)} placeholder={hint} inputMode={words ? undefined : 'decimal'} autoCapitalize="off" autoComplete="off" spellCheck={false} />
      </span>
    </label>{!long && after}</span>
  )
}

/** Today's price of what's typed, and the closes before it if it's on the person's list. */
function usePrice(symbol: string) {
  const [quote, setQuote] = useState<{ symbol: string; price: number } | null>(null)
  const [closes, setCloses] = useState<Record<string, number[]>>({})
  useEffect(() => {
    api.today().then((t) => setCloses(Object.fromEntries((t.rows ?? []).map((r) => [r.symbol.toUpperCase(), r.closes.map((c) => c.price)])))).catch(() => {}) // the drawing does without
  }, [])
  useEffect(() => {
    if (!symbol) return
    let current = true
    const id = setTimeout(() => {
      api.quote(symbol).then((q) => current && setQuote({ symbol, price: q.price })).catch(() => current && setQuote(null))
    }, 500)
    return () => {
      current = false
      clearTimeout(id)
    }
  }, [symbol])
  return { price: quote?.symbol === symbol ? quote.price : undefined, past: closes[symbol.toUpperCase()] }
}

interface Typed { entry?: number; stop?: number; target?: number; amount?: number }

/** What the plan comes to, in money. */
function inWords({ entry, stop, target, amount }: Typed, what: string, fee: number, j: Journal): ReactNode {
  if (!entry || !amount) return null
  const quantity = amount / (1 + fee) / entry
  const loss = stop && stop < entry ? amount - quantity * stop * (1 - fee) : 0
  return (
    <>
      You’d buy about {money(amount)} of {what} at {tradePrice(entry)}.{' '}
      {loss > 0 && <>If it falls to {tradePrice(stop)} you lose about <b>{money(loss)}</b>, {pct(loss / j.equity)} of your account, fees included. </>}
      {loss / j.equity > j.settings.riskPerTrade * 1.5 && <b>That’s above your {pct(j.settings.riskPerTrade, 0)} rule. </b>}
      {!stop && 'Without a stop, the whole amount counts as at risk. '}
      {target && target > entry && <>If it reaches {tradePrice(target)} you make about <b>{money(quantity * target * (1 - fee) - amount)}</b>.</>}
    </>
  )
}

/** How much to spend so that a stop-out costs what the person's rule allows. */
function sized(entry: number, stop: number, fee: number, j: Journal): { amount: string; why: string } {
  const s: JournalSettings = j.settings, fall = (entry - stop) / entry
  // Loss if the stop is hit: the fall to it, the fee on buying, and the fee on selling at the stop.
  const lost = fall + fee + fee * (1 - fall)
  const share = s.riskPerTrade * j.sizeMultiplier, risk = j.equity * share
  const byRisk = (risk / lost) * (1 + fee), cap = j.equity * s.maxPosition
  return {
    amount: Math.min(byRisk, cap).toFixed(2),
    why: `Your rule risks ${pct(share)} of ${money(j.equity)}, which is ${money(risk)}. Being stopped out loses ${pct(lost)} of what you spend, fees included, so spend ${money(byRisk)}${byRisk > cap ? `, held to your ${pct(s.maxPosition, 0)} limit for one trade (${money(cap)})` : ''}.${j.sizeMultiplier < 1 ? ' That’s half the usual, because of your recent losses.' : ''}`,
  }
}

export function TradeForm({ j, onDone, onCancel }: { j: Journal; onDone: () => void; onCancel: () => void }) {
  const [params] = useSearchParams()
  const [symbol, setSymbol] = useState(params.get('symbol') ?? '')
  const [text, setText] = useState({ stop: params.get('stop') ?? '', target: params.get('target') ?? '', amount: '', entry: '' })
  const [note, setNote] = useState('')
  const signal = params.get('signal') ?? ''
  const [why, setWhy] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const because = useId()
  const sym = symbol.trim(), s = j.settings, fee = feeFor(s, sym)
  const { price, past } = usePrice(sym)
  const set = (k: keyof typeof text) => (v: string) => {
    setText((t) => ({ ...t, [k]: v }))
    setErr('')
    if (k !== 'entry') setWhy('')
  }

  const typed: Typed = { amount: num(text.amount), stop: num(text.stop), target: num(text.target), entry: num(text.entry) }
  // JSON has no NaN: sent as it is, a mistyped stop would be saved as no stop at all.
  const typo = ([['amount', typed.amount], ['stop', typed.stop], ['target', typed.target], ['price you bought at', typed.entry]] as const).find(([, v]) => Number.isNaN(v))?.[0]
  const { amount, stop, target } = typed
  const entry = Number.isNaN(typed.entry) ? undefined : typed.entry || price
  const what = isTokenAddress(sym) ? 'this coin' : sym.toUpperCase()

  // A stop above the price, or a target below it, has no place in the drawing.
  const plan = entry ? { entry, stop: stop && stop < entry ? stop : undefined, target: target && target > entry ? target : undefined, past: past && !typed.entry ? past.slice(0, -1) : undefined } : null
  const wrongSide = entry && stop && stop >= entry ? 'The stop has to be below the price you buy at.' : entry && target && target <= entry ? 'The target has to be above the price you buy at.' : ''

  const size = () => {
    if (typo) return setErr(`The ${typo} isn’t a number.`)
    if (!sym || !stop) return setErr('Say what you’re buying and where you’d be wrong first.')
    if (!entry) return setErr('We’re still getting today’s price. Try again in a moment, or type the price you bought at.')
    if (stop >= entry) return setErr('The stop has to be below the price you buy at.')
    const r = sized(entry, stop, fee, j)
    set('amount')(r.amount)
    setWhy(r.why)
  }
  const submit = async () => {
    if (typo) return setErr(`The ${typo} isn’t a number.`)
    setBusy(true)
    setErr('')
    try {
      await api.openPosition({ symbol: sym, amount, entry: typed.entry, stop, target, note, signal })
      onDone()
    } catch (e) {
      setErr((e as Error).message)
      setBusy(false)
    }
  }

  const problem = err || (typo && `The ${typo} isn’t a number.`) || wrongSide
  return (
    <div className="sky">
      <form className="wrap opening journal-form" onSubmit={(e) => { e.preventDefault(); submit() }}>
        <div className="journal-form-top">
          <h1>New paper trade</h1>
          <button type="button" className="txt" onClick={onCancel}>Cancel</button>
        </div>
        <div className="journal-write">
          <div className="journal-sentence">
            <p>Buy <Blank label="How much to spend, in dollars" before="$" hint="500" value={text.amount} onChange={set('amount')} /> of <Blank words after="." label="What to buy: a symbol, or a coin’s address" hint="AAPL" value={symbol} onChange={(v) => { setSymbol(v); setErr('') }} /></p>
            <p>I’m wrong below <Blank after="." label="Stop: the price you sell at if it falls" before="$" hint="stop" value={text.stop} onChange={set('stop')} /></p>
            <p>Enough at <Blank after="." label="Target: the price you sell at if it rises. You can leave it empty" before="$" hint="target" value={text.target} onChange={set('target')} /></p>
            <p className="journal-because">
              <label htmlFor={because}>Because</label>
              <textarea id={because} rows={2} value={note} onChange={(e) => setNote(e.target.value)} placeholder="why you’d buy it, and what would prove you wrong" />
            </p>
          </div>
          <div className="journal-preview">
            {plan && !typo ? <PlanDrawing plan={plan} startNote={typed.entry ? 'your price' : 'now'} />
              : <PlanDrawing unpriced plan={UNPRICED} startNote={sym ? 'getting today’s price…' : 'today’s price'} />}
          </div>
        </div>
        <div className="journal-check">
          <div>
            {problem && <p role="alert"><b>{problem}</b></p>}
            {!typo && !wrongSide && <p>{inWords({ ...typed, entry }, what, fee, j)}</p>}
            {why && <p className="soft">{why}</p>}
            {signal && <p className="soft">Saved with it: {signalText(signal)}.</p>}
            <p className="soft sm">You can only buy, not bet on a fall. Fees come out of the amount, on buying and again on selling: {rate(s.feeStock)} for stocks, {rate(s.feeCrypto)} for crypto, {rate(s.feeToken)} for coins bought by address.</p>
            <div className="journal-worth"><WorthALook key={sym} symbol={sym} amount={amount} entry={entry} stop={stop} fee={fee} /></div>
          </div>
          <div className="slabs journal-go">
            <label className="slab"><span>Price you bought at, if not today’s</span><input value={text.entry} onChange={(e) => set('entry')(e.target.value)} inputMode="decimal" placeholder={price ? tradePrice(price) : 'today’s price'} /></label>
            <button type="button" className="journal-size" onClick={size}>Work out the amount from my {rate(s.riskPerTrade)} rule</button>
            <button className="slab-go" disabled={busy || !sym || !amount}>{busy ? 'Saving…' : 'Record this trade'}</button>
          </div>
        </div>
      </form>
    </div>
  )
}
