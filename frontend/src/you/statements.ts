/** What the person told the app, as sentences about them. */
import type { ProfileInput, ProfileView } from '../api'
import { names } from '../forecasts/headline'
import { DROPS, EXPERIENCE, GOALS, HORIZONS, INTERESTS, type Opt } from '../pages/profileOptions'

export type Key = 'experience' | 'goals' | 'horizon' | 'interests' | 'dropReaction' | 'wording' | 'detail'
export interface Question { ask: string; opts: Opt[]; multi?: boolean }

const DECIDE: Opt = { v: '', label: 'Decide from my answers' }
export const QUESTIONS: Record<Key, Question> = {
  experience: { ask: 'How much investing have you done?', opts: EXPERIENCE },
  goals: { ask: 'What do you want from investing? Pick all that apply.', opts: GOALS, multi: true },
  horizon: { ask: 'How long do you usually hold something?', opts: HORIZONS },
  interests: { ask: 'What are you interested in? Pick all that apply.', opts: INTERESTS, multi: true },
  dropReaction: { ask: 'Something you own falls 30% in a month. What would you most likely do?', opts: DROPS },
  wording: {
    ask: 'How should things be explained?',
    opts: [DECIDE, { v: 'beginner', label: 'Plain words', sub: 'No jargon.' }, { v: 'intermediate', label: 'Some terms', sub: 'The precise wording on Today.' }, { v: 'advanced', label: 'With the numbers', sub: 'Also the test statistics behind each forecast.' }],
  },
  detail: {
    ask: 'How much should be shown?',
    opts: [DECIDE, { v: 'simple', label: 'Simple', sub: 'Forecast, chart and summary first; technical panels folded away.' }, { v: 'full', label: 'Full detail', sub: 'Every panel open.' }],
  },
}

/** The API's name for each answer, and ours. The knowledge check has no key: it's taken again, not edited. */
export const FIELDS: Record<string, Key | 'quiz'> = {
  Experience: 'experience', 'Knowledge check': 'quiz', 'How it’s explained': 'wording', 'How much is shown': 'detail',
  Goals: 'goals', 'Time horizon': 'horizon', Interests: 'interests', 'After a 30% fall you would…': 'dropReaction',
}

const SAID: Record<string, string> = {
  new: 'You’re new to investing', some: 'You have some experience', experienced: 'You’re an experienced investor',
  '1d': 'You hold for days', '1w': 'You hold for weeks', '1m': 'You hold for months', '1y': 'You hold for a year or more',
  grow: 'grow your savings over years', income: 'have a regular income', trade: 'trade short term', learn: 'learn how markets work', protect: 'protect your money from inflation or a weak currency',
  stocks: 'individual stocks', funds: 'funds', crypto: 'major crypto', meme: 'meme coins',
  sell_all: 'sell everything', sell_some: 'sell some', hold: 'hold and wait', buy_more: 'buy more',
  beginner: 'You get plain words', intermediate: 'You get some of the terms', advanced: 'You get the numbers too',
  simple: 'You see the simple view', full: 'You see full detail',
}
const all = (list: string[] | null) => names((list ?? []).map((v) => SAID[v] ?? v), 9)

export function statement(key: Key | 'quiz', { profile: p, settings: s }: Pick<ProfileView, 'profile' | 'settings'>): string {
  switch (key) {
    case 'experience': return `${SAID[p.experience] ?? 'You haven’t said how much you’ve invested'}.`
    case 'quiz': return p.quiz ? `You got ${p.quiz.score} of ${p.quiz.total} on the knowledge check.` : 'You haven’t taken the knowledge check.'
    case 'wording': return `${SAID[s.level]}.`
    case 'detail': return `${SAID[s.detail]}.`
    case 'goals': return p.goals?.length ? `You want to ${all(p.goals)}.` : 'You haven’t said what you want from investing.'
    case 'horizon': return `${SAID[p.horizon] ?? 'You haven’t said how long you hold things'}.`
    case 'interests': return p.interests?.length ? `You follow ${all(p.interests)}.` : 'You haven’t said what interests you.'
    case 'dropReaction': return p.dropReaction ? `After a 30% fall, you’d ${SAID[p.dropReaction]}.` : 'You haven’t said what you’d do after a 30% fall.'
  }
}

/** The two facts that say most, for the top of the page. */
export function opening(view: Pick<ProfileView, 'profile' | 'settings'>): string[] {
  const { experience, horizon, goals, interests } = view.profile
  const said = [experience && 'experience', horizon && 'horizon', interests?.length && 'interests', goals?.length && 'goals'].filter(Boolean) as Key[]
  return said.length ? said.slice(0, 2).map((k) => statement(k, view)) : ['You haven’t told us anything yet.']
}

/** Whether the app decided this itself: "chosen from your answers", "your choice". */
export const decidedBy = (answer: string) => /\(([^)]*(?:answers|choice|answer))\)$/.exec(answer)?.[1]

export const inputFrom = (p: ProfileView['profile']): ProfileInput => ({
  experience: p.experience, goals: p.goals ?? [], horizon: p.horizon, interests: p.interests ?? [], dropReaction: p.dropReaction,
  detail: p.detail, wording: p.wording ?? '', status: p.status || 'done',
})
