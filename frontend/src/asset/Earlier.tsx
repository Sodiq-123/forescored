import { useEffect, useState } from 'react'
import { api, publicApi, type PublicForecast } from '../api'
import { shortDay } from '../forecasts/days'
import { Move } from '../forecasts/Figures'
import { calls, leaned, parseRecord, saidUp } from '../record/marked'
import { unitName, type HorizonKey } from '../stage/forecast'

const FIRST = 16, FEW_MORE = 8 // not worth a button

/** The marked forecasts for one asset: the public record if it's on that list, otherwise the latest ones we have. */
async function marked(symbol: string): Promise<PublicForecast[]> {
  const all = parseRecord(await publicApi.trackRecordCsv()).filter((f) => f.symbol === symbol)
  if (all.length) return all
  const { recent } = await api.trackRecord()
  return (recent ?? []).filter((p) => p.symbol === symbol && p.realizedReturn !== undefined).map((p) => {
    const r = p.realizedReturn!, up = saidUp(p)
    return {
      ...p, madeOn: p.createdAt.slice(0, 10), scoredOn: (p.exitDate ?? p.targetDate).slice(0, 10), return: r, called: /BUY|SELL/.test(p.signal),
      right: p.signal.includes('SELL') ? r <= 0 : up === r > 0, // as the server marks them
    }
  })
}

/** What we said about this asset before, the wrong ones crossed out. */
export function Earlier({ symbol, horizon }: { symbol: string; horizon: HorizonKey }) {
  const [all, setAll] = useState<PublicForecast[] | null>(null)
  const [more, setMore] = useState(false)
  useEffect(() => {
    let current = true
    marked(symbol).then((list) => { if (current) setAll(calls(list).reverse()) }, () => {}) // without the record the page just ends sooner
    return () => { current = false }
  }, [symbol])
  if (!all) return null

  const list = all.filter((f) => f.horizon === horizon), unit = unitName(horizon)
  const folds = list.length > FIRST + FEW_MORE
  const right = list.filter((f) => f.right).length
  return (
    <div className="sky earlier">
      <section className="wrap" aria-labelledby="earlier-title">
        {list.length ? (
          <>
            <h2 id="earlier-title">{list.length === 1 ? `One earlier forecast a ${unit} ahead. It was ${right ? 'right' : 'wrong'}.` : `${list.length} earlier forecasts a ${unit} ahead. ${right || 'None'} ${right > 1 ? 'were' : 'was'} right.`}</h2>
            <p>{list.every((f) => f.method < 2) ? 'Our first method always leaned up or down, even by a hair. ' : ''}A coin toss would get about half.</p>
            <ul className={list.some((f) => !saidUp(f)) ? 'plain-list earlier-list wide' : 'plain-list earlier-list'}>
              {(more || !folds ? list : list.slice(0, FIRST)).map((f, i) => {
                const said = `${saidUp(f) ? 'Up' : 'Down'} ${leaned(f)}`
                return (
                  <li key={i}>
                    <b>{f.right ? said : <><s>{said}</s><span className="vh"> wrong</span></>}</b>
                    <span className="soft"><span>{shortDay(f.scoredOn)}</span> <Move percent={100 * f.return} /></span>
                  </li>
                )
              })}
            </ul>
            {folds && <p><button className="txt" onClick={() => setMore(!more)}>{more ? 'Show fewer' : `Show all ${list.length}`}</button></p>}
          </>
        ) : (
          <>
            <h2 id="earlier-title">{horizon === '1y' ? 'No year has gone by yet.' : `Nothing marked a ${unit} ahead yet.`}</h2>
            <p>{horizon === '1y' ? 'We’ll mark a year-ahead forecast when its year is up, and leave it here either way.' : 'When we say up or down, we mark it when its day comes, and leave it here either way.'}</p>
          </>
        )}
      </section>
    </div>
  )
}
