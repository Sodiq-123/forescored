import type { RefObject } from 'react'
import { Link } from 'react-router-dom'
import type { ProfileView, QuizQuestion } from '../api'

/** What was answered, what it changes, and the knowledge check explained. */
export function Results({ view, questions, answers, heading }: { view: ProfileView; questions: QuizQuestion[]; answers: Record<string, number>; heading: RefObject<HTMLHeadingElement | null> }) {
  const quiz = view.profile.quiz, correct = view.correct
  return (
    <div className="welcome2-results">
      <div className="sky">
        <div className="wrap opening">
          <h1 ref={heading} tabIndex={-1}>You’re set up.</h1>
          {view.starter && view.starter.length > 0 && <p className="lead">Your watchlist starts with <b>{view.starter.join(', ')}</b>, based on your interests. Add or remove anything.</p>}
          <div className="welcome2-go">
            <Link className="slab-go alone" to="/">See my day</Link>
            <Link to="/about-you">Review on About you</Link>
          </div>
        </div>
      </div>
      <section className="wrap welcome2-section">
        <h2 className="section-title">What your answers change</h2>
        <dl className="welcome2-effects">
          {view.effects.map((e) => <div key={e.field}><dt>{e.field}</dt><dd className={/^Not /.test(e.answer) ? 'answer soft' : 'answer'}>{e.answer}</dd><dd className="soft">{e.effect}</dd></div>)}
        </dl>
      </section>
      {quiz && correct && (
        <section className="wrap welcome2-section">
          <h2 className="welcome2-score">{quiz.score} of {quiz.total}</h2>
          <p className="soft">on the knowledge check. The explanations are worth a read even for the ones you got right.</p>
          <ol className="welcome2-quiz">
            {questions.map((q) => (
              <li key={q.id}>
                <h3>{q.text}</h3>
                <div>
                  <ul className="plain-list">
                    {q.options.map((o, j) => <li key={j} className={j === correct[q.id] ? 'right' : undefined}>{o}{(j === correct[q.id] || j === answers[q.id]) && <span className="sm"> {j !== correct[q.id] ? 'Your answer' : j === answers[q.id] ? 'Right, and yours' : 'Right answer'}</span>}</li>)}
                  </ul>
                  <p>{q.explain}</p>
                </div>
              </li>
            ))}
          </ol>
        </section>
      )}
    </div>
  )
}
