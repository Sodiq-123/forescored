/**
 * The price line, the words it can cross out, and the dot that moves it.
 *
 * This draws on the page directly instead of through React: it redraws on
 * every pointer move, and it has to read back where the letters landed before
 * it can say what is crossed out. The rule it keeps is in scale.ts.
 */
import { clamp, distance, svgPath, touches, type Box, type Point } from './geometry'
import { painted, trialPath, type PathShape } from './path'
import { above, below, breaks, reachOf, type Claim, type Scale } from './scale'
import { placeWords, type PlacedWords } from './words'

/** A price being tried: how far across the line has got, and the value it's at. */
export interface Trial { x: number; value: number }

export interface StageState {
  trial: Trial | null
  crossed: string[] // ids of the claims the line touches
  waiting: boolean // a claim is wrong at this value, but the line hasn't reached it yet
  at: Point // the end of the line
  line: Point[]
  words: Box[] // round each claim
}

export interface StageLayout extends PathShape {
  xEnd: number
  scale: Scale
  claims: Claim[]
  history: Point[] // [x in px, value], oldest first
  mode: 'drag' | 'hover' | 'still' // still: nothing to try
  dot?: boolean // a still stage may show where the price is now
  snap?: (value: number) => number // to a price that can be quoted
  keyStep?: number
  rest?: Trial // where Escape puts it; today's price if not given
  label?: string // what the dot is called by a screen reader
  describe?: (s: StageState) => string
  onChange?: (s: StageState) => void
}

interface Word extends PlacedWords { claim: Claim; el: HTMLElement }

const HANDLE = 24 // half the dot's touch target, px
const still = () => matchMedia('(prefers-reduced-motion: reduce)').matches
const div = (className: string, html = '') => Object.assign(document.createElement('div'), { className, innerHTML: html })

export class Stage {
  words: Word[] = []
  state!: StageState
  private readonly path: SVGPathElement
  private readonly dot?: HTMLDivElement
  private readonly handle?: HTMLDivElement
  private trial: Trial | null = null
  private min = 0
  private max = 0
  private frame = 0
  private readonly off = new AbortController() // removes every listener at once
  private readonly el: HTMLElement
  layout: StageLayout

  constructor(el: HTMLElement, layout: StageLayout) {
    this.el = el
    this.layout = layout
    el.classList.add('stage')
    el.replaceChildren()
    el.insertAdjacentHTML('beforeend', '<svg aria-hidden="true"><path /></svg>')
    this.path = el.querySelector('path')!
    if (layout.mode === 'still') {
      if (layout.dot) el.append((this.dot = div('stage-dot deco', '<i></i>')))
    } else {
      this.handle = div('stage-dot', '<i></i>')
      this.handle.tabIndex = 0
      this.handle.setAttribute('role', 'slider')
      this.handle.setAttribute('aria-orientation', 'vertical')
      el.append(this.handle)
      this.listen(this.handle)
    }
    this.update(layout)
  }

  destroy() {
    cancelAnimationFrame(this.frame)
    this.off.abort()
    this.el.replaceChildren()
  }

  /** Lays everything out again, keeping the price being tried. */
  update(layout: StageLayout) {
    this.layout = layout
    const { claims, scale, y0 } = layout
    this.path.style.strokeWidth = String(layout.stroke)
    this.words.forEach((w) => w.el.remove())
    this.words = claims.map((claim) => {
      const el = document.createElement('span')
      el.className = claim.weight === 500 ? 'stage-words tested' : 'stage-words'
      el.textContent = claim.text
      if (claim.note) el.append(Object.assign(document.createElement('em'), { textContent: claim.note }))
      el.style.cssText = `font-size:${claim.size.toFixed(2)}px;left:${claim.x ?? layout.xWords}px`
      this.el.insertBefore(el, this.handle ?? null)
      const edge = scale.edge(claim)
      const baseline = claim.side === 'calm' ? y0 + (above(claim) - below(claim)) / 2 : claim.side === 'high' ? y0 - edge - below(claim) : y0 + edge + above(claim)
      return { claim, el, ...placeWords(this.el, el, claim, baseline) }
    })

    const { min, max } = reachOf(claims, scale)
    this.min = min
    this.max = max
    if (this.handle) {
      this.handle.setAttribute('aria-label', layout.label ?? 'Try a price')
      this.handle.setAttribute('aria-valuemin', this.min.toFixed(1))
      this.handle.setAttribute('aria-valuemax', this.max.toFixed(1))
    }
    if (this.trial) this.trial = { ...this.trial, value: this.limit(this.trial.value) }
    this.draw()
  }

  /** Tries a price; null goes back to today's. */
  try(trial: Trial | null) {
    this.trial = trial
    this.draw()
  }

  /** Tries a value with the line drawn all the way across. */
  show(value: number) {
    this.try({ x: this.layout.xEnd, value: this.limit(value) })
  }

  reset() {
    cancelAnimationFrame(this.frame)
    const { rest } = this.layout
    this.try(rest ? { ...rest } : null)
  }

  focus() {
    this.handle?.focus({ preventScroll: true })
  }

  /** Draws the line on from where it has got to the far edge. */
  finish(ms = 180) {
    const from = this.trial
    if (!from) return cancelAnimationFrame(this.frame)
    this.animate(ms, (k) => ({ ...from, x: from.x + (this.layout.xEnd - from.x) * (1 - (1 - k) ** 3) }))
  }

  /** Draws the line from today's price all the way across to `value`. */
  cross(value: number, ms: number) {
    this.animate(ms, (k) => {
      const { x0, xEnd } = this.layout
      return { x: x0 + 1 + (xEnd - x0 - 1) * (k < 0.5 ? 2 * k * k : 1 - (2 - 2 * k) ** 2 / 2), value }
    })
  }

  /** Runs `at` from 0 to 1; anything the person does stops it. */
  private animate(ms: number, at: (k: number) => Trial) {
    cancelAnimationFrame(this.frame)
    if (still()) return this.try(at(1))
    const start = performance.now()
    const tick = (now: number) => {
      const k = clamp((now - start) / ms, 0, 1)
      this.try(at(k))
      if (k < 1) this.frame = requestAnimationFrame(tick)
    }
    this.frame = requestAnimationFrame(tick)
  }

  private limit(value: number) {
    return clamp((this.layout.snap ?? ((v: number) => Math.round(v * 100) / 100))(value), this.min, this.max)
  }

  private draw() {
    const { layout, trial, words } = this
    const y = (value: number) => layout.y0 - layout.scale.px(value)
    const end: Point = trial ? [trial.x, y(trial.value)] : [layout.x0, layout.y0]
    const line = painted([
      ...layout.history.map(([x, value]): Point => [x, y(value)]),
      [layout.x0, layout.y0],
      ...(trial ? trialPath(layout, end, trial.value, words) : []),
    ])
    this.path.setAttribute('d', svgPath(line))

    // A claim that is wrong at this value is crossed out once the line reaches its letters.
    const wrong = trial ? words.filter((w) => breaks(w.claim, trial.value)) : []
    const crossed = wrong.filter((w) => w.letters.some((l) => touches(line, layout.stroke, l)))
    words.forEach((w) => w.el.classList.toggle('crossed', crossed.includes(w)))
    this.state = { trial, line, at: end, words: words.map((w) => w.box), crossed: crossed.map((w) => w.claim.id), waiting: crossed.length < wrong.length }

    const move = `translate(${end[0]}px,${end[1]}px)`
    if (this.dot) this.dot.style.transform = move
    if (this.handle) {
      this.handle.style.transform = move
      this.handle.setAttribute('aria-valuenow', (trial?.value ?? 0).toFixed(1))
      if (layout.describe) this.handle.setAttribute('aria-valuetext', layout.describe(this.state))
    }
    layout.onChange?.(this.state)
  }

  private pointAt(clientX: number, clientY: number): Trial {
    const { layout } = this
    const box = this.el.getBoundingClientRect()
    return { x: clamp(clientX - box.left, layout.x0 + 1, layout.xEnd), value: this.limit(layout.scale.value(layout.y0 - (clientY - box.top))) }
  }

  private listen(handle: HTMLElement) {
    const { el } = this
    const { signal } = this.off
    let dragging = false
    let grab: Point = [0, 0] // where on the dot it was picked up
    const past = (e: MouseEvent, slack = 0) => e.clientX - el.getBoundingClientRect().left > this.layout.x0 - slack

    const start = (e: PointerEvent, byDot: boolean) => {
      if (e.button) return
      cancelAnimationFrame(this.frame)
      dragging = true
      el.classList.add('dragging')
      const dot = handle.getBoundingClientRect()
      grab = byDot ? [dot.left + HANDLE - e.clientX, dot.top + HANDLE - e.clientY] : [0, 0]
      ;(byDot ? handle : el).setPointerCapture(e.pointerId)
      if (!byDot) this.try(this.pointAt(e.clientX, e.clientY))
      if (e.pointerType === 'mouse') {
        e.preventDefault()
        this.focus()
      }
    }
    const stop = () => {
      if (!dragging) return
      dragging = false
      el.classList.remove('dragging')
      if (!this.trial) return
      if (this.trial.x < this.layout.x0 + 16) this.try(null) // put back where it was
      else this.finish()
    }

    handle.addEventListener('pointerdown', (e) => { e.stopPropagation(); start(e, true) }, { signal })
    el.addEventListener('pointerdown', (e) => { if (e.pointerType === 'mouse' && past(e, 8)) start(e, false) }, { signal })
    // On a touch screen a drag scrolls the page, so away from the dot a tap picks the price.
    el.addEventListener('click', (e) => {
      if ((e as PointerEvent).pointerType === 'mouse' || handle.contains(e.target as Node) || !past(e)) return
      this.try({ x: this.layout.x0 + 1, value: this.pointAt(e.clientX, e.clientY).value })
      this.finish(220)
    }, { signal })
    el.addEventListener('pointermove', (e) => {
      if (dragging) this.try(this.pointAt(e.clientX + grab[0], e.clientY + grab[1]))
      else if (this.layout.mode === 'hover' && e.pointerType === 'mouse') this.try(past(e) ? { x: this.layout.xEnd, value: this.pointAt(e.clientX, e.clientY).value } : null)
    }, { signal })
    el.addEventListener('pointerup', stop, { signal })
    el.addEventListener('pointercancel', stop, { signal })

    if (this.layout.mode === 'hover') {
      el.addEventListener('pointerleave', (e) => { if (!dragging && e.pointerType === 'mouse') this.try(null) }, { signal })
      handle.addEventListener('blur', () => this.try(null), { signal })
      document.addEventListener('pointerdown', (e) => { if (e.pointerType !== 'mouse' && this.trial && !el.contains(e.target as Node)) this.try(null) }, { signal })
    }
    handle.addEventListener('keydown', (e) => this.key(e), { signal })
  }

  private key(e: KeyboardEvent) {
    const step = (this.layout.keyStep ?? 0.5) * (e.shiftKey ? 4 : 1)
    const now = this.trial?.value ?? 0
    const to: Record<string, number> = { ArrowUp: now + step, ArrowRight: now + step, ArrowDown: now - step, ArrowLeft: now - step, Home: this.min, End: this.max }
    if (e.key === 'Escape') {
      e.preventDefault()
      this.reset()
    } else if (e.key in to) {
      e.preventDefault()
      cancelAnimationFrame(this.frame)
      const value = to[e.key]
      this.show(Math.abs(value) < step / 4 ? 0 : value)
    }
  }
}

/** A place for a label near a point, clear of the words and the line; null if there is none. */
export function labelSpot(label: { width: number; height: number }, near: Point, field: { width: number; height: number; gap: number }, words: Box[], line: Point[]): Point | null {
  const { width: w, height: h } = label
  const { gap } = field
  const [x, y] = near
  const middle = clamp(x - w / 2, 0, field.width - w)
  const before = Math.max(0, x - w - gap)
  const spots: Point[] = [
    [middle, y - gap - h], [middle, y + gap], [Math.min(field.width - w, x + gap + 4), y - h / 2],
    [middle, y - gap - h - 28], [middle, y + gap + 28], [before, y - gap - h], [before, y + gap],
  ]
  const free = ([left, top]: Point) => {
    const box = { left, top, right: left + w, bottom: top + h }
    if (top < -6 || box.bottom > field.height + 6) return false
    if (x > left - gap + 4 && x < box.right + gap - 4 && y > top - gap + 4 && y < box.bottom + gap - 4) return false
    if (words.some((r) => left < r.right + 6 && box.right > r.left - 6 && top < r.bottom && box.bottom > r.top)) return false
    return line.every((p, i) => !i || distance(line[i - 1], p, box) > 3)
  }
  return spots.find(free) ?? null
}
