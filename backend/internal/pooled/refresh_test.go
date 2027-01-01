package pooled

import (
	"context"
	"testing"
	"time"
)

// A daily run that comes due while the server's first training is still going
// must wait for it, or that day's forecasts are made without the new models.
func TestRefreshWaitsForARunningTraining(t *testing.T) {
	old := waitTick
	waitTick = time.Millisecond
	defer func() { waitTick = old }()

	tr := &Trainer{dir: map[string]*DirModel{}, warn: map[string]*WarnModel{}}
	tr.setProg(func(p *Progress) { p.Running = true })
	done := make(chan error, 1)
	go func() { done <- tr.Refresh(context.Background(), time.Hour) }()
	select {
	case err := <-done:
		t.Fatalf("returned while training was running: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	tr.mu.Lock()
	tr.dir["stocks/1d"] = &DirModel{TrainedAt: time.Now()}
	tr.warn["stocks/1d"] = &WarnModel{}
	tr.prog.Running = false
	tr.mu.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting after training finished")
	}

	tr.setProg(func(p *Progress) { p.Running = true })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := tr.Refresh(ctx, time.Hour); err == nil {
		t.Fatal("a cancelled wait should return an error")
	}
}
