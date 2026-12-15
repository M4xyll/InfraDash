package demo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/infradash/infradash/internal/installer/steps"
	"github.com/infradash/infradash/pkg/protocol"
)

const (
	binarySize = 11<<20 + 337<<10 // ~11.3 MiB, like a stripped static Go binary
	chunkSize  = 64 << 10
	// Simulated link speed oscillates around ~7 MB/s.
	baseBytesPerSec = 7_000_000
)

// transport is an in-memory InfraDash server.
type transport struct {
	st     *state
	arch   string
	binary []byte
	sum    [32]byte
}

func newTransport(st *state, arch string) (*transport, error) {
	// Deterministic pseudo-random content: realistic size, stable checksum.
	rng := rand.New(rand.NewChaCha8([32]byte{'i', 'n', 'f', 'r', 'a', 'd', 'a', 's', 'h'}))
	bin := make([]byte, binarySize)
	for i := 0; i < len(bin); i += 8 {
		v := rng.Uint64()
		for j := 0; j < 8 && i+j < len(bin); j++ {
			bin[i+j] = byte(v >> (8 * j))
		}
	}
	return &transport{st: st, arch: arch, binary: bin, sum: sha256.Sum256(bin)}, nil
}

// RoundTrip implements http.RoundTripper.
func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	if err := sleepCtx(ctx, t.st.scaled(time.Duration(35+rand.IntN(40))*time.Millisecond)); err != nil {
		return nil, err
	}
	switch path := req.URL.Path; {
	case path == steps.PathVersion:
		body := fmt.Sprintf(`{"version":%q,"protocol_version":%d}`, AgentVersion, protocol.Version)
		return t.respond(req, http.StatusOK, strings.NewReader(body), int64(len(body))), nil
	case path == protocol.PathDownload+"/checksums.txt":
		var b strings.Builder
		for _, arch := range []string{"amd64", "arm64"} {
			for _, bin := range []string{"infradash-agent", "infradash-installer"} {
				sum := t.sum
				if arch != t.arch || bin != "infradash-agent" {
					sum = sha256.Sum256([]byte(arch + bin))
				}
				fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(sum[:]), steps.ArtifactName("linux", arch, bin))
			}
		}
		return t.respond(req, http.StatusOK, strings.NewReader(b.String()), int64(b.Len())), nil
	case path == protocol.PathDownload+"/linux/"+t.arch+"/infradash-agent":
		data := t.binary
		if t.st.failNow("checksum") {
			// Simulate a corrupted mirror: one flipped byte.
			data = bytes.Clone(t.binary)
			data[len(data)/2] ^= 0xff
		}
		return t.respond(req, http.StatusOK, &throttled{ctx: ctx, r: bytes.NewReader(data), st: t.st, start: time.Now()}, int64(len(data))), nil
	}
	return t.respond(req, http.StatusNotFound, strings.NewReader("not found"), 9), nil
}

func (t *transport) respond(req *http.Request, code int, body io.Reader, size int64) *http.Response {
	h := http.Header{}
	h.Set("Date", t.st.clock.Now().UTC().Format(http.TimeFormat))
	h.Set("Content-Length", fmt.Sprint(size))
	return &http.Response{
		Status: fmt.Sprintf("%d %s", code, http.StatusText(code)), StatusCode: code,
		Proto: "HTTP/2.0", ProtoMajor: 2,
		Header: h, Body: io.NopCloser(body), ContentLength: size, Request: req,
	}
}

// throttled paces reads to simulate a real link with a varying throughput.
type throttled struct {
	ctx   context.Context
	r     io.Reader
	st    *state
	start time.Time
}

func (t *throttled) Read(p []byte) (int, error) {
	if len(p) > chunkSize {
		p = p[:chunkSize]
	}
	n, err := t.r.Read(p)
	if n > 0 {
		phase := time.Since(t.start).Seconds()
		rate := baseBytesPerSec * (1 + 0.35*math.Sin(phase*2.1) + 0.1*rand.Float64())
		rate *= t.st.cfg.Speed
		if werr := sleepCtx(t.ctx, time.Duration(float64(n)/rate*float64(time.Second))); werr != nil {
			return n, werr
		}
	}
	return n, err
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
