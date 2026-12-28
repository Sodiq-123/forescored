package pooled

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"
)

// S&P 500 membership history (every ticker that has been in the index since
// 1996 with its start and end dates), maintained at github.com/fja05680/sp500.
const sp500URL = "https://raw.githubusercontent.com/fja05680/sp500/master/S%26P%20500%20Ticker%20Intervals.csv"

// Membership maps a Yahoo symbol to the date ranges it was in the index.
type Membership map[string][][2]string

func fetchSP500(ctx context.Context) (Membership, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sp500URL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sp500 membership: http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseSP500(string(body))
}

// parseSP500 finds the columns by name: the file has gained one before.
func parseSP500(body string) (Membership, error) {
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil || len(rows) < 100 {
		return nil, fmt.Errorf("sp500 membership: bad csv")
	}
	tick, from, to := slices.Index(rows[0], "ticker"), slices.Index(rows[0], "start_date"), slices.Index(rows[0], "end_date")
	if tick < 0 || from < 0 || to < 0 {
		return nil, fmt.Errorf("sp500 membership: unexpected columns %q", rows[0])
	}
	m := Membership{}
	for _, r := range rows[1:] {
		sym, start, end := strings.TrimSpace(r[tick]), strings.TrimSpace(r[from]), strings.TrimSpace(r[to])
		if sym == "" || start == "" {
			continue
		}
		for _, d := range []string{start, end} {
			if _, err := time.Parse(time.DateOnly, d); d != "" && err != nil {
				return nil, fmt.Errorf("sp500 membership: %s has a date %q", sym, d)
			}
		}
		sym = strings.ReplaceAll(strings.ToUpper(sym), ".", "-")
		m[sym] = append(m[sym], [2]string{start, end})
	}
	return m, nil
}

// sp500Membership downloads the list, falling back to the copy saved at the
// last successful training.
func (t *Trainer) sp500Membership(ctx context.Context) (Membership, error) {
	m, err := fetchSP500(ctx)
	if err == nil {
		if t.Models != nil {
			t.save(ctx, "sp500-membership", "meta", time.Now().UTC(), m)
		}
		return m, nil
	}
	if t.Models != nil {
		if all, lerr := t.Models.LoadModels(ctx); lerr == nil {
			for _, b := range all["meta"] {
				var saved Membership
				if json.Unmarshal(b, &saved) == nil && len(saved) > 100 {
					t.Log.Warn("sp500 membership download failed; using saved copy", "err", err)
					return saved, nil
				}
			}
		}
	}
	return nil, err
}

// symbolsSince lists tickers that were members at any time on or after date,
// sorted: training rows follow this order, so it must not vary between runs.
func (m Membership) symbolsSince(date string) []string {
	var out []string
	for sym, ivs := range m {
		for _, iv := range ivs {
			if iv[1] == "" || iv[1] >= date {
				out = append(out, sym)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// intervalsFor returns membership ranges that the price history actually
// covers. A range starting well before the history does is dropped: the
// ticker was most likely reused by a different company.
func (m Membership) intervalsFor(sym, firstBar string) [][2]string {
	var out [][2]string
	for _, iv := range m[sym] {
		if firstBar > addDaysStr(iv[0], 30) {
			if iv[1] != "" && iv[1] < firstBar {
				continue
			}
			// Partially covered: only trust it from the first bar if the
			// history began within a year of joining (late data, same firm).
			if firstBar > addDaysStr(iv[0], 365) {
				continue
			}
			iv[0] = firstBar
		}
		out = append(out, iv)
	}
	return out
}

// SP500 returns the point-in-time S&P 500 membership (downloaded, or the
// copy saved at the last training).
func (t *Trainer) SP500(ctx context.Context) (Membership, error) { return t.sp500Membership(ctx) }

// SymbolsSince lists tickers that were members at any time on or after date.
func (m Membership) SymbolsSince(date string) []string { return m.symbolsSince(date) }

// MemberOn reports whether sym was in the index on date.
func (m Membership) MemberOn(sym, date string) bool {
	for _, iv := range m[sym] {
		if iv[0] <= date && (iv[1] == "" || iv[1] >= date) {
			return true
		}
	}
	return false
}

// maxMemberPrice is above any price an S&P 500 stock has traded at.
const maxMemberPrice = 1e6

// WrongCompany reports whether a price history can't be the index member's own.
// Tickers are reused: Yahoo's PARA is now a company whose split-adjusted price
// fell from $80 million to $2, not Paramount. No member has cost a million
// dollars, or risen or fallen tenfold in a day, so either while a member gives
// it away. One such day swamps the average of 500 stocks.
func WrongCompany(dates []string, closes []float64, member func(date string) bool) bool {
	for i, c := range closes {
		if !member(dates[i]) {
			continue
		}
		if c > maxMemberPrice {
			return true
		}
		if i > 0 && (c > 10*closes[i-1] || c < closes[i-1]/10) {
			return true
		}
	}
	return false
}
