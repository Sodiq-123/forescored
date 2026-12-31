import type { ReactNode } from 'react'
import type { ResearchFinding } from '../api'
import type { Sources, Tally } from './text'

/** The numbers after a statement, each a link to where it came from. */
export function Cites({ ids, src }: { ids: number[] | null; src: Sources }) {
  if (!ids?.length) return <span className="paper-unverified"> (unverified)</span>
  return (
    <span className="paper-cites">
      {ids.map((id) => {
        const s = src.get(id), label = id === 0 ? 'data' : String(id)
        return s?.url
          ? <a key={id} href={s.url} target="_blank" rel="noreferrer" title={s.title || s.url} aria-label={`Source ${label}: ${s.title || s.url}`}>{label}</a>
          : <span key={id} title={s?.title}>{label}</span>
      })}
    </span>
  )
}

/** Text with "[38, 1, 0]" in it turned into links. */
export function Cited({ text, src }: { text: string; src: Sources }) {
  const out: ReactNode[] = []
  let at = 0
  for (const m of text.matchAll(/\s*\[([0-9,\s]+)\]/g)) {
    out.push(text.slice(at, m.index))
    out.push(<Cites key={m.index} ids={m[1].split(',').map((x) => Number(x.trim())).filter(Number.isFinite)} src={src} />)
    at = m.index + m[0].length
  }
  out.push(text.slice(at))
  return <>{out}</>
}

const TONE = { positive: ['up', 'Good'], negative: ['down', 'Concern'], neutral: ['even', 'Neutral'] } as const
export const Mark = ({ tone }: { tone: keyof typeof TONE }) => <i className={`paper-mark ${(TONE[tone] ?? TONE.neutral)[0]}`} aria-hidden="true" />

/** One mark per finding, so the balance shows before a word is read. */
export function Marks({ count }: { count: Tally }) {
  return (
    <span className="paper-marks" aria-hidden="true">
      {(['positive', 'negative', 'neutral'] as const).flatMap((t) => Array.from({ length: count[t] }, (_, i) => <Mark key={t + i} tone={t} />))}
    </span>
  )
}

export function Findings({ list, src }: { list: ResearchFinding[]; src: Sources }) {
  return (
    <ul className="paper-findings plain-list">
      {list.map((f, i) => (
        <li key={i}><Mark tone={f.tone} /><span><span className="vh">{(TONE[f.tone] ?? TONE.neutral)[1]}: </span>{f.text}<Cites ids={f.sources} src={src} /></span></li>
      ))}
    </ul>
  )
}
