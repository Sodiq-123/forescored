import { textWidth } from '../stage/ink'

export const NARROW = 860 // px; below this the drawing goes under the text
const SPACING = -0.034 // em, as in public.css

/** The width of the landing page's biggest words, in em. */
export const bigWidth = (text: string, weight: 400 | 500) => textWidth(text, weight, SPACING)
