package ipmi

import (
	"os"
	"strconv"
	"testing"
	"time"
)

// TestFakeBMCServe exposes the fake BMC so that independent clients
// (ipmitool, FreeIPMI) can be pointed at it. That cross-checks the fake BMC —
// and therefore the client it validates — for cipher suite 17, which
// ipmi_sim does not implement. Skipped unless configured:
//
//	INFRADASH_IPMI_FAKE_SERVE=0.0.0.0:16624 INFRADASH_IPMI_FAKE_SERVE_SECONDS=120 \
//	  go test -run TestFakeBMCServe ./pkg/ipmi/
//	ipmitool -I lanplus -H <host> -p 16624 -U admin -P s3cret-pass -L USER -C 17 dcmi power reading
func TestFakeBMCServe(t *testing.T) {
	addr := os.Getenv("INFRADASH_IPMI_FAKE_SERVE")
	if addr == "" {
		t.Skip("INFRADASH_IPMI_FAKE_SERVE not set")
	}
	secs, _ := strconv.Atoi(os.Getenv("INFRADASH_IPMI_FAKE_SERVE_SECONDS"))
	if secs <= 0 {
		secs = 60
	}
	b := startFakeBMCOn(t, addr, defaultFakeOptions())
	t.Logf("fake BMC listening on %s for %ds (user %q)", b.addr(), secs, b.opts.user)
	time.Sleep(time.Duration(secs) * time.Second)
	packets, reqs, replies, closes := b.snapshot()
	t.Logf("received %d datagrams; served %d in-session requests, %d replies, %d Close Session",
		packets, len(reqs), replies, closes)
}
