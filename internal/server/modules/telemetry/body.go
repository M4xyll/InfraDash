package telemetry

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/infradash/infradash/internal/server/httpx"
)

// errPayloadTooLarge is answered when a body exceeds its limit; the agent
// reacts by resending its report without inventory.
var errPayloadTooLarge = httpx.NewError(http.StatusRequestEntityTooLarge, httpx.CodePayloadTooLarge,
	"Request body is too large")

// readAgentBody reads an agent request body, transparently decompressing
// gzip. limit applies to the DECOMPRESSED size so a small compressed body
// cannot expand into gigabytes (zip bomb): decompression stops as soon as
// limit+1 bytes have been produced.
func readAgentBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		return nil, httpx.NewError(http.StatusUnsupportedMediaType, httpx.CodeBadRequest, "Content-Type must be application/json")
	}
	// Compressed data is never meaningfully larger than its plain form, so
	// the raw stream gets the same bound.
	raw := http.MaxBytesReader(w, r.Body, limit)
	var src io.Reader = raw
	switch enc := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding"))); enc {
	case "", "identity":
	case "gzip", "x-gzip":
		zr, err := gzip.NewReader(raw)
		if err != nil {
			return nil, bodyReadError(err, "Malformed gzip body")
		}
		defer zr.Close()
		src = zr
	default:
		return nil, httpx.NewError(http.StatusUnsupportedMediaType, httpx.CodeBadRequest, "Unsupported Content-Encoding")
	}
	data, err := io.ReadAll(io.LimitReader(src, limit+1))
	if err != nil {
		return nil, bodyReadError(err, "Malformed request body")
	}
	if int64(len(data)) > limit {
		return nil, errPayloadTooLarge
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, httpx.BadRequest("Request body must not be empty")
	}
	return data, nil
}

func bodyReadError(err error, msg string) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return errPayloadTooLarge
	}
	return httpx.BadRequest(msg)
}

// decodeAgentJSON decodes data leniently: unknown fields are accepted so
// newer agents keep working with an older server (forward compatibility).
func decodeAgentJSON(data []byte, dst any) error {
	if err := json.Unmarshal(data, dst); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) && typeErr.Field != "" {
			return httpx.FieldError(typeErr.Field, "has an invalid type")
		}
		return httpx.BadRequest("Malformed JSON body")
	}
	return nil
}
