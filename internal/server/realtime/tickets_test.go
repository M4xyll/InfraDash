package realtime

import (
	"sync"
	"testing"
	"time"

	"github.com/infradash/infradash/internal/server/identity"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newTestClock() *fakeClock { return &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)} }

func TestTicketSingleUse(t *testing.T) {
	clock := newTestClock()
	s := newTicketStore(ticketTTL, 100, clock.now)
	p := &identity.Principal{UserID: "u1", Permissions: []string{identity.PermAssetsRead}}

	ticket, exp, err := s.issue(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(ticket) != ticketLength || !exp.Equal(clock.now().Add(ticketTTL)) {
		t.Fatalf("ticket %q expires %v", ticket, exp)
	}
	got, ok := s.redeem(ticket)
	if !ok || got.UserID != "u1" {
		t.Fatalf("first redeem failed: %v %v", got, ok)
	}
	if _, ok := s.redeem(ticket); ok {
		t.Fatal("ticket redeemed twice")
	}
}

func TestTicketExpiry(t *testing.T) {
	clock := newTestClock()
	s := newTicketStore(ticketTTL, 100, clock.now)
	p := &identity.Principal{UserID: "u1"}

	fresh, _, _ := s.issue(p)
	stale, _, _ := s.issue(p)
	clock.advance(ticketTTL - time.Millisecond)
	if _, ok := s.redeem(fresh); !ok {
		t.Fatal("ticket must be valid just before expiry")
	}
	clock.advance(time.Millisecond)
	if _, ok := s.redeem(stale); ok {
		t.Fatal("expired ticket accepted")
	}

	_, _, _ = s.issue(p)
	clock.advance(ticketTTL)
	if n := s.purge(); n != 1 || s.pending() != 0 {
		t.Fatalf("purge removed %d, %d pending", n, s.pending())
	}
}

func TestTicketRejectsGarbage(t *testing.T) {
	s := newTicketStore(ticketTTL, 100, time.Now)
	for _, bad := range []string{"", "short", string(make([]byte, ticketLength))} {
		if _, ok := s.redeem(bad); ok {
			t.Fatalf("garbage ticket %q accepted", bad)
		}
	}
}

func TestTicketSnapshot(t *testing.T) {
	s := newTicketStore(ticketTTL, 100, time.Now)
	p := &identity.Principal{UserID: "u1", Permissions: []string{identity.PermAssetsRead}}
	ticket, _, _ := s.issue(p)
	p.Permissions[0] = identity.PermAll // caller mutates its principal afterwards
	p.UserID = "u2"
	got, ok := s.redeem(ticket)
	if !ok || got.UserID != "u1" || got.Permissions[0] != identity.PermAssetsRead {
		t.Fatalf("snapshot was mutated: %+v", got)
	}
}

func TestTicketCap(t *testing.T) {
	clock := newTestClock()
	s := newTicketStore(ticketTTL, 2, clock.now)
	p := &identity.Principal{UserID: "u1"}
	for range 2 {
		if _, _, err := s.issue(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.issue(p); err != errTooManyTickets {
		t.Fatalf("expected errTooManyTickets, got %v", err)
	}
	clock.advance(ticketTTL)
	if _, _, err := s.issue(p); err != nil {
		t.Fatalf("expired tickets must be purged to make room: %v", err)
	}
	if _, _, err := s.issue(nil); err == nil {
		t.Fatal("nil principal accepted")
	}
}
