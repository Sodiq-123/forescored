package token

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// How a pool prices trades decides what can be said about a sale.
type poolKind string

const (
	kindFormula poolKind = "formula" // constant product: the two sides alone set the price of every trade
	kindRanges  poolKind = "ranges"  // concentrated liquidity: each provider covers a price range of their own
	kindUnknown poolKind = "unknown"
)

func kindOf(p dsPair) poolKind {
	for _, l := range p.Labels {
		switch strings.ToUpper(l) {
		case "V2", "CPMM":
			return kindFormula
		case "V3", "V4", "CLMM", "DLMM", "WP":
			return kindRanges
		}
	}
	// These carry no label on DexScreener.
	if p.ChainID == "solana" && len(p.Labels) == 0 && (p.DexID == "pumpswap" || p.DexID == "raydium") {
		return kindFormula
	}
	return kindUnknown
}

// knownMoney are the coins whose own value isn't in doubt, by address: a name
// can be copied. A pool against anything else can claim any dollar figure.
var knownMoney = map[string]string{
	"so11111111111111111111111111111111111111112":  "SOL",
	"epjfwdd5aufqssqem2qn1xzybapc8g4weggkzwytdt1v": "USDC",
	"es9vmfrzacermjfrf4h2fyd4kconky11mcce8benwnyb": "USDT",
	"0x0000000000000000000000000000000000000000":   "ETH",
	"0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2":   "WETH",
	"0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48":   "USDC",
	"0xdac17f958d2ee523a2206206994597c13d831ec7":   "USDT",
	"0x6b175474e89094c44da98b954eedeac495271d0f":   "DAI",
	"0x2260fac5e5542a773aa44fbcfedf7c193bc2c599":   "WBTC",
	"0x4200000000000000000000000000000000000006":   "WETH",
	"0x833589fcd6edb6e08f4c7c32d4f71b54bda02913":   "USDC",
	"0xcbb7c0000ab88b473b1f5afd9ef808440eed33bf":   "cbBTC",
}

// quoteMoney is the dollar value of the side of the pool a seller is paid from
// (0 if unknown). It counts the pool's other coin only: a pool can be deep in
// the token itself and hold next to nothing to pay a seller with.
func quoteMoney(p dsPair) float64 {
	price, native := num(p.PriceUSD), num(p.PriceNative)
	if !(price > 0) || !(native > 0) || p.Liquidity.Quote <= 0 {
		return 0
	}
	return p.Liquidity.Quote * price / native
}

// sellable is a pool's size counting the coin itself only up to the money that
// could pay for it: a pool quoted at $800M can hold $2 of anything else.
func sellable(p dsPair) float64 {
	if m := quoteMoney(p); m > 0 {
		return math.Min(p.Liquidity.USD, 2*m)
	}
	return p.Liquidity.USD
}

// sellSizes are the example sales shown, in dollars.
var sellSizes = []float64{100, 1_000, 10_000}

// Impact estimates what sales of a few sizes would fetch in the largest pool.
type Impact struct {
	Dex   string  `json:"dex"`
	Money float64 `json:"money"` // dollars a seller can be paid from
	Tax   float64 `json:"tax"`   // sell tax taken off first, as a share
	Sells []Sell  `json:"sells"`
}

type Sell struct {
	USD  float64 `json:"usd"`  // worth of the coins at the quoted price
	Gets float64 `json:"gets"` // what they would fetch
	Lost float64 `json:"lost"` // share of the worth lost, tax included
}

// impactOf uses the constant-product rule: selling x dollars' worth into a
// pool that can pay out m returns m·x/(m+x). The pool's own fee is left out.
// On 31 December 2026 it matched live quotes from ten such Solana pools to
// within 0.1 points for $1,000 and 2 points for $10,000. On two concentrated
// pools it was about six times out, so those get no estimate.
func impactOf(p dsPair, tax float64) *Impact {
	m := quoteMoney(p)
	if kindOf(p) != kindFormula || m <= 0 {
		return nil
	}
	// The two sides of such a pool are always worth the same. If they aren't,
	// the figures are stale or it isn't that kind of pool after all.
	if r := p.Liquidity.Base * num(p.PriceUSD) / m; !(r > 0.9 && r < 1.1) {
		return nil
	}
	im := &Impact{Dex: p.DexID, Money: m, Tax: tax}
	for _, usd := range sellSizes {
		x := usd * (1 - tax)
		gets := m * x / (m + x)
		im.Sells = append(im.Sells, Sell{USD: usd, Gets: gets, Lost: 1 - gets/usd})
	}
	return im
}

// agree reports whether two sources put a pool's size within a factor of two.
func agree(a, b float64) bool { return a > 0 && b > 0 && a < 2*b && b < 2*a }

// checkPool confirms the main pool's money with a second source and works out
// what a sale would fetch. Anything it can't confirm goes on the list of gaps.
func (s *Service) checkPool(ctx context.Context, rep *Report, main dsPair, network string) {
	rep.Exit = quoteMoney(main)
	rep.PoolRanges = kindOf(main) == kindRanges || rep.poolType == kindRanges
	if main.PairCreated > 0 {
		rep.PoolDays = time.Since(time.UnixMilli(main.PairCreated)).Hours() / 24
	}
	if main.Liquidity.USD <= 0 {
		rep.missed("How much money is in the pool", "DexScreener gives no figure for the main pool. Don't assume you could sell.")
		return
	}
	quote := strings.TrimSpace(main.QuoteToken.Symbol)
	switch _, known := knownMoney[strings.ToLower(main.QuoteToken.Address)]; {
	case !known:
		rep.missed("Whether the money in the pool is real", fmt.Sprintf("The main pool trades against %s, a coin whose own value we don't check. Its %s could be worth much less than it says.", orUnknown(quote), usd(main.Liquidity.USD)))
		return
	case rep.Exit <= 0:
		rep.missed("How much a seller could be paid", "DexScreener doesn't say how much of the pool is the coin itself and how much is money to pay sellers with.")
		return
	}
	second, source := rep.poolUSD, "GoPlus"
	if second <= 0 {
		source = "GeckoTerminal"
		second = s.geckoPool(ctx, network, main.PairAddress)
	}
	switch {
	case second <= 0:
		rep.missed("Whether the pool's money is really there", fmt.Sprintf("Only DexScreener reports it (%s). No second source answered, and a single figure can be wrong or faked.", usd(main.Liquidity.USD)))
	case !agree(second, main.Liquidity.USD):
		rep.missed("How much money is in the pool", fmt.Sprintf("DexScreener says %s and %s says %s. We can't tell which is right.", usd(main.Liquidity.USD), source, usd(second)))
	default:
		rep.LiquidityChecked = true
	}
	if rep.LiquidityChecked || second <= 0 {
		rep.Impact = impactOf(main, rep.sellTax)
	}
	if rep.Impact == nil {
		detail := fmt.Sprintf("We couldn't tell how the main pool prices a sale. All we can say is that it holds %s of %s, the most that every seller together could take out.", usd(rep.Exit), quote)
		if rep.PoolRanges {
			detail = fmt.Sprintf("The main pool spreads its money unevenly over prices, and we can't see how. A sale could cost less than in an ordinary pool of that size, or far more. All we can say is that it holds %s of %s, the most that every seller together could take out.", usd(rep.Exit), quote)
		}
		rep.never("What a sale would do to the price", detail)
	}
}

func orUnknown(symbol string) string {
	if symbol == "" {
		return "an unnamed coin"
	}
	return symbol
}

// geckoPool is GeckoTerminal's figure for a pool, 0 if it has none.
func (s *Service) geckoPool(ctx context.Context, network, pool string) float64 {
	var r struct {
		Data struct {
			Attributes struct {
				Reserve string `json:"reserve_in_usd"`
			} `json:"attributes"`
		} `json:"data"`
	}
	if err := s.getJSON(ctx, fmt.Sprintf("https://api.geckoterminal.com/api/v2/networks/%s/pools/%s", network, url.PathEscape(pool)), &r); err != nil {
		return 0
	}
	v, err := strconv.ParseFloat(r.Data.Attributes.Reserve, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0
	}
	return v
}

// goplusPool reads what GoPlus knows of the main pool: its size, how it works
// and, on Solana, the share of its pool tokens burned.
func (r *Report) goplusPool(g map[string]any) {
	pools, _ := g["dex"].([]any)
	for _, x := range pools {
		m, _ := x.(map[string]any)
		id := str(m, "id")
		if id == "" {
			id = str(m, "pair")
		}
		if id == "" || !strings.EqualFold(id, r.PairAddress) {
			continue
		}
		switch str(m, "type") + str(m, "liquidity_type") {
		case "Standard":
			r.poolType, r.poolUSD = kindFormula, positive(num(str(m, "tvl")))
			if b := num(str(m, "burn_percent")); !math.IsNaN(b) {
				burned := b / 100
				r.LPLocked = &burned
			}
		case "Concentrated":
			r.poolType, r.poolUSD = kindRanges, positive(num(str(m, "tvl")))
		case "UniV2":
			// GoPlus counts one side of these pools. Its figure for the
			// concentrated kinds isn't a dollar value at all.
			r.poolType, r.poolUSD = kindFormula, 2*positive(num(str(m, "liquidity")))
		case "UniV3", "UniV4":
			r.poolType = kindRanges
		}
		return
	}
}

func positive(x float64) float64 {
	if x > 0 {
		return x
	}
	return 0
}
