import type { Opt } from '../pages/profileOptions'
import './choices.css'

/** Answers as lines of large type. They are real radio buttons or tick boxes, so the arrow keys and Space work. */
export function Choices({ name, label, opts, value, onChange, multi }: { name: string; label: string; opts: Opt[]; value: string[]; onChange: (v: string[]) => void; multi?: boolean }) {
  return (
    <fieldset className="choices2">
      <legend className="vh">{label}</legend>
      {opts.map((o) => {
        const on = value.includes(o.v)
        return (
          <label key={o.v}>
            <input type={multi ? 'checkbox' : 'radio'} name={name} checked={on} onChange={() => onChange(multi ? (on ? value.filter((x) => x !== o.v) : [...value, o.v]) : [o.v])} />
            <span className="choices2-label">{o.label}</span>
            {o.sub && <span className="choices2-sub">{o.sub}</span>}
          </label>
        )
      })}
    </fieldset>
  )
}
