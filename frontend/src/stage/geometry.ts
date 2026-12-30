/** Plain geometry in pixels. y grows downwards, as on the screen. */
export type Point = [x: number, y: number]
export interface Box { left: number; top: number; right: number; bottom: number }

/** Distance from the straight line a–b to a box: 0 when they meet. */
export function distance(a: Point, b: Point, box: Box): number {
  if (crosses(a, b, box)) return 0
  const [ax, ay] = a
  const dx = b[0] - ax, dy = b[1] - ay
  const length2 = dx * dx + dy * dy || 1
  // They don't meet, so the nearest pair includes an end of the line or a corner of the box.
  const endToBox = ([x, y]: Point) => Math.hypot(Math.max(box.left - x, 0, x - box.right), Math.max(box.top - y, 0, y - box.bottom))
  const cornerToLine = (x: number, y: number) => {
    const t = clamp(((x - ax) * dx + (y - ay) * dy) / length2, 0, 1)
    return Math.hypot(ax + dx * t - x, ay + dy * t - y)
  }
  return Math.min(
    endToBox(a), endToBox(b),
    cornerToLine(box.left, box.top), cornerToLine(box.right, box.top),
    cornerToLine(box.left, box.bottom), cornerToLine(box.right, box.bottom),
  )
}

/** Whether a–b passes through the box (Liang–Barsky clipping). */
function crosses(a: Point, b: Point, box: Box): boolean {
  const dx = b[0] - a[0], dy = b[1] - a[1]
  let enter = 0, leave = 1
  const sides: Point[] = [[-dx, a[0] - box.left], [dx, box.right - a[0]], [-dy, a[1] - box.top], [dy, box.bottom - a[1]]]
  for (const [speed, room] of sides) {
    if (speed === 0) {
      if (room < 0) return false
      continue
    }
    const t = room / speed
    if (speed < 0) enter = Math.max(enter, t)
    else leave = Math.min(leave, t)
    if (enter > leave) return false
  }
  return true
}

/** Whether a line drawn this thick puts any paint on the box. */
export function touches(line: Point[], stroke: number, box: Box): boolean {
  for (let i = 1; i < line.length; i++) {
    const a = line[i - 1], b = line[i]
    if (Math.max(a[0], b[0]) < box.left - stroke || Math.min(a[0], b[0]) > box.right + stroke) continue
    if (distance(a, b, box) <= stroke / 2) return true
  }
  return false
}

export const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v))
export const overlaps = (a: Box, b: Box) => a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top
/** An SVG path through the points. */
export const svgPath = (line: Point[]) => (line.length ? 'M' + line.map((p) => `${p[0].toFixed(1)} ${p[1].toFixed(1)}`).join('L') : '')
