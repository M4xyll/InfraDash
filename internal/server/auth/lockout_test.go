package auth

import (
	"testing"
	"time"
)

func TestLockDurationSchedule(t *testing.T) {
	cases := map[int]time.Duration{
		0: 0, 1: 0, 4: 0,
		5: 15 * time.Minute,
		6: 0, 9: 0,
		10:  30 * time.Minute,
		15:  time.Hour,
		20:  2 * time.Hour,
		25:  4 * time.Hour,
		30:  8 * time.Hour,
		35:  16 * time.Hour,
		40:  24 * time.Hour, // 32 h capped
		45:  24 * time.Hour,
		500: 24 * time.Hour,
	}
	for failures, want := range cases {
		if got := lockDuration(failures); got != want {
			t.Errorf("lockDuration(%d) = %v, want %v", failures, got, want)
		}
	}
}

func TestIsLocked(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	future, past := now.Add(time.Minute), now.Add(-time.Minute)
	if isLocked(nil, now) || isLocked(&past, now) || !isLocked(&future, now) || isLocked(&now, now) {
		t.Fatal("isLocked returned an unexpected value")
	}
}

func TestAttemptCounter(t *testing.T) {
	c := newAttemptCounter(time.Minute)
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	for i := 1; i <= 3; i++ {
		if n := c.Fail("s1", now); n != i {
			t.Fatalf("attempt %d counted as %d", i, n)
		}
	}
	if n := c.Fail("s2", now); n != 1 {
		t.Fatalf("keys must be independent, got %d", n)
	}
	// Expired counters start over.
	if n := c.Fail("s1", now.Add(2*time.Minute)); n != 1 {
		t.Fatalf("expired counter not reset, got %d", n)
	}
	c.Reset("s1")
	if n := c.Fail("s1", now); n != 1 {
		t.Fatalf("reset counter continued at %d", n)
	}
	c.Sweep(now.Add(time.Hour))
	if len(c.m) != 0 {
		t.Fatalf("sweep left %d entries", len(c.m))
	}
}
