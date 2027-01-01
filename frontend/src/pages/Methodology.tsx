import { useEffect, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { publicApi } from '../api'
import { LIMITS, SECTIONS, WORDS } from '../how/content'
import { Decades, Scored, Scores, Tries, TwoModels } from '../how/Drawings'
import { liveSoFar } from '../how/record'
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
            <p className="method-lead">So this app tests everything it says against simple guessing, keeps the results, and tells you when guessing was as good.</p>
            <dl>
              <div><dt>How far</dt><dd>This it can often say better than guessing: whether a move is likely to be bigger than usual, a range for the price, and how bad a bad stretch can be.</dd></div>
              <div className="soft"><dt>Which way</dt><dd>This it mostly can’t. On most assets our models are no better than always saying what usually happens. There, we make no call.</dd></div>
            </dl>
            <p className="method-edge">So use it to see how much you could lose, more than to pick what will rise. Most days it has no view on which way, and that is the answer.</p>
          </div>
        </div>
      </div>
      <ol className="plain-list" aria-label="From data to a live score">
        <Step n={1} title="Start with the past." text="Daily prices as far back as they go, the market around each asset, and company earnings."><Decades /></Step>
        <Step n={2} title="Ask two models." text="One learns how each input has mattered; one finds the most similar past days."><TwoModels /></Step>
        <Step n={3} title="Test them on what they haven’t seen." text="Rebuilt about 40 times through history, each time seeing only what was known then."><Tries /></Step>
        <Step n={4} title="Show only what passes." text="We say up or down only if the model beat guessing by more than luck would give, counting everything we tried. Often nothing passes."><Scores /></Step>
        <li className="night method-last">
          <div className="wrap">
            <div className="method-last-head">
              <h2><span className="method-n">5</span> Then the price decides.</h2>
              <p>Every forecast is saved and marked when its day comes. The wrong ones stay up with the right ones.</p>
            </div>
            <Scored />
          </div>
        </li>
      </ol>
      <div className="wrap method-body">
        <Limits />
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

/** The limits stand on the page, not behind a button. The live record is said from its own figures. */
function Limits() {
  const [live, setLive] = useState('')
  useEffect(() => { publicApi.trackRecord().then((r) => setLive(liveSoFar(r))).catch(() => {}) }, []) // the link stands without them
  return (
    <section>
      <h2 className="section-title">Before you lean on it</h2>
      <dl className="method-words">
        <div><dt>The live results so far</dt><dd>{live} <Link to="/track-record">See every one of them</Link></dd></div>
        {LIMITS.map((l) => <div key={l.title}><dt>{l.title}</dt><dd>{l.body}</dd></div>)}
      </dl>
    </section>
  )
}

const MARKS: [mark: string, gone: number, example: string, name: string, meaning: string][] = [
  ['✓', 0, 'Still standing', 'Passed its test', 'Beat simple guessing on days it hadn’t seen, by more than luck is likely to give. It can still be wrong.'],
  ['◐', 0.5, 'Halfway gone', 'Weak evidence', 'Some sign of skill, not enough to rely on, and possibly luck.'],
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
