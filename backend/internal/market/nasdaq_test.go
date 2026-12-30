package market

import (
	"context"
	"testing"
	"time"
)

func TestNasdaqRestsAfterFailuresInARow(t *testing.T) {
	n := NewNasdaqPrices()
	n.answered(false)
	n.answered(false)
	n.answered(true) // an answer starts the count again
	n.answered(false)
	n.answered(false)
	if n.resting() {
		t.Fatal("two failures in a row shouldn't stop it")
	}
	n.answered(false)
	if !n.resting() {
		t.Fatal("three failures in a row should")
	}
	start := time.Now()
	if _, err := n.Fetch(context.Background(), "BHI"); err == nil || time.Since(start) > time.Second {
		t.Fatalf("a resting provider should fail at once, got %v after %v", err, time.Since(start))
	}
	n.rest = time.Now().Add(-time.Second)
	if n.resting() {
		t.Fatal("it should be asked again after the rest")
	}
}
