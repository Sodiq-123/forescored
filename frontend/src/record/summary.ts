import type { TrackStats } from '../api'

export const ENOUGH = 30 // fewer scored forecasts than this tells you little

/** How often the better of "always up" and "always down" was right. */
export const guessing = (s: TrackStats) => Math.max(s.baseRate, 1 - s.baseRate)
export const guessWord = (s: TrackStats) => (s.baseRate >= 0.5 ? 'up' : 'down')
