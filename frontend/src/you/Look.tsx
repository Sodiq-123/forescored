import type { ThemeChoice } from '../api'
import { examples } from '../forecasts/examples'
import { useTheme } from '../useTheme'
import { Drawing } from '../welcome/Drawing'

const LOOKS: { v: ThemeChoice; label: string; sub: string; themes: ('light' | 'dark')[] }[] = [
  { v: 'light', label: 'Light', sub: 'Always', themes: ['light'] },
  { v: 'dark', label: 'Dark', sub: 'Always', themes: ['dark'] },
  { v: 'auto', label: 'Auto', sub: 'Follows your device', themes: ['light', 'dark'] },
]

/** The same example in each look. Picking one changes the page at once, and every device. */
export function Look() {
  const { theme, choose, err } = useTheme()
  return (
    <>
      <fieldset className="you-looks">
        <legend className="vh">Light or dark</legend>
        {LOOKS.map((l) => (
          <label key={l.v}>
            <input type="radio" name="look" checked={theme === l.v} onChange={() => choose(l.v)} />
            <span className="you-sample" aria-hidden="true">
              {l.themes.map((t) => <span key={t} data-theme={t}><span className="sky"><Drawing subject={examples[1]} h="1m" tall={230} /></span></span>)}
            </span>
            <span className="you-look"><b>{l.label}</b> <span>{theme === l.v ? 'Yours now' : l.sub}</span></span>
          </label>
        ))}
      </fieldset>
      {err && <p role="alert"><b>That didn’t save.</b> {err}</p>}
    </>
  )
}
