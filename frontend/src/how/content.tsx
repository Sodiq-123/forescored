import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'

export const WORDS: [string, string][] = [
  ['Usual rate', 'How often something happens anyway, such as how often a stock is higher a month later. Any forecast has to beat it. Older pages call it the base rate.'],
  ['80% range', 'Where we aim for 8 in 10 outcomes to land. One in five should fall outside it, and that isn’t a fault. Where testing found a different share, we say that one.'],
  ['Guessing', 'The simplest forecast there is, made without looking at today. For direction, always saying what happened more often in the past.'],
  ['Test on unseen data', 'A forecast made for a past day by a model that was shown nothing after that day. The only kind of test we count.'],
  ['By luck', 'Try enough ideas and some will pass by chance. The more we try, the harder each one has to work to be called tested.'],
  ['Higher', 'Prices here include dividends. So “higher in a month” counts the dividend as well as the price.'],
]

/** What to know before leaning on anything here. The live record is written from its own figures, on the page. */
export const LIMITS: { title: string; body: ReactNode }[] = [
  { title: 'The past looks better than it was', body: 'We test mostly on companies, funds and coins that still exist. Many that failed are missing, so results from the past are kinder than living through it would have been.' },
  { title: 'A stop is not a promise', body: 'It says where you’d like to sell. Prices jump, mostly overnight. When we replayed stops on stocks and funds, about one in six that were reached sold at a loss more than a tenth bigger than planned.' },
  { title: 'New things can’t be forecast here', body: 'The first forecast needs about 1,090 days of trading, which is over four years for a stock and three for a coin. A forecast for a year ahead needs about six years.' },
  { title: 'A year ahead is the weakest', body: 'There are only a few separate years to test on, and we can’t judge year-ahead forecasts live until years have passed. Read them as how bad or good a year has been, not as a view.' },
  { title: 'It doesn’t know you', body: <>Nothing here is financial advice. It can’t see what you own elsewhere, what you owe or when you’ll need the money. Try ideas in the <Link to="/journal">Journal</Link> before you risk anything real.</> },
]

export const SECTIONS: { title: string; sum: string; body: ReactNode }[] = [
  {
    title: 'Data',
    sum: 'Daily prices as far back as we can get them, the market around each asset, rates, the dollar and, for crypto, sentiment.',
    body: (
      <ul className="list">
        <li>Daily prices, often 20 years or more, from Yahoo Finance, for stocks around the world, funds, indices, crypto and futures. Twelve Data, CoinGecko and Nasdaq stand in when it doesn’t answer. Prices are adjusted for splits and, except in the last case, for dividends.</li>
        <li>Each asset’s own market (the S&amp;P 500, FTSE, DAX or Nikkei; Bitcoin for smaller coins), the VIX, the US 10-year yield and the dollar index. Crypto also gets the Fear &amp; Greed index.</li>
        <li>When another market closes after the asset’s own, its figures are held back a day, so a test never uses something nobody could have known.</li>
      </ul>
    ),
  },
  {
    title: 'Inputs',
    sum: 'About 25 measures of momentum, trend, swings, volume and the wider market.',
    body: (
      <ul className="list">
        <li>Momentum: returns over the last day, week, month and three months, and over a year leaving out its last month.</li>
        <li>Trend and stretch: how far the price is from its 20, 50 and 200-day averages and from its highs and lows of the year, with the usual chart readings (RSI, MACD, Bollinger, ADX).</li>
        <li>How much it has been swinging, and how heavily it trades.</li>
        <li>What its market, the VIX, rates and the dollar are doing.</li>
      </ul>
    ),
  },
  {
    title: 'Up or down',
    sum: 'Two models, blended. On most assets they do no better than guessing, and we say so.',
    body: (
      <ul className="list">
        <li><strong>One learns weights</strong> (a logistic regression): how much each input has mattered for this asset, this far ahead. Its parts add up exactly, so a page can show what pushed the number.</li>
        <li><strong>One finds similar days:</strong> the past days most like today, and what followed them.</li>
        <li>The two are blended, then checked against what really happened. That check can only pull a chance towards the middle, never make it bolder. With fewer than 20 separate test periods it’s skipped, and the forecast says so.</li>
        <li><strong>A third learns from many assets at once</strong>, one model for each kind. It joins a forecast only where it has beaten guessing.</li>
        <li><strong>We also tried speaking only when surest:</strong> the top 5%, 10% and 20% of days, for each kind of asset and distance. After allowing for all 27 tries, none beat guessing by more than luck explains. So there’s no “high confidence” call to give.</li>
      </ul>
    ),
  },
  {
    title: 'The test a direction has to pass',
    sum: 'It has to beat guessing on days it hadn’t seen, by more than luck would give after everything we tried.',
    body: (
      <ul className="list">
        <li>The model is rebuilt about 40 times through history. Each time it sees only what was known then, with a gap before the days it’s tested on so that no answer leaks in.</li>
        <li>To be called tested, its chances must be closer to what happened than the usual rate, it must rank rises above falls better than chance, and there must be at least 20 separate test periods.</li>
        <li>Its lead must also be too big for luck. We test many assets at four distances, so some would pass by chance. The bar is raised to allow for every asset and distance together, not one at a time. Once passed, a small wobble the next day doesn’t take it away, so the label doesn’t flicker. It’s possible, and honest, for nothing to pass.</li>
        <li>We also run the test on made-up random prices, where there’s nothing to find, to check that it finds nothing.</li>
        <li>Passing says it did better than guessing in the past. It isn’t proof that it will again.</li>
      </ul>
    ),
  },
  {
    title: 'How far, not which way',
    sum: 'Calm spells and rough spells tend to last. That makes the size of a move easier to forecast than its direction.',
    body: (
      <ul className="list">
        <li>The range on each forecast is drawn from what followed past days, stretched or squeezed by how much the price has been swinging lately. We make the same range for every earlier day, using only what was known then, and count how often it held. Each forecast shows that count.</li>
        <li>When a range hasn’t been tested enough, held too rarely or is too wide to mean anything, we don’t show it. That’s common a year ahead.</li>
        <li>When we warn of a big move in a share or fund the next day, we widen its range for that day. Without that, such ranges held only about 77 times in 100. Widened, they held about 82.</li>
        <li>The words follow that count. Where ranges held 8 times in 10 we say so, and where it was 3 in 4 we say that.</li>
        <li>The poor and good cases also say how often the price touched them on the way, which happens more often than ending there.</li>
        <li>A big move is one larger than four in five of the asset’s own moves over the same stretch in the past year, up or down. The forecast is the chance of one.</li>
        <li>For each kind of asset, a model learns from how much prices have swung lately, how much options traders expect the market to swing, and whether a company is about to report.</li>
        <li>We say “expect a bigger move than usual” when that chance reaches 30%. In testing from 2023 to 2026, a big move followed about 1 in 3 of the weakest warnings and a little under half of the strongest, against 1 in 5 normally. So most warnings are still followed by an ordinary move. Beside each one we show how those about as strong did, not the average of them all.</li>
        <li>That test only used report dates that could have been guessed a year before, since we can’t tell when each date was announced.</li>
        <li>We only warn on assets like the ones tested: US-listed shares and funds that cost $5 or more and trade at least $20 million on a typical day, and the coins and commodities in the test itself. </li>
        <li>The model learns from 80 large shares and funds. We also tested it on more than 550 other large US shares. There its warnings mostly came true less often: a week ahead with no earnings report due, 28% to 38% of them, against 32% to 47% in its own group. So for those shares we quote the record of such shares, and say so. Where signs like these were followed by a big move less than 30% of the time, we don’t warn. We haven’t tested other funds, so we don’t warn about those either.</li>
        <li>To be used, a model had to beat guessing, the price swings options traders expect, and a simple rule that only watches for rough spells. A week ahead for crypto, and a month ahead for crypto and commodities, none did, so we say nothing there.</li>
      </ul>
    ),
  },
  {
    title: 'Rankings',
    sum: 'Which assets might do better than the rest of their group. That’s a different question from whether they’ll rise.',
    body: (
      <ul className="list">
        <li>For each group, a model guesses which assets will beat the middle one, after taking out the moves of the whole market. Otherwise it could win just by picking whatever swings most.</li>
        <li>It has to pass two tests, each too well for luck after allowing for the 15 rankings we test. Its order has to match what happened. And its top fifth has to beat the group after fees, with the whole market’s moves taken out. The later half of the years has to show both alone, or they may have worn off.</li>
        <li>It also has to beat simply buying the calmest fifth of the group, which needs no model.</li>
        <li>We made these rules harder on 31 December 2026, after we’d seen results under easier ones that let some rankings pass. A ranking judged by older rules isn’t shown until it has been tested again.</li>
        <li>The result is averaged over every day it could have started, so it doesn’t depend on the day you look.</li>
        <li>Stocks are tested on the S&amp;P 500 as it stood on each date, though some companies that left it have no price history to be had. The other groups are today’s lists, so anything that died is missing.</li>
        <li>A top place can still fall, and so can the whole group.</li>
      </ul>
    ),
  },
  {
    title: 'Popular ideas we checked',
    sum: 'Buying good companies when they’re cheap, and the 0.618 level.',
    body: (
      <ul className="list">
        <li><strong>The 0.618 level.</strong> We took every stock’s first weekly close into the level after a rise of 30% or more, and asked one thing: did the price turn back up there more often than at 0.55 and 0.68, two levels nobody names? We didn’t test other ways of drawing the levels, other charts or other markets. A turn at the level isn’t a profit either, because rising markets turn up from almost anywhere.</li>
        <li><strong>Stronger business, lower price.</strong> Companies whose sales and profit had grown while their shares fell by 20% or more, against the average company in the S&amp;P 500.</li>
        <li>What each one showed is on <Link to="/scanner#strategies">Opportunities</Link>, with the figures.</li>
      </ul>
    ),
  },
  {
    title: 'Earnings',
    sum: 'Ranges are wider when a company reports inside the forecast.',
    body: (
      <ul className="list">
        <li>US company reports since 2010, from Nasdaq’s public calendar: the date, the profit per share and what analysts expected.</li>
        <li>When a report falls inside a forecast of up to a month, we widen the range by how much that company’s past reports have moved it.</li>
        <li>The calendar often leaves out the time of day. We then go by whether the company’s past reports moved its price the same day or the day after.</li>
        <li>When we can’t check the calendar, we say so. We then go by the date Alpha Vantage expects, if that is set up, or else by the date of last year’s report, which since 2024 was within a week of the real one about 9 times in 10.</li>
        <li>We checked it on the reports of 53 companies since 2022, using only what was known before each one. Ranges meant to hold 8 moves in 10 held about 76 in 100 a day ahead, 77 a week ahead and 76 a month ahead, and about 75 on more than 550 other large US shares. Without the widening they held 32, 53 and 69. So with a report due we say about 3 times in 4, or whatever that company’s own reports showed if it’s worse. None of this says which way the price goes.</li>
      </ul>
    ),
  },
  {
    title: 'News',
    sum: 'Headlines are there for you to read. They don’t move the forecast.',
    body: (
      <ul className="list">
        <li>Headlines about the asset and the world around it, from Google News and Yahoo Finance. Where the AI analyst is switched on, Claude says how each one bears on the asset. Otherwise a word list does.</li>
        <li>News used to shift the forecast by a few points. In the live record that made forecasts slightly worse, so it stopped counting. What it would have added is still saved and scored.</li>
      </ul>
    ),
  },
  {
    title: 'What happens after a forecast is made',
    sum: 'It’s saved as it was, marked when its day comes, and kept.',
    body: (
      <ul className="list">
        <li>Every result counts, right or wrong, and each method is scored on its own, so a new one can’t hide what the last one did.</li>
        <li>The ✓ can be lost. For a week and a month ahead, one asset gives too few separate results to judge it by, so we judge all the assets of a kind together. If they do worse than guessing, that kind loses its ✓.</li>
        <li>Forecasts for a year ahead aren’t judged this way at all. It would take many years of results.</li>
      </ul>
    ),
  },
  {
    title: 'Coins',
    sum: 'New coins are checked for danger, never forecast.',
    body: (
      <ul className="list">
        <li>We read the coin’s own rules, who holds it, and the pool it trades in, and look its address up on CoinGecko.</li>
        <li>Each report lists what it couldn’t check. A missing answer counts against the coin, never for it.</li>
        <li>A clean report means we found none of the dangers we look for. It doesn’t make a coin safe.</li>
      </ul>
    ),
  },
]
