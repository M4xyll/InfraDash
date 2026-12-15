package httpx

import (
	"context"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// List is the standard paginated list envelope.
type List[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// NewList builds a List, never encoding a null items array.
func NewList[T any](items []T, total int, p Page) List[T] {
	if items == nil {
		items = []T{}
	}
	return List[T]{Items: items, Total: total, Limit: p.Limit, Offset: p.Offset}
}

// Items is the envelope for unpaginated collections: {"items": [...]}.
type Items[T any] struct {
	Items []T `json:"items"`
}

// NewItems builds an Items envelope, never encoding null.
func NewItems[T any](items []T) Items[T] {
	if items == nil {
		items = []T{}
	}
	return Items[T]{Items: items}
}

// Page holds pagination parameters.
type Page struct {
	Limit  int
	Offset int
}

const (
	DefaultLimit = 50
	MaxLimit     = 500
)

// ParsePage reads limit/offset query parameters (default 50, max 500).
func ParsePage(r *http.Request) (Page, error) {
	return ParsePageMax(r, DefaultLimit, MaxLimit)
}

// ParsePageMax is ParsePage with custom default and maximum.
func ParsePageMax(r *http.Request, def, max int) (Page, error) {
	p := Page{Limit: def}
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > max {
			return p, FieldError("limit", "must be between 1 and "+strconv.Itoa(max))
		}
		p.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 10_000_000 {
			return p, FieldError("offset", "must be a positive integer")
		}
		p.Offset = n
	}
	return p, nil
}

// PathUUID returns the named chi URL parameter, validated as a UUID.
func PathUUID(r *http.Request, name string) (string, error) {
	v := chi.URLParam(r, name)
	id, err := uuid.Parse(v)
	if err != nil {
		return "", NotFound("")
	}
	return id.String(), nil
}

// QueryUUID returns an optional UUID query parameter ("" when absent).
func QueryUUID(r *http.Request, name string) (string, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return "", nil
	}
	id, err := uuid.Parse(v)
	if err != nil {
		return "", FieldError(name, "must be a valid UUID")
	}
	return id.String(), nil
}

// QueryBool returns an optional boolean query parameter (nil when absent).
func QueryBool(r *http.Request, name string) (*bool, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return nil, FieldError(name, "must be true or false")
	}
	return &b, nil
}

// QueryTime returns an optional RFC 3339 query parameter (nil when absent).
func QueryTime(r *http.Request, name string) (*time.Time, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, FieldError(name, "must be an RFC 3339 timestamp")
	}
	t = t.UTC()
	return &t, nil
}

// QueryEnum returns an optional query parameter restricted to allowed values.
func QueryEnum(r *http.Request, name string, allowed ...string) (string, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return "", nil
	}
	for _, a := range allowed {
		if v == a {
			return v, nil
		}
	}
	return "", FieldError(name, "must be one of: "+strings.Join(allowed, ", "))
}

// QuerySearch returns the trimmed "q" parameter, limited to 200 characters.
func QuerySearch(r *http.Request) string {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 200 {
		q = q[:200]
	}
	return q
}

// TimeRange values accepted by metric endpoints.
var TimeRanges = map[string]time.Duration{
	"1h":  time.Hour,
	"6h":  6 * time.Hour,
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
	"30d": 30 * 24 * time.Hour,
}

// QueryRange parses the "range" parameter (default def).
func QueryRange(r *http.Request, def string) (string, time.Duration, error) {
	v := r.URL.Query().Get("range")
	if v == "" {
		v = def
	}
	d, ok := TimeRanges[v]
	if !ok {
		return "", 0, FieldError("range", "must be one of 1h, 6h, 24h, 7d, 30d")
	}
	return v, d, nil
}

// --- client IP -------------------------------------------------------------

type ctxKey int

const clientIPKey ctxKey = 1

// WithClientIP stores the resolved client IP in the context (set by the
// real-IP middleware, which honours trusted proxies only).
func WithClientIP(ctx context.Context, ip netip.Addr) context.Context {
	return context.WithValue(ctx, clientIPKey, ip)
}

// ClientIP returns the resolved client IP (invalid Addr when unknown).
func ClientIP(ctx context.Context) netip.Addr {
	ip, _ := ctx.Value(clientIPKey).(netip.Addr)
	return ip
}

// ClientIPString returns the client IP as a string ("" when unknown).
func ClientIPString(ctx context.Context) string {
	ip := ClientIP(ctx)
	if !ip.IsValid() {
		return ""
	}
	return ip.String()
}

// --- effective scheme ------------------------------------------------------

const schemeKey ctxKey = 2

// WithScheme stores the effective request scheme ("http"/"https"), resolved by
// the real-IP middleware (X-Forwarded-Proto is honoured from trusted proxies only).
func WithScheme(ctx context.Context, scheme string) context.Context {
	return context.WithValue(ctx, schemeKey, scheme)
}

// Scheme returns the effective scheme of the request.
func Scheme(r *http.Request) string {
	if s, ok := r.Context().Value(schemeKey).(string); ok && s != "" {
		return s
	}
	if r.TLS != nil {
		return "https"
	}
	return "http"
}
