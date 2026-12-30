import type { ReactNode, Ref } from 'react'
import { Link } from 'react-router-dom'
import { Brand } from '../components'
import { usePageTitle } from '../pageTitle'
import { Wall, type WallHandle } from './Wall'
import './account.css'

interface Props {
  title: string // with its full stop or question mark
  tab?: string // what the browser's tab says, when it isn't the title
  lead?: ReactNode
  statement: string
  progress?: number
  wall?: Ref<WallHandle>
  corner: ReactNode // the link at the top right
  heading?: Ref<HTMLHeadingElement>
  children: ReactNode
}

/** What signing in, joining and changing a password have in common. */
export function AccountPage({ title, tab, lead, statement, progress = 0, wall, corner, heading, children }: Props) {
  usePageTitle(`${tab ?? title.replace(/\.$/, '')} · Forescored`)
  return (
    <div className="account">
      <div className="account-wall" data-theme="dark">
        <Wall statement={statement} progress={progress} ref={wall} />
        <Brand />
      </div>
      <div className="account-side sky">
        <div className="account-corner">{corner}</div>
        <main>
          <h1 ref={heading} tabIndex={-1}>{title}</h1>
          {lead && <p className="account-lead">{lead}</p>}
          {children}
        </main>
        <footer>
          <span>Forescored shows probabilities, not promises. Nothing here is financial advice.</span>{' '}
          <Link to="/track-record">Track record</Link>
        </footer>
      </div>
    </div>
  )
}
