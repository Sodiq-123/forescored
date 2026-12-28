package market

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// toServer sends every request to a test server, whatever its host.
type toServer struct{ base *url.URL }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = t.base.Scheme, t.base.Host
	return http.DefaultTransport.RoundTrip(r)
}

func fakeAPI(t *testing.T, h http.HandlerFunc) *http.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Transport: toServer{u}}
}

func fakePolite(t *testing.T, h http.HandlerFunc) *politeClient {
	c := newPoliteClient(0)
	c.http = fakeAPI(t, h)
	return c
}

func newCache(t *testing.T) *DiskCache {
	t.Helper()
	c, err := NewDiskCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// While Yahoo is down, a long cached history is extended by a fallback whose
// prices are on another level. The join must not look like a price move.
func TestFallbackSpliceHasNoSeam(t *testing.T) {
	for _, tc := range []struct {
		name, symbol    string
		fallbackScale   float64
		wantFirst, last float64
	}{
		{"index proxied by an ETF stays in index points", "^GSPC", 0.1, 100, 209},
		{"a split since the cache was written moves the old side", "AAPL", 0.25, 25, 52.25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := newCache(t)
			if err := cache.Put(tc.symbol, series(100, 1)); err != nil {
				t.Fatal(err)
			}
			fresh := series(110, tc.fallbackScale)
			fresh.Bars = fresh.Bars[40:]
			fresh.Meta = Meta{Symbol: tc.symbol, Provider: "nasdaq", Price: fresh.Last().Close}
			s := NewServiceWithProviders(cache, time.Hour, quiet, &fakeProvider{name: "nasdaq", s: fresh})
			// Twice: the second refresh finds a cache already written by the fallback.
			for round := 1; round <= 2; round++ {
				got, err := s.Series(context.Background(), tc.symbol, true)
				if err != nil {
					t.Fatal(err)
				}
				if len(got.Bars) != 110 {
					t.Fatalf("round %d: long history lost: %d bars", round, len(got.Bars))
				}
				for i := 1; i < len(got.Bars); i++ {
					if r := got.Bars[i].Close / got.Bars[i-1].Close; r < 0.99 || r > 1.02 {
						t.Fatalf("round %d: fake move of ×%.2f on %s", round, r, got.Bars[i].Date)
					}
				}
				if math.Abs(got.Bars[0].Close-tc.wantFirst) > 1e-6 || math.Abs(got.Last().Close-tc.last) > 1e-6 || math.Abs(got.Meta.Price-tc.last) > 1e-6 {
					t.Fatalf("round %d: first %v last %v price %v", round, got.Bars[0].Close, got.Last().Close, got.Meta.Price)
				}
			}
		})
	}
}

// Features order market closes by UTC offset, so a topped-up series must not
// keep the offset it had before a clock change.
func TestTopUpRefreshesUTCOffset(t *testing.T) {
	cache := newCache(t)
	old := series(100, 1)
	old.Meta.GMTOffset, old.Meta.Name = -14400, "X Corp"
	if err := cache.Put("X", old); err != nil {
		t.Fatal(err)
	}
	recent := series(110, 1)
	recent.Bars = recent.Bars[80:]
	recent.Meta.GMTOffset = -18000
	s := NewServiceWithProviders(cache, time.Hour, quiet, &fakeRecent{recent: recent})
	got, err := s.Series(context.Background(), "X", false)
	if err != nil || got.Meta.GMTOffset != -18000 || got.Meta.Name != "X Corp" {
		t.Fatalf("err %v meta %+v", err, got.Meta)
	}
}

func TestTwelveDataKeyNotInErrors(t *testing.T) {
	var auth string
	td := NewTwelveData("sekret")
	td.c = fakePolite(t, func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization") + "|" + r.URL.RawQuery
		fmt.Fprint(w, `{"status":"ok","meta":{"currency":"USD","exchange_timezone":"America/New_York"},"values":[
			{"datetime":"2026-01-06","open":"1","high":"1","low":"1","close":"2"},
			{"datetime":"2026-01-05","open":"","high":"","low":"","close":""}]}`)
	})
	ser, err := td.Fetch(context.Background(), "AAPL")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(auth, "apikey sekret|") || strings.Contains(strings.SplitN(auth, "|", 2)[1], "sekret") {
		t.Errorf("key must travel only in the header: %q", auth)
	}
	if len(ser.Bars) != 1 || ser.Bars[0].Close != 2 {
		t.Errorf("a row without prices must be dropped, not become a zero: %+v", ser.Bars)
	}
}

func TestNasdaqUnusableRows(t *testing.T) {
	n := NewNasdaqPrices()
	n.c = fakePolite(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":{"tradesTable":{"rows":[{"date":"N/A","close":"N/A"}]}}}`)
	})
	if _, err := n.Fetch(context.Background(), "AAPL"); err == nil {
		t.Fatal("want an error")
	}
}

func TestCoinGeckoIDs(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	g := NewCoinGecko("")
	g.c = fakePolite(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/search") {
			q := r.URL.Query().Get("query")
			fmt.Fprintf(w, `{"coins":[{"id":"id-%s","symbol":"%s","market_cap_rank":1}]}`, strings.ToLower(q), q)
			return
		}
		fmt.Fprint(w, `{"prices":[[1791158400000,5]],"total_volumes":[]}`)
	})
	// Yahoo's ELIZA34079 is the coin CoinGecko calls ai16z; a search for
	// "ELIZA" finds a different one.
	if _, err := g.Fetch(context.Background(), "ELIZA34079-USD"); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != "/api/v3/coins/ai16z/market_chart" {
		t.Errorf("must use the verified id: %v", asked)
	}
	// Different coins are fetched concurrently (run with -race).
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if _, err := g.Fetch(context.Background(), fmt.Sprintf("C%cX-USD", 'A'+i)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

func TestFundingPartialDay(t *testing.T) {
	s := NewServiceWithProviders(newCache(t), time.Hour, quiet)
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	calls := 0
	s.hyperC = fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls > 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		type row struct {
			FundingRate string `json:"fundingRate"`
			Time        int64  `json:"time"`
		}
		var rows []row
		for h := range 500 { // 20 days and 20 hours
			rows = append(rows, row{"0.01", start.Add(time.Duration(h) * time.Hour).UnixMilli()})
		}
		_ = json.NewEncoder(w).Encode(rows)
	})
	got, err := s.Funding(context.Background(), "SOL-USD")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := got["2024-01-21"]; ok {
		t.Errorf("a day cut off by a rate limit must not be stored as complete: %v", v)
	}
	if v := got["2024-01-20"]; math.Abs(v-0.24) > 1e-9 {
		t.Errorf("complete day = %v", v)
	}
}

func TestImpliedVolNextDayExpiry(t *testing.T) {
	now := time.Date(2026, 3, 10, 16, 0, 0, 0, newYork())
	rows := []map[string]any{
		{"expirygroup": "March 11, 2026"},
		{"strike": "100", "c_Bid": "1", "c_Ask": "1", "p_Bid": "1", "p_Ask": "1"},
	}
	out := summariseChain(rows, 100, now)
	if len(out) != 1 {
		t.Fatalf("%+v", out)
	}
	if want := 0.02 / (0.8 * math.Sqrt(1.0/365)); math.Abs(out[0].ImpliedVol-want) > 1e-9 {
		t.Errorf("one full day to expiry: IV %.3f, want %.3f", out[0].ImpliedVol, want)
	}
}

func TestFearGreedKeepsLastGoodCopy(t *testing.T) {
	s := NewServiceWithProviders(newCache(t), time.Hour, quiet)
	body := `{"data":[{"value":"40","timestamp":"1791158400"}]}`
	s.fngC = fakePolite(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
	if _, err := s.FearGreed(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.fngAt, body = time.Time{}, `{"data":[]}`
	got, err := s.FearGreed(context.Background())
	if err != nil || got["2026-10-05"] != 40 {
		t.Fatalf("an empty reply must not replace good data: %v %v", got, err)
	}
}
