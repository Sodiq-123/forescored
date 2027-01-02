# Forescored: open-source stock, ETF and crypto forecasts, tested before you trust them

[![License: MIT](https://img.shields.io/badge/License-MIT-2dd4bf.svg)](LICENSE)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)
![TypeScript](https://img.shields.io/badge/TypeScript-6-3178C6?logo=typescript&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-14+-4169E1?logo=postgresql&logoColor=white)

**Forescored** is a self-hosted, open-source **market forecasting app** for stocks on any exchange, ETFs, indices,
commodities and crypto. It estimates the probability that a price will be higher in **a day, a week, a month and a
year**. Every model is **tested on past days it hadn't seen** before it may say up or down. On most assets it turns out no
better than guessing, and the app says so. It does better at **how far** a price may move, and that is the best use of it.

It also runs **meme-coin safety checks** (known signs of a trap, copycats and concentrated holders on Solana, Ethereum
and Base, with a list of what couldn't be checked) and writes **sourced AI due-diligence reports** with Claude. There's a **paper-trading journal** and **practice
rounds** on real past days, plus a personal model that learns from your own trades.

> For research and education. Not financial advice.

<!-- Demo video: on GitHub, edit this file and drag the video onto this line to embed it. -->

![Today: each forecast is written at the price that would prove it wrong](docs/screenshots/today.png)

## Features

- **Probability forecasts with ranges.** Each one shows the chance the price is higher at each horizon, next to how
  often it usually rises, plus the likely price range (10th to 90th percentile).
- **Tested before trusted.** Walk-forward validation with purged training windows. Every forecast is marked ✓ passed
  its test, ◐ weak evidence or ○ not proven. Often nothing passes.
- **When to expect a big move.** For six kinds of forecast (stocks and funds up to a month ahead, crypto a day ahead,
  commodities up to a week ahead) it warns when an unusually big move is likely, up or down. In testing on 2023–2026, a
  big move followed about 1 in 3 of the weakest warnings and a little under half of the strongest, against 1 in 5 normally. Each
  warning quotes the record of those about as strong, on assets like it. Where that record falls under 30%, the test
  failed, or the asset is unlike those tested, it says nothing.
- **An honest track record.** Every forecast is stored unchanged and scored when its time is up, with calibration
  charts and a check that takes the ✓ away from forecasts doing worse than guessing. The first method did no better than
  guessing live, and that record stays up.
- **Plain-English explanations.** Every forecast is explained, from the drivers and similar past days to the news
  headlines and earnings.
- **Opportunities.** Cross-asset ranking models and a direction scan with a false-discovery correction. Popular
  strategies are backtested before they're shown.
- **Meme-coin and DEX token safety.** Search by name or contract address. It looks for copycats, owner powers in the
  contract, concentrated holders and thin or unconfirmed liquidity, and estimates what a sale would fetch where the pool
  allows it. Whatever it couldn't check is listed, and never counts in the coin's favour.
- **AI research reports.** Claude searches and reads the web and writes a cited report on the fundamentals: team,
  token supply, real activity, roadmap against delivery, and red flags. A monthly budget caps the spend.
- **Paper-trading journal.** Fees are included, and portfolio risk checks and "Worth a look" reminders draw on your
  own record.
- **Practice rounds.** Decide on a real past day with the name and date hidden, then see what happened straight away.
- **Replay.** Go back to any day and see what the app would have said, using only what was known then.
- **Learns from you, and always asks first.** Suggestions come from how you use the app, and each one says why.
  Everything learned is listed and can be paused or forgotten.
- **Multi-user.** Accounts, invites, light and dark themes, beginner-friendly wording, and Telegram alerts.

## Screenshots

| | |
|---|---|
| ![Asset page: the price line and the words it would have to cross](docs/screenshots/asset.png) | ![Meme-coin safety report](docs/screenshots/token.png) |
| **Asset page:** drag the price to see which forecasts it would cross out, and what backs each one | **Meme-coin safety:** is it the real token, and how could you lose money? |
| ![Practice rounds on a hidden real past day](docs/screenshots/practice.png) | ![Opportunities: every idea tested, with the failed ones crossed out](docs/screenshots/opportunities.png) |
| **Practice rounds:** decide, then see the month that followed | **Opportunities:** every idea we tested, with the failed ones crossed out |
| ![Track record: every forecast, with the wrong ones crossed out](docs/screenshots/track-record.png) | ![Sourced AI research report](docs/screenshots/research.png) |
| **Track record:** every forecast stays up, and the wrong ones are crossed out | **Research:** a sourced due-diligence report |
| ![Watchlist: the chosen asset's forecasts, each at its own price](docs/screenshots/watchlist.png) | |
| **Watchlist:** what you follow, and the prices each forecast rules out | |

## How it's built

- **Backend:** Go (`backend/`), standard-library HTTP, PostgreSQL (everything is stored there). No ML dependencies:
  ridge logistic regression, k-NN analogs, gradient-boosted trees and HAR volatility models are written in Go.
- **Frontend:** React + TypeScript + Vite (`frontend/`).
- **Data:** Yahoo Finance, Twelve Data, Nasdaq, Alpha Vantage, SEC EDGAR, CoinGecko, DexScreener, GoPlus and GeckoTerminal. Claude
  is optional, for news analysis and research.
- **Why things are built this way, plus the roadmap:** [DECISIONS.md](DECISIONS.md). Read it before trading.
- **How to use it:** [TUTORIAL.md](TUTORIAL.md). New to investing? Start with the step-by-step guide
  [docs/WALKTHROUGH.md](docs/WALKTHROUGH.md) (Apple, Bitcoin and the PUMP meme coin, every number explained).

## Quick start

Requirements: Go 1.26+, Node 20+ and PostgreSQL 14+. The app expects a database called `market_oracle` on
localhost by default (`createdb market_oracle`), or set `DATABASE_URL`. Tables are created automatically.

```bash
cp .env.example .env          # optional: add ANTHROPIC_API_KEY for the AI news analyst
cd frontend && npm install && cd ..
make dev                      # backend :8080 + UI :5173, then open http://localhost:5173
```

Single-binary mode (the Go server also serves the built UI):

```bash
make run                      # open http://localhost:8080
```

To miss none of the daily forecasts, have the app running and the computer awake for about 15 minutes each day between
05:15 and 12:00 UTC (weekends too, for coins). On mains power with the lid open, `make run` keeps a Mac awake.

To be able to prove later that no forecast was changed, run `make fingerprints` once a day after that, then commit and push
`record/` before 21:00 UTC. See [record/README.md](record/README.md).

On first start the server downloads the earnings history (about an hour, in the background, resumable) and trains the
cross-asset models (a few minutes). You can do both ahead of time:

```bash
cd backend
go run ./cmd/server -backfill   # earnings reports since 2010 from Nasdaq's calendar
go run ./cmd/server -train      # cross-asset direction + ranking models, prints their out-of-sample record
go run ./cmd/server -refetch    # list doubtful price histories; add -apply to download them again
go run ./cmd/server -rescore    # list forecasts whose outcome was scored wrongly; add -apply to correct them
```

Analyse one symbol from the terminal:

```bash
make analyze SYM=NVDA
cd backend && go run ./cmd/server -analyze BTC-USD -no-llm
```

## Accounts

Everyone signs in, and each person has their own watchlist, journal and profile. Forecasts, the track record, rankings,
research reports and token checks are shared, and are the same for everyone.

**First start.** With no accounts yet, the server prints a one-time link in its log:
`no accounts yet: create the admin account at http://localhost:8080/signup?invite=...`. Open it to create the admin
account. That account takes over the watchlist and journal from before accounts existed.

**Inviting people.** Go to *Admin* (in the menu under your initials) and choose *Create invite link*. One link can be shared
with a whole group: choose how many people may use it and for how long. The link is shown once; only a fingerprint of it
is stored. Set `SIGNUP=open` to let anyone join without an invite.

**Who can do what.** Members can use everything for themselves. Only admins can run scans, retrain models, use *Run all
now*, re-run the strategy tests, see Claude spend, receive Telegram alerts, and manage people. Members get a daily
allowance of AI-assisted refreshes (`MEMBER_AI_RUNS_PER_DAY`) and a monthly allowance of research reports
(`MEMBER_RESEARCH_PER_MONTH`). Reading existing reports is unlimited.

**Forgotten passwords.** Set the `SMTP_*` variables and people can reset their password by email. Without email, an
admin makes a one-day reset link on the Admin page and sends it to the person.

**Setup questions.** After signing up, each person answers a few questions (experience, goals, horizon, interests,
reaction to a 30% fall) and a 5-question knowledge check. The answers decide the default horizon, how much detail is
shown, the tips on the watchlist page and the starter watchlist. They never change a forecast, a test result or a
warning. *About you* lists every answer with exactly what it changes, and lets people edit it, download their data,
sign out other devices or delete the account.

**Hosting for others.** Put the server behind HTTPS (for example Caddy or nginx), set `APP_URL=https://your-domain`, which
marks the sign-in cookie Secure, and set `TRUSTED_PROXIES` to the number of
reverse proxies in front (0 if none). Visitors must not be able to reach the server around them.

## Today and your look

**Each forecast is written at the price that would prove it wrong.** One orange line is the price. If it goes through the
words, they're crossed out, and they stay up. "Not this calm" means the app expects a bigger move than usual, up or down;
it's written only where that model passed its test and the chance stands at least ten points above usual. Drag the line,
or use the arrow keys, to see what a price would cross out.

The home screen (`/`) is **Today**: what moved, what to expect, your list with a line and words for each asset at a chosen
horizon, how the last forecasts turned out, and **one suggestion**. The full watchlist table is at `/watchlist`.

- The suggestion is chosen by rules in `backend/internal/today` (earnings within two days, depending on whether you hold
  the stock; a very-high-risk token falling 10% or more; a trade without a stop; unfinished setup; one beginner read).
  **Not today** hides it until tomorrow (with Undo); acting on it means it isn't suggested again.
- Each person picks **light / dark / same as device** in the menu. It's saved to the account (`PUT /api/account/prefs`)
  and cached on the device so pages don't flash. Up and down are shown by ▲ ▼, never by colour alone.
- A range that contradicts the chance of a rise isn't shown (`rangeStands` in `frontend/src/forecasts/subject.ts`).
- The font (Special Gothic) is bundled with the app; no third-party font requests.

## Symbols

Use Yahoo Finance tickers: `AAPL`, `BRK-B`, `VOD.L` (London), `SAP.DE` (Xetra), `7203.T` (Tokyo), `RELIANCE.NS`
(India), `SHOP.TO` (Toronto), `BTC-USD`, `SOL-USD`, `GC=F` (gold), `CL=F` (oil), `^GSPC` (S&P 500). The search box in
the top bar looks symbols up for you, and also finds DEX tokens by name. Paste a Solana address (base58) or an
Ethereum/Base address (`0x…`) to open that token's safety report.

## What runs when

| When | What |
|---|---|
| `RUN_TIMES` (default 07:30 and 19:30 local) | Score due predictions, refresh upcoming earnings dates, retrain the cross-asset models if older than `RETRAIN_AFTER` (20h), re-analyse every watchlist symbol with the AI analyst, then run the direction scan |
| As each trading day closes, or soon after start-up | Forecast every asset of the public record (and everything watched) from the final close, retrying failures. A day missed stays missed |
| "Run full analysis" on an asset page | Fresh data, full model and AI news analysis for that symbol |
| "Run all now" on the watchlist | The scheduled cycle, on demand |
| Opportunities → Rankings | Cross-asset ranking per universe (stocks, ETFs, crypto, commodities) and horizon, refreshed with each training |
| Opportunities → Direction scan | Each asset's own model across a universe, keeping only forecasts that passed their test, after a correction for how many were tried |
| After each scheduled run | Check tested forecasts against their live results (for a week and a month ahead, all assets of a kind together; year-ahead forecasts aren't judged live) and take the ✓ from those doing worse than guessing; if Telegram is configured, send alerts for signal changes, demotions, journal stops and targets, and the circuit-breaker |
| Token page / Journal page | Live: token checks are cached 10 minutes; journal positions are revalued on every load |

Every analysis is saved. Every forecast is stored unchanged and later scored in **Track record**.

## Tests

```bash
make test
```

Key tests: indicators never read future data; the model reports *no edge* on pure random walks and finds a planted
signal; training windows are purged; external market data is lagged correctly; predictions resolve correctly; and the
Claude request and response format is checked against a mock server. Database tests need a local Postgres; each uses
its own temporary schema. `cmd/server` tests start the whole program and call it over HTTP.

## Layout

```
backend/
  cmd/server/            entrypoint (HTTP server, scheduler, -analyze CLI)
  internal/config/       settings from the environment and .env, checked at start
  internal/market/       Yahoo / Twelve Data / Nasdaq / CoinGecko providers, disk cache, benchmarks
  internal/indicators/   causal technical indicators
  internal/features/     ~25 time-aligned model inputs (incl. benchmark, VIX, rates, dollar, crypto F&G)
  internal/model/        ridge logistic regression, k-NN analogs, walk-forward validation, metrics, backtest
  internal/pooled/       cross-asset direction models and cross-sectional ranking models (train, validate, apply)
  internal/earnings/     Nasdaq earnings-calendar history (Postgres), resumable backfill
  internal/news/         RSS collection, finance lexicon, Claude analyst
  internal/engine/       orchestration, explanations, signals, risk plan, scanner, replay
  internal/vol/          HAR volatility forecasts, validated against 63-day volatility
  internal/gbm/          gradient-boosted trees (part of the big-move warnings for commodities)
  internal/token/        DEX token search and safety reports (DexScreener, GoPlus, GeckoTerminal)
  internal/journal/      paper-trading journal and portfolio risk checks
  internal/alert/        Telegram alerts
  internal/research/     on-demand due-diligence reports (Claude + web search, sourced, with memory)
  internal/fundamentals/ point-in-time company financials from SEC EDGAR; "business vs price" pattern and backtest
  internal/levels/       weekly Fibonacci and support levels, entry/stop plan, level test
  internal/strategies/   runs both strategy tests across the point-in-time S&P 500 and today's screen
  internal/store/        PostgreSQL persistence (all tables, incl. price cache and trained models)
  internal/tracker/      live prediction scoring, verdicts on each method and drift monitor
  internal/evidence/     how much a live record proves: ranges that allow for overlap and daily looks
  internal/scheduler/    twice-daily runs, and each asset's daily forecast for the record
  internal/api/          JSON API + static UI (every route is in routes.go; GET /healthz for uptime checks)
frontend/src/
  pages/                 Watchlist, Asset (full reasoning), Token (safety report), Opportunities, Track record,
                         Research, Journal, Practice, Replay, Welcome, About you, How it works, Admin
  <page folders>/        the parts of each page and its styles: watch, coin, ideas, research, journal, practice, …
  kit/                   shared pieces: the giant words a price can cross out, the night field, section titles
```

## Licence

[MIT](LICENSE). Forescored is for research and education. It is not financial advice, and past results, tested or live, do not guarantee future ones. Tests here lean towards assets that survived.
