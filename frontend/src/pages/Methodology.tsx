import { useState, type ReactNode } from 'react'
import { SECTIONS, WORDS } from '../how/content'
import { Decades, Scored, Scores, Tries, TwoModels } from '../how/Drawings'
import { BigWords } from '../kit/BigWords'
import { fitSize, useWidth } from '../kit/big'
import { useViewport } from '../stage/hooks'
import '../how/how.css'

/** How the app works, shown with its own drawings. */
export default function Methodology() {
  return (
    <div className="method">
      <div className="sky">
        <div className="wrap">
          <div className="method-top">
            <h1>No one can predict markets with certainty.</h1>
            <p className="method-lead">So the app measures its own accuracy, and only shows what has earned trust.</p>
            <dl>
              <div><dt>51–56%</dt><dd>Honest accuracy for next-day direction on busy markets.</dd></div>
              <div className="soft"><dt>70–90%</dt><dd>Anything claiming this is overfitted or peeking at the future.</dd></div>
            </dl>
            <p className="method-edge">The edge comes from acting only on tested signals, sizing small and cutting losers, not from being right every time.</p>
          </div>
        </div>
      </div>
      <ol className="plain-list" aria-label="From data to a live score">
        <Step n={1} title="Start with the past." text="Decades of daily prices, the market around each asset, earnings and news."><Decades /></Step>
        <Step n={2} title="Ask two models." text="One learns how each input has mattered; one finds the most similar past days."><TwoModels /></Step>
        <Step n={3} title="Test them on what they haven’t seen." text="Rebuilt about 40 times through history, each time seeing only what was known then."><Tries /></Step>
        <Step n={4} title="Show only what passes." text="A signal shows only if it beat simple guessing in that test. Otherwise: no proven edge."><Scores /></Step>
        <li className="night method-last">
          <div className="wrap">
            <div className="method-last-head">
              <h2><span className="method-n">5</span> Then the price decides.</h2>
              <p>Every forecast is saved and scored when its date arrives. Signals that slip get switched off.</p>
            </div>
            <Scored />
          </div>
        </li>
      </ol>
      <div className="wrap method-body">
        <Marks />
        <section>
          <h2 className="section-title">Words you’ll see</h2>
          <dl className="method-words">{WORDS.map(([w, d]) => <div key={w}><dt>{w}</dt><dd>{d}</dd></div>)}</dl>
        </section>
        <Detail />
      </div>
    </div>
  )
}

function Step({ n, title, text, children }: { n: number; title: string; text: string; children: ReactNode }) {
  return (
    <li className="wrap method-step">
      <div><h2><span className="method-n">{n}</span> {title}</h2><p>{text}</p></div>
      {children}
    </li>
  )
}

const MARKS: [mark: string, gone: number, example: string, name: string, meaning: string][] = [
  ['✓', 0, 'Still standing', 'Tested edge', 'Beat simple guessing out of sample, by enough to be unlikely to be luck.'],
  ['◐', 0.5, 'Halfway gone', 'Weak evidence', 'Some sign of skill, not enough to rely on.'],
  ['○', 1, 'Crossed out', 'Not proven', 'Shown so you can see it, not to act on.'],
]

/** The same marks as on Opportunities: past prices cross out the ideas that failed. */
function Marks() {
  const [ref, width] = useWidth<HTMLDivElement>()
  const { fonts } = useViewport()
  const phone = width < 700
  const size = width && fonts ? fitSize(MARKS.map((m) => m[2]), phone ? width : width * 0.55, 108) : 0
  return (
    <section>
      <h2 className="section-title">What the marks mean</h2>
      <div className="method-marks" ref={ref}>
        {size > 0 && MARKS.map(([mark, gone, example, name, meaning], i) => (
          <div key={name}>
            <BigWords text={example} size={size} gone={gone} seed={611 + i * 97} />
            <p><b><span aria-hidden="true">{mark} </span>{name}</b>{meaning}</p>
          </div>
        ))}
      </div>
      <p className="method-note">On Opportunities, each idea is written large and past prices run through the ones that failed the test. <span className="tri" aria-hidden="true" />is up and <span className="tri down" aria-hidden="true" />is down. Personal settings change how much is explained, never a forecast, a test result or a warning.</p>
    </section>
  )
}

function Detail() {
  const [open, setOpen] = useState<Record<number, boolean>>({})
  const all = SECTIONS.every((_, i) => open[i])
  return (
    <section>
      <div className="method-head">
        <div><h2 className="section-title">All the detail</h2><p className="soft">Each step in full, for when you want to check the working.</p></div>
        <button className="txt" onClick={() => setOpen(Object.fromEntries(SECTIONS.map((_, i) => [i, !all])))}>{all ? 'Close all' : 'Open all'}</button>
      </div>
      {SECTIONS.map((s, i) => (
        <div key={s.title} className="method-section">
          <h3><button aria-expanded={!!open[i]} aria-controls={`method-${i}`} onClick={() => setOpen({ ...open, [i]: !open[i] })}><span>{s.title}</span><span aria-hidden="true">{open[i] ? '−' : '+'}</span></button></h3>
          <div><p>{s.sum}</p><div id={`method-${i}`} hidden={!open[i]}>{s.body}</div></div>
        </div>
      ))}
    </section>
  )
}
