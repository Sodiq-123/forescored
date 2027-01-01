import { useEffect, useMemo, useRef, useState } from 'react'
import { useLocation, useSearchParams } from 'react-router-dom'
import { api, ApiError, type RankModel, type ScanResult, type StrategyResults } from '../api'
import { Loading } from '../components'
import { useNow } from '../hooks'
import { HowTested } from '../ideas/HowTested'
import { countOf, firstIdea, ideasOf, meaning, modesty, type Idea } from '../ideas/ideas'
import { IdeaWall } from '../ideas/IdeaWall'
import { RankingEvidence } from '../ideas/RankingEvidence'
import { ScanEvidence } from '../ideas/ScanEvidence'
import { LevelsEvidence, ValueEvidence } from '../ideas/StrategyEvidence'
import '../ideas/ideas.css'

/** Opportunities: every idea we tested, with the ones past prices proved wrong crossed out. */
export default function Scanner() {
  const [models, setModels] = useState<RankModel[] | null>(null)
  const [scan, setScan] = useState<ScanResult | null | undefined>(undefined)
  const [strat, setStrat] = useState<StrategyResults | null | undefined>(undefined)
  const [retesting, setRetesting] = useState(false)
  const [err, setErr] = useState('')
  const [params, setParams] = useSearchParams()
  const { hash } = useLocation()
  const [picked, setPicked] = useState('')
  const evidence = useRef<HTMLElement>(null)
  useEffect(() => {
    const failed = (e: Error) => setErr(e.message)
    api.rankings().then((m) => setModels(m ?? [])).catch((e) => { setModels([]); failed(e as Error) })
    api.latestScan().then(setScan).catch((e) => {
      setScan(null)
      if (!(e instanceof ApiError && e.status === 404)) failed(e as Error) // 404: no scan has run yet
    })
    api.strategies().then(setStrat).catch((e) => { setStrat(null); failed(e as Error) })
  }, [])

  const unranked = models?.length === 0
  useEffect(() => {
    // No rankings: they may be training right now, and then they show up when they're done.
    if (!unranked) return
    let left = false
    const check = async () => {
      const on = await api.status().then((s) => !!s.training?.running).catch(() => false)
      const found = await api.rankings().catch(() => null)
      if (left) return
      setRetesting(on)
      if (found?.length) setModels(found)
    }
    void check()
    const id = setInterval(check, 15000)
    return () => { left = true; clearInterval(id) }
  }, [unranked])

  const now = useNow().getTime()
  const loaded = !!models && scan !== undefined && strat !== undefined // together, so the wall is set once
  const ideas = useMemo(() => (loaded ? ideasOf(models, scan, strat) : []), [loaded, models, scan, strat])
  const chosen = ideas.find((i) => i.id === picked) ?? firstIdea(ideas, { universe: params.get('universe'), horizon: params.get('h'), hash })
  const linked = hash === '#strategies' || params.has('universe')
  useEffect(() => {
    // A link to one idea goes to it. The wall above is measured after this, so wait for it.
    if (!loaded || !linked) return
    const t = setTimeout(() => evidence.current?.scrollIntoView(), 120)
    return () => clearTimeout(t)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [loaded])

  const pick = (i: Idea) => {
    setPicked(i.id)
    if (i.model) setParams({ universe: i.model.universe, h: i.model.horizon }, { replace: true })
    else setParams({}, { replace: true })
  }
  const open = (i: Idea) => {
    pick(i)
    requestAnimationFrame(() => {
      evidence.current?.focus({ preventScroll: true })
      evidence.current?.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
    })
  }

  const count = countOf(ideas, retesting)
  return (
    <>
      <div className="sky">
        <div className={`wrap ideas-top ${loaded && ideas.length === 0 ? 'opening' : ''}`}>
          <div className="ideas-says">
            <h1>{!loaded ? 'Opportunities' : ideas.length === 0 ? 'Nothing has been tested yet.' : <>{count.lead} <span className="soft">{count.rest}</span></>}</h1>
            {ideas.length > 0 && <p className="sm soft">{modesty(ideas, now, retesting)} Choose an idea to see the evidence.</p>}
          </div>
          {!loaded ? <Loading label="Getting the tests…" /> : ideas.length > 0 ? <IdeaWall ideas={ideas} chosen={chosen?.id} onPick={open} />
            : <p className="ideas-none">The first tests start by themselves and take a few minutes. They download the prices of about 110 stocks, funds, coins and commodities.</p>}
          {err && <p className="ideas-problem" role="alert">Some of this didn’t load. {err}</p>}
        </div>
      </div>
      {chosen && (
        <section className="wrap ideas-evidence" ref={evidence} tabIndex={-1} aria-labelledby="idea">
          <h2 id="idea">{chosen.text}</h2>
          <p className="ideas-means">{meaning(chosen)}</p>
          {chosen.model && <Siblings ideas={ideas} chosen={chosen} onPick={pick} />}
          {chosen.model ? <RankingEvidence key={chosen.id} m={chosen.model} now={now} />
            : chosen.id === 'scan' && scan ? <ScanEvidence scan={scan} now={now} />
              : chosen.id === 'value' && strat?.results ? <ValueEvidence r={strat.results} />
                : strat?.results && <LevelsEvidence r={strat.results} />}
        </section>
      )}
      {loaded && <HowTested scan={scan} onScan={setScan} strat={strat} onStrat={setStrat} />}
    </>
  )
}

const LABEL: Record<string, string> = { '1d': 'Next day', '1w': 'Next week', '1m': 'Next month', '1y': 'Next year' }

/** The same group ranked over other stretches. */
function Siblings({ ideas, chosen, onPick }: { ideas: Idea[]; chosen: Idea; onPick: (i: Idea) => void }) {
  const same = ['1d', '1w', '1m', '1y'].flatMap((h) => ideas.find((i) => i.model?.universe === chosen.model!.universe && i.model.horizon === h) ?? [])
  if (same.length < 2) return null
  return (
    <div className="switch ideas-siblings" role="group" aria-label="How far ahead">
      {same.map((i) => <button key={i.id} aria-pressed={i === chosen} data-label={LABEL[i.model!.horizon]} onClick={() => onPick(i)}>{LABEL[i.model!.horizon]}</button>)}
    </div>
  )
}
