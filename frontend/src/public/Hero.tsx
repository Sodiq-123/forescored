import { useCallback, useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { useViewport } from '../stage/hooks'
import { capHeight, ink } from '../stage/ink'
import { random } from '../stage/noise'
import { above, below, buildScale, clearance, round2, type Claim } from '../stage/scale'
import type { StageLayout } from '../stage/Stage'
import { useStage } from '../stage/useStage'
import { bigWidth, NARROW } from './sizes'

const HIGH = 'Not this high.', CALM = 'Not this calm.', LOW = 'Not this low.'

const VERDICT: Record<string, string> = {
  high: 'Crossed out. It rose further than we said it would.',
  calm: 'Crossed out. It hardly moved, and we’d said it would.',
  low: 'Crossed out. It fell further than we said it would.',
}

/** A made-up past: a wander that starts and ends at the same place. */
const PAST = (() => {
  const next = random(1201)
  let v = 0
  const wander = Array.from({ length: 90 }, () => (v += next() - 0.5))
  const drift = (wander[89] - wander[0]) / 89
  return wander.map((x, i) => x - wander[0] - drift * i)
})()

interface Drawing {
  stage: StageLayout
  height: number
  cap: number // height of a capital letter, px
  wrongAt: number // the value the price arrives at
  gloss: number // top of the explanation under the middle claim, px
  verdict: number // and of the sentence below
}

/** Laid out in pixels, because there are no figures here: a limit is simply where its letters start. */
function layout(width: number, height: number, page: number, narrow: boolean): Drawing {
  const em = Math.max(bigWidth(HIGH, 500), bigWidth(CALM, 500))
  const size = narrow ? Math.min(104, (width - 74) / em) : Math.max(70, Math.min(132, (width * 0.53 - 24) / em))
  const cap = size * capHeight(), unit = cap / 2, stroke = narrow ? 5 : 7
  const clear = 2 * clearance(stroke)
  const calm: Claim = { id: 'calm', side: 'calm', text: CALM, weight: 500, size, at: 1 }
  const upGap = narrow ? cap * 0.95 : 1.8 * unit, downGap = narrow ? 52 : 1.8 * unit
  const claims: Claim[] = [
    { id: 'high', side: 'high', text: HIGH, weight: 400, size, at: round2(1 + (upGap - ink(HIGH, 400).below * size - clear) / unit) },
    calm,
    { id: 'low', side: 'low', text: LOW, weight: 400, size, at: -round2(1 + (downGap - clear) / unit) },
  ]
  const scale = buildScale(claims, { px: (v) => v * unit, value: (y) => y / unit }, stroke)
  const [high, , low] = claims
  const tall = narrow ? Math.round(scale.tip(high) + scale.tip(low) + 54) : height
  const y0 = narrow ? Math.round(scale.tip(high) + 18) : Math.round(tall / 2)
  const xWords = narrow ? width - size * em - 16 : width * 0.47
  const x0 = narrow ? Math.max(28, xWords - size * 0.55) : xWords - size * 0.95
  const left = -(page - width) / 2 - 8 // the past starts off the page
  const swing = narrow ? 0.42 : 0.5, fall = narrow ? 1.2 : 4.6
  const xEnd = width - (narrow ? 6 : 14)
  const wrongAt = scale.value(-scale.edge(low) - cap * 0.52)
  return {
    stage: {
      claims, scale, stroke, x0, xWords, xEnd, y0, mode: 'drag', rest: { x: xEnd, value: wrongAt },
      grain: narrow ? 7 : 13, wiggle: cap * 0.3, keyStep: 0.5, label: 'Drag the example price',
      history: PAST.map((v, i) => {
        const t = i / PAST.length
        return [left + (x0 - left) * t, v * swing - fall * (1 - t) ** 0.8]
      }),
    },
    height: tall, cap, wrongAt,
    gloss: y0 + (above(calm) + below(calm)) / 2 + (narrow ? 11 : (downGap - 24) / 2 - 1),
    verdict: y0 + scale.tip(low) + 44,
  }
}

/** The example forecast. The price arrives by itself once and proves it wrong; then it's yours to drag. */
export function Hero() {
  const { width: page, fonts } = useViewport()
  const narrow = page <= NARROW
  const box = useRef<HTMLDivElement>(null)
  const gloss = useRef<HTMLParagraphElement>(null)
  const pull = useRef<HTMLSpanElement>(null)
  const [verdict, setVerdict] = useState('')
  const [used, setUsed] = useState(false)
  const [drawing, setDrawing] = useState<Drawing | null>(null)
  useLayoutEffect(() => {
    const { clientWidth, clientHeight } = box.current!
    if (fonts) setDrawing(layout(clientWidth, clientHeight, document.documentElement.clientWidth, narrow))
  }, [page, narrow, fonts])

  const build = useCallback((): StageLayout | null => {
    if (!drawing) return null
    const { stage, cap, gloss: top } = drawing
    return {
      ...stage,
      describe: (s) => (s.crossed.length ? VERDICT[s.crossed[0]] : 'All of it stands'),
      onChange({ trial, crossed, waiting, at: [x, y] }) {
        const due = trial && trial.x >= stage.xWords + 12 && !waiting
        setVerdict(crossed.length ? VERDICT[crossed[0]] : due ? 'It stands. This time.' : 'Not due yet.')
        pull.current!.style.transform = `translate(${x + 2}px,${y + cap / 2 + (narrow ? 10 : 6)}px) translateX(-100%)`
        // The explanation gives way where the line would run through it.
        const behind = trial && trial.x > stage.xWords - 20 && y > top - 10 && y < top + 34
        gloss.current!.style.opacity = behind ? '0' : '1'
      },
    }
  }, [drawing, narrow])
  const { el, stage } = useStage(build, true)

  const entered = useRef(false)
  useLayoutEffect(() => {
    if (!stage.current || !drawing || entered.current) return
    entered.current = true
    if (window.location.hash) stage.current.reset()
    else stage.current.cross(drawing.wrongAt, 1100)
  }, [stage, drawing])

  const place = drawing && ({ '--height': `${drawing.height}px`, '--words': `${drawing.stage.xWords}px`, '--gloss': `${drawing.gloss}px`, '--verdict': `${drawing.verdict}px` } as CSSProperties)
  return (
    <div className="hero-example" ref={box} style={place ?? { visibility: 'hidden' }}>
      <div className="hero-stage" ref={el} role="group" aria-label="Example forecast" onPointerDownCapture={() => setUsed(true)} onKeyDownCapture={(e) => e.key.startsWith('Arrow') && setUsed(true)} />
      <p className="hero-gloss" ref={gloss}>It’ll move more than usual, up or down.</p>
      <span className="hero-pull" ref={pull} hidden={used} aria-hidden="true">Drag the price</span>
      <p className="hero-verdict"><span className="soft">Example.</span> <span aria-live="polite">{verdict}</span></p>
    </div>
  )
}
