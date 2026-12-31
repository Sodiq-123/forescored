import { useEffect, useMemo, useState } from 'react'
import { useViewport } from '../stage/hooks'
import { textWidth } from '../stage/ink'
import { BigWords } from '../kit/BigWords'
import { BIG_SPACING, useWidth } from '../kit/big'
import { GONE, meaning, type Idea, type Standing } from './ideas'
import { wallRows } from './wallRows'

const BEFORE = -0.05 // the line hasn't started; at 0 its first bit shows
const LETTERS = 0.07 // em the letters' box adds after the last one
const ORDER: Standing[] = ['stands', 'half', 'gone']
const SIZE: Record<Standing, [wide: number, phone: number]> = { stands: [92, 40], half: [54, 27], gone: [40, 23] }
const NAME: Record<Standing, string> = { stands: 'Still standing', half: 'Crossed halfway', gone: 'Crossed out' }

/** Every idea, as large as it has earned. Each opens its evidence. */
export function IdeaWall({ ideas, chosen, onPick }: { ideas: Idea[]; chosen?: string; onPick: (i: Idea) => void }) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const { fonts } = useViewport()
  const [arrived, setArrived] = useState(false)
  const ready = width > 0 && fonts > 0
  useEffect(() => {
    if (!ready) return
    const t = setTimeout(() => setArrived(true), 250)
    return () => clearTimeout(t)
  }, [ready])
  const groups = useMemo(() => (!ready ? [] : ORDER.map((standing) => {
    const mine = ideas.filter((i) => i.standing === standing), [wide, phone] = SIZE[standing]
    const target = phone + (wide - phone) * Math.min(1, Math.max(0, (width - 340) / 900))
    return { standing, rows: wallRows(mine, (i) => textWidth(i.text, 600, BIG_SPACING) + LETTERS, width - 1, target) }
  }).filter((g) => g.rows.length)), [ideas, width, ready])

  const order = groups.flatMap((g) => g.rows.flatMap((r) => r.items))
  const firstCrossed = order.findIndex((i) => i.standing !== 'stands')
  return (
    <div className="ideas-wall" ref={ref}>
      {groups.map((g) => (
        <div key={g.standing} className={`ideas-group ${g.standing}`} role="group" aria-label={NAME[g.standing]}>
          {g.rows.map((row) => (
            <div key={row.items[0].id} className="ideas-line" style={{ fontSize: row.size }}>
              {row.items.map((i) => (
                <button key={i.id} aria-pressed={i.id === chosen} aria-label={`${i.text}. ${meaning(i)}`} title={meaning(i)} onClick={() => onPick(i)}>
                  <BigWords text={i.text} size={row.size} gone={arrived && GONE[i.standing] ? GONE[i.standing] : BEFORE} seed={701 + order.indexOf(i) * 97} delay={Math.max(0, order.indexOf(i) - firstCrossed) * 90} />
                </button>
              ))}
            </div>
          ))}
        </div>
      ))}
    </div>
  )
}
