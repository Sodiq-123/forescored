package token

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const evmToken = "0x532f27101965dd16442e59d40670faf5ebb142e4"

// toServer sends every request to a test server, whatever its host.
type toServer struct{ base *url.URL }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-Host", r.URL.Host)
	r.URL.Scheme, r.URL.Host = t.base.Scheme, t.base.Host
	return http.DefaultTransport.RoundTrip(r)
}

// apis answers for each outside service; a missing one replies 503.
type apis map[string]func(r *http.Request) string

func fakeService(t *testing.T, a apis) *Service {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := ""
		if f := a[r.Header.Get("X-Host")]; f != nil {
			body = f(r)
		}
		if body == "" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	c := &http.Client{Transport: toServer{u}}
	reg := NewRegistry("", nil)
	reg.http = c
	return &Service{http: c, Registry: reg}
}

// A deep, old, healthy-looking pool, so only the checks under test add flags.
func dexScreener(*http.Request) string {
	created := time.Now().AddDate(-2, 0, 0).UnixMilli()
	return fmt.Sprintf(`{"pairs":[{"chainId":"base","pairAddress":"0xpool","labels":["v2"],"priceUsd":"1",
		"baseToken":{"address":"%s","name":"Brett","symbol":"BRETT"},"liquidity":{"usd":5000000},"marketCap":50000000,"pairCreatedAt":%d}]}`, evmToken, created)
}

func goPlus(fields string) func(*http.Request) string {
	return func(*http.Request) string { return fmt.Sprintf(`{"code":1,"result":{"%s":{%s}}}`, evmToken, fields) }
}

func coinGecko(r *http.Request) string {
	if strings.HasSuffix(r.URL.Path, "/coins/list") {
		return `[{"id":"based-brett","symbol":"brett","name":"Brett","platforms":{"base":"0x1111111111111111111111111111111111111111","ethereum":"0x2222222222222222222222222222222222222222"}}]`
	}
	return `{"coins":[{"id":"based-brett","symbol":"BRETT","name":"Brett","market_cap_rank":400}]}`
}

func flag(r *Report, title string) *Flag {
	for i, f := range r.Flags {
		if strings.Contains(f.Title, title) {
			return &r.Flags[i]
		}
	}
	return nil
}

func gap(r *Report, title string) *Gap {
	for i, g := range r.Unchecked {
		if strings.Contains(g.Title, title) {
			return &r.Unchecked[i]
		}
	}
	return nil
}

func report(t *testing.T, a apis) *Report {
	t.Helper()
	rep, err := fakeService(t, a).Report(context.Background(), evmToken)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

// When the contract check is down, or rate-limited (HTTP 200 with another
// code), the token must not come out with the mildest verdict.
func TestContractCheckDownIsNotSafe(t *testing.T) {
	for name, gp := range map[string]func(*http.Request) string{
		"down":         nil,
		"rate limited": func(*http.Request) string { return `{"code":4029,"message":"too many requests","result":null}` },
	} {
		t.Run(name, func(t *testing.T) {
			rep := report(t, apis{"api.dexscreener.com": dexScreener, "api.gopluslabs.io": gp})
			if !rep.ContractUnchecked || rep.Verdict == mildest || rep.RiskScore < elevatedScore {
				t.Errorf("verdict %q score %d unchecked %v", rep.Verdict, rep.RiskScore, rep.ContractUnchecked)
			}
			if gap(rep, "The coin's rules") == nil {
				t.Errorf("missing from the list: %+v", rep.Unchecked)
			}
		})
	}
}

// Fields GoPlus leaves out are unknown, not good news.
func TestMissingContractFieldsAreNotGreen(t *testing.T) {
	rep := report(t, apis{"api.dexscreener.com": dexScreener, "api.gopluslabs.io": goPlus(`"is_open_source":"0","transfer_pausable":"1"`)})
	if f := flag(rep, "Ownership renounced"); f != nil {
		t.Errorf("owner is unknown, not renounced: %+v", f)
	}
	if f := flag(rep, "Trading can be paused"); f == nil || f.Level != "red" {
		t.Errorf("a pause power with an unknown owner is a danger: %+v", f)
	}
	if gap(rep, "Whether you could sell it") == nil {
		t.Error("an untested sell must be mentioned")
	}

	rep = report(t, apis{"api.dexscreener.com": dexScreener, "api.gopluslabs.io": goPlus(`"is_open_source":"1","is_honeypot":"0","owner_address":"","hidden_owner":"0","can_take_back_ownership":"0","is_proxy":"0"`)})
	if f := flag(rep, "Ownership renounced"); f == nil || f.Level != "green" {
		t.Errorf("an empty owner means none: %+v", rep.Flags)
	}

	sol := &Report{Address: "pumpCmXqMfrsAkQ5r49WcJnRayYRqmXz6ae8H7H9Dfn"}
	s := fakeService(t, apis{"api.gopluslabs.io": goPlus(`"holder_count":"10"`)})
	if err := s.security(context.Background(), sol, "solana", nil); err != nil {
		t.Fatal(err)
	}
	for _, f := range sol.Flags {
		if f.Level == "green" {
			t.Errorf("nothing was reported, so nothing is green: %+v", f)
		}
	}
}

func TestIdentityWhenListingsFail(t *testing.T) {
	healthy := goPlus(`"is_open_source":"1","is_honeypot":"0","owner_address":""`)
	// The address book loads but the ticker search fails: this token copies
	// a listed coin, and "not listed" alone would hide that.
	rep := report(t, apis{"api.dexscreener.com": dexScreener, "api.gopluslabs.io": healthy, "api.coingecko.com": func(r *http.Request) string {
		if strings.HasSuffix(r.URL.Path, "/search") {
			return ""
		}
		return coinGecko(r)
	}})
	if gap(rep, "Whether this is the real BRETT") == nil || rep.Brief().Identity != identityUnknown {
		t.Errorf("identity %q flags %+v", rep.Brief().Identity, rep.Flags)
	}
	rep = report(t, apis{"api.dexscreener.com": dexScreener, "api.gopluslabs.io": healthy, "api.coingecko.com": coinGecko})
	if f := flag(rep, "Not the listed BRETT"); f == nil || f.Level != "red" {
		t.Errorf("copy of a listed coin: %+v", rep.Flags)
	}
	// Listed on two chains: always the same one, not map order.
	for range 20 {
		if l, err := fakeService(t, apis{"api.coingecko.com": coinGecko}).Registry.Official(context.Background(), "brett"); err != nil || l.Chain != "base" {
			t.Fatalf("%+v %v", l, err)
		}
	}
}

func TestSearchWithoutListingsHasNoOriginal(t *testing.T) {
	out, err := fakeService(t, apis{"api.dexscreener.com": dexScreener}).Search(context.Background(), "brett")
	if err != nil || len(out) != 1 {
		t.Fatalf("%v %v", out, err)
	}
	if out[0].Original || !strings.Contains(out[0].Warning, "couldn't be checked") {
		t.Errorf("can't be called the original unchecked: %+v", out[0])
	}
}

// GeckoTerminal has no candle for days without a trade.
func TestHistoryWithGaps(t *testing.T) {
	last := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	daysAgo := []int{0, 1, 2, 20, 40, 60, 80, 90} // price now 1, then 1, 1, 2, 2, 4, 4, 4
	price := []float64{1, 1, 1, 2, 2, 4, 4, 4}
	var rows []string
	for i, d := range daysAgo {
		p := price[i]
		rows = append(rows, fmt.Sprintf("[%d,%g,%g,%g,%g,1]", last.AddDate(0, 0, -d).Unix(), p, p, p, p))
	}
	s := fakeService(t, apis{"api.geckoterminal.com": func(*http.Request) string {
		return `{"data":{"attributes":{"ohlcv_list":[` + strings.Join(rows, ",") + `]}}}`
	}})
	h, err := s.history(context.Background(), "base", "0xpool", 400, 1)
	if err != nil {
		t.Fatal(err)
	}
	if h.WindowDays != 91 {
		t.Errorf("window %v days, want 91", h.WindowDays)
	}
	if h.Return7d == nil || math.Abs(*h.Return7d+0.5) > 1e-9 {
		t.Errorf("7 days ago the last trade was at 2: %v", h.Return7d)
	}
	if h.Return30d == nil || math.Abs(*h.Return30d+0.5) > 1e-9 {
		t.Errorf("30 days ago the last trade was at 2: %v", h.Return30d)
	}
	d, c, _ := s.tokenHistory(context.Background(), &Report{History: h})
	if len(d) != 91 || c[len(c)-8] != 2 || c[0] != 4 {
		t.Errorf("risk statistics need one entry per day: %d %v", len(d), c)
	}
}
