import { useLayoutEffect, useRef } from 'react'
import { Stage, type StageLayout } from './Stage'

/**
 * Draws a stage in the element the returned ref is put on, again whenever
 * `build` changes: wrap it in useCallback. It returns null while there is
 * nothing to draw. A price being tried is kept if `keep` is set.
 */
export function useStage(build: (el: HTMLElement) => StageLayout | null, keep = false) {
  const el = useRef<HTMLDivElement>(null)
  const stage = useRef<Stage | null>(null)
  useLayoutEffect(() => {
    const layout = el.current && build(el.current)
    if (!layout) {
      stage.current?.destroy()
      stage.current = null
    } else if (stage.current && keep && (stage.current.layout.mode === 'still') === (layout.mode === 'still')) {
      stage.current.update(layout)
    } else {
      stage.current?.destroy()
      stage.current = new Stage(el.current!, layout)
    }
  }, [build, keep])
  useLayoutEffect(() => () => {
    stage.current?.destroy()
    stage.current = null
  }, [])
  return { el, stage }
}
