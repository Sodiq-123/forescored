import { useId, useState, type ReactNode } from 'react'
import { api, type JournalSettings } from '../api'
import { money, num, rate } from './figures'

function Fold({ title, open, close = 'Done', sum, children }: { title: string; open: string; close?: string; sum: ReactNode; children: ReactNode }) {
  const [on, setOn] = useState(false)
  const id = useId()
  return (
    <section className="journal-fold">
      <h2>{title}</h2>
      <p>{sum}</p>
      <button className="txt" onClick={() => setOn(!on)} aria-expanded={on} aria-controls={id}>{on ? close : open}</button>
      <div id={id} hidden={!on}>{children}</div>
    </section>
  )
}

const asPercent = (x: number) => String(Number((100 * x).toFixed(6))) // 0.07 * 100 is 7.000000000000001
const FIELDS = [
  ['account', 'Starting account, $'], ['riskPerTrade', 'Risk on one trade, %'], ['maxOpenRisk', 'Risk in all, %'], ['maxPosition', 'Largest trade, % of account'],
  ['feeStock', 'Fee, stocks and funds, % each way'], ['feeCrypto', 'Fee, crypto, % each way'], ['feeToken', 'Fee, coins by address, % each way'],
] as const
type Key = (typeof FIELDS)[number][0]

export function Rules({ s, onDone }: { s: JournalSettings; onDone: () => void }) {
  const [v, setV] = useState(() => Object.fromEntries(FIELDS.map(([k]) => [k, k === 'account' ? String(s.account) : asPercent(s[k])])) as Record<Key, string>)
  const [said, setSaid] = useState('')
  const save = async () => {
    // A blank or mistyped box must not be saved as zero: zero is a valid fee.
    const typed = FIELDS.map(([k]) => [k, num(v[k]) ?? NaN] as const)
    if (typed.some(([, x]) => Number.isNaN(x))) return setSaid('Every box needs a number.')
    try {
      await api.saveJournalSettings(Object.fromEntries(typed.map(([k, x]) => [k, k === 'account' ? x : x / 100])) as unknown as JournalSettings)
      setSaid('Saved.')
      onDone()
    } catch (e) {
      setSaid((e as Error).message)
    }
  }
  return (
    <Fold title="Your rules" open="Change them" sum={<>Risk {rate(s.riskPerTrade)} on a trade and {rate(s.maxOpenRisk)} in all. No trade above {rate(s.maxPosition)} of the account. <span className="soft">Fees each way: {rate(s.feeStock)} for stocks, {rate(s.feeCrypto)} for crypto, {rate(s.feeToken)} for coins by address. You started with {money(s.account)}.</span></>}>
      <form onSubmit={(e) => { e.preventDefault(); save() }}>
        <div className="slabs journal-rules">
          {FIELDS.map(([k, label]) => <label key={k} className="slab"><span>{label}</span><input value={v[k]} onChange={(e) => { setV({ ...v, [k]: e.target.value }); setSaid('') }} inputMode="decimal" /></label>)}
          <button className="slab-go">Save</button>
        </div>
        <p role="status">{said}</p>
        <p className="soft sm">Common starting points are 1% on a trade, 6% in all and no trade above 20%. Count the gap between buying and selling prices in the fees, and match them to your real broker. New fees apply to new trades only.</p>
      </form>
    </Fold>
  )
}

/** For admins: the messages the server sends. */
export function Alerts({ on }: { on: boolean }) {
  const [said, setSaid] = useState('')
  const test = () => api.testAlert().then(() => setSaid('Sent. Check Telegram.')).catch((e) => setSaid((e as Error).message))
  return (
    <Fold title="Telegram alerts" open={on ? 'Test them' : 'How to turn them on'} sum={<>{on ? 'On.' : 'Off.'} <span className="soft">After each scheduled update: changes on your watchlist, stops and targets reached here, and when a run of losses halves your size.</span></>}>
      {on ? <p><button className="txt" onClick={test}>Send a test message</button> <span role="status">{said}</span></p>
        : <p>Create a bot with @BotFather in Telegram and send it any message. Put <code>TELEGRAM_BOT_TOKEN</code> and <code>TELEGRAM_CHAT_ID</code> in the server’s <code>.env</code>, then restart it.</p>}
      <p className="soft sm">They cover your own watchlist and journal only, and go to the one chat set on the server.</p>
    </Fold>
  )
}
