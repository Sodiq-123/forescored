import { useState, type ReactNode } from 'react'
import { copyText } from '../clipboard'

/** A link that is shown once, large enough not to miss, with the one thing to do with it. */
export function SecretLink({ link, children }: { link: string; children: ReactNode }) {
  const [done, setDone] = useState(false)
  const copy = () => copyText(link).then((ok) => {
    if (!ok) return
    setDone(true)
    setTimeout(() => setDone(false), 1500)
  })
  return (
    <div className="night admin-secret">
      <p>{children}</p>
      <code>{link}</code>
      <button className="slab-go alone" onClick={copy}>{done ? 'Copied' : 'Copy the link'}</button>
    </div>
  )
}
