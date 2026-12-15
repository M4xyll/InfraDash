package proxmox

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	testTokenID = "infradash@pve!agent"
	testSecret  = "5c8f3e2a-1b7d-4e9a-a6c3-0f2d9b8e7a61"
)

// route describes the canned answer for one API path.
type route struct {
	status  int    // default 200
	fixture string // testdata file served as body
	body    string // raw body when fixture is empty
	reason  string // custom reason phrase (written through a hijacked connection, like pveproxy does)
	header  http.Header
	hang    bool // never answer: block until the client gives up
}

// fakePVE is a TLS test server mimicking the Proxmox API: it checks the token
// header and serves fixtures keyed by path (optionally "path?query").
type fakePVE struct {
	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	routes map[string]route
	hits   map[string]int
}

func newFakePVE(t *testing.T, routes map[string]route) *fakePVE {
	t.Helper()
	f := &fakePVE{t: t, routes: routes, hits: map[string]int{}}
	f.srv = httptest.NewUnstartedServer(http.HandlerFunc(f.serve))
	// Handshake failures are expected in TLS tests: keep the output readable.
	f.srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	f.srv.StartTLS()
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakePVE) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "PVEAPIToken="+testTokenID+"="+testSecret {
		writeRaw(w, http.StatusUnauthorized, "authentication failure", `{"data":null}`, nil)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, apiPrefix)
	key := path
	if r.URL.RawQuery != "" {
		key += "?" + r.URL.RawQuery
	}
	f.mu.Lock()
	rt, ok := f.routes[key]
	if !ok {
		rt, ok = f.routes[path]
	}
	f.hits[key]++
	f.mu.Unlock()
	if !ok {
		writeRaw(w, http.StatusNotImplemented, fmt.Sprintf("Method 'GET %s' not implemented", path), `{"data":null}`, nil)
		return
	}
	if rt.hang {
		<-r.Context().Done()
		return
	}
	body := rt.body
	if rt.fixture != "" {
		b, err := os.ReadFile(filepath.Join("testdata", rt.fixture))
		if err != nil {
			f.t.Errorf("fixture %s: %v", rt.fixture, err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		body = string(b)
	}
	status := rt.status
	if status == 0 {
		status = http.StatusOK
	}
	if rt.reason != "" {
		writeRaw(w, status, rt.reason, body, rt.header)
		return
	}
	for k, v := range rt.header {
		w.Header()[k] = v
	}
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// writeRaw writes a response with a custom reason phrase, which net/http's
// ResponseWriter cannot do: pveproxy reports errors that way.
func writeRaw(w http.ResponseWriter, status int, reason, body string, header http.Header) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		w.WriteHeader(status)
		return
	}
	conn, buf, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	fmt.Fprintf(buf, "HTTP/1.1 %d %s\r\n", status, reason)
	for k, vs := range header {
		for _, v := range vs {
			fmt.Fprintf(buf, "%s: %s\r\n", k, v)
		}
	}
	fmt.Fprintf(buf, "Content-Type: application/json;charset=UTF-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", len(body), body)
	_ = buf.Flush()
}

func (f *fakePVE) hitCount(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hits[key]
}

// pinnedOptions returns options pinned to the test server certificate.
func (f *fakePVE) pinnedOptions() Options {
	return Options{
		BaseURL:           f.srv.URL,
		TokenID:           testTokenID,
		TokenSecret:       testSecret,
		FingerprintSHA256: CertificateFingerprint(f.srv.Certificate()),
	}
}

func (f *fakePVE) client(t *testing.T) *Client {
	t.Helper()
	c, err := New(f.pinnedOptions())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(c.CloseIdleConnections)
	return c
}

// clusteredRoutes serves a 3-node cluster: pve1 (local) and pve2 online, pve3 offline.
func clusteredRoutes() map[string]route {
	return map[string]route{
		"/version":                                          {fixture: "version.json"},
		"/cluster/status":                                   {fixture: "cluster_status_clustered.json"},
		"/nodes":                                            {fixture: "nodes_clustered.json"},
		"/cluster/resources?type=vm":                        {fixture: "cluster_resources_vm.json"},
		"/cluster/resources?type=storage":                   {fixture: "cluster_resources_storage.json"},
		"/nodes/pve1/status":                                {fixture: "node_status.json"},
		"/nodes/pve1/storage":                               {fixture: "node_storage_pve1.json"},
		"/nodes/pve2/storage":                               {fixture: "node_storage_pve2.json"},
		"/nodes/pve3/storage":                               {status: 595, reason: "Connection refused", body: `{"data":null}`},
		"/nodes/pve1/qemu/100/config":                       {fixture: "qemu_config_100.json"},
		"/nodes/pve1/qemu/101/config":                       {fixture: "qemu_config_101.json"},
		"/nodes/pve1/qemu/9000/config":                      {fixture: "qemu_config_9000.json"},
		"/nodes/pve1/lxc/200/config":                        {fixture: "lxc_config_200.json"},
		"/nodes/pve2/qemu/102/config":                       {status: 500, reason: "unable to read config: Input/output error", body: `{"data":null}`},
		"/nodes/pve1/lxc/200/interfaces":                    {fixture: "lxc_interfaces_200.json"},
		"/nodes/pve2/qemu/102/agent/network-get-interfaces": {fixture: "qemu_agent_interfaces_100.json"},
		"/nodes/pve1/qemu/100/agent/network-get-interfaces": {fixture: "qemu_agent_interfaces_100.json"},
		"/nodes/pve1/qemu/101/agent/network-get-interfaces": {
			status: 500, reason: "QEMU guest agent is not running", body: `{"data":null,"message":"QEMU guest agent is not running\n"}`,
		},
	}
}

// standaloneRoutes serves a single, non-clustered node "pve".
func standaloneRoutes() map[string]route {
	return map[string]route{
		"/version":                   {fixture: "version.json"},
		"/cluster/status":            {fixture: "cluster_status_standalone.json"},
		"/nodes":                     {fixture: "nodes_standalone.json"},
		"/cluster/resources?type=vm": {fixture: "cluster_resources_vm_standalone.json"},
		"/nodes/pve/storage":         {fixture: "node_storage_pve.json"},
		"/nodes/pve/qemu/100/config": {fixture: "qemu_config_standalone_100.json"},
		"/nodes/pve/qemu/100/agent/network-get-interfaces": {status: 500, reason: "QEMU guest agent is not running"},
	}
}
