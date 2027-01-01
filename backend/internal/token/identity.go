package token

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"
)

func rankText(l *Listing) string {
	if l.Rank > 0 {
		return fmt.Sprintf(" (#%d by market cap)", l.Rank)
	}
	return ""
}

// What a report says of a coin's identity.
const (
	original         = "original"          // CoinGecko lists this address, and no bigger coin shares the ticker
	differentProject = "different_project" // listed, but a bigger coin uses the same ticker
	listedOnly       = "listed"            // listed; we couldn't compare it with others of its ticker
	lookalike        = "lookalike"
	unlisted         = "unlisted"
	identityUnknown  = "unknown"
)

// identity checks whether this address is the coin people mean by its
// ticker, using CoinGecko's record of official contract addresses.
func (s *Service) identity(ctx context.Context, rep *Report) {
	rep.Identity = identityUnknown
	who := "Whether this is the real " + strings.ToUpper(rep.Symbol)
	if s.Registry == nil {
		rep.missed(who, "This server doesn't look coins up on CoinGecko, so this may be a copycat. Check the address on the project's official site.")
		return
	}
	add := func(level, title, detail string) {
		rep.Flags = append(rep.Flags, Flag{Level: level, Area: "Identity", Title: title, Detail: detail})
	}
	unconfirmed := func(err error) {
		rep.missed(who, "CoinGecko's listings couldn't be reached, so this may be a copycat. Check the address on the project's official site.")
		slog.Warn("coin listing", "coin", rep.Address, "err", err)
	}
	own, err := s.Registry.ByAddress(ctx, rep.Address)
	if err != nil {
		unconfirmed(err)
		return
	}
	official, err := s.Registry.Official(ctx, rep.Symbol)
	if err != nil && own == nil {
		// "Not listed" would hide that this may be a copy of a listed coin.
		unconfirmed(err)
		return
	}
	sym := strings.ToUpper(rep.Symbol)
	switch {
	case own != nil && err != nil:
		rep.Identity, rep.Listing = listedOnly, own
		rep.missed("Whether a bigger coin is also called "+sym, fmt.Sprintf("CoinGecko lists this exact address as %s, but its search didn't answer, so we couldn't look for a better-known %s.", own.Name, sym))
	case own != nil && (official == nil || official.ID == own.ID || !official.better(*own)):
		rep.Identity, rep.Listing = original, own
		add("green", fmt.Sprintf("The listed %s: %s%s", sym, own.Name, rankText(own)),
			"CoinGecko records this exact contract address as the official one for this coin, so this is the token people mean by the name. A listing confirms identity, not safety.")
	case own != nil:
		rep.Identity, rep.Listing, rep.Lookalike = differentProject, own, official
		where := "on another blockchain"
		if !official.Elsewhere {
			where = fmt.Sprintf("at %s on %s", official.Address, chains[official.Chain].label)
		}
		add("amber", "A bigger coin uses the same ticker",
			fmt.Sprintf("CoinGecko lists this token as %s%s, a different project from %s%s %s. Make sure this is the one you mean.",
				own.Name, rankText(own), official.Name, rankText(official), where))
	case official != nil && official.Elsewhere:
		rep.Identity, rep.Lookalike = lookalike, official
		add("red", "Not the real "+sym,
			fmt.Sprintf("CoinGecko's %s is %s%s, which isn't on Solana, Ethereum or Base at all (it lives on its own blockchain or another network). A token on %s using this ticker or name is a lookalike, most likely made to catch people searching for the real coin.",
				sym, official.Name, rankText(official), rep.ChainLabel))
	case official != nil:
		rep.Identity, rep.Lookalike = lookalike, official
		add("red", "Not the listed "+sym,
			fmt.Sprintf("CoinGecko lists %s (%s)%s at %s on %s. This token copies the ticker at a different address. Unless you deliberately want this one, it is most likely a copycat.",
				sym, official.Name, rankText(official), official.Address, chains[official.Chain].label))
	default:
		rep.Identity = unlisted
		rep.missed(who, "CoinGecko doesn't list this address, so nothing independent ties it to the name. New coins often aren't listed yet, and copycats usually aren't either. Get the address from the project's own site or account.")
	}
}

// Brief is a one-row summary of a report for lists such as the watchlist.
type Brief struct {
	Address    string    `json:"address"`
	Chain      string    `json:"chain"`
	ChainLabel string    `json:"chainLabel"`
	Name       string    `json:"name"`
	Symbol     string    `json:"symbol"`
	PriceUSD   float64   `json:"priceUsd"`
	Change24h  float64   `json:"change24h"`
	MarketCap  float64   `json:"marketCap"`
	Liquidity  float64   `json:"liquidity"`
	Top10      float64   `json:"top10"`
	Verdict    string    `json:"verdict"`
	RiskScore  int       `json:"riskScore"`
	Reds       int       `json:"reds"`
	Ambers     int       `json:"ambers"`
	Unchecked  int       `json:"unchecked"` // checks that had no answer
	Identity   string    `json:"identity"`  // see the constants above
	Listing    *Listing  `json:"listing,omitempty"`
	CheckedAt  time.Time `json:"checkedAt"`
}

func (r *Report) Brief() Brief {
	b := Brief{Address: r.Address, Chain: r.Chain, ChainLabel: r.ChainLabel, Name: r.Name, Symbol: r.Symbol, PriceUSD: r.PriceUSD,
		Change24h: r.Change["h24"], MarketCap: firstPositive(r.MarketCap, r.FDV), Liquidity: r.TotalLiq, Top10: r.Top10,
		Verdict: r.Verdict, RiskScore: r.RiskScore, Listing: r.Listing, CheckedAt: r.FetchedAt, Identity: r.Identity}
	for _, f := range r.Flags {
		switch f.Level {
		case "red":
			b.Reds++
		case "amber":
			b.Ambers++
		}
	}
	for _, g := range r.Unchecked {
		if g.Failed {
			b.Unchecked++
		}
	}
	if b.Identity == "" { // reports saved before the field existed
		b.Identity = r.oldIdentity()
	}
	return b
}

func (r *Report) oldIdentity() string {
	switch {
	case r.Listing != nil && r.Lookalike == nil:
		return original
	case r.Listing != nil:
		return differentProject
	case r.Lookalike != nil:
		return lookalike
	}
	for _, f := range r.Flags {
		if f.Area == "Identity" && f.Title == "Not listed on CoinGecko" {
			return unlisted
		}
	}
	return identityUnknown
}

var digits = regexp.MustCompile(`[0-9][0-9.,]*%?|\$[0-9.,]+[KMB]?`)

// RedKinds returns the red flags with numbers stripped ("One wallet holds
// 27.6%" -> "One wallet holds #"), so reports can be compared over time.
func (r *Report) RedKinds() map[string]bool {
	out := map[string]bool{}
	for _, f := range r.Flags {
		if f.Level == "red" {
			t := digits.ReplaceAllString(f.Title, "#")
			if strings.HasPrefix(t, "Launched") {
				t = "Launched # days ago" // it was hours yesterday
			}
			out[t] = true
		}
	}
	return out
}
