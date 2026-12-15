package proxmox

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestTokenNeverInErrorStrings(t *testing.T) {
	echo := "PVEAPIToken=" + testTokenID + "=" + testSecret
	f := newFakePVE(t, map[string]route{
		// A misbehaving proxy echoing the request header in the reason phrase and body.
		"/version": {status: http.StatusForbidden, reason: "denied for " + echo,
			body: `{"data":null,"message":"header was ` + echo + `","errors":{"token":"` + testSecret + `"}}`},
		"/nodes": {status: http.StatusBadRequest, reason: "Parameter verification failed.",
			body: `{"data":null,"errors":{"node":"invalid format - ` + testSecret + `"}}`},
	})
	c := f.client(t)

	_, err := c.Version(context.Background())
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.StatusCode != http.StatusForbidden || apiErr.Path != "/version" || apiErr.Method != http.MethodGet {
		t.Errorf("APIError = %+v", apiErr)
	}
	_, err2 := c.Nodes(context.Background())
	for _, e := range []error{err, err2} {
		msg := e.Error()
		if strings.Contains(msg, testSecret) || strings.Contains(msg, testTokenID) {
			t.Fatalf("error leaks credentials: %s", msg)
		}
		if !strings.Contains(msg, "[REDACTED]") {
			t.Errorf("expected redaction marker in %q", msg)
		}
	}
	if !IsAuthError(err) || IsNotFound(err) {
		t.Errorf("IsAuthError/IsNotFound misclassify %v", err)
	}
}

func TestWrongTokenIsAuthError(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	opts := f.pinnedOptions()
	opts.TokenSecret = "00000000-0000-0000-0000-000000000000"
	c, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Version(context.Background())
	if StatusCode(err) != http.StatusUnauthorized || !IsAuthError(err) {
		t.Fatalf("error = %v, want 401", err)
	}
	if !strings.Contains(err.Error(), "authentication failure") || !strings.Contains(err.Error(), "/version") {
		t.Errorf("error should carry the reason and the path: %v", err)
	}
	if strings.Contains(err.Error(), opts.TokenSecret) {
		t.Fatalf("error leaks the secret: %v", err)
	}
}

func TestAPIErrorMessageFromReasonPhrase(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	_, err := f.client(t).QemuAgentInterfaces(context.Background(), "pve1", 101)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.StatusCode != 500 || apiErr.Message != "QEMU guest agent is not running" {
		t.Errorf("APIError = %+v", apiErr)
	}
	if apiErr.Path != "/nodes/pve1/qemu/101/agent/network-get-interfaces" {
		t.Errorf("Path = %q", apiErr.Path)
	}
}

func TestNotFound(t *testing.T) {
	f := newFakePVE(t, map[string]route{"/nodes/pve1/qemu/999/config": {status: 404, body: `{"data":null}`}})
	_, err := f.client(t).QemuConfig(context.Background(), "pve1", 999)
	if !IsNotFound(err) {
		t.Fatalf("error = %v, want 404", err)
	}
}

func TestInvalidArgumentsNeverReachServer(t *testing.T) {
	f := newFakePVE(t, clusteredRoutes())
	c := f.client(t)
	ctx := context.Background()
	calls := map[string]func() error{
		"traversal node": func() error { _, err := c.NodeStorage(ctx, "../cluster"); return err },
		"slash node":     func() error { _, err := c.NodeStatus(ctx, "pve1/qemu"); return err },
		"empty node":     func() error { _, err := c.NodeStatus(ctx, ""); return err },
		"query node":     func() error { _, err := c.LXCConfig(ctx, "pve1?x=1", 200); return err },
		"zero vmid":      func() error { _, err := c.QemuConfig(ctx, "pve1", 0); return err },
		"huge vmid":      func() error { _, err := c.LXCInterfaces(ctx, "pve1", 1_000_000_000); return err },
		"resource type":  func() error { _, err := c.ClusterResources(ctx, "qemu"); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s: error = %v, want ErrInvalidArgument", name, err)
		}
	}
}

func TestRedactorClean(t *testing.T) {
	r := newRedactor("user@pve!tok", "s3cr3t")
	got := r.clean("a\x00b\nuser@pve!tok=s3cr3t   end")
	if got != "a b [REDACTED]=[REDACTED] end" {
		t.Errorf("clean = %q", got)
	}
	long := r.clean(strings.Repeat("é", 600))
	if len(long) > maxMessageLen+len("…") || !strings.HasSuffix(long, "…") {
		t.Errorf("clean did not truncate: len=%d", len(long))
	}
}
