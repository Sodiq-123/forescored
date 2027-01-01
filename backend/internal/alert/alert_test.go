package alert

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/token"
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

func TestSignalChangeReadsAsAForecast(t *testing.T) {
	var sent string
	n := New("t", "1", "http://app", store.OpenTest(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
	n.http = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}
	rep := func(signal string) *engine.Report {
		return &engine.Report{Symbol: "AAPL", Horizons: []engine.HorizonForecast{{Key: "1w", Label: "Next week", Available: true, Signal: signal, Status: "validated"}}}
	}
	n.SignalChanges(context.Background(), rep("LEAN UP"), rep("BUY"))
	if !strings.Contains(sent, "Next week: Weak lean up") || !strings.Contains(sent, "Leans up") || strings.Contains(sent, "BUY") {
		t.Errorf("sent %q", sent)
	}
}

// Three services down adds 24 to a coin's score but says nothing about the coin.
func TestUnansweredChecksAreNotNews(t *testing.T) {
	sent := 0
	n := New("t", "1", "http://app", store.OpenTest(t), slog.New(slog.NewTextHandler(io.Discard, nil)))
	n.http = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		sent++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})}
	prev := &token.Report{Address: "a", RiskScore: 8, Flags: []token.Flag{{Level: "amber", Title: "Young"}}}
	n.TokenChanges(context.Background(), prev, &token.Report{Address: "a", RiskScore: 32, Flags: prev.Flags})
	if sent != 0 {
		t.Error("alerted about checks that had no answer")
	}
	worse := append([]token.Flag{{Level: "amber", Title: "Thin"}, {Level: "amber", Title: "Few holders"}}, prev.Flags...)
	n.TokenChanges(context.Background(), prev, &token.Report{Address: "a", RiskScore: 24, Flags: worse})
	if sent != 1 {
		t.Errorf("two new warnings sent %d alerts, want 1", sent)
	}
}
