import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { publicApi, PUBLIC_RECORD_CSV, type PublicForecast, type PublicTrackRecord, type Verdict } from '../api'
import { Loading } from '../components'
import { dayMonth, fullDay } from '../forecasts/days'
import { pct } from '../format'
import { DailyCount } from './DailyCount'
import { Evidence } from './Evidence'
import { n, overall, plural } from './judged'
import { calls, parseRecord, saidUp, standings } from './marked'
import { RunningShare } from './RunningShare'
import { ENOUGH, guessing, guessWord } from './summary'
import { Wall } from './Wall'
import './record.css'

/** A record with every forecast in it, or null if the full list didn't load. */
interface Loaded { rec: PublicTrackRecord; all: PublicForecast[] | null }

/** The public track record, the same signed in or out. `more` goes under it. */
export function Record({ more }: { more?: ReactNode }) {
  const [loaded, setLoaded] = useState<Loaded | null>(null)
  const [error, setError] = useState('')
  const load = useCallback(() => {
    const full = publicApi.trackRecordCsv().then(parseRecord, () => null)
    publicApi.trackRecord().then(async (rec) => setLoaded({ rec, all: await full }), (e: Error) => setError(e.message))
  }, [])
  useEffect(load, [load])
  const retry = () => {
    setError('')
    load()
  }

  if (!loaded) {
    return (
      <div className="sky record-top"><div className="wrap">
        <h1>Track record</h1>
        {error ? <p role="alert">The track record couldn’t be loaded: {error} <button className="txt" onClick={retry}>Try again</button></p> : <div role="status"><Loading label="Loading the track record…" /></div>}
      </div></div>
    )
  }
  return <><Top {...loaded} /><div className="wrap record"><DailyCount c={loaded.rec.coverage} />{loaded.rec.total + loaded.rec.current.total > 0 && <Body {...loaded} onRetry={retry} />}<NewMethod rec={loaded.rec} />{more}</div></>
}

const says: { [v in Verdict]: (who: string) => string } = {
  better: (who) => `${who} beat guessing.`,
  level: (who) => `${who} was no better than guessing.`,
  early: (who) => `It’s too early to judge ${who.replace(/^Our/, 'our')}.`,
}

function Top({ rec, all }: Loaded) {
  const { current } = rec
  // The page is about the method with results: the one in use once it has enough calls.
  const now = current.calls.n >= ENOUGH || rec.total === 0
  const stats = now ? current.calls : rec.overall
  const chosen = useMemo(() => all && calls(all).filter((f) => (now ? f.method === current.method : f.method < 2)), [all, now, current.method])
  const days = useMemo(() => standings(chosen ?? []), [chosen])

  if (stats.n === 0) {
    const waiting = rec.open + current.open
    const marked = current.total
    return (
      <div className="sky record-top"><div className="wrap record-split">
        <h1>{marked ? 'No calls marked yet.' : 'Nothing marked yet.'}</h1>
        <p>
          {marked ? `We’ve marked ${plural(marked, 'forecast')}, but none of them said up or down. ` : ''}
          {waiting > 0 && `${plural(waiting, 'forecast is', 'forecasts are')} waiting for ${waiting === 1 ? 'its' : 'their'} day to come. `}
          We mark each one right or wrong when its day comes, and it stays here either way.
        </p>
      </div></div>
    )
  }

  const right = Math.round(stats.hitRate * stats.n)
  const assets = chosen && new Set(chosen.map((f) => f.symbol)).size
  const judged = rec.methods.find((m) => (now ? m.inUse : m.method === 1))
  const found = overall(judged?.horizons.map((h) => h.chances) ?? [])
  const guess = guessing(stats)
  return (
    <div className="sky record-top">
      <div className="wrap">
        <div className="record-split">
          <h1>{says[found](now ? 'Our method' : 'Our first method')}</h1>
          <p>
            We’ve marked {n(stats.n)} of its {now ? 'calls' : 'forecasts'}{assets ? `, on ${plural(assets, 'asset')}` : ''}{rec.since && !now ? `, since ${dayMonth(rec.since)}` : ''}. It leaned the right way {plural(right, 'time')} and the wrong way {plural(stats.n - right, 'time')}. That’s {pct(stats.hitRate)} right. A coin toss gets 50%
            {stats.hitRate > 0.5 && guess > 0.5 + 0.005 ? `, and always saying “${guessWord(stats)}” would have got ${pct(guess)}` : ''}. {!now && newMethod(rec)}
          </p>
        </div>
        {/* "Guessing" on the chart is a coin toss. When guessing the usual way did better, only claim the coin toss. */}
        {days.length > 2 && <RunningShare days={days} text={stats.hitRate <= 0.5 || found === 'better' ? 'Beats guessing.' : 'Beats a coin toss.'} />}
      </div>
    </div>
  )
}

const newMethod = ({ current }: PublicTrackRecord) =>
  !current.since ? 'A new method takes over with the next forecasts.' : `A new method started on ${dayMonth(current.since)} and has ${current.total ? `${plural(current.total, 'result')} so far` : 'no results yet'}.`

function Body({ rec, all, onRetry }: Loaded & { onRetry: () => void }) {
  const words = useMemo(() => calls(all ?? rec.recent ?? []), [all, rec])
  const { overall: o } = rec
  const first = (all ?? []).filter((f) => f.method < 2)
  const ups = first.filter(saidUp).length
  const assets = new Set((all ?? []).map((f) => f.symbol)).size
  const missing = rec.assets - assets
  return (
    <>
      {!all && !words.length && <p>The list of forecasts didn’t load. <button className="txt" onClick={onRetry}>Try again</button></p>}
      {words.length > 0 && (
        <section aria-labelledby="every-one">
          <div className="record-split">
            <h2 id="every-one">{all ? 'Every one of them.' : 'The latest ones.'}</h2>
            <p>{all ? 'Each word is a forecast, in the order we marked them. The wrong ones are crossed out, and they stay.' : <>The full list didn’t load, so these are only the latest. <button className="txt" onClick={onRetry}>Try again</button></>}</p>
          </div>
          <Wall calls={words} />
          <p className="soft sm record-note">{rec.counted} {rec.lastScored && `Marked up to ${fullDay(rec.lastScored)}. `}<a href={PUBLIC_RECORD_CSV} download>Download all of them (CSV)</a></p>
        </section>
      )}
      <Evidence methods={rec.methods} />
      <section className="record-split" aria-labelledby="in-the-count">
        <h2 id="in-the-count">What’s in the count.</h2>
        <div>
          {first.length > 0 && <p>The first method leaned up on {n(ups)} of its {n(first.length)}{o.baseRate < 0.45 ? ', and prices mostly fell' : o.baseRate > 0.55 ? ', and prices mostly rose' : ''}.{rec.noEdge > rec.total / 2 && ' Most of its forecasts were labelled “no proven edge” when they were made.'}</p>}
          <p>{all && `Our list has ${n(rec.assets)} assets${missing > 0 ? `, and ${n(missing)} of them ${missing === 1 ? 'has' : 'have'} no results yet` : ''}. `}Nothing leaves the list because of how it did.</p>
          <p className="soft sm">The CSV has what you need to work all this out again: the chance we gave, each asset’s usual rate at the time, the range, and what the price did.</p>
        </div>
      </section>
    </>
  )
}

function NewMethod({ rec: { current } }: { rec: PublicTrackRecord }) {
  return (
    <section className="record-split" aria-labelledby="current-title">
      <h2 id="current-title">{!current.since ? 'A new method starts with the next forecasts.' : `A new method started on ${dayMonth(current.since)}.${current.total ? '' : ' It has no results yet.'}`}</h2>
      <div>
        <p>It claims less about which way. It says up or down only when a model passes a test that allows for every asset we try. So far none has, so it makes no call. It leaves the news out.</p>
        <p>What it does say is how far: a price range that held in testing, and a warning when a big move is likelier than usual. On the chart that’s “not this calm”.{current.total ? '' : ' When the first forecasts come due, we’ll mark them here.'}</p>
      </div>
    </section>
  )
}
