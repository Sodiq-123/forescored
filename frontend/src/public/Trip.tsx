import { useMemo } from 'react'
import { useViewport } from '../stage/hooks'
import { svgPath, type Point } from '../stage/geometry'
import { capHeight } from '../stage/ink'
import { random } from '../stage/noise'
import { bigWidth, NARROW } from './sizes'

/** Three claims and one price that crosses out each in turn: the words sit at `level` of the height, and the line jitters by `jitter` px across them. */
const STOPS = [
  { text: 'Not this low', weight: 400, note: 'We said it wouldn’t fall this far.', level: 0.72, jitter: 14 },
  { text: 'Not this calm', weight: 500, note: 'We said it would move more than usual.', level: 0.44, jitter: 2.5 },
  { text: 'Not this high', weight: 400, note: 'We said it wouldn’t rise this far.', level: 0.16, jitter: 14 },
] as const

function draw(page: number) {
  const width = document.documentElement.clientWidth
  const narrow = page <= NARROW, phone = width < 480
  const margin = narrow ? Math.max(16, (width - 560) / 2) : Math.max(page <= 1180 ? 32 : 48, (width - 1360) / 2 + 48)
  const widths = STOPS.map((s) => bigWidth(s.text, s.weight))
  const gap = narrow ? 0 : Math.max(56, width * 0.055), indent = phone ? 44 : 80
  const size = narrow
    ? Math.min(104, (width - margin * 2 - indent) / Math.max(...widths))
    : Math.min(112, (width - 2 * margin - 2 * gap) / widths.reduce((a, b) => a + b))
  const cap = size * capHeight(), panel = cap + 112 // on a phone each has a panel of its own
  const height = narrow ? panel * 3 + 20 : Math.max(400, size * 5.1)
  const grain = narrow ? 6 : 11, next = random(733)

  let x = margin, level = height * STOPS[0].level + cap / 2 - height * 0.42
  const lines: Point[][] = []
  const words = STOPS.map((s, i) => {
    const middle = narrow ? panel * i + cap / 2 + 36 : height * s.level + cap / 2
    const left = narrow ? margin + indent : x, right = left + widths[i] * size
    const start = !narrow && i ? x - gap : -8, end = narrow || i === 2 ? width + 8 : right
    const from = narrow ? middle + [-52, 34, 46][i] : level
    if (narrow || !i) lines.push([])
    for (let at = start; at <= end; at += grain) {
      const k = Math.min(1, (at - start) / (left - start))
      // The first fall is slow, then sudden; the others ease in and out.
      const ease = i || narrow ? k * k * (3 - 2 * k) : k < 0.55 ? k * 0.22 : 0.121 + ((k - 0.55) / 0.45) * 0.879
      const jitter = k < 1 ? s.jitter * 1.3 + 5 : s.jitter * (narrow ? 0.7 : 1.6)
      lines[lines.length - 1].push([at, from + (middle - from) * ease + (next() - 0.5) * jitter])
    }
    level = middle
    x = right + gap
    return { ...s, left, baseline: middle + cap / 2, noteTop: middle + cap / 2 + (narrow ? 10 : 16) }
  })
  return { height, size, words, stroke: narrow ? 5 : 7, path: lines.map(svgPath).join('') }
}

export function Trip() {
  const { width, fonts } = useViewport()
  const d = useMemo(() => (fonts ? draw(width) : null), [width, fonts])
  return (
    <div className="trip" role="img" style={{ height: d?.height }} aria-label="Example: one price falls through “not this low”, goes still through “not this calm”, then jumps through “not this high”. All three stay, crossed out.">
      {d && (
        <>
          <svg aria-hidden="true">
            {d.words.map((w) => <text key={w.text} x={w.left - 0.05 * d.size} y={w.baseline} style={{ fontSize: d.size, fontWeight: w.weight }}>{w.text}</text>)}
            <path d={d.path} strokeWidth={d.stroke} />
          </svg>
          {d.words.map((w) => <span key={w.text} style={{ left: w.left, top: w.noteTop }}>{w.note}</span>)}
        </>
      )}
    </div>
  )
}
