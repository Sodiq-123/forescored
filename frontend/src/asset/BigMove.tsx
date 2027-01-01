import { chancePct } from '../forecasts/howOften'
import type { Outlook } from '../stage/forecast'
import type { SizeView } from '../api'
import { alike, UNCHECKED } from './warnings'

const pct = (x: number) => `${Math.round(100 * x)}%`

/** How far to trust "expect a bigger move than usual": this warning's own chance, and what followed ones like it. Only shown beside one. */
export function BigMove({ outlook: o, size }: { outlook?: Outlook; size?: SizeView }) {
  if (!o?.bigger || !o.limit || o.chance == null || !size?.record) return null
  return (
    <p className="asset-big-move soft">
      We put the chance of a move over {o.limit.toFixed(1)}%, up or down, at {chancePct(o.chance)}. Normally it’s {pct(size.record.normal)}.
      {size.like && ` In testing, ${pct(size.like.follows)} of ${alike(size.like, size.unchecked)} came true.`}
      {size.unchecked && ` ${UNCHECKED}`}
    </p>
  )
}
