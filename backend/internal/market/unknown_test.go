package market

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type failing struct {
	name string
	err  error
}

func (f failing) Name() string                                   { return f.name }
func (f failing) Fetch(context.Context, string) (*Series, error) { return nil, f.err }

// failingMain is the main provider, which can also top a history up.
type failingMain struct{ failing }

func (f failingMain) FetchRecent(context.Context, string, time.Time) (*Series, error) {
	return nil, f.err
}

// Only a provider's own "no such symbol" makes a symbol unknown. Trouble reaching
// them must never do so.
func TestUnknownSymbol(t *testing.T) {
	down := errors.New("connection refused")
	for name, c := range map[string]struct {
		symbol       string
		first, other error
		unknown      bool
	}{
		"nobody knows it":                     {"ZZZQQQ", ErrNotFound, ErrNotFound, true},
		"the main one doesn't, another fails": {"ZZZQQQ", ErrNotFound, down, true},
		"a coin the main one doesn't list":    {"NEWCOIN-USD", ErrNotFound, down, false},
		"a coin nobody lists":                 {"NEWCOIN-USD", ErrNotFound, ErrNotFound, true},
		"the main one fails":                  {"AAPL", down, ErrNotFound, false},
		"all fail":                            {"AAPL", down, down, false},
		"asked too often":                     {"AAPL", ErrRateLimited, ErrNotFound, false},
	} {
		cache, _ := NewDiskCache(t.TempDir())
		s := NewServiceWithProviders(cache, time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)),
			failingMain{failing{"yahoo", c.first}}, failing{"nasdaq", c.other})
		if _, err := s.Series(context.Background(), c.symbol, false); err == nil || errors.Is(err, ErrUnknownSymbol) != c.unknown {
			t.Errorf("%s: %v", name, err)
		}
	}
}
