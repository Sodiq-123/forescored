package token

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

// world is everything the outside services say about one coin. The clean one is
// a listed, five-year-old Ethereum coin with every check answered well.
type world struct {
	pair, goplus, coin map[string]any
	gecko              string // GeckoTerminal's size of the pool; "" is no answer
	candles            bool
	listed, searchDown bool
}

func cleanWorld() *world {
	pool := "0x00000000000000000000000000000000000000aa"
	var holders []any
	for i := range 10 {
		holders = append(holders, map[string]any{"address": fmt.Sprintf("0x%040d", i+500), "percent": "0.01"})
	}
	gp := map[string]any{
		"owner_address": "", "holder_count": "250000", "holders": holders, "buy_tax": "0", "sell_tax": "0", "is_open_source": "1",
		"lp_holders": []any{map[string]any{"address": "0x000000000000000000000000000000000000dead", "percent": "0.99"}},
		"dex":        []any{map[string]any{"liquidity_type": "UniV2", "liquidity": "5000000", "pair": pool}},
	}
	for _, k := range []string{"is_honeypot", "cannot_sell_all", "cannot_buy", "is_mintable", "hidden_owner", "can_take_back_ownership", "selfdestruct",
		"external_call", "is_proxy", "transfer_pausable", "is_blacklisted", "slippage_modifiable", "personal_slippage_modifiable", "trading_cooldown"} {
		gp[k] = "0"
	}
	return &world{
		pair: map[string]any{"chainId": "ethereum", "dexId": "uniswap", "pairAddress": pool, "labels": []any{"v2"}, "priceUsd": "0.5", "priceNative": "0.00025",
			"baseToken": map[string]any{"address": evmToken, "name": "Brett", "symbol": "BRETT"}, "quoteToken": map[string]any{"address": "0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2", "symbol": "WETH"},
			"liquidity": map[string]any{"usd": 10e6, "base": 10e6, "quote": 2500.0}, "marketCap": 100e6, "volume": map[string]any{"h24": 1e6},
			"txns": map[string]any{"h24": map[string]any{"buys": 900, "sells": 800}}, "pairCreatedAt": time.Now().AddDate(-5, 0, 0).UnixMilli()},
		goplus: gp, candles: true, listed: true,
	}
}

func (w *world) report(t *testing.T) *Report {
	t.Helper()
	enc := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	rep, err := fakeService(t, apis{
		"api.dexscreener.com": func(*http.Request) string { return enc(map[string]any{"pairs": []any{w.pair}}) },
		"api.gopluslabs.io": func(*http.Request) string {
			if w.goplus == nil {
				return ""
			}
			return enc(map[string]any{"code": 1, "result": map[string]any{evmToken: w.goplus}})
		},
		"api.coingecko.com": func(r *http.Request) string {
			switch {
			case strings.HasSuffix(r.URL.Path, "/coins/list"):
				at := evmToken
				if !w.listed {
					at = "0x1111111111111111111111111111111111111111"
				}
				return `[{"id":"based-brett","symbol":"brett","name":"Brett","platforms":{"ethereum":"` + at + `"}}]`
			case strings.HasSuffix(r.URL.Path, "/search") && !w.searchDown:
				return `{"coins":[{"id":"based-brett","symbol":"BRETT","name":"Brett","market_cap_rank":400}]}`
			}
			return ""
		},
		"api.geckoterminal.com": func(r *http.Request) string {
			if strings.Contains(r.URL.Path, "/ohlcv/") {
				if !w.candles {
					return ""
				}
				var rows []string
				for i := range 200 {
					rows = append(rows, fmt.Sprintf("[%d,1,1,1,%g,1]", time.Now().AddDate(0, 0, -i).Unix(), 0.5+0.01*float64(i%2)))
				}
				return `{"data":{"attributes":{"ohlcv_list":[` + strings.Join(rows, ",") + `]}}}`
			}
			if w.gecko == "" {
				return ""
			}
			return `{"data":{"attributes":{"reserve_in_usd":"` + w.gecko + `"}}}`
		},
	}).Report(context.Background(), evmToken)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func judged(r *Report) (greens []string) {
	for _, f := range r.Flags {
		if f.Level == "green" && f.Area != "Contract" && f.Area != "Identity" {
			greens = append(greens, f.Title)
		}
	}
	return greens
}

func TestCleanCoinGetsTheMildestVerdict(t *testing.T) {
	r := cleanWorld().report(t)
	if r.Verdict != mildest || r.RiskScore != 0 {
		t.Fatalf("%s %d %+v %+v", r.Verdict, r.RiskScore, r.Flags, r.Unchecked)
	}
	if len(judged(r)) != 4 || !r.LiquidityChecked || r.Impact == nil {
		t.Errorf("holders, liquidity, lock and age should all reassure: %v", judged(r))
	}
	// Even then the page says what is never looked at.
	if g := gap(r, "belong to one person"); g == nil || g.Failed {
		t.Errorf("wallets aren't people: %+v", r.Unchecked)
	}
}

// Take any one answer away from a clean coin. It must never keep the mildest
// verdict, never score lower, and always say what is missing.
func TestMissingDataNeverReassures(t *testing.T) {
	drop := func(m func(w *world) map[string]any, k string) func(*world) {
		return func(w *world) { delete(m(w), k) }
	}
	cases := map[string]func(*world){
		"no contract check":      func(w *world) { w.goplus = nil },
		"no price history":       func(w *world) { w.candles = false },
		"ticker search down":     func(w *world) { w.searchDown = true },
		"no pool size":           drop(func(w *world) map[string]any { return w.pair }, "liquidity"),
		"no sides of the pool":   func(w *world) { w.pair["liquidity"] = map[string]any{"usd": 10e6} },
		"no launch date":         drop(func(w *world) map[string]any { return w.pair }, "pairCreatedAt"),
		"no market value":        drop(func(w *world) map[string]any { return w.pair }, "marketCap"),
		"no second source":       func(w *world) { w.goplus["dex"] = []any{} },
		"sources disagree":       func(w *world) { w.goplus["dex"] = []any{}; w.gecko = "300000" },
		"pool of an odd coin":    func(w *world) { w.pair["quoteToken"] = map[string]any{"address": "0xbad", "symbol": "WETH"} },
		"holders without shares": func(w *world) { w.goplus["holders"] = []any{map[string]any{"address": "0x5"}} },
		"only pools as holders": func(w *world) {
			w.goplus["holders"] = []any{map[string]any{"address": w.pair["pairAddress"], "percent": "0.4"}}
		},
	}
	for k := range cleanWorld().goplus {
		if k != "dex" && k != "cannot_buy" { // a blocked purchase can't hurt a holder
			cases["GoPlus leaves out "+k] = drop(func(w *world) map[string]any { return w.goplus }, k)
		}
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			w := cleanWorld()
			change(w)
			r := w.report(t)
			b := r.Brief()
			if r.Verdict == mildest || r.RiskScore < elevatedScore {
				t.Errorf("verdict %q score %d", r.Verdict, r.RiskScore)
			}
			if b.Unchecked == 0 {
				t.Errorf("nothing on the list of failed checks: %+v", r.Unchecked)
			}
			if !strings.Contains(r.Summary, "had no answer") {
				t.Errorf("summary hides it: %s", r.Summary)
			}
		})
	}
}

// A finding may only reassure when the coin's identity, its pool and its
// contract were all confirmed.
func TestNothingReassuresAboutAnUnconfirmedCoin(t *testing.T) {
	days := func(w *world, n int) { w.pair["pairCreatedAt"] = time.Now().AddDate(0, 0, -n).UnixMilli() }
	for name, c := range map[string]struct {
		change  func(*world)
		verdict string
	}{
		"copies a listed coin": {func(w *world) { w.listed = false }, "High risk"},
		"contract unread":      {func(w *world) { w.goplus = nil }, notChecked},
		"three days old":       {func(w *world) { days(w, 3) }, "High risk"},
	} {
		t.Run(name, func(t *testing.T) {
			w := cleanWorld()
			c.change(w)
			r := w.report(t)
			if g := judged(r); len(g) > 0 {
				t.Errorf("reassures: %v", g)
			}
			if r.Verdict != c.verdict {
				t.Errorf("verdict %q, want %q", r.Verdict, c.verdict)
			}
		})
	}
	// A search that fails leaves the listing standing, but not "the original".
	w := cleanWorld()
	w.searchDown = true
	if r := w.report(t); r.Identity != listedOnly || flag(r, "The listed") != nil || len(judged(r)) > 0 {
		t.Errorf("identity %q flags %+v", r.Identity, r.Flags)
	}
	// An old coin whose money moved to a new pool this week.
	r := &Report{Identity: original, AgeDays: 900, PoolDays: 2, Liquidity: 5e6, Exit: 2.5e6, LiquidityChecked: true, MarketCap: 1e8, TotalLiq: 5e6, HolderCount: 9e4, wallets: 10, Top10: 0.1}
	assess(r)
	if r.Verdict != "Elevated risk" || flag(r, "main pool opened 2 days ago") == nil || len(judged(r)) > 0 {
		t.Errorf("%s %+v", r.Verdict, r.Flags)
	}
}

func TestDangersAreFlagged(t *testing.T) {
	soon := time.Now().AddDate(0, 0, 20).UTC().Format(time.RFC3339)
	past := time.Now().AddDate(0, 0, -20).UTC().Format(time.RFC3339)
	lock := func(end string) []any {
		return []any{map[string]any{"address": "0x77", "percent": "0.98", "is_locked": 1, "locked_detail": []any{map[string]any{"end_time": end}}}}
	}
	for name, c := range map[string]struct {
		change       func(*world)
		level, title string
	}{
		"replaceable code with no owner": {func(w *world) { w.goplus["is_proxy"] = "1" }, "amber", "Upgradeable"},
		"nobody sells": {func(w *world) {
			w.pair["txns"] = map[string]any{"h24": map[string]any{"buys": 60, "sells": 0}}
		}, "red", "Nobody has sold"},
		"deep in itself only": {func(w *world) { w.pair["liquidity"] = map[string]any{"usd": 10e6, "base": 19e6, "quote": 5.0} }, "red", "Liquidity only $20K"},
		"lock already over":   {func(w *world) { w.goplus["lp_holders"] = lock(past) }, "red", "Only 0.0% of pool tokens"},
		"lock nearly over":    {func(w *world) { w.goplus["lp_holders"] = lock(soon) }, "amber", "lock ends soon"},
		"concentrated pool":   {func(w *world) { w.pair["labels"] = []any{"v3"} }, "amber", "money can leave"},
	} {
		t.Run(name, func(t *testing.T) {
			w := cleanWorld()
			c.change(w)
			if f := flag(w.report(t), c.title); f == nil || f.Level != c.level {
				t.Errorf("want %s %q, got %+v", c.level, c.title, w.report(t).Flags)
			}
		})
	}
	w := cleanWorld()
	w.goplus["is_proxy"] = "1"
	if f := flag(w.report(t), "Ownership renounced"); f != nil {
		t.Errorf("whoever can replace the code still controls it: %+v", f)
	}
	rug := &Report{Symbol: "X", ChainLabel: "Solana", Liquidity: 4000, TotalLiq: 4000, MarketCap: 1e6, AgeDays: 3, HolderCount: 40, wallets: 1, Top1: 0.9, Top10: 0.95}
	assess(rug)
	if rug.Verdict != "Very high risk" || rug.RiskScore < 60 {
		t.Errorf("obvious rug: %s %d", rug.Verdict, rug.RiskScore)
	}
}

// Four of the ten largest are pools: six wallets hold 27%, but the four we can't
// see could each hold up to 2%.
func TestShortHolderListIsNotGood(t *testing.T) {
	w := cleanWorld()
	var hs []any
	for i := range 10 {
		h := map[string]any{"address": fmt.Sprintf("0x%040d", i+500), "percent": "0.045"}
		if i >= 6 {
			h["tag"], h["percent"] = "Uniswap pool", "0.02"
		}
		hs = append(hs, h)
	}
	w.goplus["holders"] = hs
	r := w.report(t)
	if math.Abs(r.Top10-0.27) > 1e-9 || flag(r, "Top 10 wallets hold") != nil {
		t.Errorf("top ten %v: %+v", r.Top10, flag(r, "Top 10"))
	}
}

func TestImpact(t *testing.T) {
	pool := func(label string, base, quote float64) dsPair {
		p := dsPair{ChainID: "ethereum", DexID: "uniswap", PriceUSD: "0.5", PriceNative: "0.00025", Labels: []string{label}}
		p.Liquidity.Base, p.Liquidity.Quote = base, quote
		return p
	}
	im := impactOf(pool("v2", 200_000, 50), 0) // $100,000 a side
	if im == nil || im.Money != 100_000 {
		t.Fatalf("%+v", im)
	}
	for i, want := range []float64{0.000999, 0.009901, 0.090909} { // x/(100,000+x)
		if math.Abs(im.Sells[i].Lost-want) > 1e-6 {
			t.Errorf("selling $%.0f loses %v, want %v", im.Sells[i].USD, im.Sells[i].Lost, want)
		}
	}
	if taxed := impactOf(pool("v2", 200_000, 50), 0.10); math.Abs(taxed.Sells[0].Lost-0.1008) > 1e-3 {
		t.Errorf("the tax comes off too: %+v", taxed.Sells[0])
	}
	for name, p := range map[string]dsPair{
		"concentrated":       pool("v3", 200_000, 50),
		"unknown kind":       pool("", 200_000, 50),
		"sides out of step":  pool("v2", 200_000, 20),
		"nothing to pay out": pool("v2", 200_000, 0),
	} {
		if impactOf(p, 0) != nil {
			t.Errorf("%s: the data can't support an estimate", name)
		}
	}
}

func TestSolanaRulesUnsaidAreListed(t *testing.T) {
	r := &Report{}
	r.solanaRules(map[string]any{"mintable": map[string]any{"status": "0"}, "default_account_state": "2"}, func(level, title, detail string) {
		r.Flags = append(r.Flags, Flag{Level: level, Title: title, Detail: detail})
	})
	if g := gap(r, "Some of the coin's rules"); g == nil || !g.Failed || !strings.Contains(g.Detail, "frozen") || strings.Contains(g.Detail, "new coins can be made") {
		t.Errorf("%+v", r.Unchecked)
	}
	if f := flag(r, "New wallets start frozen"); f == nil || f.Level != "red" {
		t.Errorf("%+v", r.Flags)
	}
}

// A service being down must not wipe a danger found before off the page.
func TestRememberKeepsKnownDangers(t *testing.T) {
	w := cleanWorld()
	w.goplus["is_honeypot"] = "1"
	before := w.report(t)
	w.goplus = nil
	now := w.report(t)
	now.Remember(before)
	f := flag(now, "Honeypot")
	if f == nil || f.Seen == nil || !f.Seen.Equal(before.FetchedAt) || now.Verdict != "High risk" {
		t.Fatalf("verdict %q flags %+v", now.Verdict, now.Flags)
	}
	again := w.report(t)
	again.Remember(now)
	if g := flag(again, "Honeypot"); g == nil || !g.Seen.Equal(before.FetchedAt) {
		t.Errorf("the date is when it was found: %+v", g)
	}
	full := cleanWorld().report(t)
	full.Remember(before)
	if flag(full, "Honeypot") != nil {
		t.Error("a fresh check replaces the old one")
	}
}

func TestNoForecastSaysWhy(t *testing.T) {
	for days, want := range map[float64]string{12: "about 12 days", 1500: "No forecast has been tested on it"} {
		if s := noForecast(&Report{AgeDays: days}); !strings.HasPrefix(s, "No price forecast") || !strings.Contains(s, want) {
			t.Errorf("%v days: %s", days, s)
		}
	}
}

// Half a year has one bad week in twenty at most: too few to size a trade from.
func TestNoSizeFromShortHistory(t *testing.T) {
	for n, sized := range map[int]bool{180: false, 400: true} {
		var d []string
		var c []float64
		p := 1.0
		for i := range n {
			d = append(d, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format("2006-01-02"))
			c = append(c, p)
			p *= 1 + 0.05*math.Sin(float64(i))
		}
		if st := computeRisk(d, c); (st.SizeFor1Pct > 0) != sized {
			t.Errorf("%d days: size %v", n, st.SizeFor1Pct)
		}
	}
}

// With swings measured from another source, the report mustn't say it has none.
func TestMissingHistoryIsSaidAsItIs(t *testing.T) {
	for _, c := range []struct {
		r    *Report
		want string
	}{
		{&Report{}, "can't say how far it swings"},
		{&Report{Risk: &RiskStats{}}, "come from another source"},
	} {
		c.r.noHistory()
		if len(c.r.Unchecked) != 1 || !c.r.Unchecked[0].Failed || !strings.Contains(c.r.Unchecked[0].Detail, c.want) {
			t.Errorf("%+v, want %q", c.r.Unchecked, c.want)
		}
	}
	r := &Report{History: &History{}}
	if r.noHistory(); len(r.Unchecked) != 0 {
		t.Errorf("history came back, yet %+v", r.Unchecked)
	}
}
