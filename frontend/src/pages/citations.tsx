import { useMemo, type ReactNode } from 'react'
import type { Report } from '../api'

const CITE = /\s*\[([0-9a-f]{8,12})\]/g

/** Numbers the stories the analyst cites, in order of first mention. */
export function useCitations(report: Report) {
  return useMemo(() => {
    const known = new Set((report.news.articles ?? []).map((a) => a.id))
    const num = new Map<string, number>()
    const texts = [...(report.bullCase ?? []), ...(report.bearCase ?? []), ...(report.catalysts ?? []), ...(report.risks ?? []), report.narrative ?? '']
    for (const t of texts) for (const m of t.matchAll(CITE)) if (known.has(m[1]) && !num.has(m[1])) num.set(m[1], num.size + 1)
    const render = (t: string): ReactNode[] => {
      const out: ReactNode[] = []
      let at = 0
      for (const m of t.matchAll(CITE)) {
        out.push(t.slice(at, m.index))
        const n = num.get(m[1])
        if (n) out.push(<a key={`${m.index}`} className="cite" href={`#news-${m[1]}`} title="Source below">{n}</a>)
        at = (m.index ?? 0) + m[0].length
      }
      out.push(t.slice(at))
      return out
    }
    return { num, render }
  }, [report])
}
