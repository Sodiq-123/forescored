import { Fragment } from 'react'

/** An email that breaks after the @ or a dot, never in the middle of a word. */
export function Address({ email }: { email: string }) {
  return <>{email.split(/(?<=[@.])/).map((part, i) => <Fragment key={i}>{i > 0 && <wbr />}{part}</Fragment>)}</>
}
