import { ink, type Weight } from './ink'
import type { Box } from './geometry'

export interface PlacedWords {
  letters: Box[] // each letter's ink
  box: Box // round all of them
  baseline: number
}

/**
 * Moves an absolutely placed line of text so its baseline is exactly at
 * `baseline`, and says where every letter's ink ended up. Positions are read
 * back from the browser, so kerning and letter spacing are already in them.
 */
export function placeWords(field: HTMLElement, el: HTMLElement, words: { text: string; weight: Weight; size: number }, baseline: number): PlacedWords {
  const text = el.firstChild as Text
  // An empty inline box sits on the baseline, wherever the font puts it.
  const probe = document.createElement('i')
  probe.style.cssText = 'display:inline-block;width:0;height:0'
  el.append(probe)
  const offset = probe.getBoundingClientRect().bottom - el.getBoundingClientRect().top
  probe.remove()
  baseline = Math.round(baseline)
  el.style.top = `${baseline - offset}px`

  const origin = field.getBoundingClientRect().left
  const { glyphs } = ink(words.text, words.weight)
  const range = document.createRange()
  const letters: Box[] = []
  ;[...words.text].forEach((char, i) => {
    if (!char.trim()) return
    range.setStart(text, i)
    range.setEnd(text, i + 1)
    const x = range.getBoundingClientRect().left - origin
    const g = glyphs[i]
    letters.push({ left: x + g.left * words.size, right: x + g.right * words.size, top: baseline - g.above * words.size, bottom: baseline + g.below * words.size })
  })
  return { letters, box: around(letters, el.getBoundingClientRect().right - origin), baseline }
}

function around(boxes: Box[], right: number): Box {
  return {
    left: Math.min(...boxes.map((b) => b.left)),
    top: Math.min(...boxes.map((b) => b.top)),
    right: Math.max(right, ...boxes.map((b) => b.right)),
    bottom: Math.max(...boxes.map((b) => b.bottom)),
  }
}
