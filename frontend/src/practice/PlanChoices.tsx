import { useId } from 'react'

/** One choice from a few, set in large type. */
export function Pick<T extends string | number>({ label, options, value, onPick, show, big }: { label: string; options: T[]; value: T; onPick: (v: T) => void; show: (v: T) => string; big?: boolean }) {
  const name = useId()
  return (
    <fieldset className={big ? 'practice-pick big' : 'practice-pick'}>
      <legend>{label}</legend>
      <div>
        {options.map((o) => (
          <label key={o}>
            <input type="radio" name={name} checked={o === value} onChange={() => onPick(o)} />
            <span>{show(o)}</span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}
