import { useState } from 'react'
import type { ResearchReport, ResearchView } from '../api'
import { price, shortDate as day } from '../format'
import { Cited, Findings, Marks } from './Findings'
import { Since } from './Since'
import { inOrder, sectionTitle, sourcesOf, tally, tallyWords, usd, verdictWord, type Sources } from './text'

/** Everything after the case: whether the interest is earned, what to watch, and the evidence. */
export function Evidence({ r }: { r: ResearchReport }) {
  const src = sourcesOf(r), watch = r.wouldChangeView ?? []
  return (
    <>
      {r.hypeCheck && (
        <section className="paper-row">
          <h2 className="section-title">Is the excitement backed by real use?</h2>
          <p className="paper-large"><Cited text={r.hypeCheck} src={src} /></p>
        </section>
      )}
      {watch.length > 0 && (
        <section className="paper-row" id="paper-watch">
          <div><h2 className="section-title">What would change this view</h2><p className="soft">Things to watch for. New research checks them.</p></div>
          <ol className="paper-watch plain-list">{watch.map((x, i) => <li key={i}><span aria-hidden="true">{i + 1}</span>{x}</li>)}</ol>
        </section>
      )}
      <Sections r={r} src={src} />
      <SourceList r={r} />
    </>
  )
}

function Sections({ r, src }: { r: ResearchReport; src: Sources }) {
  const [open, setOpen] = useState<Record<string, boolean>>({ red_flags: true })
  const sections = inOrder(r.sections)
  if (!sections.length) return null
  const all = sections.every((s) => open[s.key])
  return (
    <section>
      <div className="paper-head">
        <div>
          <h2 className="section-title">Everything it found</h2>
          <p className="soft paper-key"><i className="paper-mark up" aria-hidden="true" /> good <i className="paper-mark down" aria-hidden="true" /> concern <i className="paper-mark even" aria-hidden="true" /> neutral. Every finding links to where it came from.</p>
        </div>
        <button className="txt" onClick={() => setOpen(Object.fromEntries(sections.map((s) => [s.key, !all])))}>{all ? 'Close all' : 'Open all'}</button>
      </div>
      {sections.map((s) => {
        const on = !!open[s.key], count = tally(s), id = `paper-${s.key}`
        return (
          <div key={s.key} className="paper-section">
            <h3>
              <button aria-expanded={on} aria-controls={id} onClick={() => setOpen({ ...open, [s.key]: !on })}>
                <span>{sectionTitle(s)}</span>
                <span className="paper-count"><Marks count={count} /><span>{tallyWords(count)}</span></span>
                <span className="paper-plus" aria-hidden="true">{on ? '−' : '+'}</span>
              </button>
            </h3>
            <p className="soft">{s.summary}</p>
            <div id={id} hidden={!on}>
              {s.findings?.length ? <Findings list={s.findings} src={src} /> : <p className="soft">Nothing found.</p>}
              {!!s.gaps?.length && <div className="paper-gaps"><b>Couldn’t check</b><ul className="plain-list">{s.gaps.map((g) => <li key={g}>{g}</li>)}</ul></div>}
            </div>
          </div>
        )
      })}
    </section>
  )
}

const host = (u: string) => {
  try { return new URL(u).hostname.replace(/^www\./, '') } catch { return '' }
}

function SourceList({ r }: { r: ResearchReport }) {
  const [list, setList] = useState(false)
  const [more, setMore] = useState<'' | 'facts' | 'notes'>('')
  const sources = r.sources ?? [], checked = sources.filter((s) => s.retrieved).length
  const toggle = (k: 'facts' | 'notes') => setMore(more === k ? '' : k)
  return (
    <section>
      <div className="paper-row">
        <h2 className="section-title">{sources.length} source{sources.length === 1 ? '' : 's'}</h2>
        <div>
          <p className="paper-large">
            {checked === sources.length ? 'All of them' : `${checked} of them`} turned up in Claude’s own searches or were read in full, so {checked === sources.length ? 'none is' : 'those aren’t'} quoted from memory. “data” means figures this app checked itself.
          </p>
          <p className="paper-actions">
            <button className="txt" onClick={() => setList(!list)} aria-expanded={list}>{list ? 'Hide the sources' : 'Show the sources'}</button>
            <button className="txt" onClick={() => toggle('facts')} aria-expanded={more === 'facts'}>What Claude was given</button>
            <button className="txt" onClick={() => toggle('notes')} aria-expanded={more === 'notes'}>Claude’s full notes</button>
          </p>
        </div>
      </div>
      {list && (
        <ol className="paper-sources plain-list">
          {sources.map((s) => (
            <li key={s.id}>
              <span className="soft">{s.id === 0 ? 'data' : s.id}</span>
              <span>
                {s.url ? <a href={s.url} target="_blank" rel="noreferrer">{s.title || s.url}</a> : s.title}
                <span className="soft">{s.url && ` ${host(s.url)}`}{!s.retrieved && ' (named only, not checked)'}</span>
              </span>
            </li>
          ))}
        </ol>
      )}
      {more && <pre className="paper-notes" tabIndex={0} aria-label={more === 'facts' ? 'What Claude was given' : 'Claude’s full notes'}>{r[more]}</pre>}
    </section>
  )
}

export function History({ v, shown, onPick }: { v: ResearchView; shown: ResearchReport; onPick: (id: number) => void }) {
  if (v.history.length <= 1) return (
    <section className="paper-row">
      <h2 className="section-title">The first report</h2>
      <p className="paper-large">There is one report on {shown.name.trim()} so far. Each new one opens with what changed since the last, and this list will show how the price moved after each, so over time you can see whether the research was useful.</p>
    </section>
  )
  return (
    <section>
      <h2 className="section-title">All {v.history.length} reports</h2>
      <p className="soft paper-under">Each with the price when it was written, and how the price has moved since.</p>
      <table className="plain-table paper-history">
        <thead><tr><th>Written</th><th>Verdict</th><th className="r wide-only">Price then</th><th className="r">Since then</th><th className="r wide-only">Cost</th><th /></tr></thead>
        <tbody>
          {v.history.map((h) => (
            <tr key={h.id}>
              <th scope="row">{day(h.createdAt)}</th>
              <td>{verdictWord(h.fundamentals)}</td>
              <td className="r wide">{price(h.price)}</td>
              <td className="r"><Since from={h.price} to={v.priceNow} /></td>
              <td className="r wide soft">{usd(h.costUsd)}</td>
              <td className="r">{shown.id === h.id ? <span className="soft">Showing</span> : <button className="txt" onClick={() => onPick(h.id)} aria-label={`Read the report of ${day(h.createdAt)}`}>Read</button>}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  )
}
