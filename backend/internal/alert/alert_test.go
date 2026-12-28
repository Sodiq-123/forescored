package alert

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFailedAlertIsSentLater(t *testing.T) {
	var logged strings.Builder
	n := New("secret-token", "1", "http://app", store.OpenTest(t), slog.New(slog.NewTextHandler(&logged, nil)))
	down, delivered := true, 0
	n.http = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		if down {
			return nil, errors.New("network down")
		}
		delivered++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}
	rows := []tracker.DriftRow{{Symbol: "AAPL", Horizon: "1w"}}
	n.Drift(context.Background(), rows)
	down = false
	n.Drift(context.Background(), rows)
	n.Drift(context.Background(), rows)
	if delivered != 1 {
		t.Errorf("delivered %d times, want once after the failure", delivered)
	}
	if strings.Contains(logged.String(), "secret-token") {
		t.Error("the bot token reached the log")
	}
}
