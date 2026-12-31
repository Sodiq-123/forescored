/** The setup's questions, one to a screen. */
import { DROPS, EXPERIENCE, GOALS, HORIZONS, INTERESTS, type Opt } from '../pages/profileOptions'

export type Field = 'experience' | 'goals' | 'horizon' | 'interests' | 'dropReaction'
export interface Step { key: Field; ask: string; hint?: string; opts: Opt[]; multi?: boolean; changes: string }

export const STEPS: Step[] = [
  { key: 'experience', ask: 'How much investing have you done?', opts: EXPERIENCE, changes: 'How things are explained, and how much is open on an asset’s page.' },
  { key: 'goals', ask: 'What do you want from investing?', hint: 'Pick all that apply.', opts: GOALS, multi: true, changes: 'Which tips you get on your watchlist page.' },
  { key: 'horizon', ask: 'How long do you usually hold something?', opts: HORIZONS, changes: 'Your watchlist leads with this distance ahead, and asset pages open on it.' },
  { key: 'interests', ask: 'What are you interested in?', hint: 'Pick all that apply.', opts: INTERESTS, multi: true, changes: 'Your starter watchlist, and whether meme-coin sections are shown.' },
  { key: 'dropReaction', ask: 'Something you own falls 30% in a month. What would you most likely do?', hint: 'There’s no right answer. It tells the app how you feel about falls.', opts: DROPS, changes: 'The warnings about volatile assets in your tips.' },
]
export const QUIZ_CHANGES = 'How much is explained. When it disagrees with how you rated yourself, the knowledge check wins.'
