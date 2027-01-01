// Package alert sends Telegram messages when something needs attention:
// a trade signal appears, flips or disappears on the watchlist, live
// monitoring demotes a horizon, a journal position hits its stop or target,
// or the losing-streak circuit-breaker turns on.
package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/journal"
	"github.com/sodiq/financial-market/backend/internal/store"
	"github.com/sodiq/financial-market/backend/internal/token"
	"github.com/sodiq/financial-market/backend/internal/tracker"
)

type Notifier struct {
	Token  string
	Chat   string
	AppURL string
	Store  *store.Store
	Log    *slog.Logger
	http   *http.Client
}

// New returns nil when Telegram isn't configured; every method is nil-safe.
func New(token, chat, appURL string, st *store.Store, log *slog.Logger) *Notifier {
	if token == "" || chat == "" {
		return nil
	}
	return &Notifier{Token: token, Chat: chat, AppURL: appURL, Store: st, Log: log, http: &http.Client{Timeout: 15 * time.Second}}
}

func (n *Notifier) Enabled() bool { return n != nil }

// Send posts one HTML-formatted message.
func (n *Notifier) Send(ctx context.Context, text string) error {
	if n == nil {
		return fmt.Errorf("telegram alerts are not configured (set TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID)")
	}
	body, _ := json.Marshal(map[string]any{"chat_id": n.Chat, "text": text, "parse_mode": "HTML", "disable_web_page_preview": true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+n.Token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.http.Do(req)
	if err != nil {
		// The URL contains the bot token; don't let it reach the logs.
		return fmt.Errorf("telegram: request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Description string `json:"description"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		return fmt.Errorf("telegram: %s (%s)", resp.Status, e.Description)
	}
	return nil
}

// once sends a message unless the same key was sent within `within`.
func (n *Notifier) once(ctx context.Context, key string, within time.Duration, text string) {
	if n == nil {
		return
	}
	// Marked before sending, so two runs at once can't both send it.
	fresh, err := n.Store.MarkAlert(ctx, key, within)
	if err != nil {
		n.Log.Warn("alert not sent", "key", key, "err", err)
		return
	}
	if !fresh {
		return
	}
	if err := n.Send(ctx, text); err != nil {
		n.Log.Warn("alert not sent", "key", key, "err", err)
		// Even when ctx was cancelled mid-send, let the next check try again.
		if err := n.Store.UnmarkAlert(context.WithoutCancel(ctx), key); err != nil {
			n.Log.Warn("alert won't be retried", "key", key, "err", err)
		}
	}
}

func actionable(signal string) bool {
	return strings.Contains(signal, "BUY") || strings.Contains(signal, "SELL")
}

// SignalChanges alerts when a horizon gains, loses or flips a trade signal
// between the previous saved report and the new one.
func (n *Notifier) SignalChanges(ctx context.Context, prev, cur *engine.Report) {
	if n == nil || cur == nil {
		return
	}
	old := map[string]string{}
	if prev != nil {
		for _, h := range prev.Horizons {
			old[h.Key] = h.Signal
		}
	}
	var lines []string
	for _, h := range cur.Horizons {
		was, now := old[h.Key], h.Signal
		if !h.Available || was == now || !(actionable(was) || actionable(now)) {
			continue
		}
		if was == "" {
			was = "none"
		}
		was, now = engine.SignalText(was), engine.SignalText(now)
		lines = append(lines, fmt.Sprintf("• %s: %s → <b>%s</b> (P(up) %.0f%%, %s)", h.Label, html.EscapeString(was), html.EscapeString(now), 100*h.PUp, h.Status))
	}
	if len(lines) == 0 {
		return
	}
	text := fmt.Sprintf("📈 <b>%s</b> signal change at %.6g\n%s\n%s\n<a href=\"%s/asset/%s\">Open the full analysis</a>",
		html.EscapeString(cur.Symbol), cur.Price, strings.Join(lines, "\n"), html.EscapeString(cur.Headline), n.AppURL, cur.Symbol)
	n.once(ctx, "signal|"+cur.Symbol+"|"+cur.AsOf+"|"+strings.Join(lines, ""), 7*24*time.Hour, text)
}

var aheadWords = map[string]string{"1d": "a day", "1w": "a week", "1m": "a month", "1y": "a year"}

// Drift alerts once a month per newly drifting symbol, or class of assets, and horizon.
func (n *Notifier) Drift(ctx context.Context, rows []tracker.DriftRow) {
	for _, d := range rows {
		who := d.Symbol
		if d.Group != "" {
			who = "All " + d.Group
		}
		n.once(ctx, "drift|"+who+"|"+d.Horizon, 30*24*time.Hour, fmt.Sprintf(
			"⚠️ Live forecasts for <b>%s, %s ahead</b>, have done worse than guessing (last %d results). They no longer count as tested until that changes.",
			html.EscapeString(who), aheadWords[d.Horizon], d.N))
	}
}

// Journal alerts on stops, targets and the circuit-breaker.
func (n *Notifier) Journal(ctx context.Context, sum *journal.Summary) {
	if n == nil || sum == nil {
		return
	}
	for _, r := range sum.Open {
		name := r.Symbol
		if r.Name != "" {
			name = r.Name
		}
		id := fmt.Sprint(r.ID)
		switch {
		case r.StopHit:
			n.once(ctx, "stop|"+id, 3*24*time.Hour, fmt.Sprintf("🛑 <b>%s</b> is at %.6g, at or below your stop %.6g (P&L %+.1f%%). That's the exit you set. <a href=\"%s/journal\">Journal</a>",
				html.EscapeString(name), r.Price, *r.Stop, 100*r.PnLPct, n.AppURL))
		case r.TargetHit:
			n.once(ctx, "target|"+id, 3*24*time.Hour, fmt.Sprintf("🎯 <b>%s</b> reached your target %.6g (P&L %+.1f%%). That's the target you set. <a href=\"%s/journal\">Journal</a>",
				html.EscapeString(name), *r.Target, 100*r.PnLPct, n.AppURL))
		}
	}
	if sum.SizeMultiplier < 1 {
		n.once(ctx, "breaker", 7*24*time.Hour, fmt.Sprintf("🧯 Circuit-breaker on: %d losing trades in a row, account %.1f%% below its peak. The journal halves its sizing sums until a winning trade.",
			sum.LossStreak, -100*sum.Drawdown))
	}
}

// TokenChanges alerts when a watched token's safety picture gets worse: a new
// kind of red flag, a worse verdict, or its identity no longer checks out.
func (n *Notifier) TokenChanges(ctx context.Context, prev, cur *token.Report) {
	if n == nil || cur == nil || prev == nil {
		return
	}
	var lines []string
	old := prev.RedKinds()
	for _, f := range cur.Flags {
		if f.Level == "red" && !old[digitsKey(f.Title)] {
			lines = append(lines, "• 🔴 "+html.EscapeString(f.Title))
		}
	}
	// Warning signs only: a service that didn't answer isn't news about the coin.
	if was, now := prev.FlagScore(), cur.FlagScore(); now >= was+15 {
		lines = append(lines, fmt.Sprintf("• Warning signs %d → %d (%s)", was, now, html.EscapeString(cur.Verdict)))
	}
	if len(lines) == 0 {
		return
	}
	text := fmt.Sprintf("🪙 <b>%s</b> (%s) safety check got worse:\n%s\n<a href=\"%s/token/%s\">Open the report</a>",
		html.EscapeString(cur.Symbol), cur.ChainLabel, strings.Join(lines, "\n"), n.AppURL, cur.Address)
	n.once(ctx, "token|"+cur.Address+"|"+strings.Join(lines, ""), 3*24*time.Hour, text)
}

func digitsKey(title string) string {
	r := &token.Report{Flags: []token.Flag{{Level: "red", Title: title}}}
	for k := range r.RedKinds() {
		return k
	}
	return title
}
