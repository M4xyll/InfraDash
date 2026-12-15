package telemetry

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/infradash/infradash/internal/server/httpx"
	"github.com/infradash/infradash/pkg/protocol"
)

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func agentRequest(body []byte, encoding string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, protocol.PathReport, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if encoding != "" {
		r.Header.Set("Content-Encoding", encoding)
	}
	return r
}

func errStatus(t *testing.T, err error) int {
	t.Helper()
	e, ok := httpx.AsError(err)
	if !ok {
		t.Fatalf("expected *httpx.Error, got %v", err)
	}
	return e.Status
}

func TestReadAgentBodyPlainAndGzip(t *testing.T) {
	payload := []byte(`{"protocol_version":1,"future_field":{"x":1}}`)
	for _, tc := range []struct {
		name, enc string
		body      []byte
	}{
		{"plain", "", payload},
		{"identity", "identity", payload},
		{"gzip", "gzip", gzipBytes(t, payload)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := readAgentBody(httptest.NewRecorder(), agentRequest(tc.body, tc.enc), 1024)
			if err != nil {
				t.Fatal(err)
			}
			var rep protocol.Report
			if err := decodeAgentJSON(data, &rep); err != nil {
				t.Fatalf("lenient decode rejected an unknown field: %v", err)
			}
			if rep.ProtocolVersion != 1 {
				t.Fatalf("decoded %+v", rep)
			}
		})
	}
}

func TestReadAgentBodyGzipBomb(t *testing.T) {
	// 64 MiB of zeros compress to ~64 KiB: the decompressed limit must stop
	// reading long before the whole stream is inflated.
	bomb := gzipBytes(t, make([]byte, 64<<20))
	if len(bomb) > protocol.MaxReportBytes {
		t.Fatalf("test bomb unexpectedly large: %d", len(bomb))
	}
	_, err := readAgentBody(httptest.NewRecorder(), agentRequest(bomb, "gzip"), protocol.MaxReportBytes)
	if got := errStatus(t, err); got != http.StatusRequestEntityTooLarge {
		t.Fatalf("gzip bomb: status %d, want 413", got)
	}
	if e, _ := httpx.AsError(err); e.Code != httpx.CodePayloadTooLarge {
		t.Fatalf("code %q", e.Code)
	}
}

func TestReadAgentBodyLimits(t *testing.T) {
	exact := bytes.Repeat([]byte(" "), 99)
	exact = append(exact, '1')
	if _, err := readAgentBody(httptest.NewRecorder(), agentRequest(exact, ""), 100); err != nil {
		t.Fatalf("body at the limit refused: %v", err)
	}
	over := append(exact, ' ')
	if got := errStatus(t, func() error {
		_, err := readAgentBody(httptest.NewRecorder(), agentRequest(over, ""), 100)
		return err
	}()); got != http.StatusRequestEntityTooLarge {
		t.Fatalf("plain body over limit: %d", got)
	}

	cases := []struct {
		name   string
		req    *http.Request
		status int
	}{
		{"bad gzip", agentRequest([]byte("not gzip at all"), "gzip"), http.StatusBadRequest},
		{"truncated gzip", agentRequest(gzipBytes(t, []byte(`{"a":1}`))[:12], "gzip"), http.StatusBadRequest},
		{"unknown encoding", agentRequest([]byte(`{}`), "br"), http.StatusUnsupportedMediaType},
		{"empty", agentRequest(nil, ""), http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := readAgentBody(httptest.NewRecorder(), tc.req, 100)
			if got := errStatus(t, err); got != tc.status {
				t.Fatalf("status %d, want %d", got, tc.status)
			}
		})
	}
	xml := agentRequest([]byte(`<a/>`), "")
	xml.Header.Set("Content-Type", "application/xml")
	if _, err := readAgentBody(httptest.NewRecorder(), xml, 100); errStatus(t, err) != http.StatusUnsupportedMediaType {
		t.Fatal("non-JSON content type accepted")
	}
}

func TestDecodeAgentJSONErrors(t *testing.T) {
	var rep protocol.Report
	if err := decodeAgentJSON([]byte(`{"protocol_version":"one"}`), &rep); errStatus(t, err) != http.StatusUnprocessableEntity {
		t.Fatal("type error not reported as validation error")
	}
	if err := decodeAgentJSON([]byte(`{"protocol_version":1} trailing`), &rep); errStatus(t, err) != http.StatusBadRequest {
		t.Fatal("trailing data accepted")
	}
}

func TestBearerToken(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	if _, ok := bearerToken(r); ok {
		t.Fatal("missing header accepted")
	}
	r.Header.Set("Authorization", "bearer  ida_abc ")
	if tok, ok := bearerToken(r); !ok || tok != "ida_abc" {
		t.Fatalf("got %q %v", tok, ok)
	}
	r.Header.Set("Authorization", "Basic Zm9v")
	if _, ok := bearerToken(r); ok {
		t.Fatal("basic auth accepted")
	}
}

func TestValidTokenFormat(t *testing.T) {
	good := "ida_" + strings.Repeat("aZ09", 10)
	if !validTokenFormat(good, protocol.AgentTokenPrefix) {
		t.Fatal("valid token refused")
	}
	for _, bad := range []string{
		"", "ida_", good + "x", good[:len(good)-1], "ide_" + strings.Repeat("aZ09", 10),
		"ida_" + strings.Repeat("aZ0-", 10), "ida_" + strings.Repeat("é", 20),
	} {
		if validTokenFormat(bad, protocol.AgentTokenPrefix) {
			t.Errorf("accepted %q", bad)
		}
	}
}
