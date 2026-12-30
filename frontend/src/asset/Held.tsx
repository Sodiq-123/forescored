import { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { shortDay } from '../forecasts/days'
import { svgPath } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { held } from './heldDays'
import { heldLayout } from './heldLayout'

interface Props { name: string; closes: number[]; dates: string[]; range: { low?: number; high?: number } }

/** Whether the day-ahead range would have held lately. */
export function HeldLately({ name, closes, dates, range }: Props) {
  const { width: screen, phone, fonts } = useViewport()
  const box = useRef<HTMLDivElement>(null)
  const [room, setRoom] = useState(0)
  const past = useMemo(() => held(name, closes, dates, range), [name, closes, dates, range])
  useLayoutEffect(() => { if (box.current) setRoom(box.current.clientWidth) }, [screen, past])
  const drawing = useMemo(() => (past && room && fonts ? heldLayout(past.moves, past, room, phone) : null), [past, room, phone, fonts])
  if (!past) return null
  return (
    <section className="held" aria-labelledby="held-title">
      <h2 id="held-title">{past.title}</h2>
      <p className="soft">{past.text}</p>
      <div className="held-drawing" ref={box} style={{ height: drawing ? drawing.height + 24 : undefined }} aria-hidden="true">
        {drawing && (
          <>
            {drawing.words.map((w) => (
              <span key={w.text}>
                <Words {...w} />
                <span className="held-note soft" style={{ left: drawing.width + (phone ? 12 : 20), top: w.baseline - (phone ? 26 : 15) }}>
                  {w.broken ? <>Broken on{phone ? <br /> : ' '}{w.broken} {w.broken === 1 ? 'day' : 'days'}</> : <>Never{phone ? <br /> : ' '}broken</>}
                </span>
              </span>
            ))}
            <svg style={{ width: drawing.width }}><path d={svgPath(drawing.line)} style={{ strokeWidth: drawing.stroke }} /></svg>
            <span className="held-day soft" style={{ top: drawing.height + 4, left: 0 }}>{shortDay(past.dates[0])}</span>
            <span className="held-day soft" style={{ top: drawing.height + 4, right: `calc(100% - ${drawing.width}px)` }}>{shortDay(past.dates[1])}</span>
          </>
        )}
      </div>
    </section>
  )
}

/** Drawn as SVG text, whose y is the baseline itself. */
function Words({ text, left, baseline, size, crossed }: { text: string; left: number; baseline: number; size: number; crossed: boolean }) {
  return <svg className={crossed ? 'held-words crossed' : 'held-words'}><text x={left} y={baseline} style={{ fontSize: size }}>{text}</text></svg>
}
