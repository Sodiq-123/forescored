package market

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Provider fetches full daily history for a symbol.
type Provider interface {
	Name() string
	Fetch(ctx context.Context, symbol string) (*Series, error)
}

// Service tries providers in order, caching results on disk. If every
// provider fails it serves the last cached copy (flagged stale) rather than
// nothing, because a slightly old history is far better than no analysis.
type Service struct {
	providers []Provider
	yahoo     *Yahoo
	cache     Cache
	maxAge    time.Duration
	log       *slog.Logger

	inflight sync.Map // symbol -> *sync.Mutex, avoids duplicate concurrent fetches
	fngMu    sync.Mutex
	fng      map[string]float64
	fngAt    time.Time
	fngC     *politeClient
	fundC    *politeClient
	hyperC   *http.Client
	optC     *politeClient

	coolMu   sync.Mutex
	cooldown map[string]time.Time // provider → skip until
}

// providerCooldown is how long a rate-limited provider is skipped. Without
// it every symbol would burn ~30s of retries against a provider that is
// refusing us before reaching a fallback.
const providerCooldown = 10 * time.Minute

func (s *Service) coolingDown(p string) bool {
	s.coolMu.Lock()
	defer s.coolMu.Unlock()
	return time.Now().Before(s.cooldown[p])
}

func (s *Service) markRateLimited(p string) {
	s.coolMu.Lock()
	defer s.coolMu.Unlock()
	s.cooldown[p] = time.Now().Add(providerCooldown)
}

func NewService(cache Cache, maxAge time.Duration, twelveDataKey, coinGeckoKey string, log *slog.Logger) *Service {
	y := NewYahoo()
	// CBOE first: it only answers for its own indices and is the primary source.
	ps := []Provider{NewCBOE(), y}
	if twelveDataKey != "" {
		ps = append(ps, NewTwelveData(twelveDataKey))
	}
	ps = append(ps, NewNasdaqPrices(), NewCoinGecko(coinGeckoKey))
	s := NewServiceWithProviders(cache, maxAge, log, ps...)
	s.yahoo = y
	return s
}

// NewServiceWithProviders is used by tests and offline runs.
func NewServiceWithProviders(cache Cache, maxAge time.Duration, log *slog.Logger, ps ...Provider) *Service {
	return &Service{
		providers: ps, cache: cache, maxAge: maxAge, log: log, cooldown: map[string]time.Time{},
		fngC:   newPoliteClient(time.Second),
		fundC:  newPoliteClient(2100 * time.Millisecond),
		hyperC: &http.Client{Timeout: 30 * time.Second},
		optC:   newPoliteClient(600 * time.Millisecond),
	}
}

// put caches a series. A failed write only costs a repeat download, so it is
// logged rather than returned.
func (s *Service) put(key string, ser *Series) {
	if err := s.cache.Put(key, ser); err != nil {
		s.log.Warn("price cache write failed", "symbol", key, "err", err)
	}
}

// Series returns daily history. force=true bypasses the freshness check.
func (s *Service) Series(ctx context.Context, symbol string, force bool) (*Series, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		return nil, errors.New("empty symbol")
	}
	muAny, _ := s.inflight.LoadOrStore(symbol, &sync.Mutex{})
	mu := muAny.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	cached, fresh := s.cache.Get(symbol, s.maxAge)
	if cached != nil && Coarse(cached) {
		cached, fresh = nil, false // never serve or splice quantised data
	}
	if fresh && !force {
		return cached, nil
	}
	if cached != nil && cached.Meta.Ended != "" && time.Since(cached.FetchedAt) < endedRecheck {
		return cached, nil // even when forced: there is nothing newer to get
	}
	if ser, ok := s.topUp(ctx, symbol, cached); ok {
		return ser, nil
	}
	var errs []string
	missing, denied := 0, false // providers that don't know it; whether the main one is among them
	stub := false               // the full-history provider no longer has the history
	for _, p := range s.providers {
		if s.coolingDown(p.Name()) {
			errs = append(errs, p.Name()+": cooling down after rate limit")
			continue
		}
		asked := time.Now()
		ser, err := p.Fetch(ctx, symbol)
		if err == nil && Coarse(ser) {
			err = fmt.Errorf("prices are rounded too coarsely to analyse (%s)", p.Name())
			ser = nil
		}
		if errors.Is(err, ErrRateLimited) {
			s.markRateLimited(p.Name())
			s.log.Warn("provider rate-limited; skipping it for a while", "provider", p.Name(), "for", providerCooldown)
		}
		if err == nil && len(ser.Bars) > 0 {
			if ser.FetchedAt.After(asked) { // the answer may be from before a midnight it came back after
				ser.FetchedAt = asked
			}
			// Prefer a longer cached history over a short fallback history
			// (e.g. CoinGecko's 365 days) by splicing the fresh tail on. Only
			// a full download from the cache's own full-history provider
			// replaces it outright.
			_, full := p.(RecentFetcher)
			if cached != nil && cached.Bars[0].Date < ser.Bars[0].Date && !(full && cached.Meta.Provider == ser.Meta.Provider) {
				ser = splice(cached, ser)
			}
			if cached == nil || !muchShorter(ser, cached) {
				s.put(symbol, ser)
				return ser, nil
			}
			stub = stub || full
			err = fmt.Errorf("only %d bars, against %d stored", len(ser.Bars), len(cached.Bars))
		}
		if errors.Is(err, ErrNotFound) {
			missing++
			if _, main := p.(RecentFetcher); main {
				denied = true
			}
		}
		errs = append(errs, fmt.Sprintf("%s: %v", p.Name(), err))
		if ctx.Err() != nil {
			break
		}
	}
	if cached != nil && stub {
		if last := cached.Last().Date; last < time.Now().AddDate(0, 0, -endedAfter).Format(time.DateOnly) {
			ended := *cached
			ended.Meta.Ended, ended.FetchedAt = last, time.Now()
			s.put(symbol, &ended)
			s.log.Info("series has ended; keeping its stored history", "symbol", symbol, "last", last, "errors", errs)
			return &ended, nil
		}
	}
	if cached != nil {
		s.log.Warn("serving stale cache", "symbol", symbol, "age", time.Since(cached.FetchedAt).Round(time.Minute), "errors", errs)
		return cached, nil
	}
	err := fmt.Errorf("no provider could serve %s (%s)", symbol, strings.Join(errs, "; "))
	// The main provider lists every exchange the others do, but not every coin.
	if missing > 0 && (missing == len(s.providers) || denied && !IsCrypto(symbol)) {
		err = errors.Join(ErrUnknownSymbol, err)
	}
	return nil, err
}

const (
	// endedAfter is how many days without a new bar make a series ended rather
	// than caught in a provider's bad day.
	endedAfter = 10
	// endedRecheck is how long an ended series is served without asking again.
	endedRecheck = 30 * 24 * time.Hour
)

// muchShorter reports whether a download has lost most of the stored history.
// Yahoo answers with a single bar once a company is acquired or delisted, and
// with the newcomer's few weeks when its ticker is reused. Storing that wiped
// out KVUE's history, so such a download never replaces the stored series.
func muchShorter(fresh, stored *Series) bool { return 2*len(fresh.Bars) < len(stored.Bars) }

// RecentFetcher is implemented by providers that can return just the latest
// bars.
type RecentFetcher interface {
	FetchRecent(ctx context.Context, symbol string, since time.Time) (*Series, error)
}

// topUp refreshes a cached history by downloading only its last few weeks.
// Adjusted prices change across the whole history after a dividend or
// split; if the overlapping bars no longer match, it gives up and the caller
// downloads everything again.
func (s *Service) topUp(ctx context.Context, symbol string, cached *Series) (*Series, bool) {
	if cached == nil || len(cached.Bars) < 30 {
		return nil, false
	}
	var rf RecentFetcher
	var name string
	for _, p := range s.providers {
		if p.Name() == cached.Meta.Provider {
			rf, _ = p.(RecentFetcher)
			name = p.Name()
		}
	}
	if rf == nil || s.coolingDown(name) {
		return nil, false
	}
	last, err := time.Parse("2006-01-02", cached.Last().Date)
	if err != nil {
		return nil, false
	}
	asked := time.Now()
	recent, err := rf.FetchRecent(ctx, symbol, last.AddDate(0, 0, -21))
	if errors.Is(err, ErrRateLimited) {
		s.markRateLimited(name)
	}
	if err != nil || len(recent.Bars) == 0 {
		return nil, false
	}
	idx := make(map[string]int, len(cached.Bars))
	for i, b := range cached.Bars {
		idx[b.Date] = i
	}
	overlap, firstDate, lastDate := 0, cached.Bars[0].Date, cached.Last().Date
	for _, b := range recent.Bars {
		// A cached bar may be from an unfinished session, as the last one often
		// is. Those aren't used to check adjustments.
		if i, ok := idx[b.Date]; ok && b.Date != lastDate && cached.Final(i) {
			if math.Abs(cached.Bars[i].Close/b.Close-1) > 1e-6 {
				return nil, false // history was re-adjusted: full refetch
			}
			overlap++
		}
	}
	if overlap < 3 {
		return nil, false
	}
	out := *cached
	out.Bars = append([]Bar(nil), cached.Bars...)
	for _, b := range recent.Bars {
		if i, ok := idx[b.Date]; ok {
			out.Bars[i] = b
		} else if b.Date > firstDate { // newer, or a day the provider had left out before
			out.Bars = append(out.Bars, b)
		}
	}
	slices.SortFunc(out.Bars, byDate)
	// Everything but the name: the UTC offset in particular changes with
	// daylight saving, and features use it to order market closes.
	out.Meta = recent.Meta
	out.Meta.Name = firstNonEmpty(cached.Meta.Name, recent.Meta.Name)
	out.Meta.Early = stillEarly(cached, recent)
	out.FetchedAt = asked
	s.put(symbol, &out)
	return &out, true
}

// Coarse reports whether a history is too rounded to analyse. Yahoo quotes
// sub-cent coins (PEPE, BONK, SHIB…) to two significant figures, so most
// days show "no change" and every model learns that the price never rises.
// Over the last year, more than 15% unchanged closes is rejected.
func Coarse(s *Series) bool {
	n := len(s.Bars)
	if n < 60 {
		return false
	}
	start := max(1, n-365)
	flat := 0
	for i := start; i < n; i++ {
		if s.Bars[i].Close == s.Bars[i-1].Close {
			flat++
		}
	}
	return float64(flat)/float64(n-start) > 0.15
}

// splice extends a cached history with a fallback provider's newer bars.
//
// Providers disagree on price level: dividends may or may not be adjusted, a
// split may have happened since the cache was written, and Nasdaq stands an
// ETF in for an index (SPY for ^GSPC, a tenth of its level). Joining the two
// as they are would put a fake crash at the seam, so one side is rescaled by
// their ratio on shared days. The old side moves to today's prices, except
// for a proxied index, which must stay in index points. Without shared days
// the ratio is unknown and the fresh history is used alone.
func splice(old, fresh *Series) *Series {
	const minShared, maxShared = 3, 10
	freshClose := make(map[string]float64, len(fresh.Bars))
	for _, b := range fresh.Bars {
		freshClose[b.Date] = b.Close
	}
	// The last cached bar may be an unfinished session, and so may an earlier
	// one (see Meta.Early): prefer the fresh ones.
	var kept []Bar
	replaced := map[string]bool{}
	for i, b := range old.Bars {
		if _, ok := freshClose[b.Date]; ok && (i == len(old.Bars)-1 || !old.Final(i)) {
			replaced[b.Date] = true
		} else {
			kept = append(kept, b)
		}
	}
	var ratios []float64 // old price / fresh price, latest shared days
	for i := len(kept) - 1; i >= 0 && len(ratios) < maxShared; i-- {
		if c := freshClose[kept[i].Date]; c > 0 && kept[i].Close > 0 {
			ratios = append(ratios, kept[i].Close/c)
		}
	}
	if len(ratios) < minShared {
		return fresh
	}
	slices.Sort(ratios)
	ratio := ratios[len(ratios)/2]

	oldScale, freshScale := 1/ratio, 1.0
	if _, proxied := nasdaqProxies[strings.ToUpper(fresh.Meta.Symbol)]; proxied && fresh.Meta.Provider == "nasdaq" {
		oldScale, freshScale = 1, ratio
	}
	out := *fresh
	out.Bars = make([]Bar, 0, len(old.Bars)+len(fresh.Bars))
	for _, b := range kept {
		out.Bars = append(out.Bars, scaled(b, oldScale))
	}
	// Recent days the old copy lacks were left out when it was downloaded. Further
	// back, the two providers may simply not agree on which days had trading.
	recent := max(0, len(kept)-20)
	have := map[string]bool{}
	for _, b := range kept[recent:] {
		have[b.Date] = true
	}
	for _, b := range fresh.Bars {
		if replaced[b.Date] || b.Date > kept[recent].Date && !have[b.Date] {
			out.Bars = append(out.Bars, scaled(b, freshScale))
		}
	}
	slices.SortFunc(out.Bars, byDate)
	out.Meta.Early = stillEarly(old, fresh)
	out.Meta.Price *= freshScale
	out.Meta.Name = firstNonEmpty(old.Meta.Name, fresh.Meta.Name)
	return &out
}

func byDate(a, b Bar) int { return strings.Compare(a.Date, b.Date) }

func scaled(b Bar, k float64) Bar {
	b.Open, b.High, b.Low, b.Close = b.Open*k, b.High*k, b.Low*k, b.Close*k
	return b
}

func (s *Service) Search(ctx context.Context, q string) ([]SearchResult, error) {
	if s.yahoo == nil {
		return nil, errors.New("search unavailable")
	}
	return s.yahoo.Search(ctx, q)
}

// Benchmark picks the market index that best represents systematic risk for
// the instrument, keyed off the Yahoo exchange suffix.
func Benchmark(symbol string, class AssetClass) string {
	s := strings.ToUpper(symbol)
	if class == ClassCrypto || IsCrypto(s) {
		if strings.HasPrefix(s, "BTC-") {
			return "^IXIC" // bitcoin trades as a high-beta tech/risk asset
		}
		return "BTC-USD"
	}
	if strings.HasPrefix(s, "^") || strings.HasSuffix(s, "=F") {
		return "^GSPC"
	}
	suffix := ""
	if i := strings.LastIndex(s, "."); i > 0 {
		suffix = s[i+1:]
	}
	m := map[string]string{
		"L": "^FTSE", "DE": "^GDAXI", "F": "^GDAXI", "PA": "^FCHI", "AS": "^AEX", "BR": "^BFX",
		"MI": "FTSEMIB.MI", "MC": "^IBEX", "SW": "^SSMI", "ST": "^OMX", "T": "^N225",
		"HK": "^HSI", "SS": "000001.SS", "SZ": "399001.SZ", "KS": "^KS11", "TW": "^TWII",
		"NS": "^NSEI", "BO": "^BSESN", "AX": "^AXJO", "NZ": "^NZ50", "TO": "^GSPTSE",
		"SA": "^BVSP", "MX": "^MXX", "JO": "^J203.JO", "SI": "^STI", "KL": "^KLSE",
		"JK": "^JKSE", "BK": "^SET.BK", "IS": "XU100.IS", "TA": "TA35.TA", "SR": "^TASI.SR",
	}
	if b, ok := m[suffix]; ok {
		return b
	}
	return "^GSPC"
}

// MacroSymbols are cross-asset series used as model inputs for every asset:
// volatility regime, rates, the dollar, and broad risk appetite.
var MacroSymbols = []string{"^VIX", "^TNX", "DX-Y.NYB", "^GSPC"}

// FearGreed returns the alternative.me crypto Fear & Greed index history
// keyed by UTC date. Cached for 6 hours.
func (s *Service) FearGreed(ctx context.Context) (map[string]float64, error) {
	s.fngMu.Lock()
	defer s.fngMu.Unlock()
	if s.fng != nil && time.Since(s.fngAt) < 6*time.Hour {
		return s.fng, nil
	}
	out, err := s.fetchFearGreed(ctx)
	if err != nil {
		if s.fng != nil {
			return s.fng, nil
		}
		return nil, err
	}
	s.fng, s.fngAt = out, time.Now()
	return out, nil
}

func (s *Service) fetchFearGreed(ctx context.Context) (map[string]float64, error) {
	body, err := s.fngC.get(ctx, "https://api.alternative.me/fng/?limit=0&format=json", nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		Data []struct {
			Value     string `json:"value"`
			Timestamp string `json:"timestamp"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(r.Data))
	for _, d := range r.Data {
		v, verr := strconv.ParseFloat(d.Value, 64)
		ts, terr := strconv.ParseInt(d.Timestamp, 10, 64)
		if verr != nil || terr != nil {
			continue
		}
		out[time.Unix(ts, 0).UTC().Format("2006-01-02")] = v
	}
	if len(out) == 0 {
		return nil, errors.New("fear & greed index: empty response")
	}
	return out, nil
}
