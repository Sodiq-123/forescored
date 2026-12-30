export interface PageLink { to: string; label: string }

/** The pages in the bar. The ones that need room move into More without it. */
export const BAR: (PageLink & { needs?: 'medium' | 'wide' })[] = [
  { to: '/', label: 'Today' },
  { to: '/watchlist', label: 'Watchlist' },
  { to: '/scanner', label: 'Opportunities', needs: 'medium' },
  { to: '/research', label: 'Research', needs: 'wide' },
  { to: '/journal', label: 'Journal', needs: 'wide' },
  { to: '/journal/practice', label: 'Practice', needs: 'wide' },
  { to: '/track-record', label: 'Track record' },
]

/** The pages that are only in the menu. */
export const MENU: PageLink[] = [
  { to: '/replay', label: 'Replay' },
  { to: '/methodology', label: 'How it works' },
  { to: '/about-you', label: 'About you' },
]
export const ADMIN: PageLink = { to: '/admin', label: 'Admin' }

/** Whether a link's page is open. Practice lives under Journal but isn't it. */
export const isOpen = (to: string, path: string) =>
  to === '/' ? path === '/' : (path === to || path.startsWith(to + '/')) && !(to === '/journal' && path.startsWith('/journal/practice'))
