package ipam

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/infradash/infradash/internal/server/httpx"
)

// queryVersion parses the optional "version" filter (4 or 6; 0 when absent).
func queryVersion(r *http.Request) (int, error) {
	v, err := httpx.QueryEnum(r, "version", "4", "6")
	if err != nil || v == "" {
		return 0, err
	}
	return strconv.Atoi(v)
}

// queryInt parses an optional integer query parameter within [lo, hi].
func queryInt(r *http.Request, name string, def, lo, hi int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		return 0, httpx.FieldError(name, fmt.Sprintf("must be an integer between %d and %d", lo, hi))
	}
	return n, nil
}
