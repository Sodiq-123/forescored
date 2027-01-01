/** Small pieces of a forecast as text. */
import { chanceShort } from './howOften'

const one = (percent: number) => Math.abs(percent).toFixed(1)

/** ▲ or ▼ that a screen reader says as a word. */
export function Arrow({ down }: { down: boolean }) {
  return <><span className={down ? 'tri down' : 'tri'} aria-hidden="true" /><span className="vh">{down ? 'down ' : 'up '}</span></>
}

/** A move in per cent. It shows no direction when it rounds to nothing. */
export function Move({ percent }: { percent: number }) {
  const text = one(percent)
  return text === '0.0' ? <>0.0%</> : <span className="move"><Arrow down={percent < 0} />{text}%</span>
}

/** A chance with what it usually is, so nobody has to know what's normal. */
export function Chance({ chance, usual }: { chance?: number; usual?: number }) {
  if (chance == null) return <>–</>
  return <>{chanceShort(chance)}{usual != null && <span className="usually"> usually {Math.round(usual * 100)}%</span>}</>
}
