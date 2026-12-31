/** Who owns a coin, as shares of the whole supply that add up to all of it. */
import type { TokenReport } from '../api'
import { shortAddress } from './money'

export type Owner = 'wallet' | 'pool' | 'locked' | 'rest'
export interface Slab { id: string; owner: Owner; name: string; share: number; from: number }

type Holder = NonNullable<TokenReport['holders']>[number]
const kind = (h: Holder): Owner => (h.isPool ? 'pool' : h.locked ? 'locked' : 'wallet')
const named = (h: Holder) => h.tag || (h.isPool ? 'Trading pool' : h.locked ? 'Locked' : shortAddress(h.address))

/** Wallets first, largest first, then pools and locked coins, then everyone the list doesn't reach. */
export function supply(holders: Holder[]): Slab[] {
  const order: Owner[] = ['wallet', 'pool', 'locked']
  const list = holders.filter((h) => h.percent > 0).sort((a, b) => order.indexOf(kind(a)) - order.indexOf(kind(b)) || b.percent - a.percent)
  const known = list.reduce((t, h) => t + h.percent, 0), whole = Math.max(1, known)
  let from = 0
  const add = (id: string, owner: Owner, name: string, share: number): Slab => {
    const slab = { id, owner, name, share: share / whole, from }
    from += slab.share
    return slab
  }
  const slabs = list.map((h, i) => add(h.address + i, kind(h), named(h), h.percent))
  if (known < 0.9995) slabs.push(add('rest', 'rest', 'Everyone else', 1 - known))
  return slabs
}

/** A share as people say it: whole per cents from ten, one decimal under. */
export const share = (x: number) => (x < 0.9999 && x >= 0.995 ? 'over 99%' : `${(x * 100).toFixed(x >= 0.0995 ? 0 : 1)}%`)

/** How large a share can be written inside its slab; 0 when it doesn't fit at all. `width` is the text's width at 1px. */
export function inside(width: number, room: { across: number; down: number }, most: number, least = 14): number {
  const size = Math.min(most, (room.across - 20) / width, room.down * 0.8)
  return size >= least ? Math.floor(size) : 0
}
