package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newJSONLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func decodeLogLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("invalid log line %q: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func TestLoggerRecordsRequest(t *testing.T) {
	var buf bytes.Buffer
	h := RequestID(Logger(newJSONLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("hello"))
	})))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/things?secret=token", nil)
	req.Header.Set(RequestIDHeader, "req-1")
	h.ServeHTTP(httptest.NewRecorder(), req)

	lines := decodeLogLines(t, &buf)
	if len(lines) != 1 {
		t.Fatalf("expected 1 log line, got %d", len(lines))
	}
	l := lines[0]
	if l["level"] != "INFO" || l["method"] != "POST" || l["path"] != "/api/v1/things" ||
		l["status"] != float64(418) || l["bytes"] != float64(5) || l["request_id"] != "req-1" {
		t.Fatalf("unexpected log record: %v", l)
	}
	if strings.Contains(buf.String(), "secret=token") {
		t.Fatal("query string must never be logged")
	}
	if _, ok := l["duration_ms"]; !ok {
		t.Fatal("missing duration_ms")
	}
}

func TestLoggerWarnsOn5xxAndSkipsHealth(t *testing.T) {
	var buf bytes.Buffer
	h := Logger(newJSONLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if buf.Len() != 0 {
		t.Fatalf("health probes must not be logged: %s", buf.String())
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	lines := decodeLogLines(t, &buf)
	if len(lines) != 1 || lines[0]["level"] != "WARN" {
		t.Fatalf("expected a WARN line, got %v", lines)
	}
}

func TestRecovererWithLogger(t *testing.T) {
	var buf bytes.Buffer
	log := newJSONLogger(&buf)
	h := Recoverer(log)(Logger(log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	})))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"]["code"] != "internal" {
		t.Fatalf("unexpected body %q", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Fatal("panic value leaked to the client")
	}
	lines := decodeLogLines(t, &buf)
	if len(lines) != 2 {
		t.Fatalf("expected access log + panic log, got %d lines", len(lines))
	}
	if lines[0]["status"] != float64(500) {
		t.Fatalf("access log should record 500, got %v", lines[0]["status"])
	}
	if lines[1]["msg"] != "panic recovered" || lines[1]["stack"] == "" {
		t.Fatalf("unexpected panic log %v", lines[1])
	}
}

func TestRecovererAfterHeadersWritten(t *testing.T) {
	var buf bytes.Buffer
	h := Recoverer(newJSONLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		panic("late")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
		t.Fatalf("recoverer must not write after headers: %d %q", rec.Code, rec.Body.String())
	}
}

func TestRecovererRepanicsAbortHandler(t *testing.T) {
	var buf bytes.Buffer
	h := Recoverer(newJSONLogger(&buf))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler {
			t.Fatalf("expected ErrAbortHandler to propagate, got %v", rec)
		}
		if buf.Len() != 0 {
			t.Fatalf("ErrAbortHandler must not be logged: %s", buf.String())
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
}

func TestContextLogHandlerAddsRequestID(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(NewContextLogHandler(slog.NewJSONHandler(&buf, nil))).With("module", "test")
	log.InfoContext(WithRequestID(context.Background(), "abc"), "hello")
	log.InfoContext(context.Background(), "no id")
	lines := decodeLogLines(t, &buf)
	if lines[0]["request_id"] != "abc" || lines[0]["module"] != "test" {
		t.Fatalf("unexpected record %v", lines[0])
	}
	if _, ok := lines[1]["request_id"]; ok {
		t.Fatalf("request_id must be absent without context id: %v", lines[1])
	}
}

func TestResponseWriterUnwrapAndStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	rw := wrapResponseWriter(rec)
	if wrapResponseWriter(rw) != rw {
		t.Fatal("wrapResponseWriter must reuse an existing wrapper")
	}
	if rw.Status() != http.StatusOK {
		t.Fatalf("default status = %d", rw.Status())
	}
	if rw.Unwrap() != rec {
		t.Fatal("Unwrap must return the underlying writer")
	}
	rw.WriteHeader(http.StatusEarlyHints) // informational: not recorded
	rw.WriteHeader(http.StatusCreated)
	rw.WriteHeader(http.StatusInternalServerError) // superfluous: ignored
	if rw.Status() != http.StatusCreated {
		t.Fatalf("status = %d", rw.Status())
	}
}
