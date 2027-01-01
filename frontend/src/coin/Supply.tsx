import { useMemo } from 'react'
import type { TokenReport } from '../api'
import { useWidth } from '../kit/big'
import { useViewport } from '../stage/hooks'
import { textWidth } from '../stage/ink'
import { inside, share, supply, type Slab } from './shares'

const TALL = 300, PHONE = 620 // px

/** The whole supply, edge to edge. Each slab is as wide as its holder's share; on a phone it stands on end. */
export function Supply({ holders, symbol }: { holders: NonNullable<TokenReport['holders']>; symbol: string }) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const { fonts, phone } = useViewport()
  const slabs = useMemo(() => supply(holders), [holders])
  const wallets = slabs.filter((s) => s.owner === 'wallet').length
  const label = `The whole supply of ${symbol}: ${slabs.map((s) => `${s.name} ${share(s.share)}`).join(', ')}.`
  return (
    <figure className="coin-supply">
      <div className={phone ? 'coin-band tall' : 'coin-band'} ref={ref} role="img" aria-label={label} style={{ height: phone ? PHONE : TALL }}>
        {fonts > 0 && width > 0 && slabs.map((s) => <Piece key={s.id} s={s} width={width} phone={phone} />)}
      </div>
      <figcaption className="wrap sm soft">
        All of {symbol}, to scale. {wallets > 0 && <>{wallets === 1 ? 'The solid slab is the largest wallet. ' : `Solid slabs are the ${wallets} largest wallets. `}</>}
        {slabs.some((s) => s.owner === 'pool' || s.owner === 'locked') && 'Striped ones are trading pools and locked coins. '}
        A large wallet can belong to the team, an exchange or one person, and one person can have several wallets.
      </figcaption>
    </figure>
  )
}

function Piece({ s, width, phone }: { s: Slab; width: number; phone: boolean }) {
  const size = s.share * (phone ? PHONE : width), text = share(s.share), em = textWidth(text, 600, -0.045)
  const number = phone ? inside(em, { across: width * 0.6, down: size }, 84, 11) : inside(em, { across: size, down: TALL }, 132)
  const nameWidth = textWidth(s.name, 500) * 14
  const named = phone ? size >= 17 : nameWidth < size - 20
  const upright = !phone && !named && size >= 20 // too thin to write across
  return (
    <div className={`coin-slab ${s.owner}`} style={{ [phone ? 'height' : 'width']: `${s.share * 100}%` }}>
      {upright ? <span className="upright">{text} {s.name}</span> : number > 0 && <b style={{ fontSize: number }}>{text}</b>}
      {named && <span>{s.name}</span>}
    </div>
  )
}
