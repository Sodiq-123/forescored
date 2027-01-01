import { useCallback, useImperativeHandle, useLayoutEffect, useMemo, useRef, useState, type Ref } from 'react'
import { shortDay } from '../forecasts/days'
import { Move } from '../forecasts/Figures'
import type { Subject } from '../forecasts/subject'
import { money, priceDigits } from '../format'
import { NOTHING_SAID, pricing, type HorizonKey } from '../stage/forecast'
import { useViewport } from '../stage/hooks'
import { labelSpot, type StageLayout, type StageState } from '../stage/Stage'
import { useStage } from '../stage/useStage'
import { fieldLayout, NOTHING_WRITTEN } from './fieldLayout'

/** What the drawing says about a price being tried. */
export interface Tried { price: string; percent: number; crossed: { id: string; text: string }[]; arrived: boolean }
export interface FieldHandle { putBack(): void }

interface Props {
  subject: Subject
  dates: string[] // of every close, the last one today's
  closes: number[]
  horizon: HorizonKey
  onTry: (t: Tried | null) => void
  ref?: Ref<FieldHandle>
}

/** The price so far, the words it would have to cross to prove us wrong, and the dot that tries it. */
export function Field({ subject, dates, closes, horizon, onTry, ref }: Props) {
  const { width: screen, phone, fonts } = useViewport()
  const box = useRef<HTMLDivElement>(null)
  const tag = useRef<HTMLSpanElement>(null)
  const [width, setWidth] = useState(0)
  const [tried, setTried] = useState<Tried | null>(null)
  useLayoutEffect(() => setWidth(box.current!.clientWidth), [screen])

  const { price, currency } = subject.quote
  const outlook = subject.outlooks[horizon] ?? NOTHING_SAID
  const written = useMemo(() => pricing(subject.quote, outlook), [subject, outlook])
  const drawing = useMemo(() => {
    if (!width || !fonts) return null
    const all = closes.length - 1
    // Labels are looked up from today backwards: how many closes are shown depends on the horizon.
    const label = (shown: number) => (index: number) => `${money(closes[all - shown + index], currency, priceDigits(price))}, ${shortDay(dates[all - shown + index])}`
    const count = Math.min(all, { '1d': 29, '1w': 44, '1m': 89, '1y': 399 }[horizon])
    const layout = fieldLayout(subject, horizon, width, window.innerHeight, phone, label(count))
    return { ...layout, labels: layout.extremes.map((e) => ({ ...e, text: label(count)(e.index) })) }
  }, [subject, closes, dates, horizon, width, phone, fonts, currency, price])

  const report = useRef(onTry)
  useLayoutEffect(() => { report.current = onTry })
  const build = useCallback((): StageLayout | null => {
    if (!drawing) return null
    const { stage, height } = drawing
    const claimText = (id: string) => stage.claims.find((c) => c.id === id)!.text
    const read = (s: StageState): Tried | null => s.trial && {
      price: written.tried(s.trial.value), percent: s.trial.value,
      crossed: s.crossed.map((id) => ({ id, text: claimText(id) })),
      arrived: !s.waiting && s.trial.x >= stage.xWords + 12,
    }
    return {
      ...stage,
      snap: written.snap,
      label: `Try a price for ${subject.name}`,
      describe: (s) => {
        const t = read(s)
        return t ? `${t.price}. ${t.crossed.length ? `Crosses out ${t.crossed.map((c) => c.text).join(' and ')}` : 'Everything still stands'}` : 'Today’s price'
      },
      onChange(s) {
        const t = read(s)
        setTried(t)
        report.current(t)
        // The label keeps clear of the words and the line; where there's no room, the sentence below still says it.
        const el = tag.current!
        const spot: [number, number] | null = t ? labelSpot({ width: el.offsetWidth || 110, height: 24 }, s.at, { width, height, gap: 16 }, s.words, s.line) : [stage.x0 + 15, stage.y0 - 12]
        el.style.visibility = spot ? 'visible' : 'hidden'
        if (spot) el.style.transform = `translate(${spot[0]}px,${spot[1]}px)`
      },
    }
  }, [drawing, written, subject, width])
  const { el, stage } = useStage(build)
  useImperativeHandle(ref, () => ({
    putBack() {
      stage.current?.reset()
      stage.current?.focus()
    },
  }), [stage])

  const nothing = drawing?.empty
  return (
    <div className="asset-field" ref={box} style={{ height: drawing?.height ?? 400 }} role="group" aria-label="Forecast">
      <div ref={el} className="asset-stage" />
      {drawing?.labels.map((l) => <span key={l.index} className="field-label soft" style={{ left: l.left, top: l.top }}>{l.text}</span>)}
      {nothing && <p className="field-nothing" style={{ fontSize: nothing.size, left: nothing.left, top: nothing.top }}>{subject.ranOut?.[horizon] != null ? 'Run out' : NOTHING_WRITTEN}</p>}
      <span ref={tag} className={tried ? 'field-tag' : 'field-tag soft'} hidden={!!nothing} aria-hidden="true">
        {tried ? <><b>{tried.price}</b> <Move percent={tried.percent} /></> : <>Pull{!phone && <svg viewBox="0 0 16 10"><path d="M0 5h14M10 1l4 4-4 4" /></svg>}</>}
      </span>
    </div>
  )
}
