import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'

export const WORDS: [string, string][] = [
  ['Out of sample', 'Tested on data the model never saw while learning. The only kind of test worth trusting.'],
  ['Base rate', 'How often something usually happens, e.g. how often a stock is higher a month later. The bar any forecast has to beat.'],
  ['80% range', 'Where 8 in 10 similar past cases ended up. One in five lands outside it, by design.'],
  ['Brier score', 'How close stated chances were to what happened. 0.25 is a coin flip; lower is better.'],
  ['AUC', 'How well the model ranks ups above downs. 0.5 is chance; 0.52 is the minimum it must reach here.'],
  ['Walk-forward', 'Testing that steps through history, retraining each time on the past only, like living through it.'],
  ['Hindcast', 'A forecast made for the past, to check the method before trusting it. Every signal here is tested on hundreds of them.'],
]

export const SECTIONS: { title: string; sum: string; body: ReactNode }[] = [
  {
    title: 'Data',
    sum: 'Full daily history, the asset’s own market, rates, the dollar and, for crypto, sentiment.',
    body: (
      <ul className="list">
        <li>Full daily history (often 20–45 years) from Yahoo Finance for global stocks, ETFs, indices, crypto and futures. Twelve Data and CoinGecko are fallbacks. Prices are split- and dividend-adjusted.</li>
        <li>Each asset’s own benchmark (S&amp;P 500, FTSE, DAX, Nikkei, BTC for altcoins…), plus VIX, the US 10-year yield and the dollar index. Crypto also gets the Fear &amp; Greed index.</li>
        <li>Foreign-market inputs are lagged a day when that market closes after the asset’s market, so the model never sees information it could not have had.</li>
      </ul>
    ),
  },
  {
    title: 'Inputs',
    sum: 'About 25 measures of momentum, trend, stretch, volatility, volume and the wider market.',
    body: (
      <ul className="list">
        <li>Momentum: 1-day, 1-week, 1-month and 3-month returns, 12-1 month momentum.</li>
        <li>Trend: distance from 20/50/200-day averages, golden/death cross, directional ADX.</li>
        <li>Mean reversion: RSI, Bollinger z-score, stochastic, MACD histogram.</li>
        <li>Volatility, volume and on-balance-volume flow, 52-week range position.</li>
        <li>Benchmark trend, relative strength, VIX regime, rate and dollar moves, crypto sentiment.</li>
      </ul>
    ),
  },
  {
    title: 'Models',
    sum: 'A factor model and a similar-days model, blended and calibrated so stated chances match reality.',
    body: (
      <ul className="list">
        <li><strong>Factor model</strong> (ridge-regularised logistic regression): learns how much each input has mattered <em>for this asset</em> at each horizon. Its contributions add up exactly, which is what makes the “Drivers” breakdown possible.</li>
        <li><strong>Similar days</strong> (k-nearest neighbours): finds the most similar past days across all inputs and reports what happened next. It captures non-linear patterns and is easy to sanity-check.</li>
        <li>The two are blended, then calibrated so the stated chances match observed frequencies. Calibration can only shrink confidence, never inflate it. With fewer than 20 separate test periods it is skipped, and the forecast says so.</li>
      </ul>
    ),
  },
  {
    title: 'The test every signal must pass',
    sum: 'Walk-forward testing with a purge gap; it must beat the base rate, rank better than chance and be significant.',
    body: (
      <ul className="list">
        <li>Walk-forward testing: the model is retrained about 40 times through history, each time using only data available before the forecast date, with a purge gap so training labels never overlap the test period.</li>
        <li>A horizon is a <strong>tested edge</strong> only if it beat the base-rate forecast (Brier skill above 0), ranks outcomes better than chance (AUC ≥ 0.52), is statistically significant (p below 0.10, comparing the model with always guessing on the same days) and has at least 20 independent test periods.</li>
        <li>A signal means the chance of a rise is above or below what is usual for that asset, not just above or below 50%.</li>
        <li>Scans apply a Benjamini–Hochberg false-discovery correction across all assets tested, so one lucky result among a hundred tests is demoted.</li>
        <li>An automated check confirms the system finds no edge in pure random walks.</li>
      </ul>
    ),
  },
  {
    title: 'How big a move to expect',
    sum: 'Which way a price goes is close to a coin toss. How far it goes is more predictable.',
    body: (
      <ul className="list">
        <li>“Usual” is the asset’s middle move over the same stretch in the past year. The forecast is the chance of a bigger one, up or down.</li>
        <li>One model per kind of asset learns from how much prices have swung lately against the past year. Calm and rough spells tend to last.</li>
        <li>It makes a call only where it beat guessing on years it hadn’t seen. A month ahead for crypto and commodities, it hasn’t.</li>
      </ul>
    ),
  },
  {
    title: 'News',
    sum: 'Headlines are there for you to read. They don’t move the forecast.',
    body: (
      <ul className="list">
        <li>Headlines about the asset and the macro backdrop (rates, inflation, geopolitics, oil, crypto regulation) from Google News and Yahoo Finance.</li>
        <li>With an Anthropic API key, Claude judges each headline’s relevance, direction, impact and time-frame, explains the link, and writes the analyst’s case. Without one, a finance-specific word list is used.</li>
        <li>News used to shift the forecast by a few points. In the live record that made forecasts slightly worse, so it no longer counts. What it would have added is still saved and scored, in case that changes.</li>
      </ul>
    ),
  },
  {
    title: 'Cross-asset models and rankings',
    sum: 'Models trained on many assets at once, and rankings of which assets should beat their peers.',
    body: (
      <ul className="list">
        <li><strong>Direction:</strong> one model per asset class (equities, crypto, commodities) trained on about 80 assets at once. Each input is measured against that asset’s own last two years. It joins a forecast only once it has beaten guessing in testing.</li>
        <li><strong>Ranking:</strong> per group (stocks = the S&amp;P 500 as it was on each date), it predicts which assets will beat the middle of their peers <em>after removing market exposure</em>, so it can’t win just by picking volatile stocks. It is judged by rank correlation and by whether a top-fifth basket beat the whole group after costs.</li>
        <li>Extra inputs: the VIX term structure, SKEW and VVIX, crypto futures funding rates, and the earnings beat streak. Both retrain daily with the same purged walk-forward test.</li>
      </ul>
    ),
  },
  {
    title: 'Earnings',
    sum: 'Every US report since 2010; ranges widen when a report falls inside a forecast.',
    body: (
      <ul className="list">
        <li>Every US earnings report since 2010 (date, timing, EPS, consensus, surprise) from Nasdaq’s public calendar, stored locally.</li>
        <li>Model inputs: drift after the last surprise and price reaction, and the effect before an announcement.</li>
        <li>When a report falls inside a horizon, the forecast range widens by the stock’s typical earnings move. Tested on 35,000 past reports, the widened 80% range held about 82% of the time.</li>
      </ul>
    ),
  },
  {
    title: 'Using what it tells you',
    sum: 'What a tested edge does and doesn’t tell you, and how to check it is still holding up.',
    body: (
      <ul className="list">
        <li>A tested edge where the models agree and similar days point the same way has the most evidence behind it. It can still be wrong.</li>
        <li>Many careful traders decide their exit before they buy, and pick a size where being wrong costs about 1% of the account. The <Link to="/journal">Journal</Link> lets you practise that on paper.</li>
        <li>Watch the <Link to="/track-record">Track record</Link>. If a signal’s live record falls behind its backtest over 100+ forecasts, it has stopped holding up; the drift check catches this and removes the tested label by itself.</li>
      </ul>
    ),
  },
]
