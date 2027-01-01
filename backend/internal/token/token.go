// Package token builds a safety and risk report for any token on Solana,
// Ethereum or Base, looked up by contract address. It is built for meme
// coins: there is too little history to forecast their price, so the report
// answers the questions that decide most meme-coin losses instead - can I
// sell it, can the creator dilute or freeze me, is there real liquidity, who
// holds the supply, and how violently does it move.
//
// Sources (free, keyless): DexScreener (pairs, price, liquidity, volume),
// GoPlus Security (contract permissions, taxes, holders), GeckoTerminal
// (price history of the main pool).
package token

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Supported chains: DexScreener id → GoPlus / GeckoTerminal ids.
var chains = map[string]struct{ goplus, gecko, label string }{
	"solana":   {"solana", "solana", "Solana"},
	"ethereum": {"1", "eth", "Ethereum"},
	"base":     {"8453", "base", "Base"},
}

var (
	evmAddr    = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
	solanaAddr = regexp.MustCompile(`^[1-9A-HJ-NP-Za-km-z]{32,44}$`)
)

// LooksLikeAddress reports whether q is a contract address we can look up.
func LooksLikeAddress(q string) bool {
	q = strings.TrimSpace(q)
	return evmAddr.MatchString(q) || solanaAddr.MatchString(q)
}

type Flag struct {
	Level  string `json:"level"` // red | amber | green
	Area   string `json:"area"`  // Contract | Holders | Liquidity | Age | Price
	Title  string `json:"title"`
	Detail string `json:"detail"`
	// Seen is when an earlier check found this, if today's couldn't look.
	Seen *time.Time `json:"seen,omitempty"`
}

// Gap is something this report couldn't find out, or never looks at.
type Gap struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	// Failed: a check we normally make had no answer. It keeps the coin away
	// from the mildest verdict and adds to the warning score, so missing data
	// can never make a coin look safer.
	Failed bool `json:"failed"`
}

type Holder struct {
	Address string  `json:"address"`
	Percent float64 `json:"percent"` // fraction of supply
	Tag     string  `json:"tag,omitempty"`
	Locked  bool    `json:"locked"`
	IsPool  bool    `json:"isPool"`
}

type Candle struct {
	Time   int64   `json:"time"` // unix seconds
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume"`
}

type History struct {
	Interval       string   `json:"interval"` // day | hour
	Candles        []Candle `json:"candles"`
	Return7d       *float64 `json:"return7d,omitempty"`
	Return30d      *float64 `json:"return30d,omitempty"`
	ReturnAll      float64  `json:"returnAll"` // over the available window
	High           float64  `json:"high"`      // highest price in the window
	FromHigh       float64  `json:"fromHigh"`  // current price vs that high
	MaxDrawdown    float64  `json:"maxDrawdown"`
	AnnualizedVol  float64  `json:"annualizedVol"`
	TypicalDayMove float64  `json:"typicalDayMove"`
	WindowDays     float64  `json:"windowDays"`
}

type Report struct {
	Address     string             `json:"address"`
	Chain       string             `json:"chain"`
	ChainLabel  string             `json:"chainLabel"`
	Name        string             `json:"name"`
	Symbol      string             `json:"symbol"`
	FetchedAt   time.Time          `json:"fetchedAt"`
	PriceUSD    float64            `json:"priceUsd"`
	MarketCap   float64            `json:"marketCap"`
	FDV         float64            `json:"fdv"`
	Liquidity   float64            `json:"liquidity"` // USD, main pool
	TotalLiq    float64            `json:"totalLiquidity"`
	Volume24h   float64            `json:"volume24h"`
	Buys24h     int                `json:"buys24h"`
	Sells24h    int                `json:"sells24h"`
	Change      map[string]float64 `json:"change"` // m5, h1, h6, h24 (fractions)
	Pairs       int                `json:"pairs"`
	DexID       string             `json:"dexId"`
	PairAddress string             `json:"pairAddress"`
	PairURL     string             `json:"pairUrl"`
	Launched    time.Time          `json:"launched"`
	AgeDays     float64            `json:"ageDays"`
	HolderCount int                `json:"holderCount"`
	Top1        float64            `json:"top1"`  // largest non-pool holder
	Top10       float64            `json:"top10"` // ten largest non-pool holders
	Holders     []Holder           `json:"holders"`
	LPLocked    *float64           `json:"lpLocked,omitempty"` // EVM v2-style pools
	History     *History           `json:"history,omitempty"`
	Flags       []Flag             `json:"flags"`
	RiskScore   int                `json:"riskScore"` // 0 (fewer warning signs) … 100
	Verdict     string             `json:"verdict"`
	Summary     string             `json:"summary"`
	NoForecast  string             `json:"noForecast"`
	Notes       []string           `json:"notes,omitempty"`
	Listing     *Listing           `json:"listing,omitempty"`   // CoinGecko listing of this exact address
	Lookalike   *Listing           `json:"lookalike,omitempty"` // the listed coin this one shares a ticker with
	Risk        *RiskStats         `json:"risk,omitempty"`      // measured volatility, drawdowns and co-movement
	Identity    string             `json:"identity,omitempty"`  // see identity.go
	Unchecked   []Gap              `json:"unchecked,omitempty"` // what this report couldn't check
	Impact      *Impact            `json:"impact,omitempty"`    // what a sale would fetch; nil when the pool doesn't allow an estimate
	Exit        float64            `json:"exit,omitempty"`      // dollars in the main pool that sellers are paid from
	PoolDays    float64            `json:"poolDays,omitempty"`  // age of the main pool
	PoolRanges  bool               `json:"poolRanges,omitempty"`
	// LiquidityChecked: a second source agrees on the main pool's money, and
	// it is held in a coin of known value.
	LiquidityChecked bool `json:"liquidityChecked,omitempty"`
	// ContractUnchecked: the contract check failed, so there may be dangers
	// this report couldn't see.
	ContractUnchecked bool `json:"contractUnchecked,omitempty"`

	// Read from GoPlus on the way to the fields above.
	poolType   poolKind
	poolUSD    float64
	sellTax    float64
	wallets    int     // how many of the ten largest wallets the list shows
	top10Most  float64 // the most ten wallets can hold, given the ones we see
	lockEnds   time.Time
	lockNoDate bool
}

func (r *Report) missed(title, detail string) {
	r.Unchecked = append(r.Unchecked, Gap{Title: title, Detail: detail, Failed: true})
}

func (r *Report) never(title, detail string) {
	r.Unchecked = append(r.Unchecked, Gap{Title: title, Detail: detail})
}

type Service struct {
	http     *http.Client
	Registry *Registry   // CoinGecko listings for identifying originals; nil disables
	Prices   PriceSource // daily closes for risk statistics; nil limits them to DEX candles

	retryAfter time.Duration // wait before asking a rate-limited service again
}

func NewService() *Service {
	return &Service{http: &http.Client{Timeout: 25 * time.Second}, retryAfter: 2 * time.Second}
}

func (s *Service) getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Forescored/1.0")
	resp, err := s.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: http %d", req.URL.Host, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// ------------------------------------------------------------- DexScreener

type dsPair struct {
	ChainID     string `json:"chainId"`
	DexID       string `json:"dexId"`
	URL         string `json:"url"`
	PairAddress string `json:"pairAddress"`
	BaseToken   struct {
		Address string `json:"address"`
		Name    string `json:"name"`
		Symbol  string `json:"symbol"`
	} `json:"baseToken"`
	QuoteToken struct {
		Address string `json:"address"`
		Symbol  string `json:"symbol"`
	} `json:"quoteToken"`
	PriceUSD    string `json:"priceUsd"`
	PriceNative string `json:"priceNative"` // in the pool's other coin
	Txns        struct {
		H24 struct{ Buys, Sells int } `json:"h24"`
	} `json:"txns"`
	Volume      struct{ H24 float64 } `json:"volume"`
	PriceChange map[string]float64    `json:"priceChange"`
	Liquidity   struct {
		USD   float64
		Base  float64 // coins of the token itself
		Quote float64 // coins of the other side
	} `json:"liquidity"`
	FDV         float64  `json:"fdv"`
	MarketCap   float64  `json:"marketCap"`
	PairCreated int64    `json:"pairCreatedAt"`
	Labels      []string `json:"labels"`

	mispriced bool // far from what the token trades at elsewhere; see flagMispriced
}

// SearchResult is one token from a name/symbol search.
type SearchResult struct {
	Address   string   `json:"address"`
	Chain     string   `json:"chain"`
	Name      string   `json:"name"`
	Symbol    string   `json:"symbol"`
	Liquidity float64  `json:"liquidity"`
	MarketCap float64  `json:"marketCap"`
	Volume24h float64  `json:"volume24h"`
	AgeDays   float64  `json:"ageDays"`
	Listing   *Listing `json:"listing,omitempty"` // CoinGecko listing of this exact address
	Original  bool     `json:"original"`          // the best-ranked CoinGecko listing of this ticker
	Warning   string   `json:"warning,omitempty"`
	unchecked bool     // CoinGecko didn't answer about this address
}

func addPairs(best map[string]*SearchResult, pairs []dsPair) {
	for _, p := range pairs {
		if _, ok := chains[p.ChainID]; !ok {
			continue
		}
		key := p.ChainID + ":" + strings.ToLower(p.BaseToken.Address)
		cur := best[key]
		if cur == nil {
			cur = &SearchResult{Address: p.BaseToken.Address, Chain: p.ChainID, Name: p.BaseToken.Name, Symbol: p.BaseToken.Symbol}
			best[key] = cur
		}
		cur.Liquidity += sellable(p)
		cur.Volume24h += p.Volume.H24
		cur.MarketCap = math.Max(cur.MarketCap, firstPositive(p.MarketCap, p.FDV))
		if p.PairCreated > 0 {
			age := time.Since(time.UnixMilli(p.PairCreated)).Hours() / 24
			cur.AgeDays = math.Max(cur.AgeDays, age)
		}
	}
}

// Search finds tokens by name or symbol on the supported chains. The coin
// people most likely mean comes first: the best-ranked CoinGecko listing with
// that ticker. Without a listing nothing is called the original: being the
// largest pool is something a copycat can buy.
// Copycats and fakes are labelled, because impersonation is the most common
// meme-coin scam.
func (s *Service) Search(ctx context.Context, q string) ([]SearchResult, error) {
	var r struct {
		Pairs []dsPair `json:"pairs"`
	}
	if err := s.getJSON(ctx, "https://api.dexscreener.com/latest/dex/search?q="+url.QueryEscape(q), &r); err != nil {
		return nil, err
	}
	best := map[string]*SearchResult{}
	addPairs(best, r.Pairs)
	elsewhere := map[string]Listing{}
	listingsDown := false

	if s.Registry != nil {
		listed, err := s.Registry.Search(ctx, q)
		listingsDown = err != nil
		if err == nil {
			// Make sure the best-known listed coins are in the results even
			// if DexScreener's search is flooded with lookalikes.
			added := 0
			for _, l := range listed {
				if added >= 3 || l.Rank == 0 {
					break
				}
				if l.Elsewhere {
					continue
				}
				if best[l.Chain+":"+strings.ToLower(l.Address)] != nil {
					continue
				}
				if pairs, err := s.pairs(ctx, l.Address); err == nil {
					addPairs(best, pairs)
					added++
				}
			}
			byAddr := map[string]Listing{}
			for _, l := range listed {
				if !l.Elsewhere {
					byAddr[strings.ToLower(l.Address)] = l
				}
			}
			// A ticker whose best-ranked listing is on another blockchain
			// has no original among these results.
			for _, l := range listed {
				sym := strings.ToUpper(l.Symbol)
				if _, seen := elsewhere[sym]; seen {
					continue
				}
				if l.Elsewhere {
					elsewhere[sym] = l
				} else {
					elsewhere[sym] = Listing{} // a covered chain ranks first: normal rules
				}
			}
			for _, v := range best {
				if l, ok := byAddr[strings.ToLower(v.Address)]; ok {
					v.Listing = &l
				} else if l, err := s.Registry.ByAddressNoRank(ctx, v.Address); err != nil {
					v.unchecked = true
				} else if l != nil {
					v.Listing = l
				}
			}
		}
	}
	var out []SearchResult
	for _, v := range best {
		v.unchecked = v.unchecked || listingsDown
		out = append(out, *v)
	}
	out = classifySearch(out, elsewhere)
	if len(out) > 12 {
		out = out[:12]
	}
	return out, nil
}

func firstPositive(xs ...float64) float64 {
	for _, x := range xs {
		if x > 0 {
			return x
		}
	}
	return 0
}

// ------------------------------------------------------------- the report

var ErrNotFound = errors.New("token not found on Solana, Ethereum or Base")

// pairs returns the token's pools on supported chains, most liquid first and
// mispriced ones last.
func (s *Service) pairs(ctx context.Context, address string) ([]dsPair, error) {
	if !LooksLikeAddress(address) {
		return nil, fmt.Errorf("%q is not a Solana or EVM (0x…) contract address", address)
	}
	var r struct {
		Pairs []dsPair `json:"pairs"`
	}
	if err := s.getJSON(ctx, "https://api.dexscreener.com/latest/dex/tokens/"+address, &r); err != nil {
		return nil, err
	}
	var pairs []dsPair
	for _, p := range r.Pairs {
		// The token's creator chose these. On one line they can't pass for
		// lines of verified data in a research prompt.
		p.BaseToken.Name = strings.Join(strings.Fields(p.BaseToken.Name), " ")
		p.BaseToken.Symbol = strings.Join(strings.Fields(p.BaseToken.Symbol), " ")
		if _, ok := chains[p.ChainID]; ok && strings.EqualFold(p.BaseToken.Address, address) {
			pairs = append(pairs, p)
		}
	}
	if len(pairs) == 0 {
		return nil, ErrNotFound
	}
	flagMispriced(pairs)
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].mispriced != pairs[j].mispriced {
			return pairs[j].mispriced
		}
		return pairs[i].Liquidity.USD > pairs[j].Liquidity.USD
	})
	return pairs, nil
}

// offPrice is how many times above or below the usual price a pool may be.
const offPrice = 3

// flagMispriced marks pools whose price is far from the price most of the
// trading happens at. A pool priced against a coin with a wrong price itself can
// be thousands of times out, and its liquidity is then overstated just as much,
// so it would otherwise pass for the main pool.
func flagMispriced(pairs []dsPair) {
	type trade struct{ price, volume float64 }
	var ts []trade
	total := 0.0
	for _, p := range pairs {
		if x, err := strconv.ParseFloat(p.PriceUSD, 64); err == nil && x > 0 {
			ts = append(ts, trade{x, p.Volume.H24})
			total += p.Volume.H24
		}
	}
	if len(ts) < 2 || total <= 0 {
		return
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].price < ts[j].price })
	usual, seen := 0.0, 0.0
	for _, t := range ts { // the median, counting each dollar traded
		usual = t.price
		if seen += t.volume; seen >= total/2 {
			break
		}
	}
	for i := range pairs {
		x, err := strconv.ParseFloat(pairs[i].PriceUSD, 64)
		pairs[i].mispriced = err != nil || x > usual*offPrice || x < usual/offPrice
	}
}

// Quote is a token's current price from its most liquid pool.
type Quote struct {
	Address  string  `json:"address"`
	Chain    string  `json:"chain"`
	Symbol   string  `json:"symbol"`
	Name     string  `json:"name"`
	PriceUSD float64 `json:"priceUsd"`
}

func (s *Service) Quote(ctx context.Context, address string) (*Quote, error) {
	pairs, err := s.pairs(ctx, strings.TrimSpace(address))
	if err != nil {
		return nil, err
	}
	m := pairs[0]
	q := &Quote{Address: m.BaseToken.Address, Chain: m.ChainID, Symbol: m.BaseToken.Symbol, Name: m.BaseToken.Name}
	q.PriceUSD, _ = strconv.ParseFloat(m.PriceUSD, 64)
	return q, nil
}

func (s *Service) Report(ctx context.Context, address string) (*Report, error) {
	address = strings.TrimSpace(address)
	pairs, err := s.pairs(ctx, address)
	if err != nil {
		return nil, err
	}
	main := pairs[0]
	ch := chains[main.ChainID]
	rep := &Report{
		Address: main.BaseToken.Address, Chain: main.ChainID, ChainLabel: ch.label, Name: main.BaseToken.Name, Symbol: main.BaseToken.Symbol,
		FetchedAt: time.Now().UTC(), MarketCap: main.MarketCap, FDV: main.FDV, Liquidity: main.Liquidity.USD,
		Buys24h: main.Txns.H24.Buys, Sells24h: main.Txns.H24.Sells, Pairs: len(pairs), DexID: main.DexID,
		PairAddress: main.PairAddress, PairURL: main.URL, Change: map[string]float64{},
	}
	rep.PriceUSD, _ = strconv.ParseFloat(main.PriceUSD, 64)
	for k, v := range main.PriceChange {
		rep.Change[k] = v / 100
	}
	oldest := int64(0)
	poolIDs := map[string]bool{}
	for _, p := range pairs {
		if !p.mispriced { // its dollar figures are as wrong as its price
			rep.TotalLiq += sellable(p)
			rep.Volume24h += p.Volume.H24
		}
		poolIDs[strings.ToLower(p.PairAddress)] = true
		if p.PairCreated > 0 && (oldest == 0 || p.PairCreated < oldest) {
			oldest = p.PairCreated
		}
	}
	if oldest > 0 {
		rep.Launched = time.UnixMilli(oldest).UTC()
		rep.AgeDays = time.Since(rep.Launched).Hours() / 24
	}

	s.identity(ctx, rep)
	if err := s.security(ctx, rep, ch.goplus, poolIDs); err != nil {
		rep.ContractUnchecked = true
		rep.missed("The coin's rules and its owners", "The security service didn't answer or doesn't know this coin yet. Whether someone can make more coins, stop you selling, tax you or freeze you is unknown, and so is who holds the supply. Check again before trusting this report.")
		slog.Warn("coin contract check", "coin", rep.Address, "err", err)
	}
	s.checkPool(ctx, rep, main, ch.gecko)
	if h, err := s.history(ctx, ch.gecko, main.PairAddress, rep.AgeDays, rep.PriceUSD); err == nil {
		rep.History = h
	} else {
		slog.Warn("coin price history", "coin", rep.Address, "err", err)
	}
	s.risk(ctx, rep)
	rep.noHistory()
	assess(rep)
	return rep, nil
}

// ---------------------------------------------------------------- GoPlus

func str(m map[string]any, k string) string {
	switch v := m[k].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

func status(m map[string]any, k string) bool { return statusText(m, k) == "1" }

// statusText is a Solana permission's "1" (active), "0" (revoked) or ""
// (GoPlus didn't say, which is not the same as revoked).
func statusText(m map[string]any, k string) string {
	sub, _ := m[k].(map[string]any)
	return str(sub, "status")
}

func num(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

// rateLimited is GoPlus's code for too many requests.
const rateLimited = 4029

func (s *Service) security(ctx context.Context, rep *Report, chainID string, poolIDs map[string]bool) error {
	var u string
	if chainID == "solana" {
		u = "https://api.gopluslabs.io/api/v1/solana/token_security?contract_addresses=" + rep.Address
	} else {
		u = fmt.Sprintf("https://api.gopluslabs.io/api/v1/token_security/%s?contract_addresses=%s", chainID, strings.ToLower(rep.Address))
	}
	var r struct {
		Code   int                       `json:"code"`
		Result map[string]map[string]any `json:"result"`
	}
	// GoPlus reports its own rate limit as HTTP 200 with another code.
	for try := 0; ; try++ {
		if err := s.getJSON(ctx, u, &r); err != nil {
			return err
		}
		if r.Code != rateLimited || try == 2 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.retryAfter):
		}
	}
	var g map[string]any
	for _, v := range r.Result {
		g = v
	}
	if len(g) == 0 {
		if r.Code != 1 {
			return fmt.Errorf("GoPlus answered with code %d", r.Code)
		}
		return errors.New("token not in GoPlus yet")
	}
	if n := num(str(g, "holder_count")); n > 0 {
		rep.HolderCount = int(n)
	}
	if hs, ok := g["holders"].([]any); ok {
		for _, h := range hs {
			hm, _ := h.(map[string]any)
			addr := str(hm, "address")
			if addr == "" {
				addr = str(hm, "account")
			}
			ho := Holder{Address: addr, Percent: num(str(hm, "percent")), Tag: str(hm, "tag")}
			if math.IsNaN(ho.Percent) {
				continue
			}
			if v, ok := hm["is_locked"].(float64); ok && v == 1 {
				ho.Locked = true
			}
			ta := strings.ToLower(str(hm, "token_account"))
			ho.IsPool = poolIDs[strings.ToLower(addr)] || poolIDs[ta] || strings.Contains(strings.ToLower(ho.Tag), "pool") ||
				strings.Contains(strings.ToLower(ho.Tag), "uniswap") || strings.Contains(strings.ToLower(ho.Tag), "raydium")
			rep.Holders = append(rep.Holders, ho)
		}
	}
	sort.Slice(rep.Holders, func(i, j int) bool { return rep.Holders[i].Percent > rep.Holders[j].Percent })
	for _, h := range rep.Holders {
		if h.IsPool || h.Locked || isBurn(h.Address) {
			continue
		}
		if rep.wallets == 0 {
			rep.Top1 = h.Percent
		}
		if rep.wallets < 10 {
			rep.Top10 += h.Percent
			rep.wallets++
		}
	}
	// The list has room for ten, pools included. Any wallet it leaves out holds
	// no more than the smallest one on it.
	rep.top10Most = rep.Top10
	if n := len(rep.Holders); n > 0 {
		rep.top10Most += float64(10-rep.wallets) * rep.Holders[n-1].Percent
	}
	rep.goplusPool(g)
	if len(rep.Holders) > 15 {
		rep.Holders = rep.Holders[:15]
	}

	add := func(level, title, detail string) {
		rep.Flags = append(rep.Flags, Flag{Level: level, Area: "Contract", Title: title, Detail: detail})
	}
	if chainID == "solana" {
		rep.solanaRules(g, add)
	} else {
		rep.evmRules(g, add)
	}
	return nil
}

func isBurn(a string) bool {
	a = strings.ToLower(a)
	return a == "0x0000000000000000000000000000000000000000" || a == "0x000000000000000000000000000000000000dead" ||
		strings.HasPrefix(a, "1111111111111111111111111111")
}

// --------------------------------------------------------- GeckoTerminal

func (s *Service) history(ctx context.Context, network, pool string, ageDays, price float64) (*History, error) {
	tf, limit := "day", 1000
	if ageDays > 0 && ageDays < 21 {
		tf, limit = "hour", 1000
	}
	var r struct {
		Data struct {
			Attributes struct {
				OHLCV [][]float64 `json:"ohlcv_list"`
			} `json:"attributes"`
		} `json:"data"`
	}
	u := fmt.Sprintf("https://api.geckoterminal.com/api/v2/networks/%s/pools/%s/ohlcv/%s?limit=%d&currency=usd", network, url.PathEscape(pool), tf, limit)
	if err := s.getJSON(ctx, u, &r); err != nil {
		return nil, err
	}
	rows := r.Data.Attributes.OHLCV
	if len(rows) < 3 {
		return nil, errors.New("too few candles")
	}
	h := &History{Interval: tf}
	for i := len(rows) - 1; i >= 0; i-- { // API is newest first
		x := rows[i]
		if len(x) < 6 || x[4] <= 0 {
			continue
		}
		h.Candles = append(h.Candles, Candle{Time: int64(x[0]), Open: x[1], High: x[2], Low: x[3], Close: x[4], Volume: x[5]})
	}
	n := len(h.Candles)
	if n < 3 {
		return nil, errors.New("too few candles")
	}
	perDay := 1.0
	if tf == "hour" {
		perDay = 24
	}
	// Hours or days without a trade have no candle, so periods are measured
	// by the clock, never by counting candles.
	span := float64(h.Candles[n-1].Time-h.Candles[0].Time) / 86400
	if span <= 0 {
		return nil, errors.New("candles out of order")
	}
	h.WindowDays = span + 1/perDay
	last := h.Candles[n-1].Close
	if price > 0 {
		last = price
	}
	ret := func(days float64) *float64 {
		since := h.Candles[n-1].Time - int64(days*86400)
		// The price then is the last trade at or before that time.
		k := sort.Search(n, func(i int) bool { return h.Candles[i].Time > since }) - 1
		if k < 0 {
			return nil
		}
		v := last/h.Candles[k].Close - 1
		return &v
	}
	h.Return7d, h.Return30d = ret(7), ret(30)
	h.ReturnAll = last/h.Candles[0].Close - 1
	peak, mdd := 0.0, 0.0
	var rets []float64
	for i, c := range h.Candles {
		h.High = math.Max(h.High, c.High)
		peak = math.Max(peak, c.Close)
		mdd = math.Min(mdd, c.Close/peak-1)
		if i > 0 {
			rets = append(rets, math.Log(c.Close/h.Candles[i-1].Close))
		}
	}
	h.MaxDrawdown = mdd
	if h.High > 0 {
		h.FromHigh = last/h.High - 1
	}
	if len(rets) > 2 {
		m, v := 0.0, 0.0
		for _, x := range rets {
			m += x
		}
		m /= float64(len(rets))
		for _, x := range rets {
			v += (x - m) * (x - m)
		}
		sd := math.Sqrt(v / float64(len(rets)-1))
		dailySD := sd * math.Sqrt(float64(len(rets))/span)
		h.AnnualizedVol = dailySD * math.Sqrt(365)
		h.TypicalDayMove = dailySD * 0.8
	}
	return h, nil
}

// classifySearch orders search results and marks likely copycats and fakes.
func classifySearch(out []SearchResult, elsewhere map[string]Listing) []SearchResult {
	// The leader of each ticker: the best-ranked CoinGecko listing (it records
	// the official contract address), otherwise the most liquid token that has
	// existed for at least a month, which others are compared with but which
	// is never called the original. Reported liquidity can be faked, so
	// brand-new tokens claiming huge liquidity don't lead.
	established := func(r SearchResult) bool { return r.AgeDays >= 30 }
	type lead struct {
		addr   string
		liq    float64
		listed *Listing
	}
	leaders := map[string]*lead{}
	for _, r := range out {
		sym := strings.ToUpper(r.Symbol)
		l := leaders[sym]
		switch {
		case r.Listing != nil && (l == nil || l.listed == nil || r.Listing.better(*l.listed) ||
			(!l.listed.better(*r.Listing) && r.Liquidity > l.liq)):
			leaders[sym] = &lead{r.Address, r.Liquidity, r.Listing}
		case r.Listing == nil && established(r) && (l == nil || (l.listed == nil && r.Liquidity > l.liq)):
			leaders[sym] = &lead{r.Address, r.Liquidity, nil}
		}
	}
	// Real coins that live on another blockchain: every token here using
	// their ticker or name is a lookalike.
	tickers := slices.Sorted(maps.Keys(elsewhere)) // a fixed order, so labels don't change between searches
	away := func(r SearchResult) *Listing {
		for _, sym := range tickers {
			l := elsewhere[sym]
			if l.ID == "" || r.Listing != nil {
				continue
			}
			name := strings.ToLower(l.Name)
			if strings.EqualFold(r.Symbol, sym) || strings.EqualFold(r.Symbol, l.Name) ||
				(len(name) >= 4 && strings.Contains(strings.ToLower(r.Name), name)) {
				return &l
			}
		}
		return nil
	}
	for i := range out {
		r := &out[i]
		l := leaders[strings.ToUpper(r.Symbol)]
		if a := away(*r); a != nil {
			r.Warning = fmt.Sprintf("Not the real %s: CoinGecko's %s (%s, #%d) isn't on Solana, Ethereum or Base, so this is a lookalike", a.Symbol, a.Symbol, a.Name, a.Rank)
			continue
		}
		switch {
		case l != nil && r.Address == l.addr:
			r.Original = r.Listing != nil
			switch {
			case r.Original:
			case r.unchecked:
				r.Warning = "CoinGecko's listings couldn't be checked, so this may be a copycat. Verify the address on the project's official site"
			default:
				r.Warning = "Not listed on CoinGecko, so nothing confirms it's the real one. Verify the address on the project's official site"
			}
		case r.AgeDays < 7 && r.Liquidity > 1_000_000 && r.Listing == nil:
			r.Warning = "Brand-new token reporting huge liquidity: very likely fake. Verify the address on the project's official site"
		case l != nil && l.listed != nil && r.Listing != nil:
			r.Warning = fmt.Sprintf("A different project with the same ticker (CoinGecko lists the bigger one as %s)", l.listed.Name)
		case l != nil && l.listed != nil:
			r.Warning = fmt.Sprintf("Not the CoinGecko-listed %s (%s): likely a copycat", strings.ToUpper(r.Symbol), l.listed.Name)
		case l != nil && r.Liquidity < l.liq/20:
			r.Warning = "Same name as a larger, older token: likely a copycat"
		case l != nil && r.Liquidity > l.liq:
			r.Warning = "An older token uses this name: make sure this is the address you want"
		case l != nil:
			r.Warning = "Another, larger token uses this name: make sure this is the address you want"
		case r.AgeDays < 7:
			r.Warning = "Launched in the last week"
		case r.Liquidity < 50000:
			r.Warning = "Very little liquidity"
		}
	}
	// Originals first, then other listed coins by CoinGecko rank, then
	// established tokens by liquidity, then the rest.
	tier := func(r SearchResult) int {
		switch {
		case r.Original:
			return 0
		case r.Listing != nil:
			return 1
		case established(r):
			return 2
		}
		return 3
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if ta, tb := tier(a), tier(b); ta != tb {
			return ta < tb
		}
		if a.Listing != nil && b.Listing != nil && (a.Listing.better(*b.Listing) || b.Listing.better(*a.Listing)) {
			return a.Listing.better(*b.Listing)
		}
		return a.Liquidity > b.Liquidity
	})
	return out
}
