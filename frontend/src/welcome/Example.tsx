import { names } from '../forecasts/headline'
import { Drawing } from './Drawing'
import { exampleOf, horizonOf, levelOf, sentence, starters, title, type Answers } from './wording'

/** A made-up forecast that is rewritten as the questions are answered. */
export function Example({ answers, changes }: { answers: Answers; changes?: string }) {
  const h = horizonOf(answers.horizon), subject = exampleOf(answers.interests, h), list = starters(answers.interests)
  const meme = answers.interests.includes('meme')
  return (
    <aside className="night welcome2-example" aria-label="Example forecast">
      <p className="welcome2-tag">Example. Made-up asset, made-up prices.</p>
      {subject ? (
        <>
          <h2>{title(subject, h)}</h2>
          <Drawing subject={subject} h={h} />
          <p className="welcome2-says">{sentence(subject.outlooks[h] ?? { bigger: false }, h, levelOf(answers.experience))}</p>
        </>
      ) : (
        <>
          <h2>A meme coin</h2>
          <p className="welcome2-says big">Coins like these get a safety check, not a forecast.</p>
          <p className="welcome2-says">Is it a copycat? Do a few wallets hold most of it? Is there enough traded to sell it again?</p>
        </>
      )}
      <dl>
        {answers.interests.length > 0 && <div><dt>An empty watchlist would start with</dt><dd>{list.length ? names(list, 9) : 'nothing yet: you add the coins'}{meme && list.length > 0 && '. Meme-coin sections are shown too'}.</dd></div>}
        {changes && <div><dt>What this answer changes</dt><dd>{changes}</dd></div>}
      </dl>
    </aside>
  )
}
