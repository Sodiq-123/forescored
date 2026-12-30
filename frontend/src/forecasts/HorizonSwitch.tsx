import { useRef, type KeyboardEvent, type Ref } from 'react'
import { HORIZONS, type HorizonKey } from '../stage/forecast'
import { horizonLabel } from './days'

interface Props {
  value: HorizonKey
  onChange: (h: HorizonKey) => void
  day: string // what to call a day ahead: "Tomorrow", or "Monday" at the weekend
  ref?: Ref<HTMLDivElement>
}

export function HorizonSwitch({ value, onChange, day, ref }: Props) {
  const buttons = useRef<(HTMLButtonElement | null)[]>([])
  const key = (e: KeyboardEvent) => {
    const by = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key]
    if (!by) return
    e.preventDefault()
    const i = (HORIZONS.indexOf(value) + by + HORIZONS.length) % HORIZONS.length
    onChange(HORIZONS[i])
    buttons.current[i]?.focus()
  }
  return (
    <div className="switch" role="radiogroup" aria-label="How far ahead" onKeyDown={key} ref={ref}>
      {HORIZONS.map((h, i) => {
        const label = horizonLabel(h, day), on = h === value
        return (
          <button key={h} type="button" role="radio" aria-checked={on} tabIndex={on ? 0 : -1} data-label={label} onClick={() => onChange(h)} ref={(el) => { buttons.current[i] = el }}>
            {label}
          </button>
        )
      })}
    </div>
  )
}
