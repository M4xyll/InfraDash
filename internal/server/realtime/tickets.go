package realtime

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/infradash/infradash/internal/server/identity"
	"github.com/infradash/infradash/internal/server/secrets"
)

const (
	// ticketTTL is the validity of a WebSocket ticket.
	ticketTTL = 30 * time.Second
	// ticketLength is the number of base62 characters of a ticket (~256 bits).
	ticketLength = 43
	// maxPendingTickets bounds memory if a client floods the ticket endpoint.
	maxPendingTickets = 10_000
	// ticketJanitorInterval is how often expired tickets are purged.
	ticketJanitorInterval = 15 * time.Second
)

// errTooManyTickets is returned when maxPendingTickets unexpired tickets exist.
var errTooManyTickets = errors.New("realtime: too many pending tickets")

type ticketEntry struct {
	principal *identity.Principal // private snapshot taken at issue time
	expiresAt time.Time
}

// ticketStore keeps single-use tickets in memory. Tickets are indexed by their
// SHA-256 so lookups never compare secret material directly.
type ticketStore struct {
	ttl time.Duration
	max int
	now func() time.Time

	mu      sync.Mutex
	entries map[string]ticketEntry
}

func newTicketStore(ttl time.Duration, max int, now func() time.Time) *ticketStore {
	return &ticketStore{ttl: ttl, max: max, now: now, entries: map[string]ticketEntry{}}
}

// issue creates a ticket bound to a snapshot of p.
func (s *ticketStore) issue(p *identity.Principal) (string, time.Time, error) {
	if p == nil {
		return "", time.Time{}, errors.New("realtime: nil principal")
	}
	ticket, err := secrets.RandomString(ticketLength)
	if err != nil {
		return "", time.Time{}, err
	}
	now := s.now()
	expiresAt := now.Add(s.ttl)

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.entries) >= s.max {
		s.purgeLocked(now)
		if len(s.entries) >= s.max {
			return "", time.Time{}, errTooManyTickets
		}
	}
	s.entries[ticketKey(ticket)] = ticketEntry{principal: snapshotPrincipal(p), expiresAt: expiresAt}
	return ticket, expiresAt, nil
}

// redeem consumes a ticket. It succeeds at most once per ticket and only
// before expiry; the returned principal is the issue-time snapshot.
func (s *ticketStore) redeem(ticket string) (*identity.Principal, bool) {
	if len(ticket) != ticketLength {
		return nil, false
	}
	key := ticketKey(ticket)
	s.mu.Lock()
	e, ok := s.entries[key]
	if ok {
		delete(s.entries, key)
	}
	s.mu.Unlock()
	if !ok || !s.now().Before(e.expiresAt) {
		return nil, false
	}
	return e.principal, true
}

// purge removes expired tickets and returns how many were removed.
func (s *ticketStore) purge() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.purgeLocked(s.now())
}

func (s *ticketStore) purgeLocked(now time.Time) int {
	n := 0
	for k, e := range s.entries {
		if !now.Before(e.expiresAt) {
			delete(s.entries, k)
			n++
		}
	}
	return n
}

func (s *ticketStore) pending() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}

// run purges expired tickets periodically until ctx is cancelled.
func (s *ticketStore) run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.purge()
		}
	}
}

func ticketKey(ticket string) string {
	return string(secrets.HashToken(ticket))
}

// snapshotPrincipal deep-copies p so later mutations of the caller's
// principal cannot change what the WebSocket is allowed to receive.
func snapshotPrincipal(p *identity.Principal) *identity.Principal {
	c := *p
	c.Permissions = slices.Clone(p.Permissions)
	return &c
}
