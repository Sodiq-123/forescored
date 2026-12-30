import { useLayoutEffect, useRef } from 'react'
import { svgPath, type Point } from '../stage/geometry'
import { useViewport } from '../stage/hooks'
import { textWidth } from '../stage/ink'
import { random } from '../stage/noise'
import { upTo } from './wallLayout'

const INDENT = 18, SIZE = 21 // px, as in account.css
const MIDDLE = 8, END = 5
// The same for everyone, so it gives away nothing about a password but its length, which its dots show anyway.
const LINE: Point[] = (() => {
  const next = random(311)
  return Array.from({ length: 110 }, (_, i): Point => [i * 10 - 10, MIDDLE + (next() - 0.5) * 7])
})()

/** The price line under an answer. It has got as far as the typing has. */
export function TypedLine({ value, hidden }: { value: string; hidden: boolean }) {
  const { width: screen, fonts } = useViewport()
  const svg = useRef<SVGSVGElement>(null)
  useLayoutEffect(() => {
    const [path, dot] = svg.current!.children
    const typed = !value || !fonts ? 0 : textWidth(hidden ? '•'.repeat(value.length) : value, 500, 0) * SIZE
    const line = typed ? upTo(LINE, Math.min(INDENT + typed + 8, svg.current!.clientWidth - INDENT)) : [], end = line[line.length - 1]
    path.setAttribute('d', svgPath(line))
    dot.setAttribute('transform', `translate(${end?.[0] ?? -99} ${end?.[1] ?? 0})`)
  }, [value, hidden, screen, fonts])
  return <svg className="typed-line" ref={svg} aria-hidden="true"><path /><circle r={END} /></svg>
}
