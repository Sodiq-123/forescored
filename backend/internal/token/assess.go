package token

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	// elevatedScore is where "Elevated risk" starts.
	elevatedScore = 15
	// newPool is the age in days under which nothing about a pool reassures.
	newPool = 7
	// sellersMissing: this many buys in a day without one sale looks like a trap.
	sellersMissing = 20
	// lockSoon is how close the end of a lock may be, in days, before it warns.
	lockSoon = 90
)

const (
	mildest    = "Fewer warning signs (still a high-risk asset class)"
	notChecked = "Not fully checked"
)

func pct(x float64) string { return fmt.Sprintf("%.1f%%", 100*x) }

func usd(x float64) string {
	switch {
	case x >= 1e9:
		return fmt.Sprintf("$%.2fB", x/1e9)
	case x >= 1e6:
		return fmt.Sprintf("$%.2fM", x/1e6)
	case x >= 1e3:
		return fmt.Sprintf("$%.0fK", x/1e3)
	}
	return fmt.Sprintf("$%.0f", x)
}

// assess adds holder, liquidity, age and price flags to the contract flags,
// lists what it couldn't check, then scores and summarises.
//
// Good news needs evidence. A figure that is missing goes on the list of gaps
// and is never read as a pass, and nothing is called good when we don't know
// that this is the coin people mean, or when its main pool is days old.
func assess(r *Report) {
	add := func(level, area, title, detail string) {
		r.Flags = append(r.Flags, Flag{Level: level, Area: area, Title: title, Detail: detail})
	}
	young := r.youngPool()
	reassure := (r.Identity == original || r.Identity == differentProject) && !young && !r.ContractUnchecked

	// Holders
	if r.wallets > 0 {
		short := ""
		if r.wallets < 10 && (r.HolderCount == 0 || r.HolderCount > 10) {
			short = fmt.Sprintf(" The list shows only %d wallets, because pools and locked coins fill the rest, so the true figure is at least this.", r.wallets)
		}
		switch {
		case r.Top1 > 0.20:
			add("red", "Holders", "One wallet holds "+pct(r.Top1), "A single wallet (excluding liquidity pools and locked or burned tokens) holds a large share. If it sells, the price can collapse. It may be a team treasury or an exchange, so check its label.")
		case r.Top1 > 0.10:
			add("amber", "Holders", "One wallet holds "+pct(r.Top1), "A large single holder. Watch for it selling.")
		}
		switch {
		case r.Top10 > 0.50:
			add("red", "Holders", "Top 10 wallets hold "+pct(r.Top10), "Supply is concentrated in a few hands. That makes coordinated dumps easy."+short)
		case r.Top10 > 0.30:
			add("amber", "Holders", "Top 10 wallets hold "+pct(r.Top10), "Moderately concentrated supply."+short)
		case r.top10Most <= 0.30 && reassure:
			add("green", "Holders", "Top 10 wallets hold "+pct(r.Top10), "No few wallets hold most of it. Several wallets can still belong to one person.")
		}
		r.never("Whether several wallets belong to one person", "We count wallets, not people. Someone can split a holding over many wallets, so the supply may be less spread out than it looks.")
	} else if !r.ContractUnchecked { // otherwise already on the list
		r.missed("Who holds the supply", "No list of the largest wallets came back. One person could hold nearly all of it.")
	}
	switch {
	case r.HolderCount > 0 && r.HolderCount < 300:
		add("red", "Holders", fmt.Sprintf("Only %d holders", r.HolderCount), "Very few people own it: easy to manipulate, hard to exit.")
	case r.HolderCount > 0 && r.HolderCount < 2000:
		add("amber", "Holders", fmt.Sprintf("%d holders", r.HolderCount), "A small community.")
	case r.HolderCount == 0 && r.wallets > 0:
		r.missed("How many wallets hold it", "The security service gave no count.")
	}

	// Liquidity. Sellers are paid from one side of the pool, which in an
	// ordinary pool is half of the figure quoted.
	depth := r.Liquidity
	if r.Exit > 0 {
		depth = math.Min(depth, 2*r.Exit)
	}
	stays := ""
	if r.LPLocked == nil {
		stays = " That holds only while the pool's owners leave the money in."
	}
	switch {
	case depth < 50_000:
		add("red", "Liquidity", "Liquidity only "+usd(depth), "Even a small sell will move the price a lot, and the pool can be drained or removed."+r.sale(1_000))
	case depth < 250_000:
		add("amber", "Liquidity", "Liquidity "+usd(depth), "Thin: large orders move the price noticeably."+r.sale(10_000))
	case r.LiquidityChecked && r.Impact != nil && reassure:
		add("green", "Liquidity", "Liquidity "+usd(depth), "Two sources agree on the main pool's size."+r.sale(10_000)+stays)
	}
	if mc := firstPositive(r.MarketCap, r.FDV); mc > 0 {
		ratio := r.TotalLiq / mc
		switch {
		case ratio < 0.005:
			add("red", "Liquidity", "Liquidity is "+pct(ratio)+" of market cap", "The market cap is mostly paper value: only a tiny fraction could be sold in these pools without crashing the price. We see pools on the blockchain only, so a coin that also trades on large exchanges may be easier to sell than this suggests.")
		case ratio < 0.02:
			add("amber", "Liquidity", "Liquidity is "+pct(ratio)+" of market cap", "Thin relative to its valuation.")
		}
	} else {
		r.missed("How the pool compares with the coin's total value", "No market value was reported, so a price that exists only on paper wouldn't show.")
	}
	if r.Liquidity > 0 && r.Volume24h/r.Liquidity > 10 {
		add("amber", "Liquidity", fmt.Sprintf("24h volume is %.0f× liquidity", r.Volume24h/r.Liquidity), "Extremely high turnover: either a frenzy or wash trading (fake volume).")
	}
	if r.Buys24h >= sellersMissing && r.Sells24h == 0 {
		add("red", "Liquidity", "Nobody has sold in 24 hours", fmt.Sprintf("The main pool saw %d buys and no sales. That is what a coin you can't sell looks like.", r.Buys24h))
	}
	r.poolCanBeEmptied(add, reassure)
	if r.Chain == "solana" && !r.ContractUnchecked {
		seen := "We saw no sales in the main pool in the last 24 hours."
		if r.Sells24h > 0 {
			seen = fmt.Sprintf("The main pool saw %d sale%s in the last 24 hours, so some wallets could sell. That doesn't prove yours could.", r.Sells24h, plural(r.Sells24h))
		}
		r.never("Whether you could sell it", "We don't run a test sale on Solana. We only read the coin's own rules. "+seen)
	}

	// Age
	switch {
	case r.AgeDays <= 0:
		r.missed("How old it is", "No launch date was reported. Treat it as brand new.")
	case r.AgeDays < newPool:
		add("red", "Age", "Launched "+agoDays(r.AgeDays), "It has no track record at all, so nothing here can tell an honest launch from a scam that hasn't happened yet.")
	case r.AgeDays < 60:
		add("amber", "Age", fmt.Sprintf("Launched %.0f days ago", r.AgeDays), "Young: little history to judge it by.")
	case r.AgeDays >= 365 && reassure:
		add("green", "Age", fmt.Sprintf("Trading for %.1f years", r.AgeDays/365), "Its oldest pool has lasted this long. That says nothing about the next year.")
	}
	if young && r.AgeDays >= newPool {
		add("amber", "Age", "Its main pool opened "+agoDays(r.PoolDays), "The coin is older, but most of its money has only just arrived and could leave as fast.")
	}

	// Price behaviour
	if h := r.History; h != nil {
		if h.FromHigh < -0.8 {
			add("amber", "Price", pct(-h.FromHigh)+" below its high", fmt.Sprintf("It has lost most of its value from the high of the last %.0f days. Nothing says it has to come back.", h.WindowDays))
		}
		if h.AnnualizedVol > 1.5 {
			add("amber", "Price", fmt.Sprintf("Typical daily swing ±%.0f%%", 100*h.TypicalDayMove), "Extremely volatile: a normal day can move more than most stocks move in a month. Size any position so that losing most of it is acceptable.")
		}
	}
	r.score()
	r.NoForecast = noForecast(r)
}

// youngPool reports whether the pool most of the money is in is days old.
func (r *Report) youngPool() bool {
	return (r.AgeDays > 0 && r.AgeDays < newPool) || (r.PoolDays > 0 && r.PoolDays < newPool)
}

// sale says what a sale of this size would lose, if that can be estimated.
func (r *Report) sale(size float64) string {
	if r.Impact != nil {
		for _, s := range r.Impact.Sells {
			if s.USD == size {
				return fmt.Sprintf(" By our estimate, selling $%s of it would lose about %s.", thousands(size), pct(s.Lost))
			}
		}
	}
	return ""
}

// agoDays is an age under a couple of months, in hours on the first day.
func agoDays(days float64) string {
	if days < 1 {
		h := max(1, int(24*days))
		return fmt.Sprintf("%d hour%s ago", h, plural(h))
	}
	d := int(math.Round(days))
	return fmt.Sprintf("%d day%s ago", d, plural(d))
}

func thousands(x float64) string {
	if x >= 1000 {
		return fmt.Sprintf("%.0f,%03.0f", math.Floor(x/1000), math.Mod(x, 1000))
	}
	return fmt.Sprintf("%.0f", x)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// poolCanBeEmptied says whether whoever put up the pool's money can take it back.
func (r *Report) poolCanBeEmptied(add func(level, area, title, detail string), reassure bool) {
	switch {
	case r.PoolRanges:
		add("amber", "Liquidity", "The pool's money can leave at any time", "In this kind of pool (concentrated liquidity) each provider can take their own money out whenever they like. We don't check who they are.")
	case r.LPLocked == nil:
		if r.Liquidity > 0 && !r.ContractUnchecked {
			r.missed("Whether the pool can be emptied", "We couldn't see who holds the main pool's shares, or whether they are locked. Whoever holds them can take the money out, and then nobody can sell.")
		}
	case *r.LPLocked < 0.5:
		add("red", "Liquidity", "Only "+pct(*r.LPLocked)+" of pool tokens locked or burned", "Whoever holds the pool tokens can withdraw the liquidity (a rug pull).")
	case *r.LPLocked < 0.9:
		add("amber", "Liquidity", pct(*r.LPLocked)+" of pool tokens locked or burned", "The rest of the pool's money can be withdrawn at any time.")
	case !r.lockEnds.IsZero() && time.Until(r.lockEnds) < lockSoon*24*time.Hour:
		add("amber", "Liquidity", "The pool's lock ends soon", "It ends on "+r.lockEnds.Format("2 January 2006")+". After that, whoever holds the pool tokens can withdraw the money.")
	case reassure:
		detail := "Whoever set up the pool can't take that money out."
		if !r.lockEnds.IsZero() {
			detail += " The first lock ends on " + r.lockEnds.Format("2 January 2006") + "."
		} else if r.lockNoDate {
			detail += " We couldn't see when the lock ends."
		}
		add("green", "Liquidity", pct(*r.LPLocked)+" of pool tokens locked or burned", detail)
	}
}

// FlagScore weighs the warning signs alone: 25 for each red, 8 for each amber.
func (r *Report) FlagScore() int {
	score := 0
	for _, f := range r.Flags {
		switch f.Level {
		case "red":
			score += 25
		case "amber":
			score += 8
		}
	}
	return min(100, score)
}

// score gives the verdict. The score counts warning signs, and 8 more for each
// check that had no answer; it isn't a probability of a rug. The mildest verdict
// needs every check answered and a pool that isn't brand new.
func (r *Report) score() {
	reds, ambers, gaps := 0, 0, 0
	for _, f := range r.Flags {
		switch f.Level {
		case "red":
			reds++
		case "amber":
			ambers++
		}
	}
	for _, g := range r.Unchecked {
		if g.Failed {
			gaps++
		}
	}
	// Checks that failed come first; what we never look at follows.
	slices.SortStableFunc(r.Unchecked, func(a, b Gap) int {
		switch {
		case a.Failed == b.Failed:
			return 0
		case a.Failed:
			return -1
		}
		return 1
	})
	found := r.FlagScore()
	r.RiskScore = min(100, found+8*gaps)
	switch {
	case reds >= 2 || found >= 60:
		r.Verdict = "Very high risk"
	case reds == 1 || found >= 35:
		r.Verdict = "High risk"
	case found >= elevatedScore || r.youngPool():
		r.Verdict = "Elevated risk"
	case gaps > 0:
		r.Verdict = notChecked
	default:
		r.Verdict = mildest
	}
	if r.Verdict != mildest {
		r.RiskScore = max(r.RiskScore, elevatedScore)
	}
	r.Summary = fmt.Sprintf("%s on %s: %d red and %d amber warning sign%s", r.Symbol, r.ChainLabel, reds, ambers, plural(reds+ambers))
	if gaps > 0 {
		r.Summary += fmt.Sprintf(", and %d check%s that had no answer", gaps, plural(gaps))
	}
	r.Summary += "."
	var top []string
	for _, f := range r.Flags {
		if f.Level == "red" && len(top) < 3 {
			top = append(top, strings.ToLower(f.Title[:1])+f.Title[1:])
		}
	}
	if len(top) > 0 {
		r.Summary += " Biggest concerns: " + strings.Join(top, "; ") + "."
	}
}

// Remember brings back the warnings an earlier report found in the contract and
// its owners when today's check of them had no answer, so that a service being
// down can't wipe a known danger off the page.
func (r *Report) Remember(prev *Report) {
	if !r.ContractUnchecked || prev == nil {
		return
	}
	for _, f := range prev.Flags {
		// Reports saved before 2027 kept unanswered checks among the flags.
		if f.Level == "green" || (f.Area != "Contract" && f.Area != "Holders") || strings.Contains(strings.ToLower(f.Title), "couldn't") || strings.HasSuffix(f.Title, "not checked") {
			continue
		}
		if slices.ContainsFunc(r.Flags, func(x Flag) bool { return x.Title == f.Title }) {
			continue
		}
		if f.Seen == nil {
			at := prev.FetchedAt
			f.Seen = &at
		}
		r.Flags = append(r.Flags, f)
	}
	r.score()
}

// forecastDays is about the shortest daily history the forecasting method
// accepts: 750 days to learn from, the inputs' own look-back, and a test.
const forecastDays = 1090

func noForecast(r *Report) string {
	days := r.AgeDays
	if r.History != nil {
		days = math.Max(days, r.History.WindowDays)
	}
	why := "This page checks a coin for danger. No forecast has been tested on it, so there is none to show."
	if days < forecastDays {
		d := max(1, int(math.Round(days)))
		why = fmt.Sprintf("There %s about %s day%s of trading to learn from. A forecast here needs at least %s, and then has to beat guessing on days it hasn't seen.", map[bool]string{true: "is", false: "are"}[d == 1], thousands(float64(d)), plural(d), thousands(forecastDays))
	}
	return "No price forecast: " + why + " News, promotion and a few large holders can move a coin like this at any moment, and past prices don't show that coming. " +
		"Use this report to avoid traps and to decide how much you could stand to lose, not to time the price."
}
