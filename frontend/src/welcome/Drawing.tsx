import { useLayoutEffect, useMemo } from 'react'
import type { Subject } from '../forecasts/subject'
import { useWidth } from '../kit/big'
import { runLayout } from '../replay/runLayout'
import type { HorizonKey } from '../stage/forecast'
import { svgPath } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { placeWords } from '../stage/words'
import './drawing.css'

const NONE: number[] = []

/** One made-up forecast, drawn as it stands today. */
export function Drawing({ subject, h, tall = 300 }: { subject: Subject; h: HorizonKey; tall?: number }) {
  const { phone, fonts } = useViewport()
  const [box, width] = useWidth<HTMLDivElement>()
  const height = phone ? 210 : tall
  const l = useMemo(() => (width && fonts ? runLayout(subject, h, NONE, 1, width, height, phone, { words: 0.42, run: 0.06 }) : null), [subject, h, width, height, phone, fonts])
  useLayoutEffect(() => {
    if (l && box.current) l.claims.forEach((c, i) => placeWords(box.current!, box.current!.querySelectorAll<HTMLElement>('span')[i], c, l.baselines[i]))
  }, [l, box])
  return (
    <div className="example-drawing" ref={box} style={{ height }} aria-hidden="true">
      {l && (
        <>
          <svg><line x1={l.x0} x2={l.x0} y1={0} y2={height} /><path key={subject.id} pathLength={1} d={svgPath(l.line)} style={{ strokeWidth: l.stroke }} /><circle cx={l.end[0]} cy={l.end[1]} r={phone ? 6 : 8} /></svg>
          {l.claims.map((c) => <span key={c.id + h + subject.id} className={c.weight === 500 ? 'tested' : undefined} style={{ fontSize: c.size, left: l.xWords }}>{c.text}</span>)}
        </>
      )}
    </div>
  )
}
