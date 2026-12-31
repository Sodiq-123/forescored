import { useMemo } from 'react'
import type { TokenReport } from '../api'
import { useWidth } from '../kit/big'
import { fmtDate } from '../format'
import { svgPath, type Point } from '../stage/geometry'
import { coinPrice } from './money'

const TOP = 34, BOTTOM = 40 // px for the words above and below the line

/** Every close there is, as one line across the page, with its highest and lowest written where they happened. */
export function PriceLine({ candles, now, height }: { candles: NonNullable<TokenReport['history']>['candles']; now: number; height: number }) {
  const [ref, width] = useWidth<HTMLDivElement>()
  const plan = useMemo(() => {
    if (!width || candles.length < 2) return null
    const closes = candles.map((c) => c.close), hi = closes.indexOf(Math.max(...closes)), lo = closes.indexOf(Math.min(...closes))
    const end = width - 14
    const at = (i: number): Point => [(i / (closes.length - 1)) * end, TOP + ((closes[hi] - closes[i]) / (closes[hi] - closes[lo] || 1)) * (height - TOP - BOTTOM)]
    return { line: closes.map((_, i) => at(i)), marks: [{ i: hi, high: true }, { i: lo, high: false }].map((m) => ({ ...m, at: at(m.i), price: closes[m.i], date: new Date(candles[m.i].time * 1000).toISOString() })) }
  }, [candles, width, height])
  const last = plan?.line[plan.line.length - 1]
  return (
    <div className="coin-price-line" ref={ref} style={{ height }} role="img" aria-label={plan ? `Closing prices. Highest ${coinPrice(plan.marks[0].price)}, lowest ${coinPrice(plan.marks[1].price)}, now ${coinPrice(now)}.` : 'Closing prices'}>
      {plan && last && (
        <>
          <svg aria-hidden="true" width={width} height={height}><path d={svgPath(plan.line)} /><circle cx={last[0]} cy={last[1]} r={9} /></svg>
          {plan.marks.map((m) => (
            <span key={m.i + String(m.high)} style={{ left: Math.max(0, Math.min(width - 190, m.at[0] - 95)), top: m.high ? 0 : height - 26 }}><b>{coinPrice(m.price)}</b> <span className="soft">{fmtDate(m.date)}</span></span>
          ))}
        </>
      )}
    </div>
  )
}
