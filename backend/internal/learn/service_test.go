package learn

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sodiq/financial-market/backend/internal/engine"
	"github.com/sodiq/financial-market/backend/internal/market"
	"github.com/sodiq/financial-market/backend/internal/store"
)

func TestServiceSuggestAnswerUndo(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	u, err := st.CreateAccount(ctx, store.Signup{Email: "learner@example.com", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Now()
	svc := &Service{Store: st, Now: func() time.Time { return clock }}

	// Five visits to Solana, a day apart, and none of them on the watchlist.
	for i := range 5 {
		clock = time.Now().Add(-time.Duration(5-i) * 24 * time.Hour)
		if err := svc.Record(ctx, u.ID, "visit", "sol-usd"); err != nil {
			t.Fatal(err)
		}
		// A refresh within 30 minutes isn't another visit.
		if err := svc.Record(ctx, u.ID, "visit", "SOL-USD"); err != nil {
			t.Fatal(err)
		}
	}
	clock = time.Now()
	evs, _ := st.Events(ctx, u.ID, time.Time{})
	if len(evs) != 5 {
		t.Fatalf("want 5 visits after de-duplication, got %d", len(evs))
	}
	if err := svc.Record(ctx, u.ID, "nonsense", "x"); err == nil {
		t.Fatal("an unknown event kind was accepted")
	}

	sh, err := svc.Current(ctx, u.ID)
	if err != nil || sh == nil || sh.Kind != KindAdd || sh.Subject != "SOL-USD" {
		t.Fatalf("want an add suggestion, got %+v %v", sh, err)
	}
	again, _ := svc.Current(ctx, u.ID)
	if again == nil || again.ID != sh.ID {
		t.Fatalf("the waiting suggestion should be shown again, got %+v", again)
	}

	if _, err := svc.Answer(ctx, u.ID, sh.ID, "yes"); err != nil {
		t.Fatal(err)
	}
	wl, _ := st.Watchlist(ctx, u.ID)
	if !slices.Contains(wl, "SOL-USD") {
		t.Fatalf("yes should add to the watchlist: %v", wl)
	}
	if next, _ := svc.Current(ctx, u.ID); next != nil {
		t.Fatalf("one suggestion a day, got another: %+v", next)
	}
	if _, err := svc.Answer(ctx, u.ID, sh.ID, "yes"); err == nil {
		t.Fatal("answering twice was accepted")
	}
	if _, err := svc.Answer(ctx, u.ID, sh.ID, "undo"); err != nil {
		t.Fatal(err)
	}
	wl, _ = st.Watchlist(ctx, u.ID)
	if slices.Contains(wl, "SOL-USD") {
		t.Fatalf("undo should remove it again: %v", wl)
	}

	// Another person can't answer it.
	other, _ := st.CreateAccount(ctx, store.Signup{Email: "other@example.com", PasswordHash: "x"})
	if _, err := svc.Answer(ctx, other.ID, sh.ID, "again"); err == nil {
		t.Fatal("someone else answered this person's suggestion")
	}

	o, err := svc.Overview(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Asked) != 1 || o.Asked[0].Answer != "undone" || o.Events != 5 {
		t.Fatalf("overview: %+v", o)
	}

	// Pausing stops recording and suggestions; forgetting clears the history.
	if err := svc.SetPrefs(ctx, u.ID, store.LearnPrefs{Paused: true, Muted: []string{"token", "bogus"}}); err != nil {
		t.Fatal(err)
	}
	_ = svc.Record(ctx, u.ID, "visit", "NVDA")
	if evs, _ := st.Events(ctx, u.ID, time.Time{}); len(evs) != 5 {
		t.Fatal("recorded while paused")
	}
	p, _ := st.LearnPrefs(ctx, u.ID)
	if !p.Paused || !slices.Equal(p.Muted, []string{"token"}) {
		t.Fatalf("prefs: %+v", p)
	}
	if err := svc.Forget(ctx, u.ID, "all"); err != nil {
		t.Fatal(err)
	}
	o, _ = svc.Overview(ctx, u.ID)
	if len(o.Asked) != 0 || o.Events != 0 || len(o.Muted) != 0 {
		t.Fatalf("forget all left things behind: %+v", o)
	}
}

func TestServiceHorizonUndoRestoresUnset(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	u, _ := st.CreateAccount(ctx, store.Signup{Email: "views@example.com", PasswordHash: "x"})
	svc := &Service{Store: st}
	// Identical events within 30 minutes count once, so space them out.
	for i := range 10 {
		if _, err := st.AddEvent(ctx, u.ID, "view", "1w", time.Now().Add(-time.Duration(i+2)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	sh, err := svc.Current(ctx, u.ID)
	if err != nil || sh == nil || sh.Kind != KindHorizon {
		t.Fatalf("want a horizon suggestion, got %+v %v", sh, err)
	}
	if _, err := svc.Answer(ctx, u.ID, sh.ID, "yes"); err != nil {
		t.Fatal(err)
	}
	p, _ := st.Profile(ctx, u.ID)
	if p.Horizon != "1w" {
		t.Fatalf("horizon not set: %q", p.Horizon)
	}
	if _, err := svc.Answer(ctx, u.ID, sh.ID, "undo"); err != nil {
		t.Fatal(err)
	}
	p, _ = st.Profile(ctx, u.ID)
	if p.Horizon != "" {
		t.Fatalf("undo should restore the unset horizon, got %q", p.Horizon)
	}
}

func TestServiceReminders(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	u, _ := st.CreateAccount(ctx, store.Signup{Email: "trader@example.com", PasswordHash: "x"})
	svc := &Service{Store: st}
	addr := "7GCihgDB8fe6KNjn2MYtkzZcRjQy3t9GHdC8uHYmW2hr"
	for i, exit := range []float64{1.2, 1.1, 0.8, 1.05} {
		stop := 0.95
		p := store.Position{Symbol: addr[:40] + string(rune('a'+i)), Kind: "token", Name: "T", OpenedAt: "2026-10-06", Entry: 1, Quantity: 100, Stop: &stop, FeeRate: 0.01, FeeOpen: 1}
		if err := st.AddPosition(ctx, u.ID, &p); err != nil {
			t.Fatal(err)
		}
		if err := st.ClosePosition(ctx, u.ID, p.ID, "2026-10-12", exit); err != nil {
			t.Fatal(err)
		}
	}
	set, err := svc.Reminders(ctx, u.ID, addr)
	if err != nil || set.Class != "token" || len(set.Items) != 2 || set.GapPct < 0.15 {
		t.Fatalf("reminders: %+v %v", set, err)
	}
	if err := svc.AnswerReminder(ctx, u.ID, "token", "muted", set.Items[0].Title); err != nil {
		t.Fatal(err)
	}
	set, _ = svc.Reminders(ctx, u.ID, addr)
	if !set.Muted || len(set.Items) != 0 {
		t.Fatalf("muted class still shows reminders: %+v", set)
	}
	if set, _ := svc.Reminders(ctx, u.ID, "NVDA"); set.Muted || set.Class != "stock" {
		t.Fatalf("muting tokens shouldn't mute stocks: %+v", set)
	}
}

func TestServiceLevelYesAndUndo(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	u, _ := st.CreateAccount(ctx, store.Signup{Email: "level@example.com", PasswordHash: "x"})
	svc := &Service{Store: st}
	if err := svc.Record(ctx, u.ID, "page", "nowhere"); err == nil {
		t.Error("an unknown page was recorded")
	}
	for i := range 4 {
		if _, err := st.AddEvent(ctx, u.ID, "page", "replay", time.Now().Add(-time.Duration(i+1)*26*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	sh, err := svc.Current(ctx, u.ID)
	if err != nil || sh == nil || sh.Kind != KindLevel {
		t.Fatalf("want a level suggestion, got %+v %v", sh, err)
	}
	if _, err := svc.Answer(ctx, u.ID, sh.ID, "yes"); err != nil {
		t.Fatal(err)
	}
	p, _ := st.Profile(ctx, u.ID)
	if p.Wording != "advanced" || p.Settings().Level != "advanced" || p.Settings().Detail != "simple" {
		t.Fatalf("yes should set only the wording: %q %+v", p.Wording, p.Settings())
	}
	if _, err := svc.Answer(ctx, u.ID, sh.ID, "undo"); err != nil {
		t.Fatal(err)
	}
	if p, _ = st.Profile(ctx, u.ID); p.Wording != "" || p.Settings().Level != "beginner" {
		t.Fatalf("undo should go back to the answers: %q %s", p.Wording, p.Settings().Level)
	}
	if err := svc.Forget(ctx, u.ID, "page"); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidInputIsMarked(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	u, _ := st.CreateAccount(ctx, store.Signup{Email: "bad@example.com", PasswordHash: "x"})
	svc := &Service{Store: st}
	decide := func(call string, stop float64) error {
		_, err := svc.DecideRound(ctx, u.ID, 1, call, stop, 0.15)
		return err
	}
	for name, c := range map[string]struct {
		err  error
		text string
	}{
		"event":           {svc.Record(ctx, u.ID, "x", "y"), `unknown event "x"`},
		"view":            {svc.Record(ctx, u.ID, "view", "2w"), `unknown view "2w"`},
		"page":            {svc.Record(ctx, u.ID, "page", "p"), `unknown page "p"`},
		"subject":         {svc.Record(ctx, u.ID, "visit", " "), "subject required (64 characters at most)"},
		"forget":          {svc.Forget(ctx, u.ID, "x"), `unknown thing to forget "x"`},
		"class":           {svc.AnswerReminder(ctx, u.ID, "x", "noted", ""), `unknown class "x"`},
		"reminder answer": {svc.AnswerReminder(ctx, u.ID, "token", "x", ""), ErrAnswer.Error()},
		"call":            {decide("maybe", 0.08), "call must be buy or skip"},
		"stop":            {decide("buy", 0.9), "stop must be 1–50% and target 1–200%"},
	} {
		if !errors.Is(c.err, ErrInvalid) || c.err.Error() != c.text {
			t.Errorf("%s: %v", name, c.err)
		}
	}
	if err := svc.AnswerReminder(ctx, u.ID, "token", "x", ""); !errors.Is(err, ErrAnswer) {
		t.Error("a bad reminder answer should still match ErrAnswer")
	}
	if err := decide("buy", 0.08); !errors.Is(err, ErrPractice) || errors.Is(err, ErrInvalid) {
		t.Errorf("no such round: %v", err)
	}
	gone, cancel := context.WithCancel(ctx)
	cancel()
	for _, err := range []error{svc.Record(gone, u.ID, "visit", "NVDA"), svc.SetPrefs(gone, u.ID, store.LearnPrefs{}), svc.Forget(gone, u.ID, "all"), svc.AnswerReminder(gone, u.ID, "token", "noted", "")} {
		if err == nil || errors.Is(err, ErrInvalid) {
			t.Errorf("a database failure must not match ErrInvalid: %v", err)
		}
	}
}

func TestSuggestionsAtOnce(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	u, _ := st.CreateAccount(ctx, store.Signup{Email: "tabs@example.com", PasswordHash: "x"})
	svc := &Service{Store: st}
	for i := range 10 {
		if _, err := st.AddEvent(ctx, u.ID, "view", "1w", time.Now().Add(-time.Duration(i+2)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	each := func(f func()) {
		var wg sync.WaitGroup
		for range 4 {
			wg.Add(1)
			go func() { defer wg.Done(); f() }()
		}
		wg.Wait()
	}
	each(func() { _, _ = svc.Current(ctx, u.ID) })
	rows, err := st.Suggestions(ctx, u.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("four pages at once should make one suggestion, got %d (%v)", len(rows), err)
	}
	each(func() { _, _ = svc.Answer(ctx, u.ID, rows[0].ID, "yes") })
	if _, err := svc.Answer(ctx, u.ID, rows[0].ID, "undo"); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.Profile(ctx, u.ID); p.Horizon != "" {
		t.Errorf("undo after a double yes should restore the unset horizon, got %q", p.Horizon)
	}
}

func TestSamplesUseOnlyWhatWasKnown(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	u, _ := st.CreateAccount(ctx, store.Signup{Email: "samples@example.com", PasswordHash: "x"})
	// A flat history, then a 30% crash on the day of the trade.
	bars := walk(300, 1)
	for i := range bars {
		bars[i].Close = 100 + float64(i%2)
	}
	open := bars[299].Date
	bars[299].Close = 70
	svc := &Service{Store: st, Bars: func(context.Context, string) (*market.Series, error) { return &market.Series{Bars: bars}, nil }}
	add := func(stop *float64, signal, edge string) {
		p := store.Position{Symbol: "NVDA", Kind: "asset", OpenedAt: open, Entry: 100, Quantity: 1, Stop: stop, Signal: signal, Edge: edge}
		if err := st.AddPosition(ctx, u.ID, &p); err != nil {
			t.Fatal(err)
		}
		if err := st.ClosePosition(ctx, u.ID, p.ID, open, 110); err != nil {
			t.Fatal(err)
		}
	}
	add(f(105), "", "untested") // the stop was raised above the entry to lock in the gain
	add(nil, "Next month: BUY", "tested")
	ss, err := svc.Samples(ctx, u.ID)
	if err != nil || len(ss) != 2 {
		t.Fatalf("%+v %v", ss, err)
	}
	a := ss[0].Answers
	if a["bigdown"] || a["dip"] {
		t.Errorf("the crash after the buy leaked into the setup: %v", a)
	}
	if a["nostop"] {
		t.Error("a raised stop was counted as no stop")
	}
	if _, known := a["applean"]; known {
		t.Error("without a signal, whether the app said buy isn't known")
	}
	if v, known := a["apptested"]; !known || v {
		t.Errorf("an untested trade should answer no to a tested buy: %v", a)
	}
	if b := ss[1].Answers; !b["nostop"] || !b["applean"] || !b["apptested"] {
		t.Errorf("no stop, tested buy: %v", b)
	}
}

func TestEdgeNeedsATestedBuy(t *testing.T) {
	st := store.OpenTest(t)
	ctx := context.Background()
	rep := &engine.Report{Method: engine.Method, Symbol: "NVDA", Class: "equity", AsOf: "2026-01-02", GeneratedAt: time.Now(), Horizons: []engine.HorizonForecast{
		{Key: "1w", Label: "Next week", Bars: 5, TargetDate: "2026-01-09", Available: true, Signal: "SELL", Status: "validated"},
		{Key: "1m", Label: "Next month", Bars: 21, TargetDate: "2026-02-02", Available: true, Signal: "BUY", Status: "validated"}}}
	if err := st.SaveReport(ctx, rep); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Store: st}
	today := time.Now()
	day := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }
	for _, c := range []struct{ signal, opened, want string }{
		{"Next month: BUY", day(0), "tested"},
		{"Next month: BUY", "", "tested"},
		{"Next week: SELL", day(0), "untested"},
		{"Next week: BUY", day(0), "untested"},   // the browser's word isn't enough
		{"Next month: HOLD", day(0), "untested"}, // not a buy when they saw it
		{"", day(0), ""},                         // nothing says the trade was made on it
		{"Next year: BUY", day(0), ""},           // no such horizon
		{"Next month: BUY", day(-1), ""},         // the analysis came after that day
		{"Next month: BUY", day(1), ""},
	} {
		if got := svc.Edge(ctx, "asset", "NVDA", c.signal, c.opened); got != c.want {
			t.Errorf("Edge(%q, opened %q) = %q, want %q", c.signal, c.opened, got, c.want)
		}
	}
	if got := svc.Edge(ctx, "token", "NVDA", "Next month: BUY", ""); got != "untested" {
		t.Errorf("tokens never have a tested forecast, got %q", got)
	}
	// Once the gate no longer passes, no later trade can say tested, but one
	// entered for a day before that still goes by the analysis of its time.
	later := *rep
	later.GeneratedAt = today.AddDate(0, 0, 2)
	later.Horizons = []engine.HorizonForecast{{Key: "1m", Label: "Next month", Bars: 21, TargetDate: "2026-02-02", Available: true, Signal: "NO EDGE", Status: "no_edge"}}
	if err := st.SaveReport(ctx, &later); err != nil {
		t.Fatal(err)
	}
	svc.Now = func() time.Time { return today.AddDate(0, 0, 3) }
	for opened, want := range map[string]string{day(3): "untested", day(1): "tested"} {
		if got := svc.Edge(ctx, "asset", "NVDA", "Next month: BUY", opened); got != want {
			t.Errorf("opened %s: %q, want %q", opened, got, want)
		}
	}
	svc.Now = func() time.Time { return today.AddDate(0, 0, 9) }
	if got := svc.Edge(ctx, "asset", "NVDA", "Next month: BUY", ""); got != "" {
		t.Errorf("an old analysis says nothing about today, got %q", got)
	}
}
