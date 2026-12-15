package seed

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"sync"
	"time"
)

// The simulators stand in for the services the TCP/HTTP monitors check.
// Each answers on the loopback "mirror" of the asset's public address
// (127.b.c.d for a.b.c.d, see Monitor.SimAddr), so the server's checks run
// for real against the same host and the monitors page moves on its own.
// Flapping services fail on their schedule: HTTP answers 502 (the proxy
// lost its upstream, as the history records), a TCP service stops
// listening (connection refused).

// simGroup is one listening address and the monitors that target it.
type simGroup struct {
	addr     string
	scheme   string // tcp|http|https
	monitors []*Monitor
}

// simGroups groups the simulated monitors by address (HTTP wins over TCP
// when both target the same address: an HTTP server accepts TCP checks).
func simGroups(p *Plan) []*simGroup {
	by := map[string]*simGroup{}
	for i := range p.Monitors {
		m := &p.Monitors[i]
		if m.Sim == SimNone || m.SimAddr == "" {
			continue
		}
		g := by[m.SimAddr]
		if g == nil {
			g = &simGroup{addr: m.SimAddr, scheme: m.Sim}
			by[m.SimAddr] = g
		}
		if m.Sim != SimTCP {
			g.scheme = m.Sim
		}
		g.monitors = append(g.monitors, m)
	}
	out := make([]*simGroup, 0, len(by))
	for _, g := range by {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].addr < out[j].addr })
	return out
}

// RunSimulators serves every simulated service until ctx ends. Addresses
// that cannot be bound are reported and skipped (their monitors go down).
func RunSimulators(ctx context.Context, p *Plan, logf func(string, ...any)) {
	var wg sync.WaitGroup
	for _, g := range simGroups(p) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if g.scheme == SimTCP {
				err = g.serveTCP(ctx)
			} else {
				err = g.serveHTTP(ctx)
			}
			if err != nil && ctx.Err() == nil {
				logf("simulator %s (%s): %v", g.addr, g.scheme, err)
			}
		}()
	}
	n := len(simGroups(p))
	logf("  %d simulated services listening on loopback mirror addresses", n)
	wg.Wait()
}

// flapping reports whether any monitor of the group is in a failing phase.
func (g *simGroup) flapping(t time.Time) bool {
	for _, m := range g.monitors {
		if m.Flap.DownAt(t) {
			return true
		}
	}
	return false
}

// serveTCP accepts connections, closing the listener while flapping.
func (g *simGroup) serveTCP(ctx context.Context) error {
	for ctx.Err() == nil {
		if g.flapping(time.Now()) {
			if err := sleepCtx(ctx, time.Second); err != nil {
				return nil
			}
			continue
		}
		ln, err := net.Listen("tcp", g.addr)
		if err != nil {
			return err
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				go func() {
					_ = c.SetDeadline(time.Now().Add(2 * time.Second))
					_, _ = c.Write([]byte(g.banner()))
					time.Sleep(50 * time.Millisecond)
					_ = c.Close()
				}()
			}
		}()
		for ctx.Err() == nil && !g.flapping(time.Now()) {
			_ = sleepCtx(ctx, time.Second)
		}
		_ = ln.Close()
		<-done
	}
	return nil
}

// banner is a plausible greeting for the port.
func (g *simGroup) banner() string {
	_, port, _ := net.SplitHostPort(g.addr)
	switch port {
	case "22", "2222":
		return "SSH-2.0-OpenSSH_9.2p1 Debian-2+deb12u3\r\n"
	case "25", "2525", "587":
		return "220 mail.acme.example ESMTP Postfix\r\n"
	case "6379":
		return "-NOAUTH Authentication required.\r\n"
	default:
		return ""
	}
}

func (g *simGroup) serveHTTP(ctx context.Context) error {
	mux := http.NewServeMux()
	for _, m := range g.monitors {
		if m.Sim == SimTCP {
			continue
		}
		path := m.SimPath
		if path == "" {
			path = "/"
		}
		mux.HandleFunc(path, g.handler(m, path))
	}
	srv := &http.Server{Addr: g.addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	ln, err := net.Listen("tcp", g.addr)
	if err != nil {
		return err
	}
	if g.scheme == SimHTTPS {
		cert, err := selfSigned(g.addr)
		if err != nil {
			_ = ln.Close()
			return err
		}
		ln = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (g *simGroup) handler(m *Monitor, path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		now := time.Now()
		if m.Flap.DownAt(now) {
			http.Error(w, "502 Bad Gateway", http.StatusBadGateway)
			return
		}
		// Answer about as fast as the real service would.
		time.Sleep(time.Duration(min(m.latencyAt(now), 1500) * float64(time.Millisecond)))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Server", "nginx")
		fmt.Fprintf(w, "<!doctype html><html><head><title>%s</title></head><body><h1>%s</h1><p>status: ok</p></body></html>\n",
			m.Name, m.Keyword)
	}
}

// selfSigned makes an in-memory certificate for the listening IP (the
// monitors are created with verify_tls off, like many internal checks).
func selfSigned(addr string) (tls.Certificate, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return tls.Certificate{}, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "infradash-seed simulator"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(30 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		tmpl.IPAddresses = []net.IP{ip.AsSlice()}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
