package ipam_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"github.com/infradash/infradash/internal/server/auth/authtest"
)

// concurrent runs fns in parallel through bearer clients and returns the
// HTTP statuses they received.
func concurrent(t *testing.T, h *harness, reqs []func(c *authtest.Client) *authtest.Response) map[int]int {
	t.Helper()
	token := authtest.InsertAPIToken(t, h.pool, h.me.User.ID, "api", []string{"ipam:read", "ipam:write"})
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		start    = make(chan struct{})
		statuses = map[int]int{}
	)
	for _, req := range reqs {
		wg.Go(func() {
			c := &authtest.Client{T: t, Handler: h.h, Bearer: token}
			<-start
			res := req(c)
			mu.Lock()
			statuses[res.Status]++
			mu.Unlock()
			if res.Status >= 500 {
				t.Errorf("server error %d: %s", res.Status, res.Body)
			}
		})
	}
	close(start)
	wg.Wait()
	return statuses
}

func TestConcurrentManualCreateAndAllocate(t *testing.T) {
	h := newHarness(t)
	sub := h.createSubnet(map[string]any{"cidr": "10.70.0.0/24"})
	var reqs []func(c *authtest.Client) *authtest.Response
	for i := 1; i <= 20; i++ {
		addr := fmt.Sprintf("10.70.0.%d", i)
		reqs = append(reqs,
			func(c *authtest.Client) *authtest.Response {
				return c.Do(http.MethodPost, "/api/v1/ipam/addresses", map[string]any{"address": addr, "status": "reserved"})
			},
			func(c *authtest.Client) *authtest.Response {
				return c.Do(http.MethodPost, "/api/v1/ipam/subnets/"+sub.ID+"/allocate", map[string]any{"status": "reserved"})
			})
	}
	statuses := concurrent(t, h, reqs)
	// Every allocation succeeds (it skips taken addresses); a manual creation
	// fails with 409 only when an allocation took its address first.
	var rows, distinct int
	h.scalar(&rows, `SELECT count(*) FROM ip_addresses`)
	h.scalar(&distinct, `SELECT count(DISTINCT address) FROM ip_addresses`)
	if rows != statuses[http.StatusCreated] || rows != distinct || statuses[http.StatusCreated]+statuses[http.StatusConflict] != 40 {
		t.Fatalf("statuses %v, rows %d, distinct %d", statuses, rows, distinct)
	}
	if statuses[http.StatusCreated] < 20 {
		t.Fatalf("allocations must never fail in a mostly empty subnet: %v", statuses)
	}
}

func TestConcurrentPrimaryChanges(t *testing.T) {
	h := newHarness(t)
	web := h.server("web")
	h.createSubnet(map[string]any{"cidr": "10.80.0.0/24"})
	var ids []string
	for i := 1; i <= 12; i++ {
		ip := h.createAddress(map[string]any{"address": fmt.Sprintf("10.80.0.%d", i), "status": "assigned", "asset_id": web})
		ids = append(ids, ip.ID)
	}
	var reqs []func(c *authtest.Client) *authtest.Response
	for _, id := range ids {
		reqs = append(reqs, func(c *authtest.Client) *authtest.Response {
			return c.Do(http.MethodPatch, "/api/v1/ipam/addresses/"+id, map[string]any{"is_primary": true})
		})
	}
	for i := 13; i <= 20; i++ {
		addr := fmt.Sprintf("10.80.0.%d", i)
		reqs = append(reqs, func(c *authtest.Client) *authtest.Response {
			return c.Do(http.MethodPost, "/api/v1/ipam/addresses",
				map[string]any{"address": addr, "status": "assigned", "asset_id": web, "is_primary": true})
		})
	}
	statuses := concurrent(t, h, reqs)
	// Same asset everywhere: the per-asset lock serialises them, none may fail.
	if statuses[http.StatusOK] != 12 || statuses[http.StatusCreated] != 8 {
		t.Fatalf("statuses %v", statuses)
	}
	var primaries int
	h.scalar(&primaries, `SELECT count(*) FROM ip_addresses WHERE asset_id = $1 AND is_primary`, web)
	if primaries != 1 {
		t.Fatalf("%d primary addresses after concurrent changes (statuses %v)", primaries, statuses)
	}
}

func TestConcurrentSubnetChangesKeepLinksConsistent(t *testing.T) {
	h := newHarness(t)
	h.createSubnet(map[string]any{"cidr": "10.90.0.0/16"})
	var reqs []func(c *authtest.Client) *authtest.Response
	for i := range 8 {
		cidr := fmt.Sprintf("10.90.%d.0/24", i)
		reqs = append(reqs, func(c *authtest.Client) *authtest.Response {
			return c.Do(http.MethodPost, "/api/v1/ipam/subnets", map[string]any{"cidr": cidr})
		})
		for j := 1; j <= 4; j++ {
			addr := fmt.Sprintf("10.90.%d.%d", i, j)
			reqs = append(reqs, func(c *authtest.Client) *authtest.Response {
				return c.Do(http.MethodPost, "/api/v1/ipam/addresses", map[string]any{"address": addr, "status": "reserved"})
			})
		}
	}
	statuses := concurrent(t, h, reqs)
	if statuses[http.StatusCreated] != len(reqs) {
		t.Fatalf("statuses %v", statuses)
	}
	var wrong int
	h.scalar(&wrong, `
		SELECT count(*) FROM ip_addresses a
		 WHERE a.subnet_id IS DISTINCT FROM (
		       SELECT s.id FROM ip_subnets s WHERE s.cidr >>= a.address ORDER BY masklen(s.cidr) DESC LIMIT 1)`)
	if wrong != 0 {
		t.Fatalf("%d addresses are not linked to their most specific subnet", wrong)
	}
}
