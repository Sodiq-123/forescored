import { useEffect } from 'react'

const APP = 'Forescored'

/** Names the browser tab while a page is open, and puts the app's name back after. */
export function usePageTitle(title: string) {
  useEffect(() => {
    document.title = title
    return () => { document.title = APP }
  }, [title])
}
