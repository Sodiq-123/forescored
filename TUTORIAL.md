# Forescored: how to use it well

This guide covers how to run the app, what to look at each day, how to read every screen, and how to test it on the
past before you trust it. Section 7 is a worked demo on real data.

> **New to investing?** Start with [docs/WALKTHROUGH.md](docs/WALKTHROUGH.md). It walks through Apple, Bitcoin and the
> PUMP meme coin step by step, explaining every number in plain language and ending with how to reach a decision.

> **The one rule:** use it to see how much you could lose, more than to pick what will rise. On most assets it can't
> tell which way the price will go, and it says so. Nothing here is financial advice.

---

## 0. The short version

**What it can often do better than guessing:** say how far a price is likely to move, give a range for it, and show how
bad a bad stretch has been.

**What it mostly can't do:** say which way. In the live record, the first method (used until 28 December 2026) did no
better than guessing for a day, a week or a month ahead. Track record shows how the method in use now is doing.

| # | Part | Question it answers | How far to trust it |
|---|---|---|---|
| 1 | **Ranges, size of move and risk plan** (asset page) | How far could this move, and how much could I lose? | The most useful part. Still, one outcome in five should fall outside the 80% range, and about one in four when an earnings report is due |
| 2 | **Earnings and options** (asset page) | Is an event coming that could move it sharply? | As a warning |
| 3 | **Up or down** (asset page) | Is it likelier to rise or fall than usual? | Only where it's marked ✓ **Passed its test**. Often nothing is, and passing is no promise |
| 4 | **Rankings** (Opportunities) | Which of a group might do better than the rest? | Only where the idea is still standing, and check whether trading costs would eat the gain |
| 5 | **News and written summary** (asset page) | Has something changed that prices don't show? | As something to read. It doesn't move the forecast |
| 6 | **Coin safety report** (paste an address) | Is this coin a trap? | It finds known dangers. It can't show a coin is safe. Read the list of what it couldn't check |
| 7 | **Research** (asset or coin page) | What is this project or company, and what has changed? | As facts with sources to check, never as a price signal |
| 8 | **Business vs price** and **Chart levels** (US stock pages) | Is the business stronger than when the stock was higher? Where did it turn before? | As background. In our tests neither the first pattern nor the 0.618 level did better than the plain alternative |
| 9 | **Journal, Replay and Track record** | Is my portfolio too risky, and did any of this work? | Always. Record every idea here first |

**A way to use it:**

1. **Start with how much you could lose.** Read the 80% range and the poor case before the chance of a rise. If the poor
   case would hurt, the position is too big, whatever the forecast says.
2. **Look at what's coming.** A company report inside your holding period can move a share several times its usual day.
3. **Read the direction last.** With no ✓, the app has no view, and the percentage is close to what usually happens.
   With one, it has a small lead on past prices.
4. **Treat rankings as a shortlist, not a list to buy.** They were tested on the group as a whole. A top place can still
   fall, and so can the whole group.
5. **Size it with the risk plan,** and remember that a stop guarantees nothing. When we replayed stops on stocks and
   funds, about one in six of those reached sold at a loss more than a tenth bigger than planned, because prices jump.
   The Journal checks total risk (up to 6%), position size (up to 20%) and positions that move together.
6. **Practise first.** Record paper trades for the first 4 to 8 weeks. **Practice rounds** (Journal → Practice on past
   days) are quicker: you decide on hidden real days and see the month that followed. They feed your personal model
   (About you → What it's learned), which gives an early read from 10 trades and runs the full test from 30.
7. **Check Track record.** Every result counts there, right or wrong. A few weeks prove little either way.
8. **Meme coins:** get the address from the project's official site, never from a name. Read the report and what it
   couldn't check. A coin with no warnings can still go to zero, so only use money you could lose entirely.

**What the past results leave out.** Many companies, funds and coins that failed have no price history to be had, so
tests lean towards the survivors and look better than living through it would have been. Prices are adjusted for
dividends, so "higher" counts them.

**Getting more from it:**
- **Turn on the AI analyst** (`ANTHROPIC_API_KEY` in `.env`). Claude reads each headline in context, which a
  word list can't. The track record measures whether news would improve the forecasts. It isn't counted until it does.
- **Add your assets** to the watchlist so they're analysed twice a day, and to the scanner lists in
  `backend/internal/engine/scanner.go` so the cross-asset models learn from them.
- **Keep it running.** Models retrain daily, earnings dates stay current, and the track record only grows while the
  server runs. Live results are the only ones nobody could have tuned, but it takes months of them to say much.
- **Turn on Telegram alerts** (`TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID`) to hear about signal changes, demotions and
  journal stops without opening the app.
- **Settings worth knowing** (`.env`): `RUN_TIMES` (when it runs), `LLM_EFFORT` (Claude cost vs depth),
  `RETRAIN_AFTER` (how often models retrain), `POOLED_YEARS` (training window), `CACHE_MAX_AGE` (how fresh prices
  must be).

---

## 1. Start it

```bash
cd ~/Documents/financial-market
PATH="/opt/homebrew/bin:$PATH" make run      # then open http://localhost:8080
```

- Leave it running: it analyses your watchlist at the times in `RUN_TIMES` (yours: 07:30 and 22:30), retrains the
  cross-asset models daily, keeps earnings dates current and scores old predictions automatically.
- Everything is stored in your Postgres database `market_oracle`. Back it up with `pg_dump market_oracle > backup.sql`.
- To get the AI news analyst, put `ANTHROPIC_API_KEY=...` in `.env` and restart. Without it, news is scored by a
  word list, and everything else works the same.

---

## 2. A daily routine (10–15 minutes)

| When | Where | What to do |
|---|---|---|
| Morning, after the 07:30 run | **Watchlist** | See what moved more than usual and where a bigger move than usual is expected. Note any ✓. Most days there is none. |
| | **Opportunities → Rankings** | See which ideas still stand. If the ranking for your group is crossed out, don't pick from it. |
| For each candidate | **Asset page** | Run the pre-trade checklist below. Click **Run full analysis** first if the report is more than a few hours old. |
| Weekly | **Track record** | See how forecasts turned out against guessing. Forecasts for a week or a month overlap, so 50 of them are far fewer separate tests. |
| Monthly | **Replay → Replay many dates** | Re-test the assets you trade most. |

---

## 3. Reading the screens

### Watchlist
Each horizon shows a **signal** and the **probability the price is higher** at that horizon.
- **Leans strongly up / Leans up / Leans down / Leans strongly down**: on past days it hadn't seen, the method beat
  guessing by more than luck is likely to give, counting everything we tried, and today's chance is far enough from the
  usual one.
- **No clear lean**: no strong view today.
- **Weak lean up / Weak lean down**: only on reports from before 28 December 2026. Weak evidence now shows as no clear
  lean.
- **No proven edge**: the method did no better than guessing here. The number is shown so you can see it, not to act on.

### Asset page, top to bottom
1. **Horizon cards.** Probability, status badge, conviction (0–100), expected move, 80% range (left out when
   it hasn't been tested enough or didn't hold), median price target,
   base rate, and the options market's implied move. An orange **earnings** tag means a report falls inside the
   horizon.
2. **"Why the model says…" panel**, with five tabs:
   - **Why:** the reasoning chain in plain English, plus *how the probability is built* (base rate → each model →
     blend → calibration → final). The news shift is shown but not counted.
     It also warns when a big move is likelier than usual, up or down, where that model passed its test.
   - **Drivers:** each input's push up or down in percentage points. Click a row for its explanation. Below that is
     the cross-asset model's view, which says whether it counts in the answer or is left out.
   - **Analogs:** the most similar past days and what happened next.
   - **Backtest:** *how we know.* Hit rate against the naive guess, calibration, accuracy at each
     confidence level, and whether trading the signals would have beaten buy-and-hold.
   - **Risk plan:** the poor-case and good-case prices, how likely the price is to end past each or touch it on the way, and
     textbook sizing sums (not recommendations).
3. **Price chart** with the selected horizon's 10th / median / 90th percentile lines.
4. **Analyst narrative and news.** Each headline shows its direction, relevance and reasoning. News doesn't
   change the forecast.
5. **Indicator readings** (textbook interpretation), **historical evidence** (raw counts of what followed today's
   conditions in this asset's past), **earnings** (next date, typical move, beat rate, drift after beats and misses),
   **options market** (expected move to each expiry) and **model inputs**.

### Opportunities
- **Rankings** answer "which of these will beat their peers?", measured after removing market exposure (beta), so
  a high-volatility stock can't win just by being high-volatility. Check four things:
  1. The idea is **still standing**, which means it passed its test.
  2. The **decile chart** slopes upward (higher-ranked assets really did better).
  3. The **top-fifth basket** beat the universe after costs.
  4. The **beta-neutral edge** is positive.
- **Direction scan** runs each asset's own model across a list and keeps only forecasts that passed their test, after
  allowing for how many were tried. It often finds none.

### Track record
Every forecast is stored unchanged and scored when its date passes. Nobody can tune a model to results that
haven't happened yet, so this is the fairest test there is. It is also slow. It also shows whether counting the news would have helped.

The rules changed on 28 and 31 December 2026, and each method is scored separately. For the one in use it shows how good its
chances of a rise were, how often a big move followed a warning, and how often the price ended inside the range.

"Better than guessing?" gives each method a verdict. The line shows where the true lead could be, and only a line wholly past
the guessing mark counts. With fewer than 20 separate days, weeks or months it says "Too early to tell".

### Replay
A time machine: pick a symbol and a past date to see what the system would have said that day, next to what
actually happened. Section 6 explains how to use it properly.

---

## 4. Pre-trade checklist

Only consider a trade when **all** of these are true:

- [ ] The forecast says **Leans up** or **Leans down** and is marked ✓ **Passed its test**.
- [ ] **Backtest tab:** at *today's* confidence level (the highlighted row) the hit rate clearly beats the naive
      guess on at least ~200 forecasts.
- [ ] **Backtest tab:** the strategy column shows the signals earned more than holding, or similar returns with a
      smaller drawdown.
- [ ] **Why tab:** the component models agree (or the disagreement is explained).
- [ ] **No earnings inside your holding period**, or you have accepted that risk. The earnings panel shows the
      typical move.
- [ ] The options market's implied move isn't far wider than the model's range. If it is, the market knows about a
      risk the model can't see.
- [ ] If a ranking for its group is still standing, the asset isn't near the bottom of it. The two views share much of
      the same data, so agreement adds less than it seems to.
- [ ] You have decided how much you could lose, where you would sell, and what size fits that, allowing for a price
      that jumps past your stop.

If you can't tick every box, the right trade is no trade. Sitting out is a position.

---

## 5. Risk rules

1. Risk at most 1–2% of your capital per trade between entry and stop. Position size = risk ÷ (entry − stop).
2. Never move a stop further away, and don't count on it to the penny. Prices can jump past it.
3. Don't hold through earnings unless that is your plan.
4. Several crypto coins that lean up at once are really one bet: crypto moves together. Treat them as a single position.
5. Start with paper trades (track them, no money) for 4–8 weeks. A few good weeks can be luck.

---

## 6. Testing the system yourself with Replay

**One date** (Replay → Replay one date): enter a symbol and a past date, or use the presets (COVID crash low, the
2022 bear-market low, a year ago). You'll see:
- **Outcome cards:** what each horizon predicted, what actually happened, whether an up/down call was right, whether
  the price finished inside the 80% range, and whether the stop or the target was hit first.
- **The path chart:** actual prices after the date against each horizon's forecast range.
- **The full analysis as it looked that day:** the same tabs as the asset page.

**Many dates** (Replay → Replay many dates): e.g. the last two years, every 30 days. How to read the summary:

| Column | Meaning | Good sign |
|---|---|---|
| Probability side right | How often P(up) > 50% matched reality | **Above** the "went up" column (guessing "up" every time) |
| Up/down calls / Calls right | How often the actual signals were right | Clearly above 50% over 15+ calls |
| Avg return per call | Average return in the call's direction | Positive |
| Inside 80% range | How often the price finished inside the forecast range | Near **80%**: the ranges are honest |

**Rules for testing honestly:**
- Don't cherry-pick dates. Use regular schedules. A model that is right on the dates you remember proves nothing.
- Test at least one calm period, one crash and one rally.
- 24 dates is a small sample. The **Backtest tab** covers thousands of dates for the same asset and is the stronger
  evidence. Replay is for seeing the system work, and for catching anything that looks wrong.
- Replays leave out news and the options market (no free history exists), so they are a slightly weaker version of
  what you get today.

---

## 7. Worked demo (run on 5 Oct 2026)

### 7.1 One date: SPY at the April 2025 tariff-crash low
Open `http://localhost:8080/replay?symbol=SPY&date=2025-04-08`.

| Horizon | What it said on 8 Apr 2025 | What happened | Verdict |
|---|---|---|---|
| Next day | 55% up, **No proven edge** | +10.5% (the tariff-pause rally) | Leaned the right way, with no tested view |
| Next week | 61% up, **Weak lean up** | +8.3% | Right direction, but not proven enough to say "Leans up" |
| Next month | 64% up, **No proven edge** | +13.8% | Leaned right; base rate was 67% anyway |
| Next year | 78% up, **No proven edge** | +38.4% | Leaned right; base rate was 83% anyway |

Lessons:
- Every move landed **outside** the 80% range: crash rebounds are exactly the extreme events ranges miss. That's
  why stops and position sizing matter more than any single forecast.
- "Leaned right" alone proves little when the base rate already points up. The Backtest tab shows that for SPY the
  1-month method was right 63.7% of the time vs 64.2% for always guessing "up". No skill, so "No proven edge" was the honest call.

*The figures in 7.2 were made with the ranges in use before 31 December 2026, kept as an example.*

### 7.2 Many dates: a stock, an ETF and a crypto, every 30 days from Sep 2024 to Aug 2026 (24 dates each)

| Asset | Horizon | Probability side right | Went up (bar to beat) | Inside 80% range |
|---|---|---|---|---|
| SPY | 1 week | 75% | 75% | 83% |
| NVDA | 1 month | 58% | 58% | 83% |
| BTC-USD | 1 month | 58% | 58% | 83% |
| BTC-USD | 1 year | 21% | 21% | **57%** |

What the demo shows:
1. **No hidden skill in single-asset direction.** On every asset, "probability side right" equals the "went up" rate:
   the model mostly leans with the base rate. That is common for daily price data, and it's why those
   horizons show "No proven edge".
2. **The ranges mostly held:** 79–88% of outcomes landed inside the 80% range at day, week and month
   horizons. They are too narrow for crypto at one year (57%): treat long crypto ranges as optimistic.
3. **The demo changed the system.** The first run issued 24 one-year BTC **up calls** on "weak evidence"; they
   were right only 21% of the 14 times we could check (BTC was lower a year later). Weak evidence was just the base
   rate in disguise, so since this demo only *validated* horizons can say "Leans up" or "Leans down", and weak
   evidence showed **Weak lean up / Weak lean down** (since 28 December 2026 it shows no lean at all). Over these two years, the system now issues **no** directional trade calls
   on SPY, NVDA or BTC, which would have kept you out of the bad BTC trades.

### 7.3 Rankings: what happened when the test got stricter

On 5 October 2026 two crypto rankings passed. On 31 December the test was rebuilt: it averages every day a basket could
start, needs the later half of the test to pass alone, and allows for all the rankings tried. Later that day it was
tightened again, after the results had been seen: the top fifth's lead after fees, with the market's own moves taken out,
now has to be too large for luck as well, and has to beat simply buying the calmest fifth.

| Ranking | 5 October | 31 December |
|---|---|---|
| Crypto, a week | Passed | Weak: its top fifth's lead after fees could be luck, and calm coins did about as well |
| Crypto, a day | Passed | Weak: the basket lost 17% a year after fees |
| Commodities, a week and a month | Passed on some days, not on others | Weak: the lead after fees could be luck |
| ETFs, a month | Passed on some days, not on others | Not proven |
| S&P 500 stocks | Weak or not proven | Weak or not proven |

**None passes now.** Weekly crypto still orders 16 surviving coins better than guessing, and its basket made 4.2% a year
after fees while the group lost 10.4%. But its lead with the market's moves taken out, 0.14% a week, is well within
luck, and always buying the calmest coins did about as well (0.11%). A good ranking chooses *which* coins to hold; it
doesn't protect you from a crypto crash.

## 8. Getting more out of it

- **Add the assets you own or follow** to the watchlist. A first forecast needs about 1,090 days of trading, which is
  over four years for a stock, and a year-ahead one needs about six years.
- **Read rankings and direction as different questions.** A ranking says which of a group may do better than the others.
  It doesn't say any of them will rise.
- **Mind the costs.** Rankings for a day ahead often lose their lead to trading costs.
- **Watch the Claude spend** under Opportunities → Models & data, and adjust `RUN_TIMES` or `LLM_EFFORT` if needed.
- **Re-read DECISIONS.md section 7** for the next upgrades (§8.8 covers the coin reports, forecasts of move size, the
  check on tested forecasts, the journal and alerts).
