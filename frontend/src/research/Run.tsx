import { useEffect, useRef, useState } from 'react'
import type { ResearchView } from '../api'
import { ago } from '../format'
import { useIsAdmin } from '../session'
import { usd } from './text'

/** Said wherever research could be started but isn't switched on. */
export function NotOn() {
  const admin = useIsAdmin()
  return (
    <p className="paper-off" role="status">
      <b>Research isn’t switched on yet.</b>{' '}
      {admin ? <>To switch it on, put an <code>ANTHROPIC_API_KEY</code> in the server’s <code>.env</code> file and restart it. Only admins see this.</> : 'Reports that are already here can still be read.'}
    </p>
  )
}

interface ConfirmProps { v: ResearchView; name: string; hasReport: boolean; copycat: boolean; onStart: () => Promise<void>; onCancel: () => void }

/** What a run costs, before it starts. */
export function Confirm({ v, name, hasReport, copycat, onStart, onCancel }: ConfirmProps) {
  const [busy, setBusy] = useState(false)
  const title = useRef<HTMLHeadingElement>(null)
  useEffect(() => { title.current?.focus() }, [])
  const a = v.allowance, member = a && a.limit >= 0
  const left = member ? Math.max(0, a.limit - a.used) : 0, out = member && left === 0
  const spent = v.spent ?? 0, budget = v.budget ?? 0
  return (
    <section className="paper-confirm night" aria-labelledby="paper-confirm">
      <h2 id="paper-confirm" ref={title} tabIndex={-1}>{hasReport ? `Research ${name} again?` : `Research ${name}?`}</h2>
      <div>
        <p>Claude searches and reads the web for a few minutes, then writes a report with sources.{hasReport && ' It will open with what has changed since the last one.'}</p>
        {copycat && <p><b>⚠ This token isn’t the listed coin with its name.</b> The report will be about this exact token, not the well-known one.</p>}
        <p>
          {member ? (
            out ? <>You’ve used all <b>{a.limit}</b> of your research reports this month. Reading reports is always free.</>
              : <>Uses <b>1 of your {a.limit}</b> research reports this month, leaving {left - 1}. Reading reports is always free.</>
          ) : <>Costs about <b>{usd(v.estimate ?? 2.5)}</b>. This month: {usd(spent)} spent of your {usd(budget)} budget ({usd(budget - spent)} left).</>}
        </p>
        <button className="slab-go alone" disabled={busy || out} onClick={() => { setBusy(true); onStart().finally(() => setBusy(false)) }}>{busy ? 'Starting…' : 'Start research'}</button>
        <button className="txt" onClick={onCancel}>Not now</button>
      </div>
    </section>
  )
}

const STAGES: [string, string, string][] = [
  ['gathering', 'Gathering verified data', 'Price, supply, code activity'],
  ['searching', 'Searching and reading the web', 'Usually 2–6 minutes'],
  ['writing', 'Writing the report', ''],
]

export function Progress({ stage, started, name }: { stage: string; started: string; name: string }) {
  const at = Math.max(0, STAGES.findIndex(([k]) => stage.startsWith(k)))
  return (
    <section className="paper-progress" aria-live="polite">
      <p>Researching {name}. Started {ago(started)}. You can leave this page: the report is saved when it’s done.</p>
      <ol className="plain-list">
        {STAGES.map(([k, label, hint], i) => (
          <li key={k} className={i < at ? 'done' : i === at ? 'now' : undefined} aria-current={i === at ? 'step' : undefined}>
            <span aria-hidden="true">{i < at ? '✓' : i + 1}</span>
            <span>{label}{i < at && <span className="vh">, done</span>}{i === at && '…'}{hint && i === at && <small>{hint}</small>}</span>
          </li>
        ))}
      </ol>
    </section>
  )
}
